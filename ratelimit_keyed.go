package httputil

import (
	"container/heap"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Keyed rate limiter defaults.
const (
	DefaultRateLimit  = 100
	DefaultRateWindow = time.Minute
	DefaultRateTTL    = 10 * time.Minute
)

const (
	headerRetryAfter     = "Retry-After"
	rateLimitExceededMsg = "rate limit exceeded"
)

// errKeyedLimitZero and friends are classified as Rejection: an invalid
// rate-limit config is unacceptable input.
const (
	codeRatelimitKeyedLimitZero     = Code("ratelimit.keyed_limit_zero")
	codeRatelimitKeyedWindowZero    = Code("ratelimit.keyed_window_zero")
	codeRatelimitKeyedTTLNegative   = Code("ratelimit.keyed_ttl_negative")
	codeRatelimitKeyedBurstTooLarge = Code("ratelimit.keyed_burst_too_large")
)

var (
	errKeyedLimitZero = codeRatelimitKeyedLimitZero.Rejection(
		"KeyedRateLimiterConfig.Limit must be greater than zero",
	)
	errKeyedWindowZero = codeRatelimitKeyedWindowZero.Rejection(
		"KeyedRateLimiterConfig.Window must be greater than zero",
	)
	errKeyedTTLNegative = codeRatelimitKeyedTTLNegative.Rejection(
		"KeyedRateLimiterConfig.TTL must not be negative",
	)
	errKeyedBurstTooLarge = codeRatelimitKeyedBurstTooLarge.Rejection(
		"KeyedRateLimiterConfig.Burst must not exceed math.MaxInt32",
	)
)

// KeyExtractor extracts a rate-limit key from an HTTP request.
// Return "" if the request should not be rate-limited (always allowed).
// Common extractors: RemoteAddr, header value, user ID from context.
//
// Warning: if a custom KeyExtractor accidentally returns "" for every request,
// all clients share a single rate-limit bucket, effectively disabling per-client
// rate limiting. Use [KeyExtractorFromRemoteAddr] or [KeyExtractorFromClientIP]
// for safe defaults that never return "".
type KeyExtractor func(r *http.Request) string

// KeyExtractorFromRemoteAddr returns a KeyExtractor that uses the request's
// RemoteAddr as the rate-limit key.
//
// Caveat: RemoteAddr includes the client port, so the key is per TCP
// connection, not per client. HTTP connection pooling and churn (every new
// connection = a fresh bucket) make the effective budget much larger than
// the configured Limit; a client that opens a connection per request is
// effectively unlimited. For per-client-IP budgets use
// [KeyExtractorFromClientIP] instead.
func KeyExtractorFromRemoteAddr() KeyExtractor {
	return func(r *http.Request) string {
		return r.RemoteAddr
	}
}

// KeyExtractorFromClientIP returns a KeyExtractor that uses [ClientIP] to
// resolve the real client IP, respecting X-Forwarded-For and X-Real-IP
// headers. Use this when deployed behind a trusted reverse proxy.
func KeyExtractorFromClientIP() KeyExtractor {
	return ClientIP
}

// KeyedRateLimiterConfig configures the token-bucket rate limiter per key.
type KeyedRateLimiterConfig struct {
	// Limit is the maximum number of requests per Window.
	Limit uint
	// Window is the time period for which Limit applies.
	Window time.Duration
	// Burst is the maximum burst size (can be greater than Limit).
	// Zero defaults to Limit.
	Burst uint
	// KeyExtractor produces the rate-limit key from a request.
	// If nil, all requests share a single key —effectively a global rate limit.
	// If an extractor returns empty string for a request, that request is
	// exempt from rate limiting (always allowed).
	KeyExtractor KeyExtractor
	// TTL is how long an idle limiter entry is kept before eviction.
	// Zero defaults to 10 minutes.
	TTL time.Duration
	// MaxKeys caps the number of tracked rate-limit keys.
	// When exceeded, the oldest entry (by last access time) is evicted.
	// The access stamp is refreshed on the slow path only, so a continuously
	// hot key refreshes at most once per TTL; eviction victim choice is
	// therefore approximate within one TTL window.
	// Zero means no cap (unbounded growth).
	MaxKeys uint
	// OnAllowed is called when a request passes rate limiting.
	OnAllowed func(r *http.Request)
	// OnRejected is called when a request is rejected due to rate limiting.
	// Contract: invoked synchronously on the request goroutine BEFORE the
	// rejection response is written, so it must not block (it is on the hot
	// path) and must not write to the ResponseWriter — RejectionHandler (or
	// the built-in 429 writer) exclusively owns the response. Observers that
	// need the response should hook RejectionHandler instead.
	OnRejected func(r *http.Request, retryAfter string)
	// RejectionHandler writes the response for rejected requests.
	// Default: writes 429 Too Many Requests with Retry-After header.
	RejectionHandler func(w http.ResponseWriter, r *http.Request, retryAfter string)
	// Now returns the limiter's notion of the current time. It stamps entry
	// last-use times, drives TTL eviction, and is handed to the underlying
	// token bucket for refill math, so one injected clock controls the whole
	// limiter — tests advance time deterministically instead of sleeping.
	// Zero defaults to time.Now. The function must be safe for concurrent
	// use: the limiter calls it on request goroutines.
	Now func() time.Time
}

// DefaultKeyedRateLimiterConfig returns a KeyedRateLimiterConfig with sensible
// production defaults: 100 requests per minute per client IP, burst equal to
// the limit, 10-minute TTL for idle entries.
func DefaultKeyedRateLimiterConfig() KeyedRateLimiterConfig {
	return KeyedRateLimiterConfig{
		Limit:        DefaultRateLimit,
		Window:       DefaultRateWindow,
		Burst:        0, // buildKeyedRateLimiter defaults to Limit when zero
		KeyExtractor: KeyExtractorFromClientIP(),
		TTL:          DefaultRateTTL,
	}
}

// Validate checks the KeyedRateLimiterConfig for invalid values. Returns nil
// if the config is usable, or a descriptive error otherwise. The constructor
// ([NewKeyedRateLimiter] / [KeyedRateLimiterMiddleware]) calls Validate at
// construction time, but applies defaults first — so a direct Validate call
// catches zero-value Limit and Window errors that default-filling would mask.
//
// Note: this method intentionally does NOT fill in defaults — validation is
// for catching user errors, not for silently coercing zero values. Defaults
// are applied by buildKeyedRateLimiter at middleware construction time.
// Burst=0 is allowed (it defaults to Limit at construction time), so the
// only fields that fail validation are those whose zero values would break
// rate calculation: Limit (must be > 0) and Window (must be > 0), and
// TTL (must not be negative; zero is valid and defaults to 10 minutes).
// Burst above math.MaxInt32 is rejected: the bucket size is converted to a
// signed int for golang.org/x/time/rate, which overflows on 32-bit platforms.
func (c KeyedRateLimiterConfig) Validate() error {
	if c.Limit == 0 {
		return errKeyedLimitZero
	}

	if c.Window <= 0 {
		return errKeyedWindowZero.WithContextAny("window", c.Window)
	}

	if c.TTL < 0 {
		return errKeyedTTLNegative.WithContextAny("ttl", c.TTL)
	}

	if c.Burst > math.MaxInt32 {
		return errKeyedBurstTooLarge.WithContextAny("burst", c.Burst)
	}

	return nil
}

// KeyedRateLimiter wraps rate-limiting middleware and exposes monitoring.
// Create one with [NewKeyedRateLimiter] when you need to track the number of
// active rate-limit keys via ActiveKeys.
type KeyedRateLimiter struct {
	middleware func(http.Handler) http.Handler
	limiter    *perKeyLimiter
}

// ActiveKeys returns the number of currently tracked rate-limit keys.
func (rl *KeyedRateLimiter) ActiveKeys() int {
	return rl.limiter.Len()
}

// Check tests whether the request is allowed under the rate limit.
// Returns (true, "") if allowed, (false, retryAfter) if rejected.
//
// Tokens are consumed at admission: the decision is instantaneous and
// request cancellation does not refund the consumed budget (see
// docs/planning/2026-08-29_21-30_rate-limiter-ctx-cancellation-design-note.md).
func (rl *KeyedRateLimiter) Check(r *http.Request) (bool, string) {
	return rl.limiter.allow(r)
}

// Middleware returns the underlying middleware function.
func (rl *KeyedRateLimiter) Middleware() func(http.Handler) http.Handler {
	return rl.middleware
}

// NewKeyedRateLimiter creates a KeyedRateLimiter with monitoring capabilities.
// Use this when you need to track the number of active rate-limit keys.
// For simple usage without monitoring, use [KeyedRateLimiterMiddleware].
func NewKeyedRateLimiter(cfg KeyedRateLimiterConfig) *KeyedRateLimiter {
	return buildKeyedRateLimiter(cfg)
}

// KeyedRateLimiterMiddleware returns HTTP middleware that rate-limits requests
// using a token bucket per key.
//
// If the rate limit is exceeded the middleware responds with 429 Too Many
// Requests and a Retry-After header in seconds. The default value is the
// configured Window in whole seconds (truncated); custom RejectionHandler
// and OnRejected callbacks receive the same string.
//
// Tokens are consumed at admission: the decision is instantaneous and request
// cancellation does not refund the consumed budget.
//
// The internal per-key limiter map uses min-heap-based eviction (default
// 10 min TTL). For monitoring, use [NewKeyedRateLimiter] instead.
func KeyedRateLimiterMiddleware(cfg KeyedRateLimiterConfig) func(http.Handler) http.Handler {
	return buildKeyedRateLimiter(cfg).Middleware()
}

// fillRateDefaults substitutes DefaultRateLimit and DefaultRateWindow for a
// zero limit and a non-positive window. Both keyed limiter constructors go
// through it, so "zero means the default" reads the same for every limiter.
func fillRateDefaults(limit uint, window time.Duration) (uint, time.Duration) {
	if limit == 0 {
		limit = DefaultRateLimit
	}

	if window <= 0 {
		window = DefaultRateWindow
	}

	return limit, window
}

// clockOrDefault substitutes time.Now for a nil clock seam.
func clockOrDefault(now func() time.Time) func() time.Time {
	if now == nil {
		return time.Now
	}

	return now
}

func buildKeyedRateLimiter(cfg KeyedRateLimiterConfig) *KeyedRateLimiter {
	cfg.Limit, cfg.Window = fillRateDefaults(cfg.Limit, cfg.Window)

	if cfg.Burst == 0 {
		cfg.Burst = cfg.Limit
	}

	validateConfig("KeyedRateLimiterConfig", cfg.Validate())

	cfg.Now = clockOrDefault(cfg.Now)

	limit := rate.Limit(float64(cfg.Limit) / cfg.Window.Seconds())
	retryAfter := strconv.Itoa(int(cfg.Window.Seconds()))

	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = DefaultRateTTL
	}

	lim := newPerKeyLimiter(
		cfg.Now, limit, cfg.Burst,
		cfg.KeyExtractor, retryAfter, ttl, cfg.MaxKeys,
	)

	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retryAfter := lim.allow(r)
			if !allowed {
				if cfg.OnRejected != nil {
					cfg.OnRejected(r, retryAfter)
				}

				if cfg.RejectionHandler != nil {
					cfg.RejectionHandler(w, r, retryAfter)
				} else {
					w.Header().Set(headerRetryAfter, retryAfter)
					w.WriteHeader(http.StatusTooManyRequests)

					writeCommittedBody(w, []byte(rateLimitExceededMsg))
				}

				return
			}

			if cfg.OnAllowed != nil {
				cfg.OnAllowed(r)
			}

			next.ServeHTTP(w, r)
		})
	}

	return &KeyedRateLimiter{middleware: mw, limiter: lim}
}

// ---------------------------------------------------------------------------
// Internal: per-key limiter with min-heap eviction
// ---------------------------------------------------------------------------

type limiterEntry struct {
	lim      *rate.Limiter
	lastUsed time.Time
	heapRef  *evictionEntry
}

type perKeyLimiter struct {
	mu           sync.RWMutex
	limit        rate.Limit
	burst        uint
	retryAfter   string
	keyExtractor KeyExtractor
	limiters     map[string]*limiterEntry
	heap         *evictionHeap
	ttl          time.Duration
	maxKeys      uint
	now          func() time.Time
}

func newPerKeyLimiter(
	nowFunc func() time.Time,
	l rate.Limit,
	burst uint,
	extractor KeyExtractor,
	retryAfter string,
	ttl time.Duration,
	maxKeys uint,
) *perKeyLimiter {
	return &perKeyLimiter{
		mu:           sync.RWMutex{},
		limit:        l,
		burst:        burst,
		retryAfter:   retryAfter,
		keyExtractor: extractor,
		limiters:     make(map[string]*limiterEntry),
		heap:         &evictionHeap{},
		ttl:          ttl,
		maxKeys:      maxKeys,
		now:          nowFunc,
	}
}

func (p *perKeyLimiter) allow(r *http.Request) (bool, string) {
	var key string
	if p.keyExtractor != nil {
		key = p.keyExtractor(r)
	}

	if key == "" && p.keyExtractor != nil {
		return true, ""
	}

	lim := p.limiter(key)
	if lim.AllowN(p.now(), 1) {
		return true, ""
	}

	return false, p.retryAfter
}

func (p *perKeyLimiter) limiter(key string) *rate.Limiter {
	p.mu.RLock()

	entry, ok := p.limiters[key]
	if ok && p.now().Sub(entry.lastUsed) < p.ttl {
		p.mu.RUnlock()

		return entry.lim
	}

	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	p.evictStale()

	if entry, ok := p.limiters[key]; ok {
		entry.lastUsed = p.now()
		if entry.heapRef != nil {
			// The limiter ranks its heap nodes by last use: the idlest entry
			// is evicted first.
			entry.heapRef.rank = entry.lastUsed
			heap.Fix(p.heap, entry.heapRef.index)
		}

		return entry.lim
	}

	p.evictOldestIfAtCapacity()

	lim := rate.NewLimiter(p.limit, int(p.burst))
	now := p.now()
	heapRef := &evictionEntry{key: key, rank: now, index: -1}
	newEntry := &limiterEntry{lim: lim, lastUsed: now, heapRef: heapRef}
	p.limiters[key] = newEntry
	heap.Push(p.heap, heapRef)

	return lim
}

// Len returns the number of active rate-limited keys.
func (p *perKeyLimiter) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return len(p.limiters)
}

func (p *perKeyLimiter) evictStale() {
	now := p.now()

	for p.heap.Len() > 0 {
		oldest := (*p.heap)[0]
		if now.Sub(oldest.rank) <= p.ttl {
			break
		}

		heap.Pop(p.heap)

		if entry, ok := p.limiters[oldest.key]; ok && entry.lastUsed.Equal(oldest.rank) {
			delete(p.limiters, oldest.key)
		}
	}
}

func (p *perKeyLimiter) evictOldestIfAtCapacity() {
	if p.maxKeys == 0 || uint(len(p.limiters)) < p.maxKeys {
		return
	}

	for p.heap.Len() > 0 {
		oldest, ok := heap.Pop(p.heap).(*evictionEntry)
		if !ok {
			continue
		}

		if entry, exists := p.limiters[oldest.key]; exists &&
			entry.lastUsed.Equal(oldest.rank) {
			delete(p.limiters, oldest.key)

			return
		}
	}
}

// --- Min-heap for O(log n) eviction ---

// evictionEntry is one key's node in an evictionHeap. rank is the instant
// the heap orders by, earliest first: the token-bucket limiter ranks its nodes
// by last use (the idlest entry evicted first), the window counter by window
// expiry (the entry about to free its budget evicted first).
type evictionEntry struct {
	key   string
	rank  time.Time
	index int
}

type evictionHeap []*evictionEntry

func (h *evictionHeap) Len() int           { return len(*h) }
func (h *evictionHeap) Less(i, j int) bool { return (*h)[i].rank.Before((*h)[j].rank) }
func (h *evictionHeap) Swap(i, j int) {
	(*h)[i], (*h)[j] = (*h)[j], (*h)[i]
	(*h)[i].index = i
	(*h)[j].index = j
}

func (h *evictionHeap) Push(x any) {
	entry, ok := x.(*evictionEntry)
	if !ok {
		return
	}

	entry.index = len(*h)
	*h = append(*h, entry)
}

func (h *evictionHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*h = old[:n-1]

	return item
}

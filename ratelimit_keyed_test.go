package httputil

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestKeyedRateLimiterMiddleware_AllowsUnderLimit(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:        10,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
	}

	handler := KeyedRateLimiterMiddleware(
		cfg,
	)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	for range 5 {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "1.2.3.4:1234"
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	}
}

func TestKeyedRateLimiterMiddleware_RejectsOverLimit(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:        2,
		Window:       time.Minute,
		Burst:        2,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
	}

	handler := KeyedRateLimiterMiddleware(
		cfg,
	)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	for range 2 {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rec.Code)
	}

	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After header missing")
	}
}

func TestKeyedRateLimiter_EmptyKeyExempt(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  1,
		Window: time.Minute,
		KeyExtractor: func(_ *http.Request) string {
			return ""
		},
	}

	handler := KeyedRateLimiterMiddleware(
		cfg,
	)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	for range 10 {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("empty key should always be allowed, got %d", rec.Code)
		}
	}
}

func TestNewKeyedRateLimiter_ActiveKeys(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:        100,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
	}

	rl := NewKeyedRateLimiter(cfg)

	for _, addr := range []string{"1.1.1.1:1", "2.2.2.2:2", "3.3.3.3:3"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		_, _ = rl.Check(req)
	}

	if count := rl.ActiveKeys(); count != 3 {
		t.Fatalf("ActiveKeys = %d, want 3", count)
	}
}

func TestKeyedRateLimiter_MaxKeysCap(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:        100,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		MaxKeys:      2,
	}

	rl := NewKeyedRateLimiter(cfg)

	for _, addr := range []string{"1.1.1.1:1", "2.2.2.2:2", "3.3.3.3:3"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		_, _ = rl.Check(req)
	}

	if count := rl.ActiveKeys(); count > 2 {
		t.Fatalf("ActiveKeys = %d, want <= 2 (MaxKeys cap)", count)
	}
}

func TestEvictionHeapPushNonPtr(t *testing.T) {
	t.Parallel()

	h := &evictionHeap{}
	h.Push("not a pointer")

	if h.Len() != 0 {
		t.Errorf("Push(non-pointer) should be ignored, got len=%d", h.Len())
	}
}

func TestDefaultKeyedRateLimiterConfig(t *testing.T) {
	t.Parallel()

	cfg := DefaultKeyedRateLimiterConfig()
	if cfg.Limit != DefaultRateLimit {
		t.Errorf("Limit = %d, want %d", cfg.Limit, DefaultRateLimit)
	}

	if cfg.Window != DefaultRateWindow {
		t.Errorf("Window = %v, want %v", cfg.Window, DefaultRateWindow)
	}
}

// ---------------------------------------------------------------------------
// Coverage closure tests for KeyedRateLimiter
// ---------------------------------------------------------------------------

func TestKeyedRateLimiterMiddleware_OnAllowedCallback(t *testing.T) {
	t.Parallel()

	var allowedCount int

	cfg := KeyedRateLimiterConfig{
		Limit:        100,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		OnAllowed: func(_ *http.Request) {
			allowedCount++
		},
	}

	handler := KeyedRateLimiterMiddleware(cfg)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	handler.ServeHTTP(rec, req)

	if allowedCount != 1 {
		t.Fatalf("expected OnAllowed called once, got %d", allowedCount)
	}
}

func TestKeyedRateLimiterMiddleware_OnRejectedCallback(t *testing.T) {
	t.Parallel()

	var rejectedCount int

	var capturedRetryAfter string

	cfg := KeyedRateLimiterConfig{
		Limit:        1,
		Window:       time.Minute,
		Burst:        1,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		OnRejected: func(_ *http.Request, retryAfter string) {
			rejectedCount++
			capturedRetryAfter = retryAfter
		},
	}

	handler := KeyedRateLimiterMiddleware(cfg)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	// First request: allowed.
	handler.ServeHTTP(httptest.NewRecorder(), req)

	// Second request: rejected.
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if rejectedCount != 1 {
		t.Fatalf("expected OnRejected called once, got %d", rejectedCount)
	}

	if capturedRetryAfter == "" {
		t.Fatal("expected non-empty retryAfter")
	}
}

func TestKeyedRateLimiterMiddleware_RejectionHandler(t *testing.T) {
	t.Parallel()

	var handlerCalled bool

	cfg := KeyedRateLimiterConfig{
		Limit:        1,
		Window:       time.Minute,
		Burst:        1,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		RejectionHandler: func(w http.ResponseWriter, _ *http.Request, _ string) {
			handlerCalled = true
			w.WriteHeader(http.StatusServiceUnavailable)
		},
	}

	handler := KeyedRateLimiterMiddleware(cfg)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	// First request: allowed.
	handler.ServeHTTP(httptest.NewRecorder(), req)

	// Second request: rejected by custom handler.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !handlerCalled {
		t.Fatal("custom RejectionHandler was not called")
	}

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 from custom handler, got %d", rec.Code)
	}
}

func TestPerKeyLimiter_EvictStale(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:        100,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		TTL:          100 * time.Millisecond,
	}

	rl := NewKeyedRateLimiter(cfg)

	// Create entries for multiple keys.
	for _, addr := range []string{"1.1.1.1:1", "2.2.2.2:2"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		_, _ = rl.Check(req)
	}

	if count := rl.ActiveKeys(); count != 2 {
		t.Fatalf("expected 2 keys, got %d", count)
	}

	// Wait for TTL to expire.
	time.Sleep(200 * time.Millisecond)

	// Access a NEW key, which triggers eviction of stale entries.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "3.3.3.3:3"
	_, _ = rl.Check(req)

	// The stale entries should have been evicted; only the new key remains.
	if count := rl.ActiveKeys(); count > 1 {
		t.Fatalf("expected stale entries evicted, ActiveKeys=%d", count)
	}
}

func TestPerKeyLimiter_ReaccessAfterTTL(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:        100,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		TTL:          100 * time.Millisecond,
	}

	rl := NewKeyedRateLimiter(cfg)

	// Create entry.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.1.1.1:1"
	_, _ = rl.Check(req)

	// Wait for TTL.
	time.Sleep(200 * time.Millisecond)

	// Re-access same key — entry is stale, should be refreshed.
	_, _ = rl.Check(req)

	if count := rl.ActiveKeys(); count != 1 {
		t.Fatalf("expected 1 active key after re-access, got %d", count)
	}
}

func TestKeyExtractorFromClientIP(t *testing.T) {
	t.Parallel()

	extractor := KeyExtractorFromClientIP()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	if got := extractor(req); got == "" {
		t.Fatal("expected non-empty key from ClientIP extractor")
	}
}

func TestKeyedRateLimiterConfigValidate_Default(t *testing.T) {
	t.Parallel()

	cfg := DefaultKeyedRateLimiterConfig()

	err := cfg.Validate()
	if err != nil {
		t.Errorf("Validate() error = %v, want nil for default config", err)
	}
}

func TestKeyedRateLimiterConfigValidate_ZeroLimit(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  0,
		Window: time.Minute,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for Limit=0")
	}

	if !errors.Is(err, errKeyedLimitZero) {
		t.Errorf("Validate() error = %v, want errKeyedLimitZero", err)
	}
}

func TestKeyedRateLimiterConfigValidate_NonPositiveWindow(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: 0,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for Window=0")
	}

	if !errors.Is(err, errKeyedWindowZero) {
		t.Errorf("Validate() error = %v, want errKeyedWindowZero", err)
	}
}

func TestKeyedRateLimiterConfigValidate_BurstAboveInt32Max(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: time.Minute,
		Burst:  math.MaxInt32 + 1,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for Burst above math.MaxInt32")
	}

	if !errors.Is(err, errKeyedBurstTooLarge) {
		t.Errorf("Validate() error = %v, want errKeyedBurstTooLarge", err)
	}
}

func TestKeyedRateLimiterConfigValidate_BurstAtInt32MaxAccepted(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: time.Minute,
		Burst:  math.MaxInt32,
	}

	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate() error = %v, want nil for Burst at the int32 boundary", err)
	}
}

func TestKeyedRateLimiterConfigValidate_NegativeWindow(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: -1 * time.Second,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for negative Window")
	}

	if !errors.Is(err, errKeyedWindowZero) {
		t.Errorf("Validate() error = %v, want errKeyedWindowZero", err)
	}
}

func TestKeyedRateLimiterConfigValidate_AllowsBurstZero(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: time.Minute,
		Burst:  0, // defaults to Limit at construction — validation must allow
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("Validate() error = %v, want nil (Burst=0 is allowed)", err)
	}
}

func TestKeyedRateLimiterConfigValidate_NegativeTTL(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: time.Minute,
		TTL:    -1 * time.Second,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for negative TTL")
	}

	if !errors.Is(err, errKeyedTTLNegative) {
		t.Errorf("Validate() error = %v, want errKeyedTTLNegative", err)
	}
}

func TestKeyedRateLimiterConfigValidate_AllowsZeroTTL(t *testing.T) {
	t.Parallel()

	cfg := KeyedRateLimiterConfig{
		Limit:  10,
		Window: time.Minute,
		TTL:    0, // defaults to 10 min at construction — validation must allow
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("Validate() error = %v, want nil (TTL=0 is allowed)", err)
	}
}

// TestKeyedRateLimiter_InvalidConfigLogsAndContinues verifies that an invalid
// KeyedRateLimiter config (negative TTL) is logged via slog but does not
// prevent the middleware from constructing and serving requests.
func TestKeyedRateLimiter_InvalidConfigLogsAndContinues(t *testing.T) {
	t.Parallel()

	// TTL < 0 is rejected by Validate even after default-filling (Limit and
	// Window are filled to sane values, but a negative TTL is always a bug).
	cfg := DefaultKeyedRateLimiterConfig()
	cfg.TTL = -1 * time.Nanosecond

	var called bool

	handler := KeyedRateLimiterMiddleware(cfg)(newCountingHandler(&called))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if !called {
		t.Error("inner handler was not called (invalid config should log and continue)")
	}
}

// assertPerKeyLimiterInvariants verifies the heap/map bookkeeping of a
// perKeyLimiter: capacity respected, map and heap the same size, every map
// entry's heapRef pointing at its own live heap slot, every heap entry
// referring to a tracked key, and the min-heap ordering on rank (last use for
// the limiter) intact.
// The caller must keep TTL expiry out of the picture (long TTL) so the
// size-equality invariant holds.
func assertPerKeyLimiterInvariants(t *testing.T, p *perKeyLimiter, maxKeys uint) {
	t.Helper()

	p.mu.RLock()
	defer p.mu.RUnlock()

	if got := uint(len(p.limiters)); got > maxKeys {
		t.Errorf("tracked keys = %d, want <= %d", got, maxKeys)
	}

	if len(p.limiters) != p.heap.Len() {
		t.Errorf(
			"map size %d != heap size %d (no TTL expiry expected in this test)",
			len(p.limiters),
			p.heap.Len(),
		)
	}

	for key, entry := range p.limiters {
		ref := entry.heapRef
		if ref == nil {
			t.Errorf("key %q has nil heapRef", key)

			continue
		}

		if ref.index < 0 || ref.index >= p.heap.Len() {
			t.Errorf(
				"key %q heapRef.index = %d, outside heap range [0,%d)",
				key,
				ref.index,
				p.heap.Len(),
			)

			continue
		}

		if (*p.heap)[ref.index] != ref {
			t.Errorf("key %q heapRef does not match heap slot %d", key, ref.index)
		}
	}

	entries := *p.heap

	for i, e := range entries {
		if _, tracked := p.limiters[e.key]; !tracked {
			t.Errorf("heap slot %d references untracked key %q", i, e.key)
		}

		for _, child := range []int{2*i + 1, 2*i + 2} {
			if child < len(entries) && entries[child].rank.Before(entries[i].rank) {
				t.Errorf(
					"heap ordering violated at slot %d: parent %v after child %v",
					i,
					entries[i].rank,
					entries[child].rank,
				)
			}
		}
	}
}

// TestPerKeyLimiter_Property_CapacityEvictionPreservesInvariants drives
// pseudo-random key churn well above MaxKeys with a fixed seed and asserts
// the heap/map invariants periodically, so a bookkeeping bug under eviction
// pressure cannot hide behind a hand-picked case list.
func TestPerKeyLimiter_Property_CapacityEvictionPreservesInvariants(t *testing.T) {
	t.Parallel()

	const (
		keyPoolSize = 128
		maxKeys     = 32
		operations  = 2000
	)

	p := newPerKeyLimiter(time.Now, rate.Limit(1e9), 1_000_000_000, nil, "0", time.Hour, maxKeys)

	// Fixed-seed property test; weak randomness is intentional.
	rng := rand.New(
		rand.NewPCG(42, 2026),
	)

	for i := range operations {
		_ = p.limiter(fmt.Sprintf("key-%d", rng.IntN(keyPoolSize)))

		if i%97 == 0 {
			assertPerKeyLimiterInvariants(t, p, maxKeys)
		}
	}

	assertPerKeyLimiterInvariants(t, p, maxKeys)
}

// TestPerKeyLimiter_MaxKeysChurn_KeepsMostRecentKeys pins the eviction policy
// under sustained churn: with unique keys inserted in strictly increasing
// time order and no TTL expiry, the survivors are exactly the most recent
// MaxKeys keys.
func TestPerKeyLimiter_MaxKeysChurn_KeepsMostRecentKeys(t *testing.T) {
	t.Parallel()

	const (
		totalKeys = 256
		maxKeys   = 32
	)

	p := newPerKeyLimiter(time.Now, rate.Limit(1e9), 1_000_000_000, nil, "0", time.Hour, maxKeys)

	for i := range totalKeys {
		_ = p.limiter(fmt.Sprintf("key-%04d", i))
	}

	if got := p.Len(); got != maxKeys {
		t.Fatalf("tracked keys = %d, want %d", got, maxKeys)
	}

	for i := totalKeys - maxKeys; i < totalKeys; i++ {
		key := fmt.Sprintf("key-%04d", i)

		p.mu.RLock()
		_, tracked := p.limiters[key]
		p.mu.RUnlock()

		if !tracked {
			t.Errorf("recent key %q evicted, want it retained", key)
		}
	}
}

// fakeClock is a deterministic time source for limiter tests: Advance moves
// time forward with no real waiting, making refill and TTL-eviction pins
// instant and flake-free. Mutex-guarded because the limiter reads it on
// request goroutines and the concurrency contract of Now demands
// concurrency safety.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(0, 0).UTC()}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

// TestKeyedRateLimiter_ClockInjection_RefillsWithoutSleeping pins the refill
// seam end to end: exhausting the burst and advancing the injected clock by
// one refill window re-admits the request with zero real-time waiting (the
// deterministic replacement for the 6-second-sleep refill pins consumers had
// to write before the Now field existed).
func TestKeyedRateLimiter_ClockInjection_RefillsWithoutSleeping(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()

	limiter := NewKeyedRateLimiter(KeyedRateLimiterConfig{
		Limit:        1,
		Window:       time.Minute,
		Burst:        1,
		TTL:          time.Hour,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		Now:          clock.Now,
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	allowed, _ := limiter.Check(req)
	if !allowed {
		t.Fatal("first request should consume the single burst token")
	}

	allowed, _ = limiter.Check(req)
	if allowed {
		t.Fatal("second request should be rejected: the bucket is empty")
	}

	clock.Advance(time.Minute)

	allowed, _ = limiter.Check(req)
	if !allowed {
		t.Fatal("after advancing the injected clock one refill window, the request should be allowed again")
	}
}

// TestKeyedRateLimiter_ClockInjection_TTLEvictionDeterministic pins the TTL
// seam: advancing the injected clock past the TTL and touching a fresh key
// evicts the expired entry deterministically, no real waits.
func TestKeyedRateLimiter_ClockInjection_TTLEvictionDeterministic(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()

	limiter := NewKeyedRateLimiter(KeyedRateLimiterConfig{
		Limit:        1000,
		Window:       time.Hour,
		TTL:          time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		Now:          clock.Now,
	})

	first := httptest.NewRequest(http.MethodGet, "/", nil)
	first.RemoteAddr = "1.2.3.4:1234"

	limiter.Check(first)

	if got := limiter.ActiveKeys(); got != 1 {
		t.Fatalf("ActiveKeys = %d after first request, want 1", got)
	}

	clock.Advance(2 * time.Minute)

	second := httptest.NewRequest(http.MethodGet, "/", nil)
	second.RemoteAddr = "5.6.7.8:1234"

	limiter.Check(second)

	if got := limiter.ActiveKeys(); got != 1 {
		t.Fatalf("ActiveKeys = %d after TTL expiry plus a second key, want 1 (expired entry evicted)", got)
	}
}

// TestKeyedRateLimiter_NilNowDefaultsToRealClock pins the zero-value
// contract: a nil Now must construct a fully working limiter on the real
// clock.
func TestKeyedRateLimiter_NilNowDefaultsToRealClock(t *testing.T) {
	t.Parallel()

	limiter := NewKeyedRateLimiter(KeyedRateLimiterConfig{
		Limit:        10,
		Window:       time.Minute,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	allowed, _ := limiter.Check(req)
	if !allowed {
		t.Fatal("nil Now must default to time.Now and keep the limiter working")
	}
}

// TestNewKeyedRateLimiter_ZeroLimitDefaultsToDefaultRateLimit pins the
// zero-value contract through the shared default-filling helper: Limit 0
// means DefaultRateLimit, and Burst defaults to it, so a frozen clock admits
// exactly that many checks.
func TestNewKeyedRateLimiter_ZeroLimitDefaultsToDefaultRateLimit(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()
	limiter := NewKeyedRateLimiter(KeyedRateLimiterConfig{
		Limit:        0,
		Window:       time.Hour,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		Now:          clock.Now,
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	for i := 1; i <= DefaultRateLimit; i++ {
		allowed, _ := limiter.Check(req)
		if !allowed {
			t.Fatalf("check %d: allowed = false, want true (Limit 0 defaults to %d)", i, DefaultRateLimit)
		}
	}

	allowed, _ := limiter.Check(req)
	if allowed {
		t.Errorf("check %d: allowed = true, want false", DefaultRateLimit+1)
	}
}

// TestNewKeyedRateLimiter_NonPositiveWindowDefaultsToDefaultRateWindow pins
// the zero-value contract through the shared default-filling helper: a
// non-positive Window means DefaultRateWindow, here one token per minute.
func TestNewKeyedRateLimiter_NonPositiveWindowDefaultsToDefaultRateWindow(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()
	limiter := NewKeyedRateLimiter(KeyedRateLimiterConfig{
		Limit:        1,
		Window:       0,
		KeyExtractor: KeyExtractorFromRemoteAddr(),
		Now:          clock.Now,
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "1.2.3.4:1234"

	allowed, _ := limiter.Check(req)
	if !allowed {
		t.Fatal("first check: allowed = false, want true")
	}

	clock.Advance(DefaultRateWindow - time.Second)

	allowed, _ = limiter.Check(req)
	if allowed {
		t.Fatalf("%v before the default window ends: allowed = true, want false", time.Second)
	}

	clock.Advance(2 * time.Second)

	allowed, _ = limiter.Check(req)
	if !allowed {
		t.Error("after the default window passed: allowed = false, want true")
	}
}

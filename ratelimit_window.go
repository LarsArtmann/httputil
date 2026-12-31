package httputil

import (
	"container/heap"
	"math"
	"sync"
	"time"
)

// KeyedWindowCounterConfig configures a [KeyedWindowCounter].
type KeyedWindowCounterConfig struct {
	// Limit is the maximum number of events counted per key per Window.
	// Zero defaults to [DefaultRateLimit] at construction; Validate rejects it.
	Limit uint
	// Window is the fixed period a key's count lives in, anchored at the key's
	// first counted event: the budget returns in full when the window expires,
	// not gradually. Zero defaults to [DefaultRateWindow] at construction;
	// Validate rejects it.
	Window time.Duration
	// MaxKeys caps the number of tracked keys. When a new key arrives at
	// capacity, the window closest to expiry is evicted — the entry that was
	// about to free its budget anyway. Zero means no cap (unbounded growth,
	// bounded in practice only by the distinct keys seen within one Window).
	MaxKeys uint
	// Now returns the counter's notion of the current time. It anchors new
	// windows, decides expiry, and drives the lazy sweep, so one injected
	// clock controls the whole counter — tests advance time deterministically
	// instead of sleeping. Zero defaults to time.Now. The function must be
	// safe for concurrent use: the counter calls it on request goroutines.
	Now func() time.Time
}

// errWindowLimitZero and friends are classified as Rejection: an invalid
// window-counter config is unacceptable input.
const (
	codeRatelimitWindowLimitZero     = Code("ratelimit.window_counter_limit_zero")
	codeRatelimitWindowDurationZero  = Code("ratelimit.window_counter_window_zero")
	codeRatelimitWindowLimitTooLarge = Code("ratelimit.window_counter_limit_too_large")
)

var (
	errWindowLimitZero = codeRatelimitWindowLimitZero.Rejection(
		"KeyedWindowCounterConfig.Limit must be greater than zero",
	)
	errWindowDurationZero = codeRatelimitWindowDurationZero.Rejection(
		"KeyedWindowCounterConfig.Window must be greater than zero",
	)
	errWindowLimitTooLarge = codeRatelimitWindowLimitTooLarge.Rejection(
		"KeyedWindowCounterConfig.Limit must not exceed math.MaxInt32",
	)
)

// maxWindowLimit is the largest Limit the counter accepts: Remaining is
// reported as int, which must hold the budget on 32-bit platforms too.
const maxWindowLimit = math.MaxInt32

// Validate checks the KeyedWindowCounterConfig for invalid values. Returns nil
// if the config is usable, or a descriptive error otherwise. The constructor
// ([NewKeyedWindowCounter]) calls Validate at construction time, but applies
// defaults first — so a direct Validate call catches zero-value Limit and
// Window errors that default-filling would mask. A Limit above
// math.MaxInt32 is rejected because the remaining budget is reported as int.
func (c KeyedWindowCounterConfig) Validate() error {
	if c.Limit == 0 {
		return errWindowLimitZero
	}

	if c.Window <= 0 {
		return errWindowDurationZero.WithContextAny("window", c.Window)
	}

	if c.Limit > maxWindowLimit {
		return errWindowLimitTooLarge.WithContextAny("limit", c.Limit)
	}

	return nil
}

// CountDecision reports a key's window after [KeyedWindowCounter.Record].
type CountDecision struct {
	// Allowed reports whether the recorded event fit the window's budget.
	Allowed bool
	// Remaining is the budget left in the window after the record. It is zero
	// when Allowed is false, and zero also for the event that used the last
	// unit: a caller that still serves that event and refuses the next one
	// (a failed sign-in answered 401, the following attempt 429) branches on
	// Remaining == 0.
	Remaining int
	// RetryAfter is how long until the window expires and the budget returns.
	// Meaningful only when Allowed is false.
	RetryAfter time.Duration
}

// KeyedWindowCounter counts events per key in fixed windows. Where
// [KeyedRateLimiter] is an admission gate that consumes a token per request,
// this is the bookkeeping behind limiters that count a subset of events and
// decide afterwards: failed sign-in attempts (blocked once the count reaches
// the limit, cleared by a successful sign-in), one-time-code sends with a
// "sends left" display, or any per-key budget a handler records by hand.
//
// A window starts at a key's first counted event and lasts Window; at expiry
// the key's budget returns in full. Recording saturates: once the limit is
// reached, further events are refused and leave the count unchanged until the
// window expires. Expired windows are swept lazily when a key starts a new
// one; MaxKeys caps the table and evicts the window closest to expiry.
//
// The zero value is not usable; create one with [NewKeyedWindowCounter].
// A KeyedWindowCounter is safe for concurrent use.
type KeyedWindowCounter struct {
	mu      sync.RWMutex
	limit   int
	window  time.Duration
	maxKeys uint
	now     func() time.Time
	entries map[string]*windowEntry
	heap    *evictionHeap
}

// NewKeyedWindowCounter creates a KeyedWindowCounter. Zero Limit and Window
// fall back to [DefaultRateLimit] and [DefaultRateWindow] before validation,
// matching [NewKeyedRateLimiter]; a Limit above math.MaxInt32 is logged and
// clamped to it. An invalid config is logged through the validate-and-log
// path and the counter still works on the corrected values.
func NewKeyedWindowCounter(cfg KeyedWindowCounterConfig) *KeyedWindowCounter {
	cfg.Limit, cfg.Window = fillRateDefaults(cfg.Limit, cfg.Window)

	validateConfig("KeyedWindowCounterConfig", cfg.Validate())

	if cfg.Limit > maxWindowLimit {
		cfg.Limit = maxWindowLimit
	}

	return &KeyedWindowCounter{
		mu:      sync.RWMutex{},
		limit:   int(cfg.Limit),
		window:  cfg.Window,
		maxKeys: cfg.MaxKeys,
		now:     clockOrDefault(cfg.Now),
		entries: make(map[string]*windowEntry),
		heap:    &evictionHeap{},
	}
}

// Record counts one event against key and reports the window's state after
// it. When the window has budget left the event is counted and Allowed is
// true; when the window is exhausted the event is refused (the count stays at
// Limit) and RetryAfter says how long until the window expires. A key with no
// live window starts one that expires Window from now.
func (c *KeyedWindowCounter) Record(key string) CountDecision {
	now := c.now()

	c.mu.Lock()
	defer c.mu.Unlock()

	entry, live := c.entries[key]
	if !live || !now.Before(entry.resetAt) {
		entry = c.startWindowLocked(key, now)
	}

	if entry.count >= c.limit {
		return CountDecision{Allowed: false, Remaining: 0, RetryAfter: entry.resetAt.Sub(now)}
	}

	entry.count++

	return CountDecision{Allowed: true, Remaining: c.limit - entry.count, RetryAfter: 0}
}

// Remaining reports how many events key may still record in its current
// window. It records nothing. A key with no live window reports the full
// Limit.
func (c *KeyedWindowCounter) Remaining(key string) int {
	peek := c.peekWindow(key)
	if !peek.live {
		return c.limit
	}

	return c.limit - peek.count
}

// Blocked reports whether key has exhausted its window and, when it has, how
// long until the window expires. It is the read side of [KeyedWindowCounter.Record]
// for callers that refuse work before attempting it (a sign-in attempt answered
// 429 without checking credentials). It records nothing.
func (c *KeyedWindowCounter) Blocked(key string) (time.Duration, bool) {
	peek := c.peekWindow(key)
	if !peek.live || peek.count < c.limit {
		return 0, false
	}

	return peek.resetAt.Sub(peek.now), true
}

// Reset discards key's window, so the next recorded event starts a fresh one
// with the full budget — a successful sign-in clears earlier failures, for
// example. Resetting an unknown key is a no-op.
func (c *KeyedWindowCounter) Reset(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return
	}

	delete(c.entries, key)

	if ref := entry.heapRef; ref != nil && ref.index >= 0 {
		heap.Remove(c.heap, ref.index)
	}
}

// ActiveKeys returns the number of currently tracked keys, including windows
// that expired but are not yet swept (the sweep runs lazily when a key starts
// a new window).
func (c *KeyedWindowCounter) ActiveKeys() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return len(c.entries)
}

// ---------------------------------------------------------------------------
// Internal: per-key windows with lazy sweep and expiry-ordered eviction
// ---------------------------------------------------------------------------

// windowEntry is one key's count and the instant its window expires. resetAt
// is fixed at creation, so the entry is also its own eviction rank.
type windowEntry struct {
	count   int
	resetAt time.Time
	heapRef *evictionEntry
}

// windowPeek is a read-only snapshot of one key's window, copied under the
// counter's read lock; its values stay valid once the lock is released.
type windowPeek struct {
	live    bool
	count   int
	resetAt time.Time
	now     time.Time
}

// peekWindow reports key's window at one clock reading without recording
// anything. A key with no window, or an expired one, reports live == false.
func (c *KeyedWindowCounter) peekWindow(key string) windowPeek {
	now := c.now()

	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.resetAt) {
		return windowPeek{live: false, count: 0, resetAt: time.Time{}, now: now}
	}

	return windowPeek{live: true, count: entry.count, resetAt: entry.resetAt, now: now}
}

// startWindowLocked opens a fresh window for key: it sweeps every expired
// window first and, at MaxKeys capacity, evicts the one closest to expiry.
// The new window's first event is counted by the caller. Callers hold c.mu.
func (c *KeyedWindowCounter) startWindowLocked(key string, now time.Time) *windowEntry {
	c.sweepLocked(now)
	c.evictIfAtCapacityLocked()

	entry := &windowEntry{count: 0, resetAt: now.Add(c.window), heapRef: nil}
	entry.heapRef = &evictionEntry{key: key, rank: entry.resetAt, index: -1}
	c.entries[key] = entry
	heap.Push(c.heap, entry.heapRef)

	return entry
}

// sweepLocked drops every window that has expired, popping it from the top of
// the expiry-ordered heap, so each entry costs one push and one pop over its
// lifetime. Callers hold c.mu.
func (c *KeyedWindowCounter) sweepLocked(now time.Time) {
	for c.heap.Len() > 0 {
		oldest := (*c.heap)[0]
		if now.Before(oldest.rank) {
			break
		}

		heap.Pop(c.heap)

		if entry, ok := c.entries[oldest.key]; ok && entry.resetAt.Equal(oldest.rank) {
			delete(c.entries, oldest.key)
		}
	}
}

// evictIfAtCapacityLocked enforces MaxKeys: when a new key would exceed the
// cap, the live window closest to expiry is dropped first — the entry about
// to free its budget anyway. Callers hold c.mu.
func (c *KeyedWindowCounter) evictIfAtCapacityLocked() {
	if c.maxKeys == 0 || uint(len(c.entries)) < c.maxKeys {
		return
	}

	for c.heap.Len() > 0 {
		oldest := (*c.heap)[0]
		heap.Pop(c.heap)

		if entry, ok := c.entries[oldest.key]; ok && entry.resetAt.Equal(oldest.rank) {
			delete(c.entries, oldest.key)

			return
		}
	}
}

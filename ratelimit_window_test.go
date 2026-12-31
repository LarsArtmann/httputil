package httputil

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"testing"
	"time"
)

// newWindowCounter builds a one-minute, Limit-wide counter on a fresh fake
// clock, the standard fixture for the window tests.
func newWindowCounter(limit uint) (*KeyedWindowCounter, *fakeClock) {
	clock := newFakeClock()

	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:  limit,
		Window: time.Minute,
		Now:    clock.Now,
	})

	return counter, clock
}

func TestKeyedWindowCounter_RecordCountsEventsPerKeyIndependently(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(1)

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Fatalf("first event for alice: Allowed = %v, want true", decision.Allowed)
	}

	if decision := counter.Record("alice"); decision.Allowed {
		t.Fatal("second event for alice: Allowed = true, want false (limit 1)")
	}

	if decision := counter.Record("bob"); !decision.Allowed {
		t.Errorf("first event for bob: Allowed = %v, want true (other keys are unaffected)", decision.Allowed)
	}
}

func TestKeyedWindowCounter_RecordReturnsRemainingBudget(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(3)

	for attempt, wantRemaining := range []int{2, 1, 0} {
		decision := counter.Record("alice")
		if !decision.Allowed {
			t.Fatalf("event %d: Allowed = %v, want true", attempt+1, decision.Allowed)
		}

		if decision.Remaining != wantRemaining {
			t.Errorf("event %d: Remaining = %d, want %d", attempt+1, decision.Remaining, wantRemaining)
		}

		if decision.RetryAfter != 0 {
			t.Errorf("event %d: RetryAfter = %v, want 0 for an allowed event", attempt+1, decision.RetryAfter)
		}
	}
}

func TestKeyedWindowCounter_RecordRefusesAtLimitAndReportsRetryAfter(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(2)

	counter.Record("alice")
	counter.Record("alice")
	clock.Advance(20 * time.Second)

	decision := counter.Record("alice")
	if decision.Allowed {
		t.Fatal("Record() at the limit: Allowed = true, want false")
	}

	if decision.Remaining != 0 {
		t.Errorf("Record() at the limit: Remaining = %d, want 0", decision.Remaining)
	}

	wantRetryAfter := 40 * time.Second
	if decision.RetryAfter != wantRetryAfter {
		t.Errorf(
			"Record() at the limit: RetryAfter = %v, want %v (time until the window expires)",
			decision.RetryAfter,
			wantRetryAfter,
		)
	}
}

func TestKeyedWindowCounter_RefusedRecordDoesNotExtendTheWindow(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(1)

	counter.Record("alice") // the window expires one minute after this event
	clock.Advance(30 * time.Second)

	decision := counter.Record("alice")
	if decision.Allowed || decision.RetryAfter != 30*time.Second {
		t.Fatalf("at +30s: Allowed = %v RetryAfter = %v, want false and 30s", decision.Allowed, decision.RetryAfter)
	}

	clock.Advance(29 * time.Second)

	// A refused event that extended the window would now report a longer wait.
	decision = counter.Record("alice")
	if decision.Allowed || decision.RetryAfter != time.Second {
		t.Fatalf("at +59s: Allowed = %v RetryAfter = %v, want false and 1s", decision.Allowed, decision.RetryAfter)
	}

	clock.Advance(time.Second)

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Errorf("at +60s: Allowed = %v, want true (the window expired)", decision.Allowed)
	}
}

func TestKeyedWindowCounter_WindowStartsAtTheFirstRecordedEvent(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(1)

	// Fifty seconds pass before the key's first event: the window is anchored
	// there, not at a wall-clock minute boundary.
	clock.Advance(50 * time.Second)
	counter.Record("alice")

	clock.Advance(59 * time.Second)

	if decision := counter.Record("alice"); decision.Allowed {
		t.Fatal("at +109s: Allowed = true, want false (the window runs to +110s)")
	}

	clock.Advance(time.Second)

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Errorf("at +110s: Allowed = %v, want true (the window expired exactly now)", decision.Allowed)
	}
}

func TestKeyedWindowCounter_RemainingNeverGoesNegativeAtTheLimit(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(3)

	for range 5 {
		counter.Record("alice")
	}

	if got := counter.Remaining("alice"); got != 0 {
		t.Errorf("Remaining() past the limit = %d, want 0 (never negative)", got)
	}

	if _, blocked := counter.Blocked("alice"); !blocked {
		t.Error("Blocked() past the limit = false, want true")
	}
}

func TestKeyedWindowCounter_RemainingReportsBudgetWithoutRecording(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(2)

	if got := counter.Remaining("alice"); got != 2 {
		t.Fatalf("Remaining() before any event = %d, want the full budget 2", got)
	}

	counter.Record("alice")

	for range 3 {
		if got := counter.Remaining("alice"); got != 1 {
			t.Errorf("Remaining() = %d, want 1 (peeking must not consume budget)", got)
		}
	}

	if _, blocked := counter.Blocked("alice"); blocked {
		t.Error("Blocked() = true with one unit of budget left, want false")
	}
}

func TestKeyedWindowCounter_RemainingIsFullAfterWindowExpiry(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(2)

	counter.Record("alice")
	counter.Record("alice")

	clock.Advance(time.Minute)

	// A pure read: no new window has started, so nothing was swept yet.
	if got := counter.Remaining("alice"); got != 2 {
		t.Errorf("Remaining() after the window expired = %d, want the full budget 2", got)
	}
}

func TestKeyedWindowCounter_BlockedReportsTimeUntilWindowExpiry(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(1)

	if _, blocked := counter.Blocked("alice"); blocked {
		t.Fatal("Blocked() before any event = true, want false")
	}

	counter.Record("alice")
	clock.Advance(20 * time.Second)

	retryAfter, blocked := counter.Blocked("alice")
	if !blocked {
		t.Fatal("Blocked() at the limit = false, want true")
	}

	if want := 40 * time.Second; retryAfter != want {
		t.Errorf("Blocked() retryAfter = %v, want %v", retryAfter, want)
	}
}

func TestKeyedWindowCounter_BlockedIsFalseAfterWindowExpiry(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(1)

	counter.Record("alice")
	clock.Advance(time.Minute)

	retryAfter, blocked := counter.Blocked("alice")
	if blocked {
		t.Errorf("Blocked() after the window expired = %v (retryAfter %v), want false", blocked, retryAfter)
	}
}

func TestKeyedWindowCounter_ResetRestoresTheFullBudget(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(2)

	counter.Record("alice")
	counter.Record("alice")

	counter.Reset("alice")

	if got := counter.Remaining("alice"); got != 2 {
		t.Errorf("Remaining() after Reset = %d, want the full budget 2", got)
	}

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Errorf("Record() after Reset: Allowed = %v, want true", decision.Allowed)
	}
}

func TestKeyedWindowCounter_ResetStartsTheNextWindowAtTheNextEvent(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(1)

	counter.Record("alice")
	clock.Advance(10 * time.Second)
	counter.Reset("alice")

	// The reset window expired at +60s; the new one is anchored at +70s.
	clock.Advance(60 * time.Second)
	counter.Record("alice")
	clock.Advance(50 * time.Second)

	if _, blocked := counter.Blocked("alice"); !blocked {
		t.Error("Blocked() at +120s = false, want true (the new window runs to +130s)")
	}

	clock.Advance(10 * time.Second)

	if _, blocked := counter.Blocked("alice"); blocked {
		t.Error("Blocked() at +130s = true, want false (the new window expired)")
	}
}

func TestKeyedWindowCounter_ResetUnknownKeyIsANoOp(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(2)

	counter.Reset("nobody")

	if got := counter.ActiveKeys(); got != 0 {
		t.Errorf("ActiveKeys() after resetting an unknown key = %d, want 0", got)
	}
}

func TestKeyedWindowCounter_ExpiredWindowsAreSweptWhenANewWindowStarts(t *testing.T) {
	t.Parallel()

	counter, clock := newWindowCounter(5)

	counter.Record("alice")
	clock.Advance(2 * time.Minute)

	if got := counter.ActiveKeys(); got != 1 {
		t.Fatalf("ActiveKeys() before any sweep = %d, want 1 (the sweep is lazy)", got)
	}

	counter.Record("bob")

	if got := counter.ActiveKeys(); got != 1 {
		t.Errorf("ActiveKeys() after bob's first event = %d, want 1 (alice's expired window swept)", got)
	}
}

func TestKeyedWindowCounter_MaxKeysEvictsTheWindowClosestToExpiry(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:   2,
		Window:  time.Minute,
		MaxKeys: 2,
		Now:     clock.Now,
	})

	counter.Record("alice")
	clock.Advance(10 * time.Second)
	counter.Record("bob")
	clock.Advance(10 * time.Second)

	// At capacity: carol's window evicts alice's, which expires first.
	counter.Record("carol")

	if got := counter.ActiveKeys(); got != 2 {
		t.Fatalf("ActiveKeys() at capacity = %d, want 2", got)
	}

	if got := counter.Remaining("alice"); got != 2 {
		t.Errorf("Remaining(alice) = %d, want 2 (her window was evicted)", got)
	}

	if got := counter.Remaining("bob"); got != 1 {
		t.Errorf("Remaining(bob) = %d, want 1 (his later window survived)", got)
	}

	if got := counter.Remaining("carol"); got != 1 {
		t.Errorf("Remaining(carol) = %d, want 1", got)
	}
}

func TestKeyedWindowCounter_MaxKeysZeroMeansUnbounded(t *testing.T) {
	t.Parallel()

	counter, _ := newWindowCounter(1)

	for i := range 1000 {
		counter.Record(fmt.Sprintf("key-%d", i))
	}

	if got := counter.ActiveKeys(); got != 1000 {
		t.Errorf("ActiveKeys() = %d, want 1000 (no cap by default)", got)
	}
}

func TestNewKeyedWindowCounter_ZeroLimitDefaultsToDefaultRateLimit(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:  0,
		Window: time.Hour,
		Now:    clock.Now,
	})

	for i := 1; i <= DefaultRateLimit; i++ {
		if decision := counter.Record("alice"); !decision.Allowed {
			t.Fatalf(
				"event %d: Allowed = %v, want true (Limit 0 defaults to %d)",
				i,
				decision.Allowed,
				DefaultRateLimit,
			)
		}
	}

	if decision := counter.Record("alice"); decision.Allowed {
		t.Errorf("event %d: Allowed = true, want false", DefaultRateLimit+1)
	}
}

func TestNewKeyedWindowCounter_ZeroWindowDefaultsToDefaultRateWindow(t *testing.T) {
	t.Parallel()

	clock := newFakeClock()
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit: 1,
		Now:   clock.Now,
	})

	counter.Record("alice")

	clock.Advance(DefaultRateWindow - time.Nanosecond)

	if decision := counter.Record("alice"); decision.Allowed {
		t.Fatalf("1ns before the default window ends: Allowed = %v, want false", decision.Allowed)
	}

	clock.Advance(time.Nanosecond)

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Errorf("at the default window's end: Allowed = %v, want true", decision.Allowed)
	}
}

func TestNewKeyedWindowCounter_NilNowDefaultsToTheRealClock(t *testing.T) {
	t.Parallel()

	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:  1,
		Window: time.Minute,
	})

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Error("Record() with a nil Now: Allowed = false, want true")
	}
}

func TestNewKeyedWindowCounter_LimitAboveInt32MaxIsClamped(t *testing.T) {
	t.Parallel()

	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:  math.MaxUint,
		Window: time.Hour,
		Now:    newFakeClock().Now,
	})

	if got := counter.Remaining("alice"); got != math.MaxInt32 {
		t.Errorf("Remaining() = %d, want %d (the limit is clamped to what int holds)", got, math.MaxInt32)
	}
}

func TestNewKeyedWindowCounter_InvalidConfigLogsAndContinues(t *testing.T) {
	t.Parallel()

	// A limit above math.MaxInt32 is rejected by Validate even after
	// default-filling, so this exercises the validate-and-log path.
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:  math.MaxInt32 + 1,
		Window: time.Minute,
		Now:    newFakeClock().Now,
	})

	if decision := counter.Record("alice"); !decision.Allowed {
		t.Error("Record() after an invalid config: Allowed = false, want true (log and continue)")
	}
}

func TestKeyedWindowCounterConfigValidate_RejectsZeroLimit(t *testing.T) {
	t.Parallel()

	err := KeyedWindowCounterConfig{
		Limit:  0,
		Window: time.Minute,
	}.Validate()
	if !errors.Is(err, errWindowLimitZero) {
		t.Errorf("Validate() error = %v, want errWindowLimitZero", err)
	}
}

func TestKeyedWindowCounterConfigValidate_RejectsNonPositiveWindow(t *testing.T) {
	t.Parallel()

	err := KeyedWindowCounterConfig{
		Limit:  10,
		Window: -time.Second,
	}.Validate()
	if !errors.Is(err, errWindowDurationZero) {
		t.Errorf("Validate() error = %v, want errWindowDurationZero", err)
	}
}

func TestKeyedWindowCounterConfigValidate_RejectsLimitAboveInt32Max(t *testing.T) {
	t.Parallel()

	err := KeyedWindowCounterConfig{
		Limit:  math.MaxInt32 + 1,
		Window: time.Minute,
	}.Validate()
	if !errors.Is(err, errWindowLimitTooLarge) {
		t.Errorf("Validate() error = %v, want errWindowLimitTooLarge", err)
	}
}

func TestKeyedWindowCounterConfigValidate_AcceptsLimitAtInt32Max(t *testing.T) {
	t.Parallel()

	err := KeyedWindowCounterConfig{
		Limit:  math.MaxInt32,
		Window: time.Minute,
	}.Validate()
	if err != nil {
		t.Errorf("Validate() error = %v, want nil at the int32 boundary", err)
	}
}

// assertWindowCounterInvariants verifies the heap/map bookkeeping of a
// KeyedWindowCounter: the MaxKeys cap holds, the map and the heap have the
// same size, every entry's heapRef points at its own live slot, every heap
// node refers to a tracked key with a matching expiry, and the heap is
// ordered by rank (window expiry).
func assertWindowCounterInvariants(t *testing.T, c *KeyedWindowCounter, maxKeys uint) {
	t.Helper()

	c.mu.RLock()
	defer c.mu.RUnlock()

	if got := uint(len(c.entries)); maxKeys > 0 && got > maxKeys {
		t.Errorf("tracked keys = %d, want <= %d", got, maxKeys)
	}

	if len(c.entries) != c.heap.Len() {
		t.Fatalf("map size %d != heap size %d", len(c.entries), c.heap.Len())
	}

	for key, entry := range c.entries {
		ref := entry.heapRef
		if ref == nil {
			t.Errorf("key %q has a nil heapRef", key)

			continue
		}

		if ref.index < 0 || ref.index >= c.heap.Len() {
			t.Errorf("key %q heapRef.index = %d, outside the heap range [0,%d)", key, ref.index, c.heap.Len())

			continue
		}

		if (*c.heap)[ref.index] != ref {
			t.Errorf("key %q heapRef does not match heap slot %d", key, ref.index)
		}
	}

	nodes := *c.heap

	for i, node := range nodes {
		entry, tracked := c.entries[node.key]
		if !tracked || !entry.resetAt.Equal(node.rank) {
			t.Errorf("heap slot %d refers to key %q without a matching window", i, node.key)
		}

		for _, child := range []int{2*i + 1, 2*i + 2} {
			if child < len(nodes) && nodes[child].rank.Before(nodes[i].rank) {
				t.Errorf(
					"heap ordering violated at slot %d: parent %v after child %v",
					i,
					nodes[i].rank,
					nodes[child].rank,
				)
			}
		}
	}
}

// TestKeyedWindowCounter_Property_ChurnPreservesInvariants drives pseudo-random
// record, reset and clock-advance operations over a key pool well above
// MaxKeys and asserts the bookkeeping invariants periodically, so a sweep or
// eviction bug cannot hide behind a hand-picked case list.
func TestKeyedWindowCounter_Property_ChurnPreservesInvariants(t *testing.T) {
	t.Parallel()

	const (
		keyPoolSize = 64
		maxKeys     = 16
		operations  = 4000
	)

	clock := newFakeClock()
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:   3,
		Window:  time.Minute,
		MaxKeys: maxKeys,
		Now:     clock.Now,
	})

	// Fixed-seed property test; weak randomness is intentional.
	rng := rand.New(rand.NewPCG(7, 2026))

	for i := range operations {
		key := fmt.Sprintf("key-%d", rng.IntN(keyPoolSize))

		switch rng.IntN(4) {
		case 0:
			clock.Advance(time.Duration(rng.Int64N(int64(time.Minute))) + time.Nanosecond)
		case 1:
			counter.Reset(key)
		default:
			counter.Record(key)
		}

		if got, want := counter.Remaining(key), 3; got > want {
			t.Fatalf("operation %d: Remaining(%q) = %d, above the limit %d", i, key, got, want)
		}

		if i%97 == 0 {
			assertWindowCounterInvariants(t, counter, maxKeys)
		}
	}

	assertWindowCounterInvariants(t, counter, maxKeys)
}

// TestKeyedWindowCounter_ConcurrentRecordAdmitsExactlyTheLimit runs many
// goroutines against one key and counts the allowed decisions: saturation
// under concurrency must admit exactly Limit events, never one more.
func TestKeyedWindowCounter_ConcurrentRecordAdmitsExactlyTheLimit(t *testing.T) {
	t.Parallel()

	const (
		goroutines = 16
		attempts   = 200
	)

	clock := newFakeClock()
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:  goroutines * attempts / 2,
		Window: time.Hour,
		Now:    clock.Now,
	})

	var (
		wg      sync.WaitGroup
		allowed sync.Map // key: goroutine index, value: *int
	)

	wg.Add(goroutines)

	for g := range goroutines {
		go func() {
			defer wg.Done()

			count := new(int)
			allowed.Store(g, count)

			for range attempts {
				decision := counter.Record("shared")
				if decision.Allowed {
					*count++
				}

				counter.Remaining("shared")
				counter.ActiveKeys()
			}
		}()
	}

	wg.Wait()

	total := 0
	allowed.Range(func(_, value any) bool {
		count, _ := value.(*int)
		total += *count

		return true
	})

	if want := goroutines * attempts / 2; total != want {
		t.Errorf("allowed events = %d, want exactly %d", total, want)
	}
}

// TestKeyedWindowCounter_ConcurrentResetAndRecordStayConsistent mixes Reset
// into the concurrent mix: with Reset in play the allowed count is not
// predictable, but the bookkeeping must stay consistent and the counter must
// not deadlock or race.
func TestKeyedWindowCounter_ConcurrentResetAndRecordStayConsistent(t *testing.T) {
	t.Parallel()

	const (
		goroutines = 8
		operations = 200
	)

	clock := newFakeClock()
	counter := NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:   2,
		Window:  time.Minute,
		MaxKeys: 4,
		Now:     clock.Now,
	})

	var wg sync.WaitGroup

	wg.Add(goroutines)

	for g := range goroutines {
		go func() {
			defer wg.Done()

			for i := range operations {
				key := fmt.Sprintf("key-%d", (g+i)%6)

				counter.Record(key)

				if i%5 == 0 {
					counter.Reset(key)
				}

				if i%11 == 0 {
					clock.Advance(time.Second)
				}
			}
		}()
	}

	wg.Wait()

	assertWindowCounterInvariants(t, counter, 4)
}

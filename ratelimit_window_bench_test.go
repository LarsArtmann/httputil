package httputil

import (
	"math"
	"strconv"
	"testing"
	"time"
)

// newBenchmarkWindowCounter builds a counter whose windows never expire and
// whose budget never runs out, so a benchmark measures one path and not the
// sweep or the refusal branch.
func newBenchmarkWindowCounter(maxKeys uint) *KeyedWindowCounter {
	return NewKeyedWindowCounter(KeyedWindowCounterConfig{
		Limit:   math.MaxInt32,
		Window:  24 * time.Hour,
		MaxKeys: maxKeys,
	})
}

// BenchmarkKeyedWindowCounter_Record measures the hot path: an event against
// a key with a live window (write lock, no sweep, no heap push).
func BenchmarkKeyedWindowCounter_Record(b *testing.B) {
	counter := newBenchmarkWindowCounter(0)

	b.ReportAllocs()

	for b.Loop() {
		_ = counter.Record("hot-key")
	}
}

// BenchmarkKeyedWindowCounter_Remaining measures the peek path (read lock,
// no mutation) that a "budget left" display calls on every render.
func BenchmarkKeyedWindowCounter_Remaining(b *testing.B) {
	counter := newBenchmarkWindowCounter(0)
	counter.Record("hot-key")

	b.ReportAllocs()

	for b.Loop() {
		_ = counter.Remaining("hot-key")
	}
}

// BenchmarkKeyedWindowCounter_MaxKeysChurn measures the slow path under
// sustained MaxKeys pressure: every iteration inserts a fresh key, so each
// insert at capacity pays the heap-pop eviction plus push.
func BenchmarkKeyedWindowCounter_MaxKeysChurn(b *testing.B) {
	const maxKeys = 1024

	counter := newBenchmarkWindowCounter(maxKeys)

	i := 0

	for b.Loop() {
		i++
		_ = counter.Record("key-" + strconv.Itoa(i))
	}
}

// BenchmarkKeyedWindowCounterConfigValidate measures config validation cost,
// which every NewKeyedWindowCounter construction pays.
func BenchmarkKeyedWindowCounterConfigValidate(b *testing.B) {
	cfg := KeyedWindowCounterConfig{Limit: 10, Window: time.Minute}

	b.ReportAllocs()

	for b.Loop() {
		if err := cfg.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

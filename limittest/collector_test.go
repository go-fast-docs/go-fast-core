// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package limittest

import (
	"math"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"testing"
)

// churn allocates 256 MiB, a mebibyte at a time, and keeps only the last
// 8: it needs 8 MiB and leaves 248 as garbage. Under GOGC=off the heap
// holds all 256 until something collects; under the default collector
// about twice what is kept.
func churn() {
	window := make([][]byte, 8)
	for i := range 256 {
		window[i%len(window)] = make([]byte, 1<<20)
	}
	sink = window
}

// settings returns the collector's settings: GOGC, and the memory limit.
func settings() (percent, limit uint64) {
	s := []metrics.Sample{{Name: "/gc/gogc:percent"}, {Name: "/gc/gomemlimit:bytes"}}
	metrics.Read(s)
	return s[0].Value.Uint64(), s[1].Value.Uint64()
}

// The peak Measure reports is that of the default collector, whatever
// the test or the environment set (GOGC=5, GOGC=off, a memory limit),
// and the settings are back when it returns.
//
// The test runs on one processor. On many, a cycle of the collector can
// end late (its workers wait for a thread), and the churn, which
// allocates some 30 GB a second, holds what it allocated meanwhile: at
// the default, its peak was 20 to 256 MiB from run to run (above 48 MiB
// in about one run of five), whatever the settings. That timing is the
// collector's, not the settings'. On one processor the peak was 16 to
// 19 MiB at each setting; before Measure held the collector, 16 at the
// default, 10 under GOGC=5 and 256 under GOGC=off. The settings measured
// under are checked as well: the peak alone cannot tell GOGC=5 from the
// default.
func TestMeasureHoldsCollector(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	defer debug.SetGCPercent(debug.SetGCPercent(100))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	const callerLimit = 1 << 30
	for _, percent := range []int{100, 5, -1} {
		debug.SetGCPercent(percent)
		debug.SetMemoryLimit(callerLimit)
		var gogc, limit uint64
		u := Measure(func() {
			churn()
			gogc, limit = settings()
		})
		sink = nil
		t.Logf("GOGC %d set: %v", percent, u)
		if gogc != 100 || limit != math.MaxInt64 {
			t.Errorf("GOGC %d set: measured under GOGC %d and a memory limit of %d", percent, int64(gogc), int64(limit))
		}
		// What churn keeps, and about twice that: never what it
		// allocated.
		if u.Peak < 8<<20 || u.Peak > 48<<20 || u.Allocated < 256<<20 {
			t.Errorf("GOGC %d set: %v, want a peak of 8 to 48 MiB", percent, u)
		}
		if got := debug.SetGCPercent(percent); got != percent {
			t.Errorf("GOGC %d set: %d after Measure", percent, got)
		}
		if got := debug.SetMemoryLimit(-1); got != callerLimit {
			t.Errorf("memory limit %d set: %d after Measure", int64(callerLimit), got)
		}
	}
}

// Functions measured at once hold the collector until the last ends,
// which puts back the settings the first found.
func TestMeasureOverlapping(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(5))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(1 << 30))
	inner, outerDone := make(chan struct{}), make(chan struct{})
	during := make(chan uint64)
	Measure(func() {
		go func() {
			var gogc uint64
			Measure(func() {
				close(inner)
				<-outerDone
				// The first has ended; this one still holds.
				gogc, _ = settings()
			})
			during <- gogc
		}()
		<-inner
	})
	close(outerDone)
	if gogc := <-during; gogc != 100 {
		t.Errorf("GOGC %d while the second ran on after the first", int64(gogc))
	}
	if gogc, limit := settings(); gogc != 5 || limit != 1<<30 {
		t.Errorf("GOGC %d and a memory limit of %d after both, want 5 and %d", int64(gogc), int64(limit), 1<<30)
	}
}

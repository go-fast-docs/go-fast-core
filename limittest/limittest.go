// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package limittest tests that an extractor's limits hold its memory: a
// small file that stands for far more (a compressed member of gigabytes,
// one string that a million cells refer to, entities that expand each
// other) must cost memory in proportion to the limit it is read under,
// not to what it stands for. Every go-fast library tests its limits this
// way, with the same rule, so that the rule is written once.
//
// Measure runs a function and reports the most heap it held, what it
// allocated and how long it took. Check runs a Case twice, under a byte
// limit of Low and of High, and fails the test if a run holds more than
// Ceiling of its limit or takes longer than the case allows. Repeat
// builds compressed inputs (deflate, zlib, zip) of up to gigabytes without
// holding what they stand for.
//
// While a measured function runs, a heap past Abort stops the test
// process: a reader that ignores its limit fails the test, not the
// machine it runs on.
//
// What a test finds must not depend on the collector's settings or
// timing: it works the same with the collector at its default settings
// (the series' rule, 2026-12-15). The heap Measure samples counts garbage
// not yet collected, so how much of it there is moves with GOGC and
// GOMEMLIMIT: with GOGC=off it is everything the function allocated.
// Measure therefore holds the collector at its defaults while it runs
// (GOGC 100, no memory limit), whatever the environment or the test set,
// and puts the settings back after: it reports the heap a reader needs
// under the default collector. Its peak, the time a run took and Abort
// do not move with the settings; what still moves with the collector's
// timing is told at Measure, and Apart runs a test without it.
package limittest

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"testing"
	"time"
)

// The two byte limits a Case runs under, and how many times the higher
// one a case's input must stand for. A reader that holds what the input
// stands for, or a share of it, passes Ceiling by far at either limit.
const (
	Low   = 4 << 20
	High  = 16 << 20
	Ratio = 100
)

// Factor and Base make Ceiling: a run under a byte limit may hold Factor
// times the limit, plus Base for what a reader holds whatever the limit
// (its buffers, tables and pools). What a limit lets a document keep
// costs more than the bytes it counts: a block is 248 bytes besides its
// text on a 64-bit system, and the collector, at the default settings
// Measure holds it at, takes garbage back late. A document of
// paragraphs of 70 bytes, compressed, held 228 MiB in go-fast-odf and
// 155 MiB in go-fast-ooxml under a MaxDecodedBytes of 16 MiB, and 106
// and 78 MiB under a MaxTextBytes of 16 MiB, which charges BlockCost a
// block. A reader that holds what the input stands for holds at least
// Ratio times the limit, several times more than Factor.
const (
	Factor = 16
	Base   = 32 << 20
)

// Ceiling returns the most heap a run under the byte limit may hold.
func Ceiling(limit int64) uint64 { return Factor*uint64(limit) + Base }

// Abort is the heap at which a measured function stops the test process.
var Abort uint64 = 4 << 30

// Usage is what a function cost.
type Usage struct {
	// Peak is the most heap it held, above what was held when it began,
	// as often as it was sampled (every 100 microseconds, and at its end),
	// under the default collector (see Measure).
	Peak uint64
	// Allocated is what it allocated, freed or not.
	Allocated uint64
	// Took is how long it ran.
	Took time.Duration
}

func (u Usage) String() string {
	return fmt.Sprintf("peak %.1f MiB, allocated %.1f MiB, %v", mib(u.Peak), mib(u.Allocated), u.Took.Round(time.Millisecond))
}

func mib(n uint64) float64 { return float64(n) / (1 << 20) }

const (
	heapMetric   = "/memory/classes/heap/objects:bytes"
	allocsMetric = "/gc/heap/allocs:bytes"
)

// Measure runs fn and reports what it cost. It collects garbage first,
// so that what was held before is not counted. Functions measured at
// once (from tests run in parallel) see each other's heap.
//
// While fn runs, Measure holds the collector at its default settings: a
// GOGC of 100 (debug.SetGCPercent) and no memory limit
// (debug.SetMemoryLimit), whatever GOGC and GOMEMLIMIT in the
// environment or the test set. The heap it samples holds garbage not yet
// collected, as much as the collector leaves: under GOGC=off, everything
// fn allocated, under GOGC=5 little more than what fn keeps. Held, the
// peak is the heap fn needs under the default collector, as it will run
// in a program, and neither the peak, the time fn took nor Abort move
// with the settings: nothing a test finds may depend on the collector's
// settings or timing (the series' rule, 2026-12-15). Measure puts the
// settings back when it returns. When several measure at once, the
// first to begin holds the collector and the last to end puts back the
// settings the first found; a setting made meanwhile, by anything else,
// is lost.
//
// What holding the settings cannot fix: the collector works beside the
// program. Everything that fn allocates while a collection runs counts as
// held until the next one ends, though it was dropped at once, and the next
// begins when the heap is twice what this one found. So on many processors,
// where fn allocates gigabytes a second and a collection can end late, the
// peak moves with how long each collection took. A reader of slides in
// go-fast-msbin held 80 to 93 MiB on 16 processors (a collector that stops
// the program while it collects finds no more), and its peak was 156 to 184
// MiB under that collector and 176 to 302 MiB, from run to run, under the
// default one. Where a peak that moves comes near Ceiling, let the reader
// allocate less first: garbage is what moves it. Where that is not enough,
// run the test with Apart.
func Measure(fn func()) Usage {
	holdCollector()
	defer releaseCollector()
	runtime.GC()
	samples := []metrics.Sample{{Name: heapMetric}, {Name: allocsMetric}}
	metrics.Read(samples)
	base, allocs := samples[0].Value.Uint64(), samples[1].Value.Uint64()

	var (
		mu   sync.Mutex
		peak = base
		done = make(chan struct{})
		quit sync.WaitGroup
	)
	sample := func(s []metrics.Sample) {
		metrics.Read(s)
		heap := s[0].Value.Uint64()
		mu.Lock()
		peak = max(peak, heap)
		mu.Unlock()
		if heap > Abort {
			fmt.Fprintf(os.Stderr, "limittest: the heap reached %.0f MiB, past Abort (%.0f MiB): stopping\n", mib(heap), mib(Abort))
			os.Exit(2)
		}
	}
	quit.Go(func() {
		s := []metrics.Sample{{Name: heapMetric}}
		tick := time.NewTicker(100 * time.Microsecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				sample(s)
			}
		}
	})
	start := time.Now()
	fn()
	took := time.Since(start)
	close(done)
	quit.Wait()
	sample(samples)
	return Usage{Peak: peak - base, Allocated: samples[1].Value.Uint64() - allocs, Took: took}
}

// collector is what Measure holds: how many measure at once, and the
// settings the first of them found.
var collector struct {
	sync.Mutex
	held    int
	percent int
	limit   int64
}

// holdCollector sets the collector to its defaults for the first of the
// functions measured at once, and keeps the settings it found.
func holdCollector() {
	collector.Lock()
	defer collector.Unlock()
	if collector.held == 0 {
		collector.percent = debug.SetGCPercent(100)
		collector.limit = debug.SetMemoryLimit(math.MaxInt64)
	}
	collector.held++
}

// releaseCollector puts back the settings holdCollector found once the
// last of the functions measured at once ends.
func releaseCollector() {
	collector.Lock()
	defer collector.Unlock()
	collector.held--
	if collector.held == 0 {
		debug.SetGCPercent(collector.percent)
		debug.SetMemoryLimit(collector.limit)
	}
}

// A Case is an input that stands for far more than it is, and a way to
// read it under a byte limit.
type Case struct {
	Name string
	// Stands is how many bytes the input stands for: decompressed,
	// repeated, expanded or decoded. It must be at least Ratio times High.
	Stands int64
	// Run reads the input under the byte limit given, set as the limit
	// the case is about (Limits.MaxDecodedBytes, Limits.MaxTextBytes),
	// and returns an error if what it gave is wrong.
	Run func(limit int64) error
	// Time is the longest a run may take; 0 for 10 seconds. Under the
	// race detector it is ten times as long.
	Time time.Duration
}

// Check runs the case under each byte limit, Low and High, and fails t if
// a run returns an error, holds more than Ceiling of its limit, or takes
// longer than the case's Time. It logs what each run cost.
func Check(t testing.TB, c Case) {
	t.Helper()
	if c.Stands < Ratio*High {
		t.Errorf("%s: the input stands for %d bytes, less than %d times the limit of %d", c.Name, c.Stands, Ratio, High)
		return
	}
	limit := c.Time
	if limit == 0 {
		limit = 10 * time.Second
	}
	if Race {
		limit *= 10
	}
	for _, n := range []int64{Low, High} {
		var err error
		u := Measure(func() { err = c.Run(n) })
		t.Logf("%s, limit %d MiB: %v", c.Name, n>>20, u)
		if err != nil {
			t.Errorf("%s, limit %d MiB: %v", c.Name, n>>20, err)
		}
		if u.Peak > Ceiling(n) {
			t.Errorf("%s, limit %d MiB: held %.1f MiB, more than %.1f MiB (%d times the limit, and %d MiB); the input stands for %d MiB",
				c.Name, n>>20, mib(u.Peak), mib(Ceiling(n)), Factor, Base>>20, c.Stands>>20)
		}
		if u.Took > limit {
			t.Errorf("%s, limit %d MiB: took %v, longer than %v", c.Name, n>>20, u.Took.Round(time.Millisecond), limit)
		}
	}
}

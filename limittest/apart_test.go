// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package limittest

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// In a process of its own a test's peak does not move with how long a
// collection takes: what churn allocates while the collector works is none,
// on any number of processors. Beside a collector that works while the
// program runs, its peak on many was 20 to 256 MiB (TestMeasureHoldsCollector).
func TestApart(t *testing.T) {
	if Apart(t) {
		return
	}
	for range 20 {
		u := Measure(churn)
		sink = nil
		t.Log(u)
		if u.Peak < 8<<20 || u.Peak > 24<<20 {
			t.Errorf("%v, want a peak of 8 to 24 MiB", u)
		}
	}
}

// A test in another test, of whatever name, is found again, and each time
// it is run.
func TestApartNames(t *testing.T) {
	for range 2 {
		t.Run("rows of 1 [cell] (a|b), 16 MiB.*", func(t *testing.T) { Apart(t) })
	}
	t.Run("a", func(t *testing.T) {
		t.Run("b/c", func(t *testing.T) { Apart(t) })
	})
}

// apartCase is set to what TestApartCase is to do in the other process.
const apartCase = "LIMITTEST_APART_CASE"

// TestApartCase is what TestApartFails runs; by itself it does nothing.
func TestApartCase(t *testing.T) {
	switch os.Getenv(apartCase) {
	case "fails":
		Apart(t)
		t.Error("the reader holds too much")
	case "stops":
		Apart(t)
		fmt.Fprintln(os.Stderr, "past Abort")
		os.Exit(2)
	case "skips":
		Apart(t)
		t.Skip("not here")
	case "does not call it":
	case "waits":
		if !Apart(t) {
			select {}
		}
	}
}

// another is a test under another name, whose failures are kept.
type another struct {
	recorder
	name            string
	skipped, logged string
}

func (a *another) Name() string { return a.name }
func (a *another) Logf(format string, args ...any) {
	a.logged += fmt.Sprintf(format, args...)
}
func (a *another) Skipf(format string, args ...any) {
	a.skipped += fmt.Sprintf(format, args...)
}

// TestApartFails: a test that fails in the other process, that ends the
// process, or that does not run there fails, with what the process wrote.
func TestApartFails(t *testing.T) {
	if stopped(os.Getenv("GODEBUG")) {
		t.Skip("run under " + stopSetting)
	}
	for _, c := range []struct{ name, does, want string }{
		{"TestApartCase", "fails", "the reader holds too much"},
		{"TestApartCase", "stops", "past Abort"},
		{"TestApartCase", "does not call it", "did not run it"},
		{"TestApartNone", "", "did not run it"},
	} {
		t.Setenv(apartCase, c.does)
		a := &another{name: c.name, recorder: recorder{TB: t}}
		if !Apart(a) || len(a.errors) != 1 || !strings.Contains(a.errors[0], c.want) {
			t.Errorf("%s, %s: %q, want %q", c.name, c.does, a.errors, c.want)
		}
	}
	t.Setenv(apartCase, "skips")
	a := &another{name: "TestApartCase", recorder: recorder{TB: t}}
	if !Apart(a) || len(a.errors) != 0 || !strings.Contains(a.skipped, "not here") {
		t.Errorf("a test that is skipped: %q, %q", a.errors, a.skipped)
	}
}

// TestApartEnds: the other process ends when the one that started it does,
// which is when its standard input ends.
func TestApartEnds(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestApartCase$", "-test.v")
	cmd.Env = append(os.Environ(), "GODEBUG="+stopSetting, apartVar+"=TestApartCase", apartCase+"=waits")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// It is waiting once it has said that it runs the test.
	var said []byte
	for b := make([]byte, 256); !strings.Contains(string(said), began("TestApartCase")); {
		n, err := out.Read(b)
		said = append(said, b[:n]...)
		if err != nil {
			t.Fatalf("%v: %s", err, said)
		}
	}
	in.Close()
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 3 {
		t.Errorf("it ended with %v", err)
	}
}

func TestStopped(t *testing.T) {
	for v, want := range map[string]bool{"": false, "gctrace=1": false, "gcstoptheworld=1": true, "gctrace=1,gcstoptheworld=1": true,
		"gcstoptheworld=1,gcstoptheworld=0": false, "gcstoptheworld=2": false} {
		if got := stopped(v); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

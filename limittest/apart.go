// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package limittest

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// apartVar is set, to the name of the test, in the process Apart starts.
const apartVar = "LIMITTEST_APART"

// stopSetting is the setting in GODEBUG under which the collector stops the
// program for as long as it collects. The runtime reads it when a process
// starts and at no other time.
const stopSetting = "gcstoptheworld=1"

// Apart runs the test that calls it in a process of its own, in which the
// collector stops the program while it collects, for a test whose peak must
// not depend on how long a collection takes (see Measure). It is the first
// thing a test does:
//
//	func TestTextLimitRows(t *testing.T) {
//		if limittest.Apart(t) {
//			return // it ran in the other process
//		}
//
// There it returns false, and the test goes on; a test run with
// GODEBUG=gcstoptheworld=1 goes on at once. Here it returns true, when the
// other process has ended: what that wrote is logged, and t fails if the
// test failed there, or did not run, and is skipped if it was skipped.
//
// The other process is the same test binary, with the same environment and
// as many processors. It ends when this one does, however this one ends, and
// before the deadline of t (go test -timeout). What it runs is not counted
// in the coverage of this one, and go test's cache does not see which files
// and variables it reads: a test that reads files is run with -count=1, or
// go test can give the result of files that have changed since.
func Apart(t testing.TB) bool {
	t.Helper()
	if stopped(os.Getenv("GODEBUG")) {
		if name := os.Getenv(apartVar); name != "" {
			tied.Do(tie)
			// A line of its own, whatever the line before it.
			fmt.Printf("\n%s\n", began(name))
		}
		return false
	}
	out, err := apart(t)
	switch {
	case err != nil:
		t.Errorf("the test in a process of its own: %v\n%s", err, out)
	case !strings.Contains(out, "\n"+began(t.Name())+"\n"):
		t.Errorf("the process for the test did not run it:\n%s", out)
	case strings.Contains(out, "--- SKIP: "+t.Name()+" ("):
		t.Skipf("skipped in a process of its own:\n%s", out)
	default:
		t.Logf("in a process of its own:\n%s", out)
	}
	return true
}

// began is the line by which the other process says that it runs the test.
func began(name string) string { return "limittest: " + name + " begins apart" }

// stopped reports whether a value of GODEBUG has stopSetting.
func stopped(godebug string) bool {
	on := false
	for s := range strings.SplitSeq(godebug, ",") {
		if strings.HasPrefix(s, "gcstoptheworld=") {
			on = s == stopSetting // the last one counts
		}
	}
	return on
}

// apart runs the test in the other process, and returns what it wrote.
func apart(t testing.TB) (string, error) {
	binary, err := os.Executable()
	if err != nil {
		return "", err
	}
	// Each name, of the test and of the tests in it, as it is.
	names := strings.Split(t.Name(), "/")
	for i, name := range names {
		names[i] = "^" + regexp.QuoteMeta(name) + "$"
	}
	args := []string{"-test.run=" + strings.Join(names, "/"), "-test.v=true", "-test.count=1"}
	if testing.Short() {
		args = append(args, "-test.short=true")
	}
	timeout := time.Duration(0) // none
	if d, ok := t.(interface{ Deadline() (time.Time, bool) }); ok {
		if at, ok := d.Deadline(); ok {
			// Before this process is stopped, so that what the test was
			// at is seen.
			timeout = max(time.Until(at)*9/10, time.Second)
		}
	}
	args = append(args, "-test.timeout="+timeout.String())

	cmd := exec.Command(binary, args...)
	set := stopSetting
	if was := os.Getenv("GODEBUG"); was != "" {
		set = was + "," + set
	}
	cmd.Env = append(os.Environ(), "GODEBUG="+set, apartVar+"="+t.Name(), fmt.Sprintf("GOMAXPROCS=%d", runtime.GOMAXPROCS(0)))
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	// The other process ends when its standard input does (tie), which is
	// when this one ends, if nothing closes it before.
	if _, err := cmd.StdinPipe(); err != nil {
		return "", err
	}
	err = cmd.Run()
	return out.String(), err
}

var tied sync.Once

// tie ends this process when its standard input ends.
func tie() {
	go func() {
		io.Copy(io.Discard, os.Stdin)
		fmt.Fprintln(os.Stderr, "limittest: the process that started this one has ended")
		os.Exit(3)
	}()
}

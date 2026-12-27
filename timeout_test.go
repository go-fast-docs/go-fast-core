// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// The error of a file is the time limit's when the limit passed, even if
// the reading returned no error, and else the one the reading gave.
func TestStartFile(t *testing.T) {
	other := errors.New("another")
	if ctx, done := StartFile(t.Context(), 0, time.Hour); ctx != t.Context() || done(nil) != nil || done(other) != other {
		t.Error("no limit changes the context or the error")
	}
	_, done := StartFile(t.Context(), time.Hour, 0)
	if err := done(other); err != other {
		t.Errorf("within the limit: %v", err)
	}
	_, done = StartFile(t.Context(), time.Hour, 0)
	if err := done(fmt.Errorf("a part: %w", context.DeadlineExceeded)); !errors.Is(err, ErrLimitExceeded) || !strings.Contains(err.Error(), "1h0m0s") {
		t.Errorf("past the limit, before the context says so: %v", err)
	}
	for _, c := range []struct{ limit, used time.Duration }{
		{time.Nanosecond, 0}, {time.Hour, time.Hour}, {time.Hour, 2 * time.Hour}, {time.Hour, time.Hour - time.Nanosecond},
	} {
		ctx, done := StartFile(t.Context(), c.limit, c.used)
		if ctx.Err() == nil {
			t.Errorf("%v with %v used: the context is not done", c.limit, c.used)
		}
		err := done(nil)
		if e, ok := errors.AsType[*TimeoutError](err); !ok || e.Limit != c.limit || !errors.Is(err, ErrLimitExceeded) || !strings.Contains(err.Error(), c.limit.String()) {
			t.Errorf("%v with %v used: %v", c.limit, c.used, err)
		}
	}
	stopped, stop := context.WithCancel(t.Context())
	ctx, done := StartFile(stopped, time.Hour, 0)
	stop()
	if err := done(ctx.Err()); err != context.Canceled {
		t.Errorf("interrupted: %v", err)
	}
	stopped, stop = context.WithCancel(t.Context())
	stop()
	ctx, done = StartFile(stopped, time.Nanosecond, 0)
	if err := done(ctx.Err()); err != context.Canceled {
		t.Errorf("interrupted before it began: %v", err)
	}
}

func TestAddTimeoutFlag(t *testing.T) {
	for _, more := range []string{"", "A member is a file"} {
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		limit := AddTimeoutFlag(fs, more)
		if *limit != DefaultTimeout {
			t.Errorf("not given: %v", *limit)
		}
		if err := fs.Parse([]string{"-timeout", "2m"}); err != nil || *limit != 2*time.Minute {
			t.Errorf("2m: %v, %v", *limit, err)
		}
		want := "the next is read (0: no limit)"
		if more != "" {
			want += ". " + more
		}
		if got := fs.Lookup("timeout").Usage; !strings.HasSuffix(got, want) {
			t.Errorf("help %q, want it to end %q", got, want)
		}
	}
}

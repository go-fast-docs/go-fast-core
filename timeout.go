// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"
)

// DefaultTimeout is the longest one file may take in a go-fast command
// when -timeout is not given. It comes from measurement: on a Raspberry
// Pi 4 with 2 GB the slowest legitimate file that fitted in its memory
// took 23.8 s beside other work.
const DefaultTimeout = 30 * time.Second

// AddTimeoutFlag defines -timeout on fs, the flag every command has for
// the longest one file may take, DefaultTimeout where it is not given.
// more is what holds for the command alone, put after the shared words,
// or "". It returns the flag's value, for StartFile; a command refuses
// one below 0.
func AddTimeoutFlag(fs *flag.FlagSet, more string) *time.Duration {
	if more != "" {
		more = ". " + more
	}
	return fs.Duration("timeout", DefaultTimeout,
		"the longest one file may take, with the files embedded in it; one that takes longer fails, and the next is read (0: no limit)"+more)
}

// TimeoutError is the error of a file that took longer than Limit, a
// command's -timeout. errors.Is finds ErrLimitExceeded in it: it is a
// limit of the command's, as the bounds on sizes are.
type TimeoutError struct{ Limit time.Duration }

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("not read within %v, the longest one file may take (-timeout)", e.Limit)
}

func (e *TimeoutError) Unwrap() error { return ErrLimitExceeded }

// StartFile starts the clock of one file in a command. limit is the
// longest it may take, 0 for no limit, and used what it has taken
// already, as one unpacked from an archive has. It returns the context to
// read the file with, and a function to call once with the error the
// reading gave, which stops the clock and returns the file's error: a
// *TimeoutError if the limit passed, whatever the reading returned, so
// that a document the deadline cut short is never written as a whole one.
//
// Where less than a microsecond is left, too little to read any file in,
// the context is done when StartFile returns: what comes of such a limit
// does not depend on how finely the clock of the system counts.
func StartFile(ctx context.Context, limit, used time.Duration) (context.Context, func(error) error) {
	if limit == 0 {
		return ctx, func(err error) error { return err }
	}
	fctx, cancel := context.WithTimeout(ctx, limit-used)
	if limit-used < time.Microsecond {
		<-fctx.Done()
	}
	return fctx, func(err error) error {
		defer cancel()
		// A library can see that the deadline has passed a moment before
		// the context's Err says so.
		if ctx.Err() == nil && (fctx.Err() != nil || errors.Is(err, context.DeadlineExceeded)) {
			return &TimeoutError{limit}
		}
		return err
	}
}

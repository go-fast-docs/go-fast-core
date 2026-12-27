// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package input keeps the error of the reader a library was handed, so
// that a file that could not be read is not taken for a damaged one.
//
// The packages that read a container (cfb, opc, ziprecover) take a read
// that fails for damage to the file, and say the reader's error in their
// message only. A library puts a Reader between them and the caller's
// reader, and gives the error it refuses a file with to Explain.
package input

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/go-fast-docs/go-fast-core"
)

// Reader is the caller's reader. It keeps the first error a read gave,
// other than io.EOF. It is safe for concurrent use if the caller's
// reader is, as every io.ReaderAt is to be.
type Reader struct {
	r       io.ReaderAt
	library string
	mu      sync.Mutex
	err     error
}

// New returns a Reader of r for a library, whose name ("gofastodf")
// begins the messages of Explain.
func New(library string, r io.ReaderAt) *Reader { return &Reader{r: r, library: library} }

func (in *Reader) ReadAt(p []byte, off int64) (int, error) {
	n, err := in.r.ReadAt(p, off)
	if err != nil && err != io.EOF {
		in.mu.Lock()
		if in.err == nil {
			in.err = err
		}
		in.mu.Unlock()
	}
	return n, err
}

// Err returns the first error a read gave, other than io.EOF.
func (in *Reader) Err() error {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.err
}

// Explain returns err, the error the input is refused with, so that
// errors.Is finds both gofastcore.ErrMalformed and the reader's error
// where a read failed. The message stays err's where it has the reader's
// error; one that says the file is damaged, or of a kind not read, was
// decided without what could not be read. A context that is done is its
// own error, and a limit or a password asked for stays what it is.
func (in *Reader) Explain(ctx context.Context, err error) error {
	read := in.Err()
	switch {
	case err == nil || read == nil:
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, gofastcore.ErrMalformed) && strings.Contains(err.Error(), read.Error()):
		return readError{err, read}
	case errors.Is(err, gofastcore.ErrMalformed), errors.Is(err, gofastcore.ErrUnsupported), errors.Is(err, read):
		return fmt.Errorf("%s: reading the input: %w: %w", in.library, read, gofastcore.ErrMalformed)
	}
	return err
}

// readError is an error and the error of the caller's reader that led to
// it; its message is the first's.
type readError struct{ err, read error }

func (e readError) Error() string   { return e.err.Error() }
func (e readError) Unwrap() []error { return []error{e.err, e.read} }

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package input

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

type failing struct{ err error }

func (f failing) ReadAt(p []byte, off int64) (int, error) { return 0, f.err }

// A file is refused with the reader's error where a read failed, and as it
// was where none did.
func TestExplain(t *testing.T) {
	broken, first := errors.New("the disk is gone"), context.Background()
	in := New("gofastodf", failing{broken})
	if n, err := in.ReadAt(make([]byte, 1), 0); n != 0 || err != broken || in.Err() != broken {
		t.Fatalf("%d, %v, kept %v", n, err, in.Err())
	}
	in.r = failing{errors.New("a later one")}
	in.ReadAt(make([]byte, 1), 0)
	if in.Err() != broken {
		t.Errorf("kept %v, not the first", in.Err())
	}
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("no zip archive: %w", gofastcore.ErrMalformed), "gofastodf: reading the input: the disk is gone: " + gofastcore.ErrMalformed.Error()},
		{fmt.Errorf("no format of ours: %w", gofastcore.ErrUnsupported), "gofastodf: reading the input: the disk is gone: " + gofastcore.ErrMalformed.Error()},
		{fmt.Errorf("directory: the disk is gone: %w", gofastcore.ErrMalformed), "directory: the disk is gone: " + gofastcore.ErrMalformed.Error()},
	} {
		got := in.Explain(first, c.err)
		if !errors.Is(got, broken) || !errors.Is(got, gofastcore.ErrMalformed) || got.Error() != c.want {
			t.Errorf("%v\n got %v\nwant %s", c.err, got, c.want)
		}
	}
	if err := in.Explain(first, gofastcore.ErrLimitExceeded); err != gofastcore.ErrLimitExceeded {
		t.Errorf("a limit: %v", err)
	}
	if err := in.Explain(first, nil); err != nil {
		t.Errorf("no error: %v", err)
	}
	stopped, stop := context.WithCancel(first)
	stop()
	if err := in.Explain(stopped, gofastcore.ErrMalformed); err != context.Canceled {
		t.Errorf("stopped: %v", err)
	}
	whole := New("gofastodf", bytes.NewReader([]byte("ab")))
	if n, err := whole.ReadAt(make([]byte, 3), 0); n != 2 || err != io.EOF || whole.Err() != nil {
		t.Errorf("past the end: %d, %v, kept %v", n, err, whole.Err())
	}
	if err := whole.Explain(first, gofastcore.ErrMalformed); err != gofastcore.ErrMalformed {
		t.Errorf("no read failed: %v", err)
	}
}

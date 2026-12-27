// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// tempDir makes dir the place of temporary files, on every system.
func tempDir(t *testing.T, dir string) {
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

// What is held comes back whole, from memory or from the temporary file,
// which only the user can read and which is gone after Drop.
func TestHeldOutput(t *testing.T) {
	dir := t.TempDir()
	tempDir(t, dir)
	left := func() int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	h := HeldOutput{InMemory: 10}
	for _, pieces := range [][]string{{"0123", "456789"}, {"0123", "456789", "a", "bcdef"}, {"more than ten bytes at once"}, {"again"}} {
		for _, p := range pieces {
			if n, err := h.Write([]byte(p)); n != len(p) || err != nil {
				t.Fatalf("%q: %d, %v", p, n, err)
			}
		}
		want := strings.Join(pieces, "")
		if inFile := h.file != nil; inFile != (len(want) > 10) {
			t.Errorf("%q: in a file: %v", want, inFile)
		}
		if h.file != nil && runtime.GOOS != "windows" {
			if info, err := h.file.Stat(); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("the temporary file: %v, %v", info.Mode(), err)
			}
			if left() != 0 {
				t.Error("the temporary file still has a name")
			}
		}
		var out bytes.Buffer
		if err := h.CopyTo(&out); err != nil || out.String() != want {
			t.Errorf("%q, %v, want %q", out.String(), err, want)
		}
		h.Drop()
		if left() != 0 {
			t.Error("the temporary file stays")
		}
	}
}

// What is held in memory is in pieces: writes of any size, across their
// ends, come back as written, before and after what was held is dropped.
func TestHeldPieces(t *testing.T) {
	var h HeldOutput
	for _, size := range []int{heldPiece - 1, heldPiece, 2*heldPiece + 7, 5} {
		var want []byte
		for i := 0; len(want) < size; i++ {
			p := bytes.Repeat([]byte{byte(i)}, min(1+i*i%300_007, size-len(want)))
			h.Write(p)
			want = append(want, p...)
		}
		var out bytes.Buffer
		if err := h.CopyTo(&out); err != nil || !bytes.Equal(out.Bytes(), want) || h.file != nil {
			t.Errorf("%d bytes: %v, %d bytes back, in a file: %v", size, err, out.Len(), h.file != nil)
		}
		h.Drop()
	}
}

// What cannot be held fails, and the error says why and what to do.
func TestHeldOutputFails(t *testing.T) {
	tempDir(t, filepath.Join(t.TempDir(), "none"))
	h := HeldOutput{InMemory: 2}
	defer h.Drop()
	if _, err := h.Write([]byte("ab")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Write([]byte("c")); err == nil || !strings.Contains(err.Error(), "cannot be held") || !strings.Contains(err.Error(), "-timeout 0") {
		t.Errorf("with no temporary folder: %v", err)
	}
}

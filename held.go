// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"fmt"
	"io"
	"os"
)

// heldPiece is the size of a piece of what is held in memory: in pieces,
// no more is taken than what is held, and none of it is copied to grow.
const heldPiece = 1 << 20

// HeldOutput holds what a command writes for one file until the file is
// read whole, so that a file that fails partway through, or passes
// -timeout, leaves none of it. Up to InMemory bytes are held in memory,
// and more in a temporary file only the user can read. The zero value is
// ready to use, and it can be used again after Drop, which every use ends
// with. It is not safe for concurrent use.
type HeldOutput struct {
	// InMemory is the most that is held in memory: 0 for 64 MiB.
	InMemory int

	pieces [][]byte // in memory, n bytes of them used
	n      int
	file   *os.File
}

// Write holds p. Where it cannot, the error says that it is the output
// that cannot be held and that -timeout 0 has none held.
func (h *HeldOutput) Write(p []byte) (int, error) {
	most := h.InMemory
	if most == 0 {
		most = 64 << 20
	}
	if h.file == nil && h.n+len(p) <= most {
		for q := p; len(q) > 0; {
			k := h.n / heldPiece
			if k == len(h.pieces) {
				h.pieces = append(h.pieces, make([]byte, heldPiece))
			}
			n := copy(h.pieces[k][h.n%heldPiece:], q)
			h.n, q = h.n+n, q[n:]
		}
		return len(p), nil
	}
	n, err := h.spill(p)
	if err != nil {
		err = fmt.Errorf("its output cannot be held in a temporary file until it is read (-timeout 0 writes it as it is read): %w", err)
	}
	return n, err
}

// spill writes p to the temporary file, made first if there is none.
func (h *HeldOutput) spill(p []byte) (int, error) {
	if h.file == nil {
		f, err := os.CreateTemp("", "gofast-*") // readable by the user only
		if err != nil {
			return 0, err
		}
		// Where the system allows it the name goes now, and the file
		// with the process, however that ends; otherwise Drop removes it.
		os.Remove(f.Name())
		h.file = f
		if err := h.writePieces(f); err != nil {
			return 0, err
		}
		h.pieces, h.n = nil, 0
	}
	return h.file.Write(p)
}

// writePieces writes what is held in memory to w.
func (h *HeldOutput) writePieces(w io.Writer) error {
	for k, left := 0, h.n; left > 0; k++ {
		piece := h.pieces[k][:min(left, heldPiece)]
		if _, err := w.Write(piece); err != nil {
			return err
		}
		left -= len(piece)
	}
	return nil
}

// CopyTo writes what is held to w.
func (h *HeldOutput) CopyTo(w io.Writer) error {
	if h.file == nil {
		return h.writePieces(w)
	}
	if _, err := h.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err := io.Copy(w, h.file)
	return err
}

// Drop forgets what is held.
func (h *HeldOutput) Drop() {
	h.n = 0
	if h.file != nil {
		h.file.Close()
		os.Remove(h.file.Name())
		h.file = nil
	}
}

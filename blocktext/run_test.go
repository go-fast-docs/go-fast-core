// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocktext

import (
	"math/rand/v2"
	"testing"
)

// slowRun is run, a byte at a time.
func slowRun(t []byte, i int) (j int, plain bool) {
	j, plain = i, true
	for j < len(t) {
		d := t[j]
		if isPlain[d] {
			j++
			continue
		}
		if d == ' ' && j > i && j+1 < len(t) && !(isSpace[t[j+1]] && spaceLen(t, j+1) > 0) {
			j++
			continue
		}
		if isSpace[d] && spaceLen(t, j) > 0 {
			break
		}
		plain = false
		j++
	}
	return j, plain
}

func checkRun(t *testing.T, b []byte) {
	t.Helper()
	for i := range b {
		if isSpace[b[i]] && spaceLen(b, i) > 0 {
			continue // no run starts here
		}
		j, plain := run(b, i)
		if wj, wp := slowRun(b, i); j != wj || plain != wp {
			t.Fatalf("run(%q, %d) = %d, %v, want %d, %v", b, i, j, plain, wj, wp)
		}
	}
}

// Run takes eight bytes at a time and ends where a byte at a time does:
// for each byte at each place of eight, alone and beside a space, and for
// random text of the bytes that matter.
func TestRun(t *testing.T) {
	for c := range 256 {
		for at := range 17 {
			b := []byte("abcdefghijklmnopq")
			b[at] = byte(c)
			checkRun(t, b)
			for _, d := range []byte{' ', '\n', 0x7F, 0x80, 0xE2} {
				if at > 0 {
					b[at-1] = d
					checkRun(t, b)
				}
			}
		}
	}
	const letters = "abcdefghi    ~!\t\n\r\f\v\x00\x1f\x7f\x80\xa0\xa8\xc3\xa9\xe2\x80\xa8\xe2\x80\x99\xff"
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		b := make([]byte, r.IntN(40))
		n := 9 + r.IntN(len(letters)-8)
		for i := range b {
			b[i] = letters[r.IntN(n)]
		}
		checkRun(t, b)
	}
}

func FuzzRun(f *testing.F) {
	f.Add([]byte("The quarterly  figures, « tels que »\u2028déclarés"))
	f.Fuzz(checkRun)
}

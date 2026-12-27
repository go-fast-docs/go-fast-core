// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package clean

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Every code point from U+0080 to U+009F is read as the windows-1252
// character of its value, and the five windows-1252 leaves undefined as
// U+FFFD: none is removed, each is counted, and what stands beside it
// stays beside it.
func TestC1ReadAsWindows1252(t *testing.T) {
	undefined := 0
	for i, w := range win1252C1 {
		c := rune(0x80 + i)
		want, counts := string(w), Counts{Mapped: 1}
		if w == 0 {
			want, counts = "�", Counts{Replaced: 1}
			undefined++
		}
		in := "L. 761" + string(c) + "1"
		for _, flags := range []Flags{Verbatim, Ligatures, Prose} {
			got, n := StringCounts([]byte(in), flags)
			if got != "L. 761"+want+"1" || n != counts {
				t.Errorf("U+%04X, flags %d: %q %+v, want %q %+v", c, flags, got, n, "L. 761"+want+"1", counts)
			}
			// At the ends of the text, where Trim looks: none is white
			// space, U+0085 included.
			got, n = StringCounts([]byte(string(c)+"x"+string(c)), flags)
			if got != want+"x"+want || n != (Counts{Mapped: 2 * counts.Mapped, Replaced: 2 * counts.Replaced}) {
				t.Errorf("U+%04X at the ends, flags %d: %q %+v", c, flags, got, n)
			}
			// The functions that return one number count only what was
			// removed, which none of these is.
			if s, removed := String([]byte(in), flags); s != "L. 761"+want+"1" || removed != 0 {
				t.Errorf("String, U+%04X: %q, %d removed", c, s, removed)
			}
			if out, removed := Append(nil, []byte(in), flags); string(out) != "L. 761"+want+"1" || removed != 0 {
				t.Errorf("Append, U+%04X: %q, %d removed", c, out, removed)
			}
		}
		if got := Label(in); got != "L. 761"+want+"1" {
			t.Errorf("Label, U+%04X: %q", c, got)
		}
	}
	if undefined != 5 {
		t.Fatalf("%d code points with no windows-1252 character, want 5", undefined)
	}
}

// The counts are apart: control characters removed, code points read as
// windows-1252 characters, and those replaced.
func TestCounts(t *testing.T) {
	in := "une somme de 800.000 \u0080 au titre de l\u0092article 700\x00, soit (\u0085) L. 761\u008f1\x7f \u009d"
	want := "une somme de 800.000 € au titre de l’article 700, soit (…) L. 761�1 �"
	got, n := StringCounts([]byte(in), Prose)
	if got != want || n != (Counts{Removed: 2, Mapped: 3, Replaced: 2}) {
		t.Errorf("%q %+v, want %q", got, n, want)
	}
	var sum Counts
	sum.Add(n)
	sum.Add(Counts{Removed: 1, Mapped: 2, Replaced: 3})
	if sum != (Counts{Removed: 3, Mapped: 5, Replaced: 5}) {
		t.Errorf("Add: %+v", sum)
	}
	if !utf8.ValidString(got) || strings.IndexFunc(got, func(r rune) bool { return r < 0xA0 && r >= 0x7F }) >= 0 {
		t.Errorf("%q holds a control character", got)
	}
}

// Text with no such code point is as it was, counted as nothing, and
// costs no allocation when the caller gives the room: the characters
// beside them in U+00A0 to U+00FF (a no-break space, guillemets, accented
// letters) are not touched.
func TestNoC1Unchanged(t *testing.T) {
	for _, in := range []string{
		"The quarterly figures, as reported.",
		"« Les chiffres de la région », tels que déclarés : 12 785 € … l’article",
		" ¡¿ÀÿĀ߿ࠀ",
	} {
		src := []byte(in)
		dst := make([]byte, 0, 2*len(src))
		var n Counts
		allocs := testing.AllocsPerRun(100, func() { dst, n = AppendCounts(dst[:0], src, Ligatures) })
		if string(dst) != in || n != (Counts{}) || allocs != 0 {
			t.Errorf("%q: %q %+v, %v allocations", in, dst, n, allocs)
		}
	}
}

// A Map's offsets hold where a code point of two bytes is read as a
// character of three (U+0080, the euro sign; U+FFFD) or of two (U+0083),
// with a control character removed among them: each byte written maps to
// the start of the character it came from.
func TestStringMapC1(t *testing.T) {
	in := []byte(" a\u0080b\u0081c\x01d\u0083\u0085 ")
	//            0 1 2-3   4 5-6   7 8   9 10-11 12-13 14
	for _, c := range []struct {
		flags Flags
		want  string
		src   []int // Source(k) for each k up to len(want)
	}{
		{Verbatim, " a€b�cdƒ… ", []int{0, 1, 2, 2, 2, 4, 5, 5, 5, 7, 9, 10, 10, 12, 12, 12, 14, 15}},
		{Prose, "a€b�cdƒ…", []int{1, 2, 2, 2, 4, 5, 5, 5, 7, 9, 10, 10, 12, 12, 12, 15}},
	} {
		s, n, m := StringMapCounts(in, c.flags)
		if s != c.want || n != (Counts{Removed: 1, Mapped: 3, Replaced: 1}) {
			t.Fatalf("flags %d: %q %+v, want %q", c.flags, s, n, c.want)
		}
		if len(c.src) != len(s)+1 {
			t.Fatalf("flags %d: %d offsets for %d bytes", c.flags, len(c.src), len(s))
		}
		for k, want := range c.src {
			if got := m.Source(k); got != want {
				t.Errorf("flags %d: Source(%d) = %d, want %d", c.flags, k, got, want)
			}
		}
		if s2, n2, _ := StringMapCounts(in, c.flags); s2 != s || n2.Removed != 1 {
			t.Errorf("StringMapCounts: %q, %d removed", s2, n2.Removed)
		}
	}
}

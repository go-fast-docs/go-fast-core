// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package clean

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// unbounded is the label of s with no bound.
func unbounded(s string) string {
	out, _ := bounded(s, 3*len(s)+3)
	return out
}

// checkBounded holds a bounded result to the rules: no more than limit
// bytes, valid UTF-8 with no control character and no white space at its
// ends, the start of what cleaning without a bound gives, and cut
// exactly when the bound left out something of it.
func checkBounded(t *testing.T, s string, limit int, out string, cut bool) {
	t.Helper()
	short := s
	if len(short) > 40 {
		short = s[:40]
	}
	if len(out) > max(limit, 0) {
		t.Fatalf("%q... (%d bytes), bound %d: %d bytes", short, len(s), limit, len(out))
	}
	if !utf8.ValidString(out) || strings.IndexFunc(out, unicode.IsControl) >= 0 || strings.TrimSpace(out) != out {
		t.Fatalf("%q... (%d bytes), bound %d: %q", short, len(s), limit, out)
	}
	whole := unbounded(s)
	if cut == (out == whole) {
		t.Fatalf("%q... (%d bytes), bound %d: cut %v, but the result is %d bytes of %d", short, len(s), limit, cut, len(out), len(whole))
	}
	if !strings.HasPrefix(whole, out) {
		t.Fatalf("%q... (%d bytes), bound %d: %q does not begin %q", short, len(s), limit, out, whole)
	}
}

// What cleaning writes can be longer than what it read: the bound is on
// the result, for every bounded function.
func TestBoundIsOnTheResult(t *testing.T) {
	for _, c := range []struct {
		name string
		s    string
		unit int // the bytes of one character of the result
	}{
		{"U+0080, the euro sign", strings.Repeat("\u0080", 3000), 3},
		{"U+0081, replaced", strings.Repeat("\u0081", 3000), 3},
		{"U+0085, the ellipsis", strings.Repeat("\u0085", 6000), 3},
		{"bytes that are no character", strings.Repeat("\xff", 3000), 3},
		{"more than the bound of them", strings.Repeat("\u0080", 9000), 3},
	} {
		for _, f := range []struct {
			name  string
			limit int
			call  func(string) (string, bool)
		}{
			{"Label", MaxLabel, func(s string) (string, bool) { return Label(s), true }},
			{"LabelCut", MaxLabel, LabelCut},
			{"Name", MaxLabel, func(s string) (string, bool) { return Name(s), true }},
			{"NameCut", MaxLabel, NameCut},
			{"Address", MaxAddress, func(s string) (string, bool) { return Address(s), true }},
			{"AddressCut", MaxAddress, AddressCut},
			{"Bounded 64", 64, func(s string) (string, bool) { return Bounded(s, 64) }},
			{"Bounded 4097", 4097, func(s string) (string, bool) { return Bounded(s, 4097) }},
		} {
			out, cut := f.call(c.s)
			if want := f.limit - f.limit%c.unit; len(out) != want || !cut || !utf8.ValidString(out) {
				t.Errorf("%s of %s: %d bytes, cut %v; want %d bytes of a bound of %d, cut", f.name, c.name, len(out), cut, want, f.limit)
			}
		}
	}
	// Ligatures written as their letters make a name no longer.
	if out, cut := NameCut(strings.Repeat("\ufb03", 2000)); len(out) > MaxLabel || !cut {
		t.Errorf("NameCut of ligatures: %d bytes, cut %v", len(out), cut)
	}
}

// A character that grows, at every place around the bound.
func TestBoundedAroundTheBound(t *testing.T) {
	const limit = 32
	for _, grow := range []string{"\u0080", "\u0081", "\u0085", "\u0092", "\u008a", "\xff", "\xc3"} {
		for before := limit - 5; before <= limit+2; before++ {
			for _, after := range []string{"", "z", " ", " z", "\x00", "\x01\x02 ", "\u0085", "\u00a0", "\u00a0\u00e9"} {
				s := strings.Repeat("a", before) + grow + after
				out, cut := Bounded(s, limit)
				checkBounded(t, s, limit, out, cut)
				s = strings.Repeat("a", max(before-3, 0)) + " " + grow + grow + after
				out, cut = Bounded(s, limit)
				checkBounded(t, s, limit, out, cut)
			}
		}
	}
}

// cut says whether anything but white space was left out: control
// characters that cleaning removes are not, a code point from U+0080 to
// U+009F is (U+0085 among them: the ellipsis, not white space).
func TestBoundedCut(t *testing.T) {
	for _, c := range []struct {
		s     string
		limit int
		out   string
		cut   bool
	}{
		{"abcd", 4, "abcd", false},
		{"abcde", 4, "abcd", true},
		{"abcd  \n\t ", 4, "abcd", false},
		{"abcd\x00\x01\x7f", 4, "abcd", false},
		{"abcd \x00 \r\n", 4, "abcd", false},
		{"abcd\u00a0\u2028", 4, "abcd", false},
		{"abcd\u0085", 4, "abcd", true},
		{"abcd\u0080", 4, "abcd", true},
		{"abcd\xff", 4, "abcd", true},
		{"abc\u00e9", 4, "abc", true},
		{"ab\u0080", 4, "ab", true},      // the euro sign is three bytes
		{"a\u0080", 4, "a\u20ac", false}, // and fits
		{"ab\u008a", 4, "ab\u0160", false},
		{"a \u0080", 4, "a", true}, // no white space is left at the end
		{"\u0080\u0080", 4, "\u20ac", true},
		{"abc", 0, "", true},
		{"abc", -1, "", true},
		{" \x00", 0, "", false},
		{"", 0, "", false},
	} {
		if out, cut := Bounded(c.s, c.limit); out != c.out || cut != c.cut {
			t.Errorf("Bounded(%q, %d) = %q, %v; want %q, %v", c.s, c.limit, out, cut, c.out, c.cut)
		}
	}
}

// A name of printable ASCII within its bound allocates nothing.
func TestBoundedPlainAllocatesNothing(t *testing.T) {
	s := "word/media/image1.png"
	if n := testing.AllocsPerRun(100, func() { Label(s); LabelCut(s); Address(s); Bounded(s, 64) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// FuzzBounded holds Bounded to its rules for any value and bound.
func FuzzBounded(f *testing.F) {
	f.Add(strings.Repeat("\u0080", 40), 64)
	f.Add("a\xff\u0085 \x00b\ufb01\r\n", 5)
	f.Add("abc", 0)
	f.Fuzz(func(t *testing.T, s string, limit int) {
		if limit > 1<<16 || limit < -1 {
			return
		}
		out, cut := Bounded(s, limit)
		checkBounded(t, s, limit, out, cut)
	})
}

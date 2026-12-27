// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package clean

import (
	"slices"
	"strings"
	"testing"
	"unicode"
)

// TestSpaceIsNotU0085 checks the white space of raw text: all that
// unicode.IsSpace reports but U+0085, which is kept at the ends of a
// value and inside a field, where the standard functions take it away.
func TestSpaceIsNotU0085(t *testing.T) {
	const nel = "\u0085"
	for r := rune(0); r <= 0x3000; r++ {
		if want := unicode.IsSpace(r) && r != 0x85; IsSpace(r) != want {
			t.Errorf("IsSpace(U+%04X) = %v", r, !want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"", ""}, {"  ", ""}, {"a", "a"}, {" a b\t\n", "a b"},
		{" a ", "a"},
		{"etc" + nel, "etc" + nel},
		{" etc" + nel + " \n", "etc" + nel},
		{nel + "a", nel + "a"},
		{" " + nel + " ", nel},
		{"a " + nel + " ", "a " + nel},
		{nel + " " + nel, nel + " " + nel},
		{"a " + nel + " ", "a " + nel},
	} {
		if got := TrimSpace(c.in); got != c.want {
			t.Errorf("TrimSpace(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := string(TrimSpaceBytes([]byte(c.in))); got != c.want {
			t.Errorf("TrimSpaceBytes(%q) = %q, want %q", c.in, got, c.want)
		}
		// Without a U+0085 they are the standard functions.
		if !strings.Contains(c.in, nel) && TrimSpace(c.in) != strings.TrimSpace(c.in) {
			t.Errorf("TrimSpace(%q) is not strings.TrimSpace", c.in)
		}
	}
	// The standard function takes the ellipsis: what these are for.
	if strings.TrimSpace("etc"+nel) != "etc" {
		t.Error("strings.TrimSpace keeps U+0085")
	}
	// TrimSpaceBytes gives a part of its argument, not a copy.
	b := []byte(" a" + nel + " ")
	if got := TrimSpaceBytes(b); &got[0] != &b[1] {
		t.Error("TrimSpaceBytes copied")
	}
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil}, {" a  b\tc\n", []string{"a", "b", "c"}},
		{"a" + nel + "b c", []string{"a" + nel + "b", "c"}},
		{nel + " a " + nel, []string{nel, "a", nel}},
		{"a b" + nel, []string{"a", "b" + nel}},
	} {
		if got := Fields(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Fields(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// What is trimmed so, cleaned, ends in the ellipsis.
	if got, _ := String([]byte(TrimSpace(" etc"+nel+" ")), Trim); got != "etc…" {
		t.Errorf("cleaned: %q", got)
	}
}

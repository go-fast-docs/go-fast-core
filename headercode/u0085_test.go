// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package headercode

import "testing"

// TestTextKeepsU0085 checks that a section's text keeps a U+0085 at its
// ends: it is the windows-1252 ellipsis, not white space, and the white
// space around it is still trimmed.
func TestTextKeepsU0085(t *testing.T) {
	const nel = "\u0085"
	for code, want := range map[string]string{
		"&Letc" + nel:                          "etc" + nel,
		"&L  etc" + nel + " &C" + nel + "b &R": "etc" + nel + "\t" + nel + "b",
		"suite" + nel + "\n":                   "suite" + nel,
		"&C " + nel + " ":                      nel,
		"&L a &R b ":                           "a\tb",
	} {
		if got := Text(code); got != want {
			t.Errorf("Text(%q) = %q, want %q", code, got, want)
		}
	}
}

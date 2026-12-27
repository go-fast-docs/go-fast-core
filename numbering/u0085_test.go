// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numbering

import "testing"

// TestLabelKeepsU0085 checks that a label keeps a U+0085 its template has
// at an end: the windows-1252 ellipsis, not white space.
func TestLabelKeepsU0085(t *testing.T) {
	const nel = "\u0085"
	n := New()
	d := &Definition{}
	d.Levels[0] = lv(1, "decimal", " %1"+nel+" ")
	d.Levels[1] = lv(1, "decimal", nel+"%2 ")
	n.Definitions[0] = d
	n.Instances[1] = &Instance{Definition: 0}
	var c Counter
	if got, _, ok := c.Next(n, 1, 0); !ok || got != "1"+nel {
		t.Errorf("label %q, want %q", got, "1"+nel)
	}
	if got, _, ok := c.Next(n, 1, 1); !ok || got != nel+"1" {
		t.Errorf("label %q, want %q", got, nel+"1")
	}
}

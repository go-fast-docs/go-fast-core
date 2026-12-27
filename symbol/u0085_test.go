// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package symbol

import "testing"

// TestByNameU0085 checks that a U+0085 is part of a name, not space
// around it: a typeface so named is not the symbol font.
func TestByNameU0085(t *testing.T) {
	if got := ByName(" Symbol\t"); got != Symbol {
		t.Errorf("ByName with spaces: %v", got)
	}
	for _, name := range []string{"Symbol\u0085", "\u0085Wingdings", " Webdings \u0085 "} {
		if got := ByName(name); got != None {
			t.Errorf("ByName(%q) = %v, want None", name, got)
		}
	}
}

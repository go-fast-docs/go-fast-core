// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import "testing"

// TestKindOfStyleU0085 checks that a U+0085 is part of a style's name,
// not space around it: a style so named is not the style without it.
func TestKindOfStyleU0085(t *testing.T) {
	if _, ok := KindOfStyle(" Title\t"); !ok {
		t.Error("Title with spaces is not known")
	}
	for _, name := range []string{"Title\u0085", "\u0085Quote", "Heading 1 \u0085"} {
		if k, ok := KindOfStyle(name); ok {
			t.Errorf("KindOfStyle(%q) = %+v", name, k)
		}
	}
}

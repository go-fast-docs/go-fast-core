// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package opc

import "testing"

// TestMimetypeKeepsU0085 checks that what a mimetype member says is
// trimmed of white space and not of a U+0085, which is a character of
// it: such a member does not name the type it would name without it.
func TestMimetypeKeepsU0085(t *testing.T) {
	p := open(t, zipOf(t,
		zm{name: "mimetype", body: " application/epub+zip\u0085\n"},
		zm{name: "content.xml", body: "<x/>"},
	), noLimits)
	if got := p.Mimetype(); got != "application/epub+zip\u0085" {
		t.Errorf("mimetype %q", got)
	}
}

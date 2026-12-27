// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package mathtext

import "testing"

func TestGroup(t *testing.T) {
	for _, c := range []struct{ in, group, name string }{
		{"", "", ""}, {"x", "x", "x"}, {"12.5", "12.5", "12.5"}, {"lim", "(lim)", "lim"}, {"a+b", "(a+b)", "(a+b)"},
		{"(a+b)", "(a+b)", "(a+b)"}, {"(a)(b)", "((a)(b))", "((a)(b))"}, {"[a", "([a)", "([a)"}, {"(", "(", "("},
		{"x\u0302", "x\u0302", "x\u0302"}, {"|x|", "|x|", "|x|"}, {"|x|+|y|", "(|x|+|y|)", "(|x|+|y|)"}, {"‖v‖", "‖v‖", "‖v‖"},
	} {
		if got := Group(c.in); got != c.group {
			t.Errorf("Group(%q) = %q, want %q", c.in, got, c.group)
		}
		if got := Name(c.in); got != c.name {
			t.Errorf("Name(%q) = %q, want %q", c.in, got, c.name)
		}
	}
	for s, want := range map[string]bool{"": false, "a": true, "2": true, "(a)": true, "+": false, "√x": false} {
		if Joins(s) != want {
			t.Errorf("Joins(%q) is not %v", s, want)
		}
	}
}

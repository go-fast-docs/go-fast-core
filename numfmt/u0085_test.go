// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numfmt

import "testing"

// TestU0085IsNotSpace checks that a format's own text keeps a U+0085 at
// its ends (the windows-1252 ellipsis, not white space), while the white
// space there is still left out, and that a condition's number is not
// read past one.
func TestU0085IsNotSpace(t *testing.T) {
	const nel = "\u0085"
	for _, c := range []struct {
		code string
		v    float64
		want string
	}{
		{`0"` + nel + `"`, 5, "5" + nel},
		{`0" ` + nel + ` "`, 5, "5 " + nel},
		{`"` + nel + ` "0`, 5, nel + " 5"},
		{`" suite` + nel + ` "`, 5, "suite" + nel},
		{`0" "`, 5, "5"},
	} {
		got, _ := Parse(c.code).Number(nil, c.v, false)
		if string(got) != c.want {
			t.Errorf("%q of %v: %q, want %q", c.code, c.v, got, c.want)
		}
	}
	if got, _ := Parse(`"`+nel+`"@" `+nel+`"`).Text(nil, "a"); string(got) != nel+"a "+nel {
		t.Errorf("text: %q", got)
	}
	if _, ok := parseCond(">5 "); !ok {
		t.Error("a condition with a space after its number is not read")
	}
	if _, ok := parseCond(">5" + nel); ok {
		t.Error("a condition with U+0085 after its number is read as the number")
	}
}

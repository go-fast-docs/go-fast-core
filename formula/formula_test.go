// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package formula

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// read reads a formula of the tokens that every format lays out alike,
// and of calls (0x21, 0x22).
func read(b []byte) (string, bool) {
	p := Tokens{B: b}
	for len(p.B) > 0 && !p.Bad {
		switch t := p.U8(); {
		case p.Common(t, Number):
		case t == 0x21 || t == 0x22:
			p.Call(t == 0x22, func(name string) string { return strings.TrimPrefix(name, "new.") })
		case t == 0x23: // a name, for the tests: its length and its bytes
			p.Push(strings.ToValidUTF8(string(p.Take(int(p.U8()))), "?"))
		default:
			p.Bad = true
		}
	}
	return p.Text()
}

func TestTokens(t *testing.T) {
	for _, c := range []struct {
		name string
		b    []byte
		want string // "" for a formula not read
	}{
		{"operators in order", []byte{0x1E, 1, 0, 0x1E, 2, 0, 0x1E, 3, 0, 0x05, 0x03}, "1+2*3"},
		{"parentheses, a sign and percent", []byte{0x1E, 5, 0, 0x15, 0x13, 0x14}, "-(5)%"},
		{"values", []byte{0x1D, 1, 0x1C, 0x2A, 0x16, 0x22, 3, 4, 0}, "SUM(TRUE,#N/A,)"},
		{"a fixed number of arguments", []byte{0x1E, 2, 0, 0x21, 20, 0}, "SQRT(2)"},
		{"a function that takes any number, called with none given", []byte{0x1E, 2, 0, 0x21, 4, 0}, ""},
		{"a function named by its first argument", []byte{0x23, 5, 'n', 'e', 'w', '.', 'F', 0x1E, 7, 0, 0x1E, 8, 0, 0x22, 3, 0xFF, 0}, "F(7,8)"},
		{"with no name", []byte{0x22, 0, 0xFF, 0}, ""},
		{"a command", []byte{0x22, 0, 0, 0x80}, "BEEP()"},
		{"a function not in the list", []byte{0x22, 0, 0xFE, 0x7F}, ""},
		{"spaces, before and inside", []byte{0x1E, 1, 0, 0x19, 0x40, 0, 1, 0x19, 0x40, 2, 1, 0x19, 0x40, 4, 2, 0x22, 1, 4, 0}, " SUM (1  )"},
		{"SUM of one, and jumps", []byte{0x19, 0x04, 1, 0, 0, 0, 0, 0, 0x1E, 1, 0, 0x19, 0x10, 0, 0}, "SUM(1)"},
		{"an operand missing", []byte{0x1E, 1, 0, 0x03}, ""},
		{"an operand too many", []byte{0x1E, 1, 0, 0x1E, 1, 0}, ""},
		{"cut short", []byte{0x1F, 1, 2}, ""},
		{"nothing", nil, ""},
	} {
		got, ok := read(c.b)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q, %v, want %q", c.name, got, ok, c.want)
		}
	}
}

// The text of a formula and the stack it is made on are bounded.
func TestTokensBounded(t *testing.T) {
	var deep []byte
	for range maxStack + 1 {
		deep = append(deep, 0x16)
	}
	if _, ok := read(deep); ok {
		t.Error("a stack past its bound")
	}
	b := []byte{0x1E, 1, 0}
	for range MaxLen {
		b = append(b, 0x13)
	}
	if _, ok := read(b); ok {
		t.Error("a text past its bound")
	}
	if s, ok := read(b[:MaxLen+2]); !ok || len(s) != MaxLen {
		t.Errorf("a text at its bound: %d bytes, %v", len(s), ok)
	}
}

func TestFunctions(t *testing.T) {
	for id, f := range functions {
		if f.name == "" || f.min > f.max {
			t.Errorf("function %d: %+v", id, f)
		}
	}
	for id, name := range commands {
		if name == "" {
			t.Errorf("command %d has no name", id)
		}
	}
	if !IsFunction("SUMIFS") || IsFunction("XLOOKUP") || IsFunction("") {
		t.Error("IsFunction")
	}
}

func TestReferences(t *testing.T) {
	r := func(n int32) Ref { return NewRef(n, true) }
	for _, c := range []struct{ got, want string }{
		{string(AppendCell(nil, r(0), NewRef(26, false))), "$AA1"},
		{string(AppendRange(nil, r(0), r(1), r(0), NewRef(2, false), 1<<16, 1<<8)), "A1:$C2"},
		{string(AppendRange(nil, r(0), r(1<<16-1), r(1), r(2), 1<<16, 1<<8)), "B:C"},
		{string(AppendRange(nil, r(2), r(3), r(0), r(1<<8-1), 1<<16, 1<<8)), "3:4"},
		{Quote("", []string{"Jan", "Mar"}), "Jan:Mar"},
		{Quote("", []string{"Jan", "it's"}), "'Jan:it''s'"},
		{BookPrefix(2, nil), "[2]"},
		{BookPrefix(2, []string{"My sheet"}), "'[2]My sheet'"},
		{SheetRef("Data"), "Data"},
		{String(`say "hi"`), `"say ""hi"""`},
	} {
		if c.got != c.want {
			t.Errorf("%s, want %s", c.got, c.want)
		}
	}
	for name, want := range map[string]bool{"": true, "Data": false, "_x.1": false, "été": false, "1st": true, "A1": true, "XFD9": true, "XFE9": false,
		"ABCD1": false, "R1C1": true, "RC": true, "R": true, "Rate": false, "true": true, "My sheet": true} {
		if Quoted(name) != want {
			t.Errorf("Quoted(%q) is not %v", name, want)
		}
	}
	for _, c := range [][3]int32{{-1, 10, 9}, {10, 10, 0}, {3, 10, 3}, {-21, 10, 9}} {
		if got := Wrap(c[0], c[1]); got != c[2] {
			t.Errorf("Wrap(%d, %d) = %d", c[0], c[1], got)
		}
	}
	xti := []XTI{{Link: 1, First: 0, Last: 2}, {Link: 2}, {Link: -1}}
	if x, l, ok := Through(xti, 2, 0); !ok || l != 1 || x.Last != 2 {
		t.Error("Through", x, l, ok)
	}
	for _, i := range []int{-1, 1, 2, 3} {
		if _, _, ok := Through(xti, 2, i); ok {
			t.Errorf("entry %d is through a link", i)
		}
	}
}

func TestNumber(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 0.1: "0.1", -2.5e-10: "-2.5E-10", 1e21: "1E+21", 123456789012345: "123456789012345", 1e-9: "0.000000001", math.MaxFloat64: "1.7976931348623157E+308"} {
		if got := Number(v); got != want {
			t.Errorf("%v: %s, want %s", v, got, want)
		}
	}
}

func TestAppendUTF16(t *testing.T) {
	for in, want := range map[string]string{"a\x00\xE9\x00": "aé", "\x3D\xD8\x00\xDE": "😀", "\x3D\xD8": "\uFFFD", "\x00\xDEa\x00": "\uFFFDa", "a\x00b": "a"} {
		if got := string(AppendUTF16([]byte(">"), []byte(in))); got != ">"+want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Any tokens give text of bounded length and valid UTF-8, or nothing.
func FuzzTokens(f *testing.F) {
	f.Add([]byte{0x1E, 1, 0, 0x1E, 2, 0, 0x03})
	f.Add([]byte{0x23, 1, 'F', 0x1E, 7, 0, 0x22, 2, 0xFF, 0})
	f.Add([]byte{0x1E, 1, 0, 0x19, 0x40, 2, 1, 0x22, 1, 4, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		text, ok := read(b)
		if !ok && text != "" || len(text) > MaxLen {
			t.Fatalf("%d bytes, %v", len(text), ok)
		}
		if !utf8.ValidString(text) {
			t.Fatalf("%q", text)
		}
	})
}

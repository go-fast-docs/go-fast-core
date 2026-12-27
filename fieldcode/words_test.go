// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package fieldcode

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/charset"
)

func TestWords(t *testing.T) {
	for in, want := range map[string][]string{
		"":                                 nil,
		" HYPERLINK  \"a b\" \\l \"c\" ":   {"HYPERLINK", "a b", `\l`, "c"},
		`INCLUDEPICTURE "C:\\pics\\a.png"`: {"INCLUDEPICTURE", `C:\pics\a.png`},
		"X \"\" y\tz\nw":                   {"X", "", "y", "z", "w"},
		`X "open`:                          {"X", "open"},
	} {
		if got := Words(in); !slices.Equal(got, want) {
			t.Errorf("Words(%q) = %q, want %q", in, got, want)
		}
	}
	if n := len(Words(strings.Repeat("a ", 1000))); n != 65 {
		t.Errorf("%d words", n)
	}
}

func TestSymbol(t *testing.T) {
	for _, c := range []struct {
		code       string
		text       string
		cp, missed int
		ok         bool
	}{
		{`SYMBOL 97 \f "Symbol" \s 12`, "α", 0, 0, true},
		{`SYMBOL 0xF061 \f Symbol`, "α", 0, 0, true},
		{`SYMBOL 0x20AC \u \h`, "€", 0, 0, true},
		{`SYMBOL 0xD800 \u`, "\uFFFD", -1, 1, true},
		{`SYMBOL 0x110000 \u`, "\uFFFD", 0, 0, true},
		{`SYMBOL 233`, "é", 1252, 0, true},
		{`SYMBOL 0x82A0 \j`, "あ", 932, 0, true},
		{`SYMBOL 0x82A0`, "", 0, 0, false},
		{`SYMBOL \f Symbol`, "", 0, 0, false},
		{`SYMBOL abc`, "", 0, 0, false},
	} {
		text, cp, missed, ok := Symbol(c.code, 1252)
		if text != c.text || cp != c.cp || missed != c.missed || ok != c.ok {
			t.Errorf("Symbol(%q) = %q, %d, %d, %v; want %q, %d, %d, %v", c.code, text, cp, missed, ok, c.text, c.cp, c.missed, c.ok)
		}
	}
	// A code its font draws nothing for is counted.
	for i := 0x20; i < 0x100; i++ {
		text, cp, missed, ok := Symbol("SYMBOL "+string(rune('0'+i/100))+string(rune('0'+i/10%10))+string(rune('0'+i%10))+` \f Symbol`, 1252)
		if !ok || (text == "\uFFFD") != (missed == 1) || missed == 1 && cp != charset.Symbol {
			t.Errorf("code %d: %q, %d, %d, %v", i, text, cp, missed, ok)
		}
	}
}

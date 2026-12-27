// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import "testing"

func TestActiveContentMessage(t *testing.T) {
	vba := Active{N: 1, One: "VBA project (macros)", Many: "VBA projects (macros)", Stored: true}
	dde := Active{One: "DDE field", Many: "DDE fields"}
	script := Active{One: "script", Many: "scripts", Stored: true}
	with := func(a Active, n int) Active { a.N = n; return a }
	for _, c := range []struct {
		items []Active
		want  string
	}{
		{nil, ""},
		{[]Active{with(dde, 0)}, ""},
		{[]Active{vba}, "1 VBA project (macros) (read as text into the stored part); none of it is run"},
		{[]Active{with(dde, 1)}, "1 DDE field; none of it is run"},
		{[]Active{with(dde, 1), with(script, 3)}, "3 scripts (read as text into the stored part), 1 DDE field; none of it is run"},
		{[]Active{with(dde, 2), with(dde, 1)}, "3 DDE fields; none of it is run"},
		// One kind, read as stored text in one place and not in another.
		{[]Active{with(dde, 1), {N: 1, One: "DDE field", Stored: true}}, "2 DDE fields (read as text into the stored part); none of it is run"},
	} {
		if got := ActiveContentMessage(c.items); got != c.want {
			t.Errorf("%+v: %q, want %q", c.items, got, c.want)
		}
	}
}

func TestLimitMessages(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{TextLimitMessage("the sheet is cut off there"), "the limit on text (Limits.MaxTextBytes) was reached; the sheet is cut off there"},
		{TextLimitMessage(""), "the limit on text (Limits.MaxTextBytes) was reached"},
		{DecodeLimitMessage("pictures from there on are named and not read"), "the limit on decoded bytes (Limits.MaxDecodedBytes) was reached; pictures from there on are named and not read"},
		{DecodeLimitMessage(""), "the limit on decoded bytes (Limits.MaxDecodedBytes) was reached"},
	} {
		if c.got != c.want {
			t.Errorf("%q, want %q", c.got, c.want)
		}
	}
}

func TestControlCharactersRemovedMessage(t *testing.T) {
	for _, c := range []struct {
		n     int
		where string
		want  string
	}{
		{0, "", ""},
		{-1, "", ""},
		{1, "", "1 control character with no meaning as text was removed from the text"},
		{5, "", "5 control characters with no meaning as text were removed from the text"},
		{1, "the message", "1 control character with no meaning as text was removed from the message"},
		{12, "the document properties", "12 control characters with no meaning as text were removed from the document properties"},
	} {
		if got := ControlCharactersRemovedMessage(c.n, c.where); got != c.want {
			t.Errorf("%d, %q: %q, want %q", c.n, c.where, got, c.want)
		}
	}
}

func TestC1ReadAsWindows1252Message(t *testing.T) {
	for _, c := range []struct {
		mapped, replaced int
		where            string
		want             string
	}{
		{0, 0, "", ""},
		{-1, 0, "", ""},
		{1, 0, "", "1 character in the range U+0080 to U+009F in the text was read as the windows-1252 character it stands for (U+0080, for example, as the euro sign)"},
		{12, 0, "", "12 characters in the range U+0080 to U+009F in the text were read as the windows-1252 characters they stand for (U+0080, for example, as the euro sign)"},
		{12, 2, "", "12 characters in the range U+0080 to U+009F in the text were read as the windows-1252 characters they stand for (U+0080, for example, as the euro sign); 2 more with no windows-1252 character were replaced by U+FFFD"},
		{1, 1, "", "1 character in the range U+0080 to U+009F in the text was read as the windows-1252 character it stands for (U+0080, for example, as the euro sign); 1 more with no windows-1252 character was replaced by U+FFFD"},
		{0, 1, "", "1 character in the range U+0080 to U+009F in the text has no windows-1252 character and was replaced by U+FFFD"},
		{0, 19, "the document properties", "19 characters in the range U+0080 to U+009F in the document properties have no windows-1252 character and were replaced by U+FFFD"},
		{3, 0, "the document properties", "3 characters in the range U+0080 to U+009F in the document properties were read as the windows-1252 characters they stand for (U+0080, for example, as the euro sign)"},
	} {
		if got := C1ReadAsWindows1252Message(c.mapped, c.replaced, c.where); got != c.want {
			t.Errorf("%d, %d, %q: %q, want %q", c.mapped, c.replaced, c.where, got, c.want)
		}
	}
}

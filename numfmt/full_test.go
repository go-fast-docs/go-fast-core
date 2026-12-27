// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numfmt

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// Full writes a number as its format does, with every digit it has.
func TestFull(t *testing.T) {
	const third = 1.0 / 3
	for _, c := range []struct {
		code  string
		v     float64
		shown string
		full  string
	}{
		{"#,##0", 840.582, "841", "840.582"},
		{"#,##0", 1234567.891, "1,234,568", "1,234,567.891"},
		{"#,##0", 1234, "1,234", "1,234"},
		{"0", 0.4, "0", "0.4"},
		{"0", -0.4, "0", "-0.4"},
		{"0.00", 12.349999, "12.35", "12.349999"},
		{"0.00", 5, "5.00", "5.00"},
		{"0.00", 5.1, "5.10", "5.10"},
		{"0.0#", 5.123, "5.12", "5.123"},
		{"0.", 5.25, "5", "5.25"},
		{"#.##", 0.125, ".13", ".125"},
		{"0.00%", 0.29536178047186851, "29.54%", "29.5361780471869%"},
		{"0%", 0.025, "3%", "2.5%"},
		{"0%", 0.96, "96%", "96%"},
		{"#,##0,", 25586404.8, "25,586", "25,586.4048"},
		{`0.0,,"M"`, 12345678, "12.3M", "12.345678M"},
		{`"$"#,##0;("$"#,##0)`, -1234.56, "($1,235)", "($1,234.56)"},
		{`_(* #,##0.00_);_(* \(#,##0.00\);_(* "-"??_);_(@_)`, 1234.5678, "1,234.57", "1,234.5678"},
		{`_(* #,##0.00_);_(* \(#,##0.00\);_(* "-"??_);_(@_)`, 0, "-", "-"},
		{"+0;-0", 158.0147872900003, "+158", "+158.01478729"},
		{"0.00E+00", 1.6912345e-16, "1.69E-16", "1.6912345E-16"},
		{"##0.0E+0", 12345.678, "12.3E+3", "12.345678E+3"},
		{"0.00", 0.1 + 0.2, "0.30", "0.30"}, // the digits past the fifteenth are the binary form's
		{"0.00", 5.551115123125783e-17, "0.00", "5.55111512312578E-17"},
		{"0.0%", 1e-12, "0.0%", "1E-10%"},
		{"# ?/?", 0.5, "1/2", "1/2"},
		{"# ?/?", 3 + third, "3 1/3", "3 1/3"},
		{"# ?/?", 3.3, "3 2/7", "3.3"},
		{`# ?/? "cup"`, -0.3, "- 2/7 cup", "-0.3 cup"},
		{"[h]:mm", 1.5 / 24, "1:30", "1:30"},
		{"[h]:mm", (1.5*3600 + 45) / 86400, "1:30", "1:30:45"},
		{"[h]", 1.5 / 24, "1", "1:30:00"},
		{"[h]:mm:ss", (3600 + 0.25) / 86400, "1:00:00", "1:00:00.25"},
		{"[mm]:ss", 90.0 / 86400, "01:30", "01:30"},
		{"yyyy", 45000.5, "2023-03-15T12:00:00", "2023-03-15T12:00:00"},
		{"General", 12.349999, "12.349999", "12.349999"},
		{`"yes";"no"`, 3, "yes", "yes"},
		{"@", 1.25, "1.25", "1.25"},
	} {
		f := Parse(c.code)
		if got, _ := f.Number(nil, c.v, false); string(got) != c.shown {
			t.Errorf("%s of %v shows %q, want %q", c.code, c.v, got, c.shown)
		}
		got, res := f.Full().Number(nil, c.v, false)
		if string(got) != c.full {
			t.Errorf("%s of %v in full is %q, want %q", c.code, c.v, got, c.full)
		}
		cache := NewCache(16)
		for range 2 { // the two forms of one format are apart in a Cache
			a, _ := cache.Number(f, nil, c.v, false)
			b, r := cache.Number(f.Full(), nil, c.v, false)
			if string(a) != c.shown || string(b) != c.full || r != res {
				t.Errorf("%s of %v from a Cache: %q and %q", c.code, c.v, a, b)
			}
		}
	}
	f := Parse("0.0")
	if full, again := f.Full(), f.Full(); full != again || full.Full() != full || General().Full() != General() {
		t.Error("a Format has one Full, which is its own")
	}
	if f := Parse("@").Full(); !f.PlainText() {
		t.Error("the text format in full is a text format")
	}
}

// Whatever the number, the digits written in full are the value's, to
// fifteen, and what the format writes of a number it does not round stays.
func FuzzFull(f *testing.F) {
	for _, v := range []float64{0, 1, -1, 0.5, 840.582, 1e-9, 123456789.123, 1e14, 99.995, 0.99999} {
		f.Add(v)
	}
	codes := []struct {
		code  string
		scale float64
	}{{"0", 1}, {"#,##0", 1}, {"0.00", 1}, {"#,##0.0##", 1}, {"0.0%", 100}, {"#,##0,", 1e-3}, {"0.00E+00", 1}, {"# ??/??", 1}}
	f.Fuzz(func(t *testing.T, v float64) {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e14 || v != 0 && math.Abs(v) < 1e-300 {
			return
		}
		for _, c := range codes {
			out, _ := Parse(c.code).Full().Number(nil, v, false)
			s := strings.TrimSuffix(strings.ReplaceAll(string(out), ",", ""), "%")
			if strings.Contains(s, "/") {
				shown, _ := Parse(c.code).Number(nil, v, false)
				if string(shown) != string(out) {
					t.Errorf("%s of %v: a fraction %q that is not the shown %q", c.code, v, out, shown)
				}
				continue
			}
			got, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatalf("%s of %v: %q: %v", c.code, v, out, err)
			}
			if want := v * c.scale; math.Abs(got-want) > 1.1e-14*math.Abs(want) {
				t.Errorf("%s of %v in full is %q", c.code, v, out)
			}
		}
	})
}

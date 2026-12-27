// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numfmt

import (
	"math"
	"strings"
	"testing"
)

func TestUnround(t *testing.T) {
	for _, c := range []struct {
		shown string
		v     float64
		comma bool
		want  string
		ok    bool
	}{
		{"841", 840.582, false, "840.582", true},
		{"841", 840.582, true, "840,582", true},
		{"78,172", 78171.768, true, "78,171.768", true}, // the thousands tell the decimal separator
		{"78.172", 78171.768, false, "78.171,768", true},
		{"78 172", 78171.768, true, "78 171,768", true},
		{"78\u202f172 €", 78171.768, true, "78\u202f171,768 €", true},
		{"1,234", 1.2341, false, "1,2341", true}, // a decimal comma, by the value
		{"1.234,57", 1234.5678, false, "1.234,5678", true},
		{"€ 302,0", 302.01, false, "€ 302,01", true},
		{"€ 302,01", 302.01000000000931, false, "€ 302,010000000009", true},
		{"(1,235)", -1234.56, false, "(1,234.56)", true},
		{"-0.0", -0.04, false, "-0.04", true},
		{"5,000", 4999.7, false, "4,999.7", true},
		{"1,000", 999.6, false, "999.6", true},
		{"1", 0.7, false, "0.7", true},
		{".5", 0.46, false, ".46", true},
		{"007", 6.8, false, "006.8", true},
		{"12,34,567", 1234567.4, false, "12,34,567.4", true},
		{"29.54%", 0.29536178, false, "29.536178%", true},
		{"3 %", 0.025, true, "2,5 %", true},
		{"25,586", 25586404.8, false, "25,586.4048", true}, // shown in thousands
		{"1.69E-16", 1.6912345e-16, false, "1.6912345E-16", true},
		{"1,2E+03", 1234.5, false, "1,2345E+03", true},
		{"0.00", 5.551115123125783e-17, false, "5.55111512312578E-17", true},
		{"0,0231", 0.023149999999999948, false, "0,02315", true}, // halfway, shown as less
		{"0,0232", 0.023149999999999948, false, "0,02315", true},
		{"5.00", 5, false, "5.00", true},
		{"0.30", 0.1 + 0.2, false, "0.30", true},
		{"0", 0, false, "0", true},
		// Not the value rounded: as it is.
		{"-", 0, false, "-", false},
		{"yes", 1, false, "yes", false},
		{"2/7", 0.3, false, "2/7", false},
		{"1:30", 0.0625, false, "1:30", false},
		{"12", 13.4, false, "12", false},
		{"Q1 2020", 2020.2, false, "Q1 2020", false},
		{"", 1.5, false, "", false},
	} {
		got, ok := Unround([]byte("x"), c.shown, c.v, c.comma)
		if string(got) != "x"+c.want || ok != c.ok {
			t.Errorf("%q for %v: %q, %v; want %q, %v", c.shown, c.v, got[1:], ok, c.want, c.ok)
		}
	}
}

func TestDecimalComma(t *testing.T) {
	for tag, want := range map[string]bool{
		"": false, "en": false, "en-GB": false, "fr": true, "fr-CA": true, "de-DE": true, "de-CH": false, "de_AT": true,
		"es-ES": true, "es-MX": false, "pt-BR": true, "sr-Latn-RS": true, "ja": false, "zh-Hant-TW": false, "xx": false,
	} {
		if DecimalComma(tag) != want {
			t.Errorf("DecimalComma(%q) = %v", tag, !want)
		}
	}
}

// Of a text a format gives, Unround makes what Full gives.
func FuzzUnround(f *testing.F) {
	for _, v := range []float64{0, 1, -1, 0.5, 840.582, 4999.7, 123456789.123, 99.995, 0.99999, 1e-9} {
		f.Add(v, "any 1,2.3E+4")
	}
	f.Fuzz(func(t *testing.T, v float64, text string) {
		Unround(nil, text, v, true) // any text: no panic
		if math.IsNaN(v) || math.Abs(v) > 1e14 || v != 0 && math.Abs(v) < 1e-300 {
			return
		}
		for _, code := range []string{"0", "#,##0", "0.00", "#,##0.0", "0.0%", "\"$\"#,##0.00"} {
			p := Parse(code)
			shown, _ := p.Number(nil, v, false)
			full, _ := p.Full().Number(nil, v, false)
			got, ok := Unround(nil, string(shown), v, false)
			// A number that rounds to zero is shown without its sign.
			if strings.TrimPrefix(string(full), "-") != strings.TrimPrefix(string(got), "-") || !ok {
				t.Errorf("%s of %v, shown %q: %q, in full %q", code, v, shown, got, full)
			}
		}
	})
}

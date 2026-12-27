// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numfmt

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Unround appends shown, the text a file states that a cell displays for
// the number v, with the digits of v that it rounds away, up to the fifteen
// a spreadsheet keeps: "841" for 840.582 becomes "840.582", "€ 302,0" for
// 302.01 "€ 302,01", "29.54%" for 0.29536178 "29.536178%". It is Format.Full
// for a format that gives the text shown beside the value, as OpenDocument
// does.
//
// What stands around the number stays, and so do its separators. comma says
// that a decimal comma is written where the text does not tell, having
// neither a decimal separator nor one of thousands that is a comma or a
// point.
//
// The second result is false, and shown is appended as it is, where the
// text is not v rounded: it has no number or more than one, or is a
// fraction, a duration, a date.
func Unround(dst []byte, shown string, v float64, comma bool) ([]byte, bool) {
	n, ok := findShown(shown)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return append(dst, shown...), false
	}
	var x decimal
	x.set(math.Abs(v))
	shifts := [...]int{0, -3, -6, -9}
	if strings.ContainsAny(shown, "%\u066a") {
		shifts[0] = 2
	}
	for i, shift := range shifts {
		if i > 0 && (v == 0 || shifts[0] == 2) {
			break
		}
		y := x
		if y.n > 0 {
			y.exp += shift - n.exp
		}
		for _, r := range n.readings() {
			if r.is(&y) {
				return n.append(dst, shown, &y, r, comma), true
			}
		}
	}
	return append(dst, shown...), false
}

// DecimalComma reports whether numbers are written with a decimal comma in
// a language, given by its tag ("fr", "de-AT", "pt_BR"), as Unicode's CLDR
// has it: "3,5" in German, but "3.5" in Switzerland. False for "" and for a
// language not known.
func DecimalComma(tag string) bool {
	tag = strings.ReplaceAll(strings.ToLower(tag), "_", "-")
	lang, rest, _ := strings.Cut(tag, "-")
	region := rest[strings.LastIndexByte(rest, '-')+1:]
	switch lang {
	case "de", "it":
		return region != "ch" && region != "li"
	case "es":
		switch region {
		case "mx", "us", "pr", "do", "gt", "hn", "ni", "pa", "pe", "sv", "cu", "bz", "419":
			return false
		}
		return true
	case "af", "az", "be", "bg", "bs", "ca", "cs", "da", "el", "et", "eu", "fi", "fo", "fr", "fy", "gl",
		"hr", "hu", "hy", "id", "is", "ka", "kk", "ky", "lb", "lt", "lv", "mk", "nb", "nl", "nn", "no",
		"pl", "pt", "ro", "ru", "sk", "sl", "sq", "sr", "sv", "tr", "uk", "uz", "vi":
		return true
	}
	return false
}

// shownNumber is where a text has its only number.
type shownNumber struct {
	from, to int // its digits and separators
	text     string
	exp      int // the power of ten written after it (1.2E+3)
}

// reading is one way to read a shown number: 1,234 is 1234 or 1.234.
type reading struct {
	whole   string // the digits before the decimal separator, as shown
	part    string // and after it
	decimal byte   // the decimal separator, 0 for none
	group   string // the separator of thousands, "" for none
}

// separator returns the separator s begins with, and "" for none.
func separator(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	switch r {
	case '.', ',', '\'', ' ', '\u00a0', '\u2009', '\u202f', '\u2019':
		return s[:size]
	}
	return ""
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

// findShown finds the number of a shown text. ok is false if it has none,
// or digits apart from it.
func findShown(s string) (n shownNumber, ok bool) {
	i := 0
	for i < len(s) && !digit(s[i]) {
		i++
	}
	if i == len(s) {
		return n, false
	}
	n.from = i
	if i > 0 && (s[i-1] == '.' || s[i-1] == ',') && (i == 1 || s[i-2] == ' ' || s[i-2] == '-') {
		n.from-- // ".5"
	}
	for i < len(s) {
		if digit(s[i]) {
			i++
			continue
		}
		sep := separator(s[i:])
		if sep == "" || i+len(sep) >= len(s) || !digit(s[i+len(sep)]) {
			break
		}
		i += len(sep)
	}
	n.to = i
	n.text = s[n.from:n.to]
	rest := s[i:]
	if len(rest) > 1 && (rest[0] == 'E' || rest[0] == 'e') {
		j := 1
		if rest[j] == '+' || rest[j] == '-' {
			j++
		}
		k := j
		for k < len(rest) && k < j+4 && digit(rest[k]) {
			k++
		}
		if k > j {
			n.exp, _ = strconv.Atoi(strings.TrimPrefix(rest[1:k], "+"))
			rest = rest[k:]
		}
	}
	for j := range len(rest) {
		if digit(rest[j]) {
			return n, false
		}
	}
	return n, true
}

// readings are the ways to read the number: with its last separator as the
// decimal one, and with all of them as separators of thousands.
func (n *shownNumber) readings() []reading {
	var seps []string
	last := -1
	for i := 0; i < len(n.text); {
		if sep := separator(n.text[i:]); sep != "" {
			seps = append(seps, sep)
			last = i
			i += len(sep)
			continue
		}
		i++
	}
	if last < 0 {
		return []reading{{whole: n.text}}
	}
	var out []reading
	end := seps[len(seps)-1]
	group := "" // of those before the last
	same := true
	for i, s := range seps[:len(seps)-1] {
		if i == 0 {
			group = s
		}
		same = same && s == group
	}
	if (end == "." || end == ",") && end != group && same {
		out = append(out, reading{whole: n.text[:last], part: n.text[last+1:], decimal: end[0], group: group})
	}
	if same && (group == "" || group == end) && last > 0 {
		out = append(out, reading{whole: n.text, group: end})
	}
	return out
}

// digits returns the digits of a whole part, without its separators.
func (r reading) digits() string {
	if r.group == "" {
		return r.whole
	}
	return strings.ReplaceAll(r.whole, r.group, "")
}

// is reports whether the number read is x, rounded to its decimals. Of a
// number halfway between two, programs show either: 0.02315 stored as
// 0.0231499999999999948 is 0.0232 in one and 0.0231 in another.
func (r reading) is(x *decimal) bool {
	if len(r.part) > 40 || x.exp > 40 {
		return false
	}
	var scratch [96]byte
	whole, part := x.fixed(scratch[:], len(r.part))
	if at := x.exp + len(r.part); at >= 0 && at == x.n-1 && x.d[at] == '5' {
		down := *x
		down.n--
		var other [96]byte
		if w, p := down.fixed(other[:], len(r.part)); string(w) == strings.TrimLeft(r.digits(), "0") && string(p) == r.part {
			return true
		}
	}
	return string(whole) == strings.TrimLeft(r.digits(), "0") && string(part) == r.part
}

// append appends shown with x, all of it, in the place of its number.
func (n *shownNumber) append(dst []byte, shown string, x *decimal, r reading, comma bool) []byte {
	need := x.n - x.exp
	if need <= len(r.part) {
		return append(dst, shown...)
	}
	point := r.decimal
	if point == 0 {
		switch {
		case r.group == ",":
			point = '.'
		case r.group == ".", comma:
			point = ','
		default:
			point = '.'
		}
	}
	dst = append(dst, shown[:n.from]...)
	switch {
	case x.exp < 0 && x.scientific():
		if n.exp != 0 {
			return append(dst, shown[n.from:]...) // a mantissa is not so small
		}
		start := len(dst)
		dst = x.appendGeneral(dst)
		if point == ',' && dst[start+1] == '.' {
			dst[start+1] = ','
		}
	default:
		var scratch [96]byte
		whole, part := x.fixed(scratch[:], need)
		if digits := r.digits(); string(whole) == strings.TrimLeft(digits, "0") {
			dst = append(dst, r.whole...)
		} else {
			// Rounded up as shown (5,000 for 4999.7).
			zeros := len(digits) - len(whole)
			if len(whole) > 0 && digits[0] != '0' {
				zeros = 0
			}
			for range zeros {
				dst = append(dst, '0')
			}
			if len(whole) == 0 && zeros <= 0 {
				dst = append(dst, '0')
			}
			for i, c := range whole {
				if left := len(whole) - i; i > 0 && left%3 == 0 {
					dst = append(dst, r.group...)
				}
				dst = append(dst, c)
			}
		}
		dst = append(dst, point)
		dst = append(dst, part...)
	}
	return append(dst, shown[n.to:]...)
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numbering

import (
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// Known reports whether format is the name of a number format
// FormatNumberIn writes as the format asks: decimal, decimalZero,
// upperRoman, lowerRoman, upperLetter, lowerLetter, ordinal,
// cardinalText, ordinalText, decimalEnclosedCircle and chicago, and
// bullet and none, which write nothing. The name is compared as written:
// "Decimal" and "" are not known. Any other name is written in decimal
// by FormatNumber, FormatNumberIn and Counter.Next, which keeps the
// number if not its look: a library says so with
// gofastcore.WarnTextNumberingFormatUnknown, counted and worded by
// UnknownFormats.
//
// A value a known format cannot write (a Roman numeral past 3,999) is
// written in decimal too; Known says nothing of it.
func Known(format string) bool {
	switch format {
	case "decimal", "decimalZero", "upperRoman", "lowerRoman", "upperLetter", "lowerLetter",
		"ordinal", "cardinalText", "ordinalText", "decimalEnclosedCircle", "chicago",
		"bullet", "none":
		return true
	}
	return false
}

// MaxNamedFormats bounds the formats UnknownFormats counts each by its
// name; numbers in any further one are counted together.
const MaxNamedFormats = 8

// MaxFormatName bounds, in bytes, a format's name in
// UnknownFormats.Message.
const MaxFormatName = 64

// UnknownFormats counts the numbers of labels written in decimal because
// their numbering format is not known (Known), for the message of
// gofastcore.WarnTextNumberingFormatUnknown. The zero value is ready to
// use. A library keeps one for a document (or one for a part), counts in
// it each such number of a label it gives, and raises the warning once
// with Message when the document is read.
//
// The first MaxNamedFormats formats are counted each by its name, in the
// order they were first given to Add; the numbers of any further format
// are counted together. So what it says depends only on the calls and
// their order, never on a map's order, and it holds no more than
// MaxNamedFormats names, as given, whatever the document.
type UnknownFormats struct {
	named []unknownFormat
	other int
}

type unknownFormat struct {
	format string
	n      int
}

// Add counts n numbers written in decimal in place of format, a name as
// the file gives it. A negative n takes back numbers counted before, for
// a label that was written and then not given: taking back what was
// added for the same name, in whatever order, leaves the counts as they
// were. A format keeps its place among the named ones when its count
// returns to zero. Add does not ask whether the format is known: the
// caller does (Known), or lets Counter do both (Counter.Unknown).
func (u *UnknownFormats) Add(format string, n int) {
	for i := range u.named {
		if u.named[i].format == format {
			u.named[i].n += n
			return
		}
	}
	if len(u.named) < MaxNamedFormats {
		u.named = append(u.named, unknownFormat{format, n})
		return
	}
	u.other += n
}

// AddAll adds to u what other counts, for a library that counts each
// part of a document in a counter of its own (a slide, read by a worker)
// and joins them for the document's one warning. It is Add for each
// format other names, in other's order, and other's numbers in any
// further format are added to those of u: so the formats u names stay
// first, in their order, those other names follow in theirs while u has
// room for them (MaxNamedFormats in all), and the numbers of the rest
// are counted together. A format keeps its place whatever its count,
// zero and below included, as with Add. other is not changed; a nil
// other, one with nothing counted, and u itself add nothing.
//
// Joined in the order of the document, the parts give the same counts
// and the same Message however many workers read them. What is named can
// differ from one counter that counted the whole document: a format a
// part counted among its further ones stays among the further ones.
func (u *UnknownFormats) AddAll(other *UnknownFormats) {
	if other == nil || other == u {
		return
	}
	for _, f := range other.named {
		u.Add(f.format, f.n)
	}
	u.other += other.other
}

// Count returns how many numbers Message counts: 0 says no warning is to
// be raised.
func (u *UnknownFormats) Count() int {
	total := max(u.other, 0)
	for _, f := range u.named {
		total += max(f.n, 0)
	}
	return total
}

// Message is the message of gofastcore.WarnTextNumberingFormatUnknown,
// worded the same in every library. With one format: `12 label numbers
// in the numbering format "hebrew1" were written in decimal, as the
// format is not known`. With several, each with its number in the order
// of first use, and after them the numbers of the formats past
// MaxNamedFormats, together: `15 label numbers with a numbering format
// not known were written in decimal: 12 in "hebrew1", 2 in "thaiLetters",
// 1 in any other format`. Singular and plural follow the numbers. A name
// is written as clean.Bounded gives it with a bound of MaxFormatName
// bytes: no control character, no more than that long; names that are
// then the same are counted as one. A format with nothing counted is
// left out. It returns "" when nothing is counted, and then no warning
// is raised.
func (u *UnknownFormats) Message() string {
	var shown []unknownFormat
	total := max(u.other, 0)
	for _, f := range u.named {
		if f.n <= 0 {
			continue
		}
		total += f.n
		name, _ := clean.Bounded(f.format, MaxFormatName)
		merged := false
		for i := range shown {
			if shown[i].format == name {
				shown[i].n, merged = shown[i].n+f.n, true
				break
			}
		}
		if !merged {
			shown = append(shown, unknownFormat{name, f.n})
		}
	}
	if total == 0 {
		return ""
	}
	numbers, were := " label numbers", " were written in decimal"
	if total == 1 {
		numbers, were = " label number", " was written in decimal"
	}
	var b strings.Builder
	b.WriteString(strconv.Itoa(total))
	b.WriteString(numbers)
	if len(shown) == 1 && u.other <= 0 {
		b.WriteString(" in the numbering format \"" + shown[0].format + "\"" + were + ", as the format is not known")
		return b.String()
	}
	b.WriteString(" with a numbering format not known" + were)
	sep := ": "
	for _, f := range shown {
		b.WriteString(sep + strconv.Itoa(f.n) + " in \"" + f.format + "\"")
		sep = ", "
	}
	if u.other > 0 && len(shown) > 0 {
		b.WriteString(sep + strconv.Itoa(u.other) + " in any other format")
	}
	return b.String()
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numbering

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// wordFormats are names of ST_NumberFormat (ECMA-376 Part 1, 17.18.59),
// the names w:numFmt gives a format.
var wordFormats = []string{
	"decimal", "upperRoman", "lowerRoman", "upperLetter", "lowerLetter", "ordinal", "cardinalText",
	"ordinalText", "hex", "chicago", "ideographDigital", "japaneseCounting", "aiueo", "iroha",
	"decimalFullWidth", "decimalHalfWidth", "japaneseLegal", "japaneseDigitalTenThousand",
	"decimalEnclosedCircle", "decimalFullWidth2", "aiueoFullWidth", "irohaFullWidth", "decimalZero",
	"bullet", "ganada", "chosung", "decimalEnclosedFullstop", "decimalEnclosedParen",
	"decimalEnclosedCircleChinese", "ideographEnclosedCircle", "ideographTraditional",
	"ideographZodiac", "ideographZodiacTraditional", "taiwaneseCounting",
	"ideographLegalTraditional", "taiwaneseCountingThousand", "taiwaneseDigital", "chineseCounting",
	"chineseLegalSimplified", "chineseCountingThousand", "koreanDigital", "koreanCounting",
	"koreanLegal", "koreanDigital2", "vietnameseCounting", "russianLower", "russianUpper", "none",
	"numberInDash", "hebrew1", "hebrew2", "arabicAlpha", "arabicAbjad", "hindiVowels",
	"hindiConsonants", "hindiNumbers", "hindiCounting", "thaiLetters", "thaiNumbers",
	"thaiCounting", "bahtText", "dollarText", "custom",
}

// Known is true for exactly the formats FormatNumberIn writes other than
// in decimal, and for decimal: a format added to one and not to the other
// fails here.
func TestKnownIsWhatFormatNumberWrites(t *testing.T) {
	names := append(slices.Clone(wordFormats), "", "Decimal", "DECIMAL", "decimal ", "1", "a", "upperroman", "no such format")
	known := 0
	for _, f := range names {
		written := f == "decimal"
		for v := 1; v <= 100 && !written; v++ {
			written = FormatNumber(v, f) != strconv.Itoa(v) || FormatNumberIn(v, f, "fr-FR") != strconv.Itoa(v)
		}
		if Known(f) != written {
			t.Errorf("Known(%q) = %v, but FormatNumber writes it as its own format: %v", f, Known(f), written)
		}
		if Known(f) {
			known++
		}
	}
	if known != 13 {
		t.Errorf("%d formats known, want 13", known)
	}
}

func TestUnknownFormatsMessage(t *testing.T) {
	type add struct {
		format string
		n      int
	}
	nine := []add{{"f1", 1}, {"f2", 2}, {"f3", 3}, {"f4", 4}, {"f5", 5}, {"f6", 6}, {"f7", 7}, {"f8", 8}}
	for _, c := range []struct {
		name string
		adds []add
		n    int
		want string
	}{
		{"nothing", nil, 0, ""},
		{"zero", []add{{"hebrew1", 0}}, 0, ""},
		{"one number", []add{{"hebrew1", 1}}, 1,
			`1 label number in the numbering format "hebrew1" was written in decimal, as the format is not known`},
		{"one format", []add{{"hebrew1", 5}, {"hebrew1", 7}}, 12,
			`12 label numbers in the numbering format "hebrew1" were written in decimal, as the format is not known`},
		// A program's own name, as an OpenDocument file has it.
		{"a name that is a sequence", []add{{"\u7532, \u4e59, \u4e19, ...", 12}}, 12,
			"12 label numbers in the numbering format \"\u7532, \u4e59, \u4e19, ...\" were written in decimal, as the format is not known"},
		{"no name", []add{{"", 2}}, 2,
			`2 label numbers in the numbering format "" were written in decimal, as the format is not known`},
		// The order is that of first use, whatever the numbers.
		{"order of first use", []add{{"thaiLetters", 1}, {"hebrew1", 12}, {"aiueo", 2}, {"thaiLetters", 1}}, 16,
			`16 label numbers with a numbering format not known were written in decimal: 2 in "thaiLetters", 12 in "hebrew1", 2 in "aiueo"`},
		{"two numbers, two formats", []add{{"a", 1}, {"b", 1}}, 2,
			`2 label numbers with a numbering format not known were written in decimal: 1 in "a", 1 in "b"`},
		{"eight named", nine, 36,
			`36 label numbers with a numbering format not known were written in decimal: 1 in "f1", 2 in "f2", 3 in "f3", 4 in "f4", 5 in "f5", 6 in "f6", 7 in "f7", 8 in "f8"`},
		{"the ninth and tenth together", append(slices.Clone(nine), add{"f9", 1}, add{"f10", 2}, add{"f9", 1}, add{"f1", 1}), 41,
			`41 label numbers with a numbering format not known were written in decimal: 2 in "f1", 2 in "f2", 3 in "f3", 4 in "f4", 5 in "f5", 6 in "f6", 7 in "f7", 8 in "f8", 4 in any other format`},
		{"one more", append(slices.Clone(nine), add{"f9", 1}), 37,
			`37 label numbers with a numbering format not known were written in decimal: 1 in "f1", 2 in "f2", 3 in "f3", 4 in "f4", 5 in "f5", 6 in "f6", 7 in "f7", 8 in "f8", 1 in any other format`},
		// A label written and then not given is taken back.
		{"taken back to nothing", []add{{"hebrew1", 1}, {"hebrew1", -1}}, 0, ""},
		{"taken back to one", []add{{"hebrew1", 2}, {"aiueo", 1}, {"aiueo", -1}}, 2,
			`2 label numbers in the numbering format "hebrew1" were written in decimal, as the format is not known`},
		{"taken back, another left", []add{{"hebrew1", 1}, {"aiueo", 1}, {"hebrew1", -1}}, 1,
			`1 label number in the numbering format "aiueo" was written in decimal, as the format is not known`},
		{"the others taken back", append(slices.Clone(nine), add{"f9", 2}, add{"f9", -2}), 36,
			`36 label numbers with a numbering format not known were written in decimal: 1 in "f1", 2 in "f2", 3 in "f3", 4 in "f4", 5 in "f5", 6 in "f6", 7 in "f7", 8 in "f8"`},
		{"one named and the others", []add{{"f1", 1}, {"f2", 0}, {"f3", 0}, {"f4", 0}, {"f5", 0}, {"f6", 0}, {"f7", 0}, {"f8", 0}, {"f9", 3}}, 4,
			`4 label numbers with a numbering format not known were written in decimal: 1 in "f1", 3 in any other format`},
		{"only the others", []add{{"f1", 0}, {"f2", 0}, {"f3", 0}, {"f4", 0}, {"f5", 0}, {"f6", 0}, {"f7", 0}, {"f8", 0}, {"f9", 3}}, 3,
			`3 label numbers with a numbering format not known were written in decimal`},
		{"only one of the others", []add{{"f1", 0}, {"f2", 0}, {"f3", 0}, {"f4", 0}, {"f5", 0}, {"f6", 0}, {"f7", 0}, {"f8", 0}, {"f9", 1}}, 1,
			`1 label number with a numbering format not known was written in decimal`},
		// Names are cleaned: no control character, white space trimmed,
		// and two that are then the same are one.
		{"control characters", []add{{"he\x00brew\x1b1\n", 1}, {"aiueo\x7f", 1}}, 2,
			`2 label numbers with a numbering format not known were written in decimal: 1 in "hebrew1", 1 in "aiueo"`},
		{"the same once cleaned", []add{{"hebrew1", 1}, {" hebrew1\x00", 2}}, 3,
			`3 label numbers in the numbering format "hebrew1" were written in decimal, as the format is not known`},
	} {
		var u UnknownFormats
		for _, a := range c.adds {
			u.Add(a.format, a.n)
		}
		if got := u.Message(); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		if got := u.Count(); got != c.n {
			t.Errorf("%s: Count %d, want %d", c.name, got, c.n)
		}
		if got := u.Message(); got != c.want {
			t.Errorf("%s: a second Message differs: %q", c.name, got)
		}
	}
}

// A name is bounded in the message, cut between characters, and the
// names kept are bounded in number whatever the document names.
func TestUnknownFormatsBounds(t *testing.T) {
	var u UnknownFormats
	u.Add(strings.Repeat("\u7532", 1000), 1)
	msg := u.Message()
	const frame = len(`1 label number in the numbering format "" was written in decimal, as the format is not known`)
	if len(msg) > frame+MaxFormatName || !utf8.ValidString(msg) || !strings.Contains(msg, `"`+strings.Repeat("\u7532", MaxFormatName/3)+`"`) {
		t.Errorf("a long name: %d bytes, valid %v: %q", len(msg), utf8.ValidString(msg), msg)
	}

	u = UnknownFormats{}
	for i := range 10000 {
		u.Add("format "+strconv.Itoa(i), 1)
	}
	if len(u.named) != MaxNamedFormats || u.other != 10000-MaxNamedFormats || u.Count() != 10000 {
		t.Errorf("%d named, %d others, %d in all", len(u.named), u.other, u.Count())
	}
	msg = u.Message()
	if want := `10000 label numbers with a numbering format not known were written in decimal: 1 in "format 0", 1 in "format 1", 1 in "format 2", 1 in "format 3", 1 in "format 4", 1 in "format 5", 1 in "format 6", 1 in "format 7", 9992 in any other format`; msg != want {
		t.Errorf("got %q\nwant %q", msg, want)
	}
	for _, r := range msg {
		if r < 0x20 || r == 0x7f {
			t.Errorf("control character %U in %q", r, msg)
		}
	}
}

// unknownLists has a list in a format not known, one whose second level
// names the first, one known, a legal level, and a bullet.
func unknownLists() *Lists {
	n := New()
	d0 := &Definition{}
	d0.Levels[0] = lv(1, "hebrew1", "%1.")
	d0.Levels[1] = lv(1, "thaiLetters", "%1-%2)")
	d0.Levels[2] = lv(1, "decimal", "%1.%2.%3")
	d0.Levels[2].Legal = true
	d0.Levels[3] = lv(1, "lowerLetter", "%4)")
	d0.Levels[4] = lv(1, "bullet", "o")
	d1 := &Definition{}
	d1.Levels[0] = lv(1, "upperRoman", "%1.")
	n.Definitions[0], n.Definitions[1] = d0, d1
	n.Instances[1] = &Instance{Definition: 0}
	n.Instances[2] = &Instance{Definition: 1}
	return n
}

func TestCounterCountsUnknownFormats(t *testing.T) {
	n := unknownLists()
	var u UnknownFormats
	c := Counter{Unknown: &u}
	for i, s := range []struct {
		numID, ilvl int
		marker      string
		last        []string
	}{
		{1, 0, "1.", []string{"hebrew1"}},
		{2, 0, "I.", nil},
		{1, 1, "1-1)", []string{"hebrew1", "thaiLetters"}},
		{1, 2, "1.1.1", nil}, // legal: the other levels are asked for in decimal
		{1, 3, "a)", nil},    // a known format alone
		{1, 4, "o", nil},     // a bullet has no number
		{9, 0, "", nil},      // not a list
		{2, 0, "II.", nil},   // a format that is known
		{1, 0, "2.", []string{"hebrew1"}},
	} {
		marker, _, _ := c.Next(n, s.numID, s.ilvl)
		if marker != s.marker || !slices.Equal(c.LastUnknown(), s.last) {
			t.Errorf("step %d: %q with %q, want %q with %q", i, marker, c.LastUnknown(), s.marker, s.last)
		}
	}
	want := `4 label numbers with a numbering format not known were written in decimal: 3 in "hebrew1", 1 in "thaiLetters"`
	if got := u.Message(); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}

	// A label written and not given is taken back by what LastUnknown
	// says of it.
	c.Next(n, 1, 1)
	for _, f := range c.LastUnknown() {
		u.Add(f, -1)
	}
	if got := u.Message(); got != want {
		t.Errorf("after taking a label back: %q\nwant %q", got, want)
	}
}

// A Counter with no UnknownFormats writes the same labels, says the same
// of each, and a label in known formats costs nothing more.
func TestCounterWithoutUnknownFormats(t *testing.T) {
	n := unknownLists()
	var c Counter
	if m, _, _ := c.Next(n, 1, 1); m != "1-1)" || !slices.Equal(c.LastUnknown(), []string{"hebrew1", "thaiLetters"}) {
		t.Errorf("%q with %q", m, c.LastUnknown())
	}
	if m, _, _ := c.Next(n, 2, 0); m != "I." || c.LastUnknown() != nil {
		t.Errorf("%q with %q", m, c.LastUnknown())
	}
	var zero Counter
	if zero.LastUnknown() != nil {
		t.Error("a Counter not yet used names formats")
	}

	known := wordLists()
	var with, without Counter
	with.Unknown = &UnknownFormats{}
	a := testing.AllocsPerRun(200, func() { with.Next(known, 1, 0) })
	b := testing.AllocsPerRun(200, func() { without.Next(known, 1, 0) })
	if a != b {
		t.Errorf("a label in a known format: %v allocations with Unknown set, %v without", a, b)
	}
}

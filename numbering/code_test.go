// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numbering

import (
	"slices"
	"testing"
)

// TestFormatOfCode checks every code of the table of [MS-OSHARED] 2.2.1.3
// (MSONFC), written out here as the table has it, and what is no code of
// it.
func TestFormatOfCode(t *testing.T) {
	table := []string{
		0: "decimal", 1: "upperRoman", 2: "lowerRoman", 3: "upperLetter", 4: "lowerLetter",
		5: "ordinal", 6: "cardinalText", 7: "ordinalText", 8: "hex", 9: "chicago",
		10: "ideographDigital", 11: "japaneseCounting", 12: "aiueo", 13: "iroha",
		14: "decimalFullWidth", 15: "decimalHalfWidth", 16: "japaneseLegal",
		17: "japaneseDigitalTenThousand", 18: "decimalEnclosedCircle", 19: "decimalFullWidth2",
		20: "aiueoFullWidth", 21: "irohaFullWidth", 22: "decimalZero", 23: "bullet", 24: "ganada",
		25: "chosung", 26: "decimalEnclosedFullstop", 27: "decimalEnclosedParen",
		28: "decimalEnclosedCircleChinese", 29: "ideographEnclosedCircle", 30: "ideographTraditional",
		31: "ideographZodiac", 32: "ideographZodiacTraditional", 33: "taiwaneseCounting",
		34: "ideographLegalTraditional", 35: "taiwaneseCountingThousand", 36: "taiwaneseDigital",
		37: "chineseCounting", 38: "chineseLegalSimplified", 39: "chineseCountingThousand",
		40: "decimal", 41: "koreanDigital", 42: "koreanCounting", 43: "koreanLegal",
		44: "koreanDigital2", 45: "hebrew1", 46: "arabicAlpha", 47: "hebrew2", 48: "arabicAbjad",
		49: "hindiVowels", 50: "hindiConsonants", 51: "hindiNumbers", 52: "hindiCounting",
		53: "thaiLetters", 54: "thaiNumbers", 55: "thaiCounting", 56: "vietnameseCounting",
		57: "numberInDash", 58: "russianLower", 59: "russianUpper",
	}
	if len(table) != 60 {
		t.Fatalf("the table has %d codes, want 60", len(table))
	}
	seen := map[string]int{}
	for code, want := range table {
		got := FormatOfCode(code)
		if got != want {
			t.Errorf("code %d is %q, want %q", code, got, want)
		}
		// Every name is one of ST_NumberFormat, and no two codes have
		// one name but 0 and 40, both decimal.
		if !slices.Contains(wordFormats, got) {
			t.Errorf("code %d is %q, no name of ST_NumberFormat", code, got)
		}
		if other, ok := seen[got]; ok && (other != 0 || code != 40) {
			t.Errorf("codes %d and %d are both %q", other, code, got)
		}
		seen[got] = code
	}
	for code, want := range map[int]string{
		255: "none", 60: "nfc60", 68: "nfc68", 254: "nfc254", 256: "nfc256", -1: "nfc-1",
		-256: "nfc-256", 1 << 20: "nfc1048576",
	} {
		if got := FormatOfCode(code); got != want {
			t.Errorf("code %d is %q, want %q", code, got, want)
		}
	}
	// What is no code of the table has a name that is no format's: the
	// numbering writes it in decimal and says so.
	for code := -300; code <= 300; code++ {
		if code >= 0 && code < 60 || code == 255 {
			continue
		}
		if name := FormatOfCode(code); Known(name) || slices.Contains(wordFormats, name) {
			t.Errorf("code %d is %q, the name of a format", code, name)
		}
	}
}

// TestFormatOfCodeReachesKnown checks that every format the numbering
// knows (Known) is the name of a code, and which codes those are.
func TestFormatOfCodeReachesKnown(t *testing.T) {
	var knownCodes []int
	reached := map[string]bool{}
	for code := 0; code <= 255; code++ {
		if name := FormatOfCode(code); Known(name) {
			knownCodes = append(knownCodes, code)
			reached[name] = true
		}
	}
	if want := []int{0, 1, 2, 3, 4, 5, 6, 7, 9, 18, 22, 23, 40, 255}; !slices.Equal(knownCodes, want) {
		t.Errorf("the codes of known formats are %v, want %v", knownCodes, want)
	}
	for _, name := range wordFormats {
		if Known(name) && !reached[name] {
			t.Errorf("%q is known and no code has it", name)
		}
	}
	// Known has thirteen names, all of them names of ST_NumberFormat.
	if len(reached) != 13 {
		t.Errorf("%d known formats reached, want 13", len(reached))
	}
}

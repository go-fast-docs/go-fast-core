// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numbering

import "strconv"

// FormatOfCode names the number format of one of Word's numeric codes
// (MSONFC: the nfc of a level of a list or of the notes of a .doc file,
// \levelnfc and \levelnfcn of an RTF file) by the name ST_NumberFormat
// gives the format (ECMA-376 Part 1, 17.18.59), which a .docx file writes
// in w:numFmt: the name Level.Format, FormatNumberIn and Known take. So a
// format has one name in every library, in what the numbering writes and
// in what gofastcore.WarnTextNumberingFormatUnknown says of it.
//
// The names of the codes 0 to 59 are those of the table of [MS-OSHARED]
// 2.2.1.3, each as that table gives it, in the spelling of
// ST_NumberFormat (the table writes "Aiueo" and "Iroha" for aiueo and
// iroha). Code 40 (msonfcChnDbNum4) is "decimal", as the table states, and
// is the one code besides 0 with that name. Code 255 (msonfcNone) is
// "none". Any other number is no code of the table and is named "nfc" and
// the number in decimal ("nfc60", "nfc-1"), a name that is no format's:
// Known is false for it, so the numbering writes its numbers in decimal
// and a library says so under that name, where naming it "decimal" would
// say nothing.
//
// The names Known knows are those of the codes 0 to 7, 9, 18, 22, 23, 40
// and 255.
func FormatOfCode(code int) string {
	if code >= 0 && code < len(codeFormats) {
		return codeFormats[code]
	}
	if code == 0xFF {
		return "none"
	}
	return "nfc" + strconv.Itoa(code)
}

// codeFormats are the names of the codes 0x00 to 0x3B, in the order of
// the table of [MS-OSHARED] 2.2.1.3 (MSONFC).
var codeFormats = [...]string{
	0x00: "decimal",
	0x01: "upperRoman",
	0x02: "lowerRoman",
	0x03: "upperLetter",
	0x04: "lowerLetter",
	0x05: "ordinal",
	0x06: "cardinalText",
	0x07: "ordinalText",
	0x08: "hex",
	0x09: "chicago",
	0x0A: "ideographDigital",
	0x0B: "japaneseCounting",
	0x0C: "aiueo",
	0x0D: "iroha",
	0x0E: "decimalFullWidth",
	0x0F: "decimalHalfWidth",
	0x10: "japaneseLegal",
	0x11: "japaneseDigitalTenThousand",
	0x12: "decimalEnclosedCircle",
	0x13: "decimalFullWidth2",
	0x14: "aiueoFullWidth",
	0x15: "irohaFullWidth",
	0x16: "decimalZero",
	0x17: "bullet",
	0x18: "ganada",
	0x19: "chosung",
	0x1A: "decimalEnclosedFullstop",
	0x1B: "decimalEnclosedParen",
	0x1C: "decimalEnclosedCircleChinese",
	0x1D: "ideographEnclosedCircle",
	0x1E: "ideographTraditional",
	0x1F: "ideographZodiac",
	0x20: "ideographZodiacTraditional",
	0x21: "taiwaneseCounting",
	0x22: "ideographLegalTraditional",
	0x23: "taiwaneseCountingThousand",
	0x24: "taiwaneseDigital",
	0x25: "chineseCounting",
	0x26: "chineseLegalSimplified",
	0x27: "chineseCountingThousand",
	0x28: "decimal",
	0x29: "koreanDigital",
	0x2A: "koreanCounting",
	0x2B: "koreanLegal",
	0x2C: "koreanDigital2",
	0x2D: "hebrew1",
	0x2E: "arabicAlpha",
	0x2F: "hebrew2",
	0x30: "arabicAbjad",
	0x31: "hindiVowels",
	0x32: "hindiConsonants",
	0x33: "hindiNumbers",
	0x34: "hindiCounting",
	0x35: "thaiLetters",
	0x36: "thaiNumbers",
	0x37: "thaiCounting",
	0x38: "vietnameseCounting",
	0x39: "numberInDash",
	0x3A: "russianLower",
	0x3B: "russianUpper",
}

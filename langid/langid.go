// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package langid names the language of a Windows language identifier as
// a language tag: "fr-FR" for 0x040C (1036), "en-US" for 0x0409 (1033).
// The binary Office formats and RTF state the language of text as such
// an identifier (sprmCRgLid0 of a .doc file, \lang and \deflang of an
// RTF file), where the formats made of XML state a tag. It is here once
// so that go-fast-rtf and go-fast-msbin, which each had a table, name the
// same language for the same identifier.
//
// # The table
//
// The table is that of [MS-LCID], "Windows Language Code Identifier
// (LCID) Reference", section 2.2 (LCID Structure, Language ID), protocol
// revision 16.0 of 2024-04-23: every row of it that names a tag, 454 of
// its 482, and nothing else. mslcid.txt holds the rows as the
// specification has them and gen.go makes tables.go from it. 41 of the
// 454 are rows the specification marks reserved and names all the same
// (0x082C "az-Cyrl-AZ, reserved", 0x2409 "en-029, reserved"): a file
// that states such an identifier states that locale, and the tag is
// the name the row gives. The other 28 rows name no tag and give none
// here: the two that say "reserved" alone (0xEEEE, 0xF2EE), the eleven
// "neither defined nor reserved", 0x007F ("reserved for invariant
// locale behavior") and those of section 2.2.1 that stand for a locale
// without an identifier of its own (0x0C00, 0x1000 and the twelve from
// 0x2000 to 0x4C00), which the specification says mean something else
// from one user to the next.
//
// A tag is the row's name as the specification writes it, without the
// word "reserved", but in two rows:
//
//   - 0x040A is "es-ES_tradnl" in the specification, and "es-ES" here.
//     What follows the underscore names a sort order (the traditional
//     one of Spanish), as in the names the specification gives the
//     alternate sorts ("de-DE_phoneb"); it is no part of a language
//     tag, and with it the name is not one (BCP 47 has no underscore).
//     0x0C0A, Spanish of Spain in the modern order, is "es-ES" as well.
//   - 0x0467 has two names in the specification, "ff-NG, ff-Latn-NG"
//     (its appendix A gives the first to Windows 10 and the second to
//     Windows 10 from version 1903 on); the first is given.
//
// Every tag is well formed by BCP 47 (RFC 5646): its syntax, which is
// all that is claimed, since the subtags are the specification's and
// are not looked up. The table has the pseudo-locales (0x0501
// "qps-ploc", 0x05FE "qps-ploca", 0x09FF "qps-plocm", and the reserved
// 0x0811 "ja-Ploc-JP" and 0x4401 "ar-Ploc-SA") and names that are no
// longer countries (0x081A "sr-Latn-CS") as the specification does.
// 0x0C5F is "tmz-MA", as its row is written, among the identifiers of
// tzm (0x045F "tzm-Arab-MA", 0x085F "tzm-Latn-DZ", 0x105F
// "tzm-Tfng-MA"): it may be a slip of the specification's for "tzm-MA",
// and is not corrected.
//
// # An identifier the table does not name
//
// The low ten bits of an identifier are its primary language (Windows'
// PRIMARYLANGID), and the bits above them say which form of it: 0x040C,
// 0x080C and 0x0C0C are French of France, of Belgium and of Canada. An
// identifier the table gives no tag is named by its primary language,
// without a region, where the table leaves no doubt of it: where every
// tag the table gives under those ten bits has the same language
// subtag. So an identifier of French the table does not name (0x400C)
// is "fr", and one of English (0x7C09) is "en": 138 primary languages
// are so. Under six the table has more than one language, and an
// identifier it does not name under them has no tag: 0x14 (no, nb,
// nn), 0x1A (hr, bs, sr), 0x2E (hsb, dsb), 0x3B (se, smj, sma, sms,
// smn), 0x51 (bo, dz) and 0x5F (tzm, and the "tmz" of 0x0C5F). The
// language is the first subtag alone: 0x0004 is "zh-Hans" in the table
// and an identifier of Chinese it does not name is "zh"; so is one
// under 0x8E, whose only row is 0x048E "zh-yue-HK". The specification
// does not describe the two parts of an identifier; its table is made
// by them throughout.
//
// # No language
//
// 0 and 0x0400 (1024) name no language: the table has neither, and
// their primary language is 0, which has none. go-fast-rtf and
// go-fast-msbin both read them as stating no language (\lang1024 is
// what Word writes for text that is not proofed). The same holds for
// 0x0800, for the identifiers of section 2.2.1, for 0x007F (the
// invariant locale) and for any other identifier under a primary
// language the table gives no tag. Tag reports false for all of them. Whether
// such a value leaves the language as it was or says that there is
// none is the reader's to decide, by its format.
//
// # Sort order
//
// An LCID is 32 bits: the language identifier in the low 16, a sort
// order in the next four (0x00010407 is German of Germany in the order
// of the phone book) and twelve that must be 0. The sort order is no
// part of the language: Tag reads the low 16 bits and gives 0x00010407
// the tag of 0x0407. A value with any of the twelve high bits set is
// not an LCID and has no tag.
package langid

//go:generate go run gen.go mslcid.txt tables.go

// Tag returns the language tag of a Windows language identifier, or of
// an LCID, whose sort order it passes over: the tag the table of
// [MS-LCID] 2.2 names the identifier by, reserved or not, or, for an
// identifier the table names no tag, the language of its primary
// language where the table has one language under it (see the
// package's doc). It reports false, with "", for a value that names no
// language: 0, 0x0400, an identifier the table does not name under a
// primary language without one language, and a value over 20 bits.
//
// It allocates nothing, and the package builds nothing when a program
// starts.
func Tag(id uint32) (tag string, ok bool) {
	if id>>20 != 0 {
		return "", false
	}
	lang := uint16(id)
	if i, ok := find(ids[:], lang); ok {
		return tagAt(i), true
	}
	if i, ok := find(primaries[:], lang&0x3FF); ok {
		tag = tagAt(int(primaryTag[i]))
		for j := 0; j < len(tag); j++ {
			if tag[j] == '-' {
				return tag[:j], true
			}
		}
		return tag, true
	}
	return "", false
}

// tagAt returns the tag of the identifier at index i of ids.
func tagAt(i int) string {
	start := 0
	if i > 0 {
		start = int(ends[i-1])
	}
	return tags[start:ends[i]]
}

// find returns the index of v in the ascending list s.
func find(s []uint16, v uint16) (int, bool) {
	lo, hi := 0, len(s)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if s[mid] < v {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, lo < len(s) && s[lo] == v
}

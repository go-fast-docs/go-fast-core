// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package loss counts what the reading of a document left out, cut or
// changed, and puts it in the words of a warning: the content past a
// library's own fixed bounds (Cap, Lost), what cleaning did to text
// (Cleaned), values held to a bound when they are cleaned
// (CleanBounded), the tables the text limit ended in (TableCuts, RowFit)
// and what a warning that would repeat is about (Names).
//
// The libraries say these things in the same words because they say them
// from here. What the bounds are is each library's, and so are their
// texts, which it gives with NewCap.
package loss

import "strconv"

// Unmapped is the message of gofastcore.WarnTextUnmappedGlyphs: n codes of
// a symbol font that have no character in Unicode.
func Unmapped(n int) string {
	return strconv.Itoa(n) + " characters of a symbol font that have no character in Unicode appear as U+FFFD"
}

// UnmappedEquation is the message of gofastcore.WarnTextUnmappedGlyphs
// for n characters of equations that Unicode has no character for.
func UnmappedEquation(n int) string {
	return strconv.Itoa(n) + " characters of equations that Unicode has no character for are U+FFFD"
}

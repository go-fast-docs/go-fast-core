// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package mathtext writes the arguments of an equation in one line of
// text, in the linear format of UnicodeMath, for the libraries that read
// equations: go-fast-ooxml (OMML) and go-fast-msbin (MTEF, the format of
// Equation Editor and MathType).
package mathtext

import (
	"unicode"
	"unicode/utf8"
)

// Group returns an argument as it is written after an operator: as it
// is if it is one symbol, a number or already in brackets, else in
// parentheses.
func Group(x string) string {
	if single(x) {
		return x
	}
	return "(" + x + ")"
}

// Name is Group for what may be the name of a function (lim, max), which
// UnicodeMath reads as one thing.
func Name(x string) string {
	for _, r := range x {
		if !unicode.IsLetter(r) {
			return Group(x)
		}
	}
	return x
}

// single reports whether x reads as one thing after an operator.
func single(x string) bool {
	if x == "" || bracketed(x) {
		return true
	}
	symbols, digits := 0, true
	for _, r := range x {
		if unicode.Is(unicode.Mn, r) {
			continue // a combining mark goes with what it follows
		}
		symbols++
		if !unicode.IsDigit(r) && r != '.' {
			digits = false
		}
	}
	return symbols == 1 || digits
}

// bracketed reports whether x is wholly inside one pair of brackets.
func bracketed(x string) bool {
	open, size := utf8.DecodeRuneInString(x)
	closer, ok := pairs[open]
	if !ok {
		return false
	}
	last, lastSize := utf8.DecodeLastRuneInString(x)
	if last != closer || len(x) == size {
		return false
	}
	// The opening bracket must close at the very end.
	depth := 0
	inner := x[:len(x)-lastSize]
	for _, r := range inner {
		switch r {
		case open:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return false
			}
		}
	}
	return depth == 1
}

// pairs are the brackets, those that open and close alike too.
var pairs = map[rune]rune{'(': ')', '[': ']', '{': '}', '〖': '〗', '⟨': '⟩', '|': '|', '‖': '‖'}

// Joins reports whether text that starts so would be read as part of a
// structure before it, and so needs a space.
func Joins(piece string) bool {
	r, _ := utf8.DecodeRuneInString(piece)
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '(' || r == '[' || r == '{'
}

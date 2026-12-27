// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package clean

import (
	"bytes"
	"strings"
	"unicode"
)

// White space in text as a file holds it, before it is cleaned, is what
// unicode.IsSpace reports but for U+0085. Unicode makes U+0085 (NEL)
// white space, and strings.TrimSpace, bytes.TrimSpace and strings.Fields
// take it as such; this package reads it as the windows-1252 character of
// its value, the horizontal ellipsis, as it reads every code point from
// U+0080 to U+009F, so it is text, at the ends of a value as inside it.
// Trimming raw text with the standard functions takes an ellipsis from
// its end, and splitting it with them breaks a word at one.
//
// Text this package or blocktext has cleaned holds no U+0085, and the
// standard functions serve there. IsSpace, TrimSpace, TrimSpaceBytes and
// Fields are for text that is trimmed or split before it is cleaned, or
// that is never cleaned (a name that is only compared): every library
// uses these and writes none of its own.

// nel is U+0085 in UTF-8.
const nel = "\u0085"

// IsSpace reports whether r is white space: unicode.IsSpace, but for
// U+0085, which is text.
func IsSpace(r rune) bool { return r != 0x85 && unicode.IsSpace(r) }

// TrimSpace returns s without the white space at its ends (IsSpace), as
// strings.TrimSpace does, but a U+0085 there is kept, with what stands
// between it and the rest of the text.
func TrimSpace(s string) string {
	t := strings.TrimSpace(s)
	if len(t) == len(s) || !strings.Contains(s, nel) {
		return t
	}
	return strings.TrimFunc(s, IsSpace)
}

// TrimSpaceBytes is TrimSpace for bytes: a part of b, as bytes.TrimSpace
// gives.
func TrimSpaceBytes(b []byte) []byte {
	t := bytes.TrimSpace(b)
	if len(t) == len(b) || !bytes.Contains(b, []byte(nel)) {
		return t
	}
	return bytes.TrimFunc(b, IsSpace)
}

// Fields splits s at white space (IsSpace), as strings.Fields does, but
// a U+0085 is part of a field.
func Fields(s string) []string {
	if !strings.Contains(s, nel) {
		return strings.Fields(s)
	}
	return strings.FieldsFunc(s, IsSpace)
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// PathOK reports whether a name taken from a file (a ZIP member, a
// storage or stream of a compound file, a package's part) can be given
// as a path: Location.Path, Part.Path, a child's Source.Origin.Loc.Path.
// It is a path only if it is valid UTF-8, not empty, and holds no
// control character (C0, DEL, C1, newline and tab among them). Validate
// requires every string to be valid UTF-8 with no control character but
// newline and tab, and a path that held one could not be followed. A
// file's names may hold anything, so an extractor checks each with
// PathOK and gives no path where it does not hold; what the name is for
// (a member, a child) is read all the same. A name that holds a control
// character is given as PathEscape writes it, which PathOK holds for.
func PathOK(name string) bool {
	return name != "" && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// PathEscape writes a name that holds a control character as a path
// PathOK holds for: each control character (unicode.IsControl: C0, DEL
// and C1) as a percent sign and the two upper-case hexadecimal digits of
// each byte of its UTF-8 form, and each percent sign of such a name as
// "%25". The property streams of a compound file are named so:
// "\x05SummaryInformation" is the path "%05SummaryInformation", and
// "\x01CompObj" is "%01CompObj"; U+0085 is "%C2%85". PathUnescape gives
// the name back.
//
// A name with no control character is returned as it is, percent signs
// included, so that every path given before PathEscape was is the same
// bytes: "word/media/image%201.png" stays itself. So is an empty name
// and one that is not valid UTF-8, which PathOK goes on refusing. For
// every other name, PathOK(PathEscape(name)) holds.
//
// One thing cannot be told from a path alone. A name with no control
// character that reads as the escaped form of another ("a%05b", a
// percent sign and the digits written out in the name itself) is the
// same path as that other name ("a", U+0005, "b") escaped. Only a name
// in which every percent sign is part of an escape PathEscape writes
// ("%25", or the bytes of a control character), at least one of them of
// a control character, is so: "a%05b%20c" is not, since a name with a
// control character would have its "%20" written "%2520". Escaping the
// percent sign of every name would leave nothing untold, and would
// change the paths given today for names that hold one.
func PathEscape(name string) string {
	if !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) < 0 {
		return name
	}
	const hex = "0123456789ABCDEF"
	b := make([]byte, 0, len(name)+8)
	for i, r := range name {
		switch {
		case r == '%':
			b = append(b, "%25"...)
		case unicode.IsControl(r):
			for j := i; j < i+utf8.RuneLen(r); j++ {
				b = append(b, '%', hex[name[j]>>4], hex[name[j]&15])
			}
		default:
			b = utf8.AppendRune(b, r)
		}
	}
	return string(b)
}

// PathUnescape gives back the name PathEscape wrote path for. A path
// PathEscape changed nothing in is returned as it is: one with no
// percent sign, and one whose percent signs are not all escapes that
// PathEscape writes for a name with a control character
// ("word/media/image%201.png"). So PathUnescape(PathEscape(name)) is
// name for every name, but for a name with no control character that
// reads as the escaped form of another (PathEscape says which): that
// one comes back as the other.
func PathUnescape(path string) string {
	if strings.IndexByte(path, '%') < 0 {
		return path
	}
	b := make([]byte, 0, len(path))
	for i := 0; i < len(path); i++ {
		if path[i] != '%' {
			b = append(b, path[i])
			continue
		}
		if i+2 >= len(path) {
			return path
		}
		hi, lo := unhex(path[i+1]), unhex(path[i+2])
		if hi < 0 || lo < 0 {
			return path
		}
		b = append(b, byte(hi<<4|lo))
		i += 2
	}
	// It is an escaped name only if escaping the name gives the path
	// again: a control character in it, and nothing escaped that
	// PathEscape leaves as it is.
	if name := string(b); name != path && PathEscape(name) == path {
		return name
	}
	return path
}

// unhex is the value of a hexadecimal digit as PathEscape writes it, in
// upper case, or -1.
func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

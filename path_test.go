// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestPathOK(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"word/media/image1.png", true},
		{"ObjectPool/_989232967", true},
		{"OEBPS/chapitre-été.xhtml", true},
		{"日本/文書.xml", true},
		{"", false},
		{"a\x00", false},
		{"a\tb", false},
		{"a\nb", false},
		{"a\x1f", false},
		{"a\x7f", false},
		{"a\u0080", false},
		{"a\u009f", false},
		{"a\xff", false},
		{"a\xc3", false},
	} {
		if got := PathOK(c.name); got != c.want {
			t.Errorf("%q: %v, want %v", c.name, got, c.want)
		}
	}
}

// A name PathOK holds for is a path Validate takes, in each place a path
// stands.
func FuzzPathOK(f *testing.F) {
	for _, s := range []string{"word/document.xml", "a\u0080", "a\x00", "\xff", "_é"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if !PathOK(name) {
			return
		}
		d := New("doc")
		d.Parts = []Part{{Kind: PartBody, Number: 1, Path: name,
			Blocks: []Block{{Kind: KindParagraph, Text: "Text.", Loc: Location{Path: name}}}}}
		c := New("child")
		c.Source.Origin = &ChildPlace{Loc: Location{Path: name}}
		c.Warn(SeverityInfo, WarnPartNoText, "")
		d.Children = []*Document{c}
		if err := d.Validate(); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
	})
}

func TestPathEscape(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		// The streams of a compound file the format itself names with a
		// control character.
		{"\x05SummaryInformation", "%05SummaryInformation"},
		{"\x05DocumentSummaryInformation", "%05DocumentSummaryInformation"},
		{"\x01CompObj", "%01CompObj"},
		{"\x01Ole", "%01Ole"},
		{"\x03ObjInfo", "%03ObjInfo"},
		{"ObjectPool/_989232967/\x01Ole10Native", "ObjectPool/_989232967/%01Ole10Native"},
		// Every kind of control character, by the bytes of its UTF-8 form.
		{"a\x00b", "a%00b"},
		{"a\tb\nc\rd", "a%09b%0Ac%0Dd"},
		{"a\x1f\x7f", "a%1F%7F"},
		{"a\u0080b\u0085c\u009f", "a%C2%80b%C2%85c%C2%9F"},
		{"\x05\u00e9t\u00e9/\u65e5\u672c", "%05\u00e9t\u00e9/\u65e5\u672c"},
		// A percent sign of a name with a control character is escaped,
		// so that the name comes back.
		{"\x05100%", "%05100%25"},
		{"\x05a%05b", "%05a%2505b"},
		{"%\x01%25", "%25%01%2525"},
	} {
		got := PathEscape(c.name)
		if got != c.want {
			t.Errorf("PathEscape(%q) = %q, want %q", c.name, got, c.want)
		}
		if !PathOK(got) {
			t.Errorf("PathEscape(%q) = %q is not a path", c.name, got)
		}
		if back := PathUnescape(got); back != c.name {
			t.Errorf("PathUnescape(%q) = %q, want %q", got, back, c.name)
		}
	}
}

// A name with no control character is the path it was before PathEscape
// was, byte for byte, and comes back as itself.
func TestPathEscapeLeavesOtherNames(t *testing.T) {
	for _, name := range []string{
		"word/document.xml", "ObjectPool/_989232967", "OEBPS/chapitre-\u00e9t\u00e9.xhtml", "\u65e5\u672c/\u6587\u66f8.xml",
		"word/media/image%201.png", "100%", "%", "%%", "a%2", "a%zz", "50%25", "a%2520b", "a%C3%A9", "a%c2%85",
		"a%0ab", "a%05b%20c", "a%05b%", "a%C2%A0b", "a%85b", "a%C2", "%05%C2%A0", "",
	} {
		if got := PathEscape(name); got != name {
			t.Errorf("PathEscape(%q) = %q, want it unchanged", name, got)
		}
		if got := PathUnescape(name); got != name {
			t.Errorf("PathUnescape(%q) = %q, want it unchanged", name, got)
		}
	}
	// A name that is not valid UTF-8 is not a path, escaped or not.
	for _, name := range []string{"\xff", "a\x05\xff", "a\xc3"} {
		if got := PathEscape(name); got != name || PathOK(got) {
			t.Errorf("PathEscape(%q) = %q, path %v", name, got, PathOK(got))
		}
	}
}

// What cannot be told from a path alone: a name with no control
// character that reads as the escaped form of another name is the same
// path as that name, and comes back as it. It is so only where every
// percent sign begins an escape PathEscape writes and one of them is a
// control character.
func TestPathEscapeAmbiguity(t *testing.T) {
	for _, c := range []struct{ path, name string }{
		{"a%05b", "a\x05b"},
		{"%05SummaryInformation", "\x05SummaryInformation"},
		{"a%0Ab%25", "a\nb%"},
		{"a%C2%85", "a\u0085"},
	} {
		if PathEscape(c.path) != c.path || PathEscape(c.name) != c.path {
			t.Errorf("%q and %q are not both the path %q", c.path, c.name, c.path)
		}
		if got := PathUnescape(c.path); got != c.name {
			t.Errorf("PathUnescape(%q) = %q, want %q", c.path, got, c.name)
		}
	}
}

// For any name: valid UTF-8 that is not empty escapes to a path; a name
// with a control character comes back; any other is unchanged; and a
// path unescapes either to itself or to a name that escapes to it.
func FuzzPathEscape(f *testing.F) {
	for _, s := range []string{"word/document.xml", "\x05SummaryInformation", "a\u0085%", "a%05b", "%25", "\xff\x05", "", "%", "a%C2%85", "%0", "\x00%C2%85\u0085"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		esc := PathEscape(name)
		control := strings.IndexFunc(name, unicode.IsControl) >= 0
		switch {
		case !utf8.ValidString(name) || !control:
			if esc != name {
				t.Fatalf("PathEscape(%q) = %q, want it unchanged", name, esc)
			}
		default:
			if !PathOK(esc) {
				t.Fatalf("PathEscape(%q) = %q is not a path", name, esc)
			}
			if back := PathUnescape(esc); back != name {
				t.Fatalf("PathUnescape(PathEscape(%q)) = %q", name, back)
			}
		}
		if name != "" && utf8.ValidString(name) && !PathOK(esc) {
			t.Fatalf("PathEscape(%q) = %q is not a path", name, esc)
		}
		if un := PathUnescape(name); un != name && (PathEscape(un) != name || strings.IndexFunc(un, unicode.IsControl) < 0) {
			t.Fatalf("PathUnescape(%q) = %q, which does not escape to it", name, un)
		}
	})
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocktext

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// win1252C1 is what each code point from U+0080 to U+009F is read as: the
// windows-1252 character of that value (the WHATWG Encoding standard's
// index-windows-1252), and 0 for the five it leaves undefined, which are
// written as U+FFFD. Written out here, apart from the table the code
// uses, so that the test holds the code to it.
var win1252C1 = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// Every code point from U+0080 to U+009F, in every mode, added as a run
// and a character at a time: the windows-1252 character of its value, or
// U+FFFD for the five with none; counted in Mapped or Replaced, never
// removed, and never white space, between words or at the ends of the
// block.
func TestC1ReadAsWindows1252(t *testing.T) {
	for i, w := range win1252C1 {
		c := string(rune(0x80 + i))
		want, mapped, replaced := string(w), 1, 0
		if w == 0 {
			want, mapped, replaced = "�", 0, 1
		}
		for _, m := range []Mode{Collapse, Keep, KeepLineEnds} {
			for _, p := range []struct{ in, want string }{
				{"L. 761" + c + "1", "L. 761" + want + "1"},
				{"pour (" + c + ") la chose", "pour (" + want + ") la chose"},
				{"a " + c + " b", "a " + want + " b"},
				{c + "x" + c, want + "x" + want},
				{c, want},
			} {
				n := 1
				if p.in == c+"x"+c {
					n = 2
				}
				var run, each Builder
				run.Flags, each.Flags = clean.Ligatures, clean.Ligatures
				run.AppendString(p.in, m)
				for _, r := range p.in {
					each.AppendRune(r, m)
				}
				for name, b := range map[string]*Builder{"Append": &run, "AppendRune": &each} {
					text, _, _ := b.Finish()
					if text != p.want || b.Removed != 0 || b.Mapped != n*mapped || b.Replaced != n*replaced {
						t.Errorf("%s(%q, mode %d): %q, removed %d, mapped %d, replaced %d; want %q", name, p.in, m, text, b.Removed, b.Mapped, b.Replaced, p.want)
					}
				}
			}
		}
	}
}

// U+0085 is the windows-1252 ellipsis, in every mode: not a line end and
// not white space. Between words the spaces around it stay; at the ends
// of a block it is text and is not trimmed; in the text of a spreadsheet
// cell (KeepStated with KeepIndent, and Lines.KeepEnds) it is kept as
// what the cell holds, with the white space stated around it.
func TestU0085IsTheEllipsis(t *testing.T) {
	const nel, ellipsis = "\u0085", "…"
	for _, m := range []Mode{Collapse, Keep, KeepLineEnds} {
		for _, c := range []struct{ in, want string }{
			{"pour (" + nel + ") la chose jugée", "pour (" + ellipsis + ") la chose jugée"},
			{"a" + nel + "b", "a" + ellipsis + "b"},
			{"a " + nel + " b", "a " + ellipsis + " b"},
			{nel + "a", ellipsis + "a"},
			{"a" + nel, "a" + ellipsis},
			{" " + nel + " a " + nel + " ", ellipsis + " a " + ellipsis},
			{nel, ellipsis},
		} {
			var b Builder
			b.AppendString(c.in, m)
			if text, _, _ := b.Finish(); text != c.want || b.Mapped == 0 || b.Removed != 0 || b.Replaced != 0 {
				t.Errorf("%q in mode %d: %q (mapped %d), want %q", c.in, m, text, b.Mapped, c.want)
			}
		}
	}
	// A cell: what is stated at its ends is kept, the ellipsis with it.
	cell := Builder{KeepIndent: true, KeepStated: true}
	cell.AppendString("  ", Keep)
	cell.AppendString(nel+" au bord "+nel, Collapse)
	cell.AppendString(" ", Keep)
	text, _, _ := cell.Finish()
	if text != "  "+ellipsis+" au bord "+ellipsis+" " || cell.Mapped != 2 {
		t.Errorf("cell: %q, mapped %d", text, cell.Mapped)
	}
	cell.AppendString(nel, Keep)
	only, _, _ := cell.Finish()
	if only != ellipsis || cell.Mapped != 3 {
		t.Errorf("cell of U+0085 alone: %q, mapped %d", only, cell.Mapped)
	}
	// The cell's paragraphs joined: an ellipsis at the end of one and at
	// the start of the next is no line end of its own, and none is lost
	// at the ends.
	l := Lines{KeepEnds: true}
	l.Add("", only, nil, 0)
	l.Add("", text, nil, 0)
	l.Add("", only, nil, 0)
	if got, _, _ := l.Finish(); got != ellipsis+"\n  "+ellipsis+" au bord "+ellipsis+" \n"+ellipsis {
		t.Errorf("lines of a cell: %q", got)
	}
	var plain Lines
	plain.Add("", only, nil, 0)
	plain.Add("", "x", nil, 0)
	if got, _, _ := plain.Finish(); got != ellipsis+"\nx" {
		t.Errorf("lines: %q", got)
	}
}

// Spans are byte ranges of the text as written: a code point of two
// bytes read as a character of three moves what follows by one byte, and
// the spans opened and closed around it follow. A span that ends with
// U+0085 covers it, as it is no white space; Pos counts what was written.
func TestC1Spans(t *testing.T) {
	bold := gofastcore.Span{Style: gofastcore.StyleBold}
	var b Builder
	b.AppendString("prix \u0080 ", Collapse) // "prix € ": the euro sign is 3 bytes
	if b.Pos() != len("prix € ") {
		t.Errorf("Pos %d", b.Pos())
	}
	h := b.Open(bold)
	b.AppendString("12\u0080", Collapse)
	b.Close(h)
	b.AppendString(" et ", Collapse)
	h = b.Open(gofastcore.Span{Href: "u"})
	b.AppendString("la suite\u0085", Collapse)
	b.Close(h)
	h = b.Open(gofastcore.Span{Style: gofastcore.StyleItalic})
	b.AppendString(" L. 761\u008f1 ", Collapse)
	b.Close(h)
	text, spans, _ := b.Finish()
	const want = "prix € 12€ et la suite… L. 761�1"
	if text != want || b.Mapped != 3 || b.Replaced != 1 || b.Removed != 0 {
		t.Fatalf("%q, mapped %d, replaced %d", text, b.Mapped, b.Replaced)
	}
	var got []string
	for _, s := range spans {
		got = append(got, text[s.Start:s.End])
	}
	if !reflect.DeepEqual(got, []string{"12€", "la suite…", "L. 761�1"}) {
		t.Errorf("spans cover %q", got)
	}
	blk := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans}
	doc := gofastcore.New("test")
	p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1, Blocks: []gofastcore.Block{blk}}
	p.Finish()
	doc.Parts = append(doc.Parts, p)
	if err := doc.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

// What a hidden passage holds is counted once, though the builder also
// builds the text shown beside the text; and a run read a second time, a
// word at a time, because a control character was removed from it, is
// counted once too.
func TestC1CountedOnce(t *testing.T) {
	var b Builder
	b.AppendString("a ", Collapse)
	h := b.Open(gofastcore.Span{Display: gofastcore.DisplayHidden})
	b.AppendString("caché \u0080 ", Collapse)
	b.Close(h)
	b.AppendString("b \u0092 \u0081", Collapse)
	text, spans, display := b.Finish()
	if text != "a caché € b ’ �" || b.Mapped != 2 || b.Replaced != 1 || b.Removed != 0 {
		t.Errorf("%q, mapped %d, replaced %d, removed %d", text, b.Mapped, b.Replaced, b.Removed)
	}
	blk := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
	if shown := blk.DisplayedText(gofastcore.DisplayHidden); shown != "a b ’ �" {
		t.Errorf("shown %q, spans %+v", shown, spans)
	}

	for _, m := range []Mode{Collapse, Keep, KeepLineEnds} {
		var b Builder
		b.AppendString("x \x01 l\u0092article \u0080\x02 \u009d fin", m)
		text, _, _ := b.Finish()
		want := "x l’article € � fin"
		if m == Keep {
			want = "x  l’article € � fin"
		}
		if text != want || b.Removed != 2 || b.Mapped != 2 || b.Replaced != 1 {
			t.Errorf("mode %d: %q, removed %d, mapped %d, replaced %d", m, text, b.Removed, b.Mapped, b.Replaced)
		}
	}
}

// Reset keeps the three counts, as it keeps Removed.
func TestResetKeepsC1Counts(t *testing.T) {
	var b Builder
	b.AppendString("\x01\u0080\u0081", Collapse)
	b.Reset()
	if b.Removed != 1 || b.Mapped != 1 || b.Replaced != 1 || !b.Empty() {
		t.Errorf("after Reset: removed %d, mapped %d, replaced %d", b.Removed, b.Mapped, b.Replaced)
	}
}

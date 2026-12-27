// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"strings"
	"testing"
)

// The name of a sheet is a heading before the first block written of it,
// in Markdown, plain text and HTML: once for a sheet given as several
// parts of one number, not at all for a sheet nothing is written of, and
// not between a table and the part that continues it.
func TestSheetNameRendered(t *testing.T) {
	table := func(text string) Block {
		return Block{Kind: KindTable, Origin: OriginNative, Table: &Table{Rows: [][]string{{text, "1"}}}}
	}
	sheet := func(n int, name string, blocks ...Block) Part {
		return Part{Kind: PartSheet, Number: n, Name: name, Blocks: blocks}
	}
	hidden := sheet(4, "Hidden", table("h"))
	hidden.Display = DisplayHidden
	child := New("xlsx")
	child.Parts = []Part{sheet(1, "Women *2025*", table("c"))}
	d := New("xlsx")
	d.Parts = []Part{
		sheet(1, "Women *2025*", table("a"), table("b")),
		sheet(1, "Women *2025*", table("band")),
		sheet(2, "Empty"),
		sheet(3, "", table("no name")),
		hidden,
		{Kind: PartSlide, Number: 5, Name: "Title of a slide", Blocks: []Block{{Kind: KindParagraph, Text: "slide"}}},
	}
	for i := range d.Parts {
		d.Parts[i].Finish()
	}
	d.Children = []*Document{child}
	var md, text, html strings.Builder
	opts := &RenderOptions{Children: true, ExcludeDisplay: DisplayHidden}
	if err := d.WriteMarkdown(&md, opts); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteText(&text, opts); err != nil {
		t.Fatal(err)
	}
	opts.Fragment = true
	if err := d.WriteHTML(&html, opts); err != nil {
		t.Fatal(err)
	}
	tab := func(s string) string { return "|  |  |\n| --- | --- |\n| " + s + " | 1 |\n" }
	const name = "## Women \\*2025\\*\n\n"
	if got, want := md.String(), name+tab("a")+"\n"+tab("b")+"\n"+tab("band")+"\n"+tab("no name")+"\nslide\n\n<!-- child 1: xlsx -->\n\n"+name+tab("c"); got != want {
		t.Errorf("Markdown\n%s\nwant\n%s", got, want)
	}
	if got, want := text.String(), "Women *2025*\n\na\t1\n\nb\t1\n\nband\t1\n\nno name\t1\n\nslide\n\n[child 1: xlsx]\n\nWomen *2025*\n\nc\t1\n"; got != want {
		t.Errorf("text\n%s\nwant\n%s", got, want)
	}
	if h := html.String(); strings.Count(h, "<h2>Women *2025*</h2>") != 2 || strings.Contains(h, "<h2>Empty") || strings.Contains(h, ">Hidden<") || strings.Contains(h, ">Title of a slide<") {
		t.Errorf("HTML\n%s", h)
	}
}

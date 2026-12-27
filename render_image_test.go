// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"io"
	"strings"
	"testing"
)

// BenchmarkMarkdownImages: a page of pictures, each with an alternative
// text and an ID.
func BenchmarkMarkdownImages(b *testing.B) {
	d := New("x")
	p := Part{Kind: PartBody, Number: 1}
	for range 1000 {
		p.Blocks = append(p.Blocks, Block{Kind: KindImage, Text: "Vue du port", Image: &Image{ID: "https://example.org/port.jpg"}})
	}
	d.Parts = []Part{p}
	b.ReportAllocs()
	for b.Loop() {
		if err := d.WriteMarkdown(io.Discard, nil); err != nil {
			b.Fatal(err)
		}
	}
}

// A picture is a link where it has an address, and otherwise a comment
// that it stands there, with its alternative text as text.
func TestMarkdownImages(t *testing.T) {
	im := func(text string, i Image) Block { return Block{Kind: KindImage, Text: text, Image: &i} }
	for _, c := range []struct {
		blocks []Block
		want   string
	}{
		{[]Block{im("Vue [1]", Image{ID: "obj-1", Src: "images/a.png"})}, "![Vue \\[1\\]](images/a.png)"},
		{[]Block{im("", Image{ID: "http://e.org/a(1).png"})}, "![](<http://e.org/a(1).png>)"},
		{[]Block{im("", Image{ID: "obj-1", Src: "a b&amp;.png"})}, "![](<a b&amp;amp;.png>)"},
		{[]Block{im("", Image{ID: "obj-1"}), im("", Image{}), {Kind: KindImage}}, "<!-- 3 images -->"},
		{[]Block{im("", Image{ID: "obj-1"}), im("# Vue\ndu *port*", Image{ID: "obj-2"}), im("", Image{ID: "obj-3"})},
			"<!-- image -->\n\n<!-- image -->\n\\# Vue du \\*port\\*\n\n<!-- image -->"},
		{[]Block{im("", Image{ID: "obj-1", Href: "https://e.org"})}, "<!-- image -->\n[image](<https://e.org>)"},
		{[]Block{im("", Image{ID: "obj-1", Href: "javascript:x"})}, "<!-- image -->"},
		{[]Block{{Kind: KindParagraph, Text: "a"}, im("", Image{ID: "obj-1"}), {Kind: KindParagraph, Text: "b", Continued: true}},
			"a\n\n<!-- image -->\n\nb"},
	} {
		if got := markdownOf(c.blocks...); got != c.want+"\n" {
			t.Errorf("got %q, want %q", got, c.want+"\n")
		}
	}
	// With a line for each block's place, each picture has its own.
	d := Document{Parts: []Part{{Kind: PartPage, Number: 1, Blocks: []Block{
		{Kind: KindImage, Loc: Location{Page: 1}, Image: &Image{ID: "a"}}, {Kind: KindImage, Loc: Location{Page: 1}, Image: &Image{ID: "b"}}}}}}
	var sb strings.Builder
	d.WriteMarkdown(&sb, &RenderOptions{LocMarkers: true})
	if strings.Count(sb.String(), "<!-- image -->") != 2 {
		t.Error(sb.String())
	}
	// Plain text has the alternative text alone, as before.
	d.Parts[0].Blocks[0].Text = "Vue"
	if got := d.Text(); got != "Vue\n" {
		t.Errorf("text %q", got)
	}
}

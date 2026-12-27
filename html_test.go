// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"bytes"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// htmlBody is what WriteHTML writes of one part with the blocks given, as
// a fragment, without the elements of the document and the part.
func htmlBody(t *testing.T, opts *RenderOptions, blocks ...Block) string {
	t.Helper()
	o := RenderOptions{}
	if opts != nil {
		o = *opts
	}
	o.Fragment = true
	d := &Document{Parts: []Part{{Kind: PartBody, Number: 1, Blocks: blocks}}}
	var sb strings.Builder
	if err := d.WriteHTML(&sb, &o); err != nil {
		t.Fatal(err)
	}
	s := sb.String()
	wellFormed(t, s)
	const from, to = "<article class=\"document\">\n<section id=\"body-1\" data-part=\"body 1\">\n", "</section>\n</article>\n"
	if !strings.HasPrefix(s, from) || !strings.HasSuffix(s, to) {
		t.Fatalf("not one section: %s", s)
	}
	return s[len(from) : len(s)-len(to)]
}

var htmlTag = regexp.MustCompile(`^<(/?)([a-z][a-z0-9]*)((?: [a-z-]+="[^"<>]*")*)>`)

// wellFormed checks that every "<" of s begins a tag, that all elements are
// closed in order, and that no ID is given twice.
func wellFormed(t *testing.T, s string) {
	t.Helper()
	s = strings.TrimPrefix(s, "<!DOCTYPE html>\n")
	var open []string
	ids := map[string]bool{}
	for i := 0; i < len(s); {
		if s[i] == '>' {
			t.Fatalf("a > in the text: %.80q", s[max(i-40, 0):])
		}
		if s[i] != '<' {
			i++
			continue
		}
		m := htmlTag.FindStringSubmatch(s[i:])
		if m == nil {
			t.Fatalf("no tag: %.80q", s[i:])
		}
		i += len(m[0])
		if _, id, ok := strings.Cut(m[3], ` id="`); ok {
			id, _, _ = strings.Cut(id, `"`)
			if ids[id] || id == "" || strings.ContainsAny(id, " \t\n") {
				t.Fatalf("ID %q", id)
			}
			ids[id] = true
		}
		switch {
		case m[1] == "/":
			if len(open) == 0 || open[len(open)-1] != m[2] {
				t.Fatalf("</%s> with %v open: %.200q", m[2], open, s[max(i-160, 0):])
			}
			open = open[:len(open)-1]
		case m[2] == "br" || m[2] == "img" || m[2] == "hr" || m[2] == "meta":
		case m[2] == "style":
			i += strings.Index(s[i:], "</style>")
			open = append(open, m[2])
		default:
			open = append(open, m[2])
		}
	}
	if len(open) > 0 {
		t.Fatalf("%v left open", open)
	}
}

func TestHTMLBlocks(t *testing.T) {
	item := func(level uint8, marker, text string) Block {
		return Block{Kind: KindListItem, Level: level, Ordered: marker != "", Marker: marker, Text: text}
	}
	para := func(text string, spans ...Span) Block { return Block{Kind: KindParagraph, Text: text, Spans: spans} }
	for _, c := range []struct {
		name   string
		opts   *RenderOptions
		blocks []Block
		want   string
	}{
		{"text is escaped", nil, []Block{para("a < b & \"c\"\n<script>x</script>")}, "<p>a &lt; b &amp; &quot;c&quot;<br>\n&lt;script&gt;x&lt;/script&gt;</p>\n"},
		{"heading", nil, []Block{{Kind: KindHeading, Level: 2, Marker: "2.3", Text: "Scope"}, {Kind: KindHeading, Level: 6, Text: "Deep", Attrs: map[string]string{AttrLevel: "8"}}},
			"<h2>2.3 Scope</h2>\n<h6 aria-level=\"8\">Deep</h6>\n"},
		{"list", nil, []Block{item(1, "", "a"), item(2, "3.", "b"), item(2, "4.", "c"), item(2, "7.", "d"), item(1, "", "e")},
			"<ul>\n<li>a\n<ol start=\"3\">\n<li>b</li>\n<li>c</li>\n<li value=\"7\">d</li>\n</ol>\n</li>\n<li>e</li>\n</ul>\n"},
		{"markers", nil, []Block{item(1, "h.", "a"), item(1, "i.", "b"), item(1, "IV.", "c"), item(1, "(a)", "d"), item(1, "4.2", "e")},
			"<ol type=\"a\" start=\"8\">\n<li>a</li>\n<li>b</li>\n</ol>\n<ol type=\"I\" start=\"4\">\n<li>c</li>\n</ol>\n<ul class=\"marked\">\n<li>(a) d</li>\n<li>4.2 e</li>\n</ul>\n"},
		{"quotes", nil, []Block{{Kind: KindQuote, Level: 2, Text: "a"}, {Kind: KindQuote, Level: 1, Text: "b"}, para("c")},
			"<blockquote>\n<blockquote>\n<p>a</p>\n</blockquote>\n<p>b</p>\n</blockquote>\n<p>c</p>\n"},
		{"code", nil, []Block{{Kind: KindCode, Language: "go", Text: "\nif a < b {"}}, "<pre><code class=\"language-go\">\n\nif a &lt; b {</code></pre>\n"},
		{"note", nil, []Block{{Kind: KindNote, Text: "gone", Attrs: map[string]string{AttrNoteType: NoteDeletion, AttrAuthor: "A \"B\""}}},
			"<aside class=\"note\" data-type=\"deletion\" data-author=\"A &quot;B&quot;\"><p><del>gone</del></p></aside>\n"},
		{"footnote after what continues", nil, []Block{para("one"), {Kind: KindFootnote, Marker: "1", Text: "note"}, {Kind: KindParagraph, Text: "two", Continued: true}},
			"<p>one\ntwo</p>\n<aside role=\"doc-footnote\"><p><sup>1</sup> note</p></aside>\n"},
		{"formula", nil, []Block{{Kind: KindFormula, Text: "a<b", Marker: "(1)", Attrs: map[string]string{AttrNotation: NotationLaTeX}}},
			"<p class=\"formula\" data-notation=\"latex\"><code>a&lt;b</code> (1)</p>\n"},
		{"right to left", nil, []Block{para("שלום"), para("“x”")}, "<p dir=\"auto\">שלום</p>\n<p>“x”</p>\n"},
		{"crossing styles", nil, []Block{para("abcdef", Span{Start: 0, End: 4, Style: StyleBold}, Span{Start: 2, End: 6, Style: StyleItalic})},
			"<p><strong>ab<em>cd</em></strong><em>ef</em></p>\n"},
		{"a link stays one", nil, []Block{para("a b c", Span{Start: 0, End: 1, Href: "https://x.org/?a=1&b=2"}, Span{Start: 2, End: 5, Href: "https://x.org/?a=1&b=2", Style: StyleBold})},
			"<p><a href=\"https://x.org/?a=1&amp;b=2\">a <strong>b c</strong></a></p>\n"},
		{"no script", nil, []Block{para("abc", Span{Start: 0, End: 3, Href: " java\nscript:alert(1)"}), para("d", Span{Start: 0, End: 1, Href: "file:///etc/passwd"})}, "<p>abc</p>\n<p>d</p>\n"},
		{"no emphasis", &RenderOptions{NoEmphasis: true}, []Block{para("abc", Span{Start: 0, End: 3, Style: StyleBold, Href: "https://x.org"})}, "<p><a href=\"https://x.org\">abc</a></p>\n"},
		{"places", nil, []Block{{Kind: KindParagraph, Text: "ab", Loc: Location{Anchor: "p 1"}, Spans: []Span{{Start: 1, End: 1, Anchor: "q"}, {Start: 1, End: 2, Anchor: "q", Href: "#p%201"}}}},
			"<p id=\"p_1\">a<span id=\"q\"></span><a href=\"#p_1\">b</a></p>\n"},
		{"hidden", nil, []Block{{Kind: KindParagraph, Text: "ab", Display: DisplayHidden, Spans: []Span{{Start: 1, End: 2, Display: DisplayHidden}}}, {Kind: KindParagraph, Text: "c", Display: DisplayHidden}},
			"<p>a<span data-display=\"hidden\">b</span></p>\n<p data-display=\"hidden\">c</p>\n"},
		{"hidden left out", &RenderOptions{ExcludeDisplay: DisplayAny}, []Block{{Kind: KindParagraph, Text: "ab", Display: DisplayHidden, Spans: []Span{{Start: 1, End: 2, Display: DisplayHidden}}}, {Kind: KindParagraph, Text: "c", Display: DisplayHidden}},
			"<p>a</p>\n"},
		{"place in the source", &RenderOptions{LocMarkers: true}, []Block{{Kind: KindParagraph, Text: "a", Loc: Location{Page: 3, PageLabel: "iii", BBox: Rect{1, 2, 3, 4.5}, Length: 7}}},
			"<p data-bbox=\"1,2,3,4.5\" data-page=\"3\" data-page-label=\"iii\" data-offset=\"0\" data-length=\"7\">a</p>\n"},
		{"table", nil, []Block{{Kind: KindTable, Table: &Table{HeaderRows: 1, Rows: [][]string{{"A", "", "B"}, {"1", "2", "3"}, {"", "x", "4"}}, Merges: []Merge{{0, 0, 1, 2}, {1, 0, 2, 2}}, Cells: []CellDetail{{Row: 1, Col: 2, Href: "https://x.org"}}}}},
			"<table>\n<thead>\n<tr><th colspan=\"2\">A</th><th>B</th></tr>\n</thead>\n<tbody>\n<tr><td rowspan=\"2\" colspan=\"2\">1<br>\n2<br>\nx</td><td><a href=\"https://x.org\">3</a></td></tr>\n<tr><td>4</td></tr>\n</tbody>\n</table>\n"},
		{"table of headers alone", nil, []Block{{Kind: KindTable, Table: &Table{HeaderRows: 1, Rows: [][]string{{"A"}}}}}, "<table>\n<thead>\n<tr><th>A</th></tr>\n</thead>\n</table>\n"},
		{"pictures", nil, []Block{
			{Kind: KindImage, Text: "a cat", Image: &Image{ID: "1", Src: "images/1.png", MIME: "image/png", Width: 4, Height: 3}},
			{Kind: KindImage, Image: &Image{ID: "2", MIME: "image/png", Data: []byte("abc")}},
			{Kind: KindImage, Image: &Image{ID: "2", MIME: "image/png"}},
			{Kind: KindImage, Text: "far", Image: &Image{ID: "https://x.org/a.png"}},
			{Kind: KindImage, Text: "host", Image: &Image{ID: "3", Src: "\\\\host/a.png"}},
			{Kind: KindImage, Image: &Image{ID: "4", MIME: "image/tiff", Src: "images/4.tif"}},
			{Kind: KindImage, Text: "gone", Image: &Image{ID: "5", MIME: "image/x-emf"}},
			{Kind: KindImage, Text: "script", Image: &Image{ID: "6", MIME: "text/html", Data: []byte("<script>")}}},
			"<figure data-id=\"1\"><img src=\"images/1.png\" alt=\"a cat\" width=\"4\" height=\"3\"></figure>\n" +
				"<figure data-id=\"2\"><img src=\"data:image/png;base64,YWJj\" alt=\"\"></figure>\n" +
				"<figure data-id=\"2\"><img src=\"data:image/png;base64,YWJj\" alt=\"\"></figure>\n" +
				"<figure data-id=\"https://x.org/a.png\"><a href=\"https://x.org/a.png\">far</a></figure>\n" +
				"<figure data-id=\"3\"><a href=\"\\\\host/a.png\">host</a></figure>\n" +
				"<figure class=\"no-picture\" data-id=\"4\" data-mime=\"image/tiff\"><a href=\"images/4.tif\">picture</a></figure>\n" +
				"<figure class=\"no-picture\" data-id=\"5\" data-mime=\"image/x-emf\">gone</figure>\n" +
				"<figure class=\"no-picture\" data-id=\"6\" data-mime=\"text/html\">script</figure>\n"},
	} {
		if got := htmlBody(t, c.opts, c.blocks...); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

// A block that goes on in the next part stays one element, and says where
// it goes on; a part with nothing in it has its section.
func TestHTMLParts(t *testing.T) {
	d := &Document{Metadata: Metadata{Title: "A & B", Language: "fr", Authors: []string{"X", "Y"}}, Parts: []Part{
		{Kind: PartPage, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "one"}, {Kind: KindFootnote, Marker: "1", Text: "n"}}},
		{Kind: PartPage, Number: 2, Name: "ii"},
		{Kind: PartPage, Number: 3, Blocks: []Block{{Kind: KindParagraph, Text: "two", Continued: true}, {Kind: KindParagraph, Text: "three"}}},
		{Kind: PartPage, Number: 4},
		{Kind: PartStored, Number: 5, Blocks: []Block{{Kind: KindCode, Text: "macro", Attrs: map[string]string{AttrStored: StoredMacro}}}},
	}, Children: []*Document{nil, {Source: Source{Name: "a.txt"}, Parts: []Part{{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "in", Loc: Location{Anchor: "x"}, Spans: []Span{{Start: 0, End: 2, Href: "#x"}}}}}}}}}
	var sb strings.Builder
	d.WriteHTML(&sb, &RenderOptions{Children: true})
	wellFormed(t, sb.String())
	want := `<section id="page-1" data-part="page 1">
<p>one
<span id="page-3" data-part="page 3"></span>two</p>
<aside role="doc-footnote"><p><sup>1</sup> n</p></aside>
</section>
<section id="page-2" data-part="page 2" data-name="ii">
</section>
<section data-part="page 3">
<p>three</p>
</section>
<section id="page-4" data-part="page 4">
</section>
<article class="child" id="child-2" data-child="2">
<p class="part-marker">child 2: a.txt</p>
<section id="child-2/body-1" data-part="body 1">
<p id="child-2/x"><a href="#child-2/x">in</a></p>
</section>
</article>
</body>
</html>
`
	head, body, _ := strings.Cut(sb.String(), "<body>\n")
	if body != want {
		t.Errorf("%s\nwant\n%s", body, want)
	}
	for _, s := range []string{"<!DOCTYPE html>\n<html lang=\"fr\">", "<title>A &amp; B</title>", `<meta name="author" content="Y">`, "default-src 'none'"} {
		if !strings.Contains(head, s) {
			t.Errorf("no %s in %s", s, head)
		}
	}
	if d.HTML() == sb.String() || !strings.Contains(d.HTML(), "<p>three</p>") {
		t.Error("HTML has the children, or not the document")
	}
}

// Links between the chapters of a book lead to the places they name.
func TestHTMLLinksBetweenParts(t *testing.T) {
	link := func(href string) Block {
		return Block{Kind: KindParagraph, Text: "a", Spans: []Span{{Start: 0, End: 1, Href: href}}}
	}
	d := &Document{Parts: []Part{
		{Kind: PartChapter, Number: 1, Path: "text/ch 1.xhtml", Blocks: []Block{link("text/ch%202.xhtml#n1"), link("text/ch 2.xhtml"), link("#n1"), link("https://x.org/#n")}},
		{Kind: PartChapter, Number: 2, Path: "text/ch 2.xhtml", Blocks: []Block{{Kind: KindParagraph, Text: "b", Loc: Location{Anchor: "n1"}}}},
	}}
	s := d.HTML()
	wellFormed(t, s)
	for _, want := range []string{`href="#text/ch_2.xhtml%23n1"`, `href="#text/ch_2.xhtml"`, `href="#text/ch_1.xhtml%23n1"`, `href="https://x.org/#n"`, `id="text/ch_2.xhtml#n1"`, `<section id="text/ch_2.xhtml"`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
}

// A link of a Word file to a file beside it stays one; one of a slide to
// another slide leads there.
func TestHTMLLinksOut(t *testing.T) {
	for _, c := range []struct{ path, href, want string }{
		{"word/document.xml", "annex 2.docx", "annex 2.docx"},
		{"word/document.xml", "../x/annex.xml#a", "../x/annex.xml#a"},
		{"ppt/slides/slide1.xml", "ppt/slides/slide3.xml", "#ppt/slides/slide3.xml"},
		{"", "page.html#a", "page.html#a"},
		{"", "#a", "#a"},
	} {
		r := newHTMLRenderer(&strings.Builder{}, nil)
		r.cur = &Part{Kind: PartBody, Path: c.path}
		if got := r.link(c.href); got != c.want {
			t.Errorf("%s in %s: %s, want %s", c.href, c.path, got, c.want)
		}
	}
}

// Whatever the document, the page is well formed, and the same whether it
// is written whole or a part at a time.
func TestHTMLRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	words := []string{"a", " ", "<b>", "&amp;", "\"", "\n", "é", "ש", "x.", "\r\n", "--", "]]>"}
	text := func() string {
		var sb strings.Builder
		for range r.IntN(8) {
			sb.WriteString(words[r.IntN(len(words))])
		}
		return sb.String()
	}
	hrefs := []string{"", "", "https://x.org/?a&b", "#x", "javascript:x", "a b\"<>", "data:text/html,x"}
	markers := []string{"", "1.", "2.", "a.", "iv.", "(a)", "<", "•"}
	for n := range 20000 {
		d := &Document{}
		for p := range 1 + r.IntN(4) {
			part := Part{Kind: PartKind(int(PartUnknown) + 1 + r.IntN(int(partEnd-PartUnknown)-1)), Number: p + 1, Name: text(), Display: Display(r.IntN(8) / 7)}
			if r.IntN(4) == 0 {
				part.Path = text()
			}
			for range r.IntN(8) {
				b := Block{Kind: Kind(int(KindUnknown) + r.IntN(int(kindEnd-KindUnknown))), Level: uint8(r.IntN(4)), Ordered: r.IntN(2) == 0, Marker: markers[r.IntN(len(markers))],
					Text: text(), Continued: r.IntN(3) == 0, Display: Display(r.IntN(4)), Loc: Location{Anchor: text(), Page: r.IntN(2)}}
				if r.IntN(2) == 0 {
					b.Kind = []Kind{KindParagraph, KindListItem, KindFootnote, KindTable}[r.IntN(4)]
				}
				switch b.Kind {
				case KindTable:
					rows, cols := 1+r.IntN(4), 1+r.IntN(4)
					b.Text, b.Table = "", &Table{HeaderRows: r.IntN(rows + 1)}
					for range rows {
						row := make([]string, cols)
						for i := range row {
							row[i] = text()
						}
						b.Table.Rows = append(b.Table.Rows, row)
					}
					for range r.IntN(4) {
						b.Table.Merges = append(b.Table.Merges, Merge{r.IntN(5) - 1, r.IntN(5) - 1, r.IntN(5), r.IntN(5)})
						b.Table.Display = append(b.Table.Display, DisplayCells{Row: r.IntN(5) - 1, Col: r.IntN(5) - 1, RowSpan: r.IntN(5), ColSpan: r.IntN(5), Display: Display(r.IntN(4))})
						b.Table.Cells = append(b.Table.Cells, CellDetail{Row: r.IntN(4), Col: r.IntN(4), Href: hrefs[r.IntN(len(hrefs))]})
					}
				case KindImage:
					b.Image = &Image{ID: text(), Src: hrefs[r.IntN(len(hrefs))], Href: hrefs[r.IntN(len(hrefs))], MIME: []string{"", "image/png", "image/tiff"}[r.IntN(3)], Data: []byte(text())}
				default:
					for range r.IntN(5) {
						s := Span{Start: r.IntN(len(b.Text)+2) - 1, End: r.IntN(len(b.Text) + 2), Style: Style(r.IntN(128)), Href: hrefs[r.IntN(len(hrefs))], Anchor: text(), Display: Display(r.IntN(4)) & b.Display}
						b.Spans = append(b.Spans, s)
					}
				}
				part.Blocks = append(part.Blocks, b)
			}
			d.Parts = append(d.Parts, part)
		}
		opts := &RenderOptions{Furniture: r.IntN(2) == 0, Stored: r.IntN(2) == 0, LocMarkers: r.IntN(2) == 0, PartMarkers: r.IntN(2) == 0, ExcludeDisplay: Display(r.IntN(3)), Fragment: r.IntN(2) == 0, Children: true}
		if r.IntN(4) == 0 {
			d.Children = []*Document{{Parts: d.Parts}, {Children: []*Document{{Parts: d.Parts[:1]}}}}
		}
		var whole bytes.Buffer
		d.WriteHTML(&whole, opts)
		wellFormed(t, whole.String())
		var parts bytes.Buffer
		w := NewHTMLRenderer(struct{ *bytes.Buffer }{&parts}, d, opts)
		for i := range d.Parts {
			w.WritePart(&d.Parts[i])
		}
		w.WriteChildren(d.Children)
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(whole.Bytes(), parts.Bytes()) {
			t.Fatalf("document %d: other bytes a part at a time", n)
		}
		if t.Failed() {
			t.Fatalf("document %d", n)
		}
	}
}

func TestMarkerNumber(t *testing.T) {
	for n := 1; n < 4000; n++ {
		if got := markerNumber(roman(n)+".", 'i'); got != n {
			t.Fatalf("%s is %d, want %d", roman(n), got, n)
		}
		if got := markerNumber(strconv.Itoa(n)+".", '1'); got != n {
			t.Fatalf("%d is %d", n, got)
		}
	}
	for _, m := range []string{"", ".", "0.", "01.", "1)", "iiii.", "aB.", "-1.", "１."} {
		for _, style := range []byte("1aAiI") {
			if n := markerNumber(m, style); n != 0 {
				t.Errorf("%q in %c is %d", m, style, n)
			}
		}
	}
}

// Documents in one page have IDs of their own; one that is alone is the page.
func TestHTMLStream(t *testing.T) {
	d := &Document{Parts: []Part{{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindParagraph, Text: "x", Loc: Location{Anchor: "a"}}}}}}
	d.Children = []*Document{{Parts: d.Parts}}
	write := func(alone bool, opts *RenderOptions, n int) string {
		var sb strings.Builder
		s := NewHTMLStream(&sb, opts, alone)
		for range n {
			if err := s.Write(d, "a<b"); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		return sb.String()
	}
	opts := &RenderOptions{Children: true}
	three := write(false, opts, 3)
	wellFormed(t, three)
	for _, want := range []string{`id="doc-3/a"`, `id="doc-2/child-1/a"`, `id="doc-1/child-1"`, `<p class="part-marker">a&lt;b</p>`} {
		if strings.Count(three, want) != 1+2*strings.Count(want, "lt;") {
			t.Errorf("%s in %s", want, three)
		}
	}
	if strings.Count(three, "<html") != 1 || strings.Count(three, "</html>") != 1 {
		t.Error("not one page")
	}
	var one strings.Builder
	d.WriteHTML(&one, opts)
	if write(true, opts, 1) != one.String() {
		t.Error("one document alone is not its page")
	}
	if write(false, opts, 0) != "" {
		t.Error("no document, and something is written")
	}
	if s := write(false, &RenderOptions{Fragment: true}, 2); strings.Contains(s, "<html") || strings.Count(s, "<article") != 2 {
		t.Error(s)
	}
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"flag"
	"io"
	"strings"
	"testing"
	"time"
)

// The styles of spans in Markdown: each case marks its spans in the text,
// "{b}" to "{/b}". That what is written is read back so is checked outside
// the repository, with two CommonMark parsers.
func TestMarkdownEmphasis(t *testing.T) {
	styles := map[string]Style{"b": StyleBold, "i": StyleItalic, "s": StyleStrike, "c": StyleCode, "u": StyleUnderline, "sup": StyleSuper, "sub": StyleSub, "a": 0}
	for _, c := range []struct{ in, want string }{
		{"Un mot {b}gras{/b} ici.", "Un mot **gras** ici."},
		{"in{b}croy{/b}able", "in**croy**able"},
		{"{b}Note :{/b} texte", "**Note :** texte"},
		{"{b}Note:{/b}texte", "<strong>Note:</strong>texte"},
		{"これは{b}「重要」{/b}です", "これは<strong>「重要」</strong>です"},
		{"これは{b}重要{/b}です", "これは**重要**です"},
		{"{b}gras {i}et italique{/b} seul{/i}", "**gras *et italique*** *seul*"},
		{"{i}un {b}deux{/b}{/i} trois", "*un **deux*** trois"},
		{"{i}a{/i}{b}b{/b}", "*a*<strong>b</strong>"},
		{"{b}voir {a}ce lien{/a}{/b}", "**voir [ce lien](<u>)**"},
		{"{b}gras {a}lien{/b} long{/a}", "**gras** [**lien** long](<u>)"},
		{"10{sup}3{/sup} m, H{sub}2{/sub}O", "10<sup>3</sup> m, H<sub>2</sub>O"},
		{"{u}souligné{/u}", "souligné"},
		{"{c}a`b{/c} et {s}non{/s}", "``a`b`` et ~~non~~"},
		{"2 * 3 * 4 et {b}5*{/b}", `2 * 3 * 4 et **5\***`},
		{"Nom : ______ date : ______", "Nom : ______ date : ______"},
		{"{b}un\ndeux{/b}", "**un**\n**deux**"},
		{"Oui !{a}lien{/a}", `Oui \![lien](<u>)`},
		{"De : Ada <ada@example.org>", "De : Ada <ada@example.org>"},
		{"List<String> et <b>", `List\<String> et \<b>`},
		// A "~" beside a "*": GitHub's parser would not read the mark.
		{"{i}~ suite{/i}", `*\~ suite*`},
		{"{b}Voir{/b} https://example.org/~ada/ ici", "**Voir** https://example.org/~ada/ ici"},
		// An address in "<" and ">" with a mark in it is one all the same.
		{"De : <{b}ada@example.org>,{/b} puis", `De : \<**ada@example.org>,** puis`},
		// A line of "_" beside formatting in another.
		{"{b}Nom{/b}\n______\nliste ___ fin\n______", "**Nom**\n\\______\nliste ___ fin\n\\______"},
	} {
		b := Block{Kind: KindParagraph}
		open := map[string]int{}
		for rest := c.in; rest != ""; {
			i := strings.IndexByte(rest, '{')
			if i < 0 {
				b.Text += rest
				break
			}
			b.Text += rest[:i]
			tag, after, _ := strings.Cut(rest[i+1:], "}")
			if name, end := strings.CutPrefix(tag, "/"); end {
				s := Span{Start: open[name], End: len(b.Text), Style: styles[name]}
				if name == "a" {
					s.Href = "u"
				}
				b.Spans = append(b.Spans, s)
			} else {
				open[name] = len(b.Text)
			}
			rest = after
		}
		if got := markdownOf(b); got != c.want+"\n" {
			t.Errorf("%s\n got %q\nwant %q", c.in, got, c.want+"\n")
		}
	}
	h := Block{Kind: KindHeading, Level: 2, Text: "Tout en gras", Spans: []Span{{Start: 0, End: 12, Style: StyleBold}}}
	if got := markdownOf(h); got != "## Tout en gras\n" {
		t.Errorf("heading bold throughout: %q", got)
	}
}

// A rule of characters on a line of its own has its first escaped, after
// which the others could end what a mark before them begins.
func TestMarkdownRuleInText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"série ___, et\n____\nfin", "série \\_\\_\\_, et\n\\____\nfin\n"},
		{"a ~~b\n~~~~\nfin", "a \\~\\~b\n\\~~~~\nfin\n"},
	} {
		if got := markdownOf(Block{Kind: KindParagraph, Text: c.in}); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func TestMarkdownHeadingEnd(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Code #", `## Code \#`}, {"Code ##", `## Code \##`}, {"#", `## \#`}, {"C#", "## C#"}, {"# de page", "## # de page"},
	} {
		if got := markdownOf(Block{Kind: KindHeading, Level: 2, Text: c.in}); got != c.want+"\n" {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// An address that is a script or holds what it names is not written as a
// link; nothing that reads as another is made of one that is written.
func TestMarkdownScriptAddresses(t *testing.T) {
	for _, c := range []struct{ href, want string }{
		{"javascript:alert(1)", "Menu"},
		{" \x01JavaScript:alert(1)", "Menu"},
		{"java\nscr\tipt:alert(1)", "Menu"},
		{"vbscript:x", "Menu"},
		{"data:text/html,<script>", "Menu"},
		{"file:///C:/a.txt", "[Menu](<file:///C:/a.txt>)"},
		{"mailto:a@example.org", "[Menu](<mailto:a@example.org>)"},
		{"tel:+33 1", "[Menu](<tel:+33 1>)"},
		{"javascript.html", "[Menu](<javascript.html>)"},
		{"data/2026:a", "[Menu](<data/2026:a>)"},
		{"/a?b=`", "[Menu](</a?b=%60>)"},
		{"&#106;avascript:x", "[Menu](<&amp;#106;avascript:x>)"},
		{"?a=1&b=2&copy;=3", "[Menu](<?a=1&b=2&amp;copy;=3>)"},
	} {
		text := Block{Kind: KindParagraph, Text: "Menu", Spans: []Span{{Start: 0, End: 4, Href: c.href}}}
		for _, o := range []*RenderOptions{nil, {NoEmphasis: true}} {
			var sb strings.Builder
			d := Document{Parts: []Part{{Blocks: []Block{text}}}}
			d.WriteMarkdown(&sb, o)
			if got := strings.TrimSuffix(sb.String(), "\n"); got != c.want {
				t.Errorf("%q, %+v: %q, want %q", c.href, o, got, c.want)
			}
		}
		cell := Block{Kind: KindTable, Table: &Table{Rows: [][]string{{"Menu"}}, Cells: []CellDetail{{Href: c.href}}}}
		if got := markdownOf(cell); !strings.Contains(got, "| "+c.want+" |") {
			t.Errorf("%q in a cell: %q", c.href, got)
		}
		image := Block{Kind: KindImage, Text: "Menu", Image: &Image{ID: "https://example.org/a.png", Href: c.href}}
		if got := markdownOf(image); strings.HasPrefix(got, "[!") != strings.HasPrefix(c.want, "[") {
			t.Errorf("%q around a picture: %q", c.href, got)
		}
	}
	if got := markdownOf(Block{Kind: KindParagraph, Text: "Voir <javascript://%0aalert(1)>"}); got != "Voir \\<javascript://%0aalert(1)>\n" {
		t.Errorf("in angle brackets: %q", got)
	}
}

// NoEmphasis writes the text as it is, and its links.
func TestMarkdownNoEmphasis(t *testing.T) {
	d := Document{Parts: []Part{{Blocks: []Block{
		{Kind: KindParagraph, Text: "un *mot* gras", Spans: []Span{{Start: 9, End: 13, Style: StyleBold}, {Start: 0, End: 2, Href: "u"}}},
		{Kind: KindTable, Table: &Table{Rows: [][]string{{"*a*", "<b>"}}}},
	}}}}
	var sb strings.Builder
	d.WriteMarkdown(&sb, &RenderOptions{NoEmphasis: true})
	if want := "[un](<u>) *mot* gras\n\n|  |  |\n| --- | --- |\n| *a* | <b> |\n"; sb.String() != want {
		t.Errorf("got %q, want %q", sb.String(), want)
	}
}

// The time inline Markdown takes grows with the text, whatever it holds. The
// race detector makes it 15 to 20 times slower, which says nothing about the
// growth: it gets less text, and the run without it gets all.
func TestMarkdownInlineTime(t *testing.T) {
	size := 4 << 20
	if raceEnabled {
		size = 256 << 10
	}
	for name, piece := range map[string]string{"line ends": "\n", "marks": "*_~`", "tags": "<a", "brackets": "](", "rules": "***\n \n"} {
		b := Block{Kind: KindParagraph, Text: "a" + strings.Repeat(piece, size/len(piece)) + "a"}
		for i := 0; i+16 < len(b.Text); i += 4096 {
			b.Spans = append(b.Spans, Span{Start: i, End: i + 8, Style: StyleBold | StyleItalic | StyleStrike, Href: "u"})
		}
		start := time.Now()
		(&Document{Parts: []Part{{Blocks: []Block{b}}}}).WriteMarkdown(io.Discard, nil)
		if d := time.Since(start); d > 20*time.Second {
			t.Errorf("%s: %v", name, d)
		} else {
			t.Logf("%s: %v", name, d)
		}
	}
}

// -spans is on for Markdown unless it is given, and -spans=false takes the
// escapes away with the formatting.
func TestSpansFlag(t *testing.T) {
	for _, c := range []struct {
		args       string
		json, md   bool
		noEmphasis bool
	}{
		{"", false, true, false},
		{"-spans", true, true, false},
		{"-spans=false", false, false, true},
		{"-emphasis=false", false, true, true},
		{"-spans -emphasis=false", true, true, true},
	} {
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		AddSpansFlag(fs, "in the bodies of messages")
		f := AddRenderFlags(fs)
		if err := fs.Parse(strings.Fields(c.args)); err != nil {
			t.Fatal(err)
		}
		var o RenderOptions
		f.Apply(&o)
		if f.Spans("json") != c.json || f.Spans("text") != c.json || f.Spans("markdown") != c.md || o.NoEmphasis != c.noEmphasis {
			t.Errorf("%q: json %v, markdown %v, NoEmphasis %v", c.args, f.Spans("json"), f.Spans("markdown"), o.NoEmphasis)
		}
	}
}

// In a cell a line end is written "<br>", whose ">" must not end a tag
// that a "<" of the text begins.
func TestMarkdownCellTag(t *testing.T) {
	d := &Document{Parts: []Part{{Blocks: []Block{{Kind: KindTable, Table: &Table{Rows: [][]string{{"un <!Os deux\ntrois"}, {"1 <b"}}}}}}}}
	if got, want := d.Markdown(), "|  |\n| --- |\n| un \\<!Os deux<br>trois |\n| 1 <b |\n"; !strings.HasSuffix(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

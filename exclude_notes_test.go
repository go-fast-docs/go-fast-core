// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"flag"
	"io"
	"slices"
	"strings"
	"testing"
)

func noteDoc() *Document {
	note := func(kind, text string) Block {
		b := Block{Kind: KindNote, Text: text}
		if kind != "" {
			b.Attrs = map[string]string{AttrNoteType: kind}
		}
		return b
	}
	stored := note("", "kept aside")
	stored.Attrs = map[string]string{AttrStored: StoredMarkupComment}
	return &Document{Parts: []Part{{Kind: PartBody, Number: 1, Blocks: []Block{
		{Kind: KindParagraph, Text: "Body"},
		{Kind: KindFootnote, Marker: "1", Text: "foot"},
		note(NoteComment, "remark"), note(NoteDeletion, "gone"), note(NoteSpeaker, "say this"), note("", "plain note"),
		stored,
	}}}}
}

// TestExcludeNotes: which notes each renderer leaves out. Footnotes stay,
// and stored data is Stored's alone.
func TestExcludeNotes(t *testing.T) {
	all := []string{"Body", "foot", "remark", "gone", "say this", "plain note", "kept aside"}
	for _, c := range []struct {
		name string
		opts RenderOptions
		want []string
	}{
		{"default", RenderOptions{}, all[:6]},
		{"all", RenderOptions{ExcludeNotes: true}, all[:2]},
		{"kinds", RenderOptions{ExcludeNoteKinds: []string{NoteComment, NoteDeletion}}, []string{"Body", "foot", "say this", "plain note"}},
		{"all and stored", RenderOptions{ExcludeNotes: true, Stored: true}, []string{"Body", "foot", "kept aside"}},
	} {
		d := noteDoc()
		for format, write := range map[string]func(io.Writer, *RenderOptions) error{"markdown": d.WriteMarkdown, "text": d.WriteText, "html": d.WriteHTML} {
			var sb strings.Builder
			if err := write(&sb, &c.opts); err != nil {
				t.Fatal(err)
			}
			for _, s := range all {
				if got, want := strings.Contains(sb.String(), s), slices.Contains(c.want, s); got != want {
					t.Errorf("%s, %s: %q written: %v, want %v", c.name, format, s, got, want)
				}
			}
		}
		for i := range d.Parts[0].Blocks {
			b := &d.Parts[0].Blocks[i]
			if got, want := c.opts.Writes(&d.Parts[0], b), slices.Contains(c.want, b.Text); got != want {
				t.Errorf("%s: Writes(%q) = %v, want %v", c.name, b.Text, got, want)
			}
		}
	}
}

// TestMarkdownDeletion: the text a tracked change removed is struck out.
func TestMarkdownDeletion(t *testing.T) {
	for _, c := range []struct {
		name, text string
		spans      []Span
		opts       RenderOptions
		want       string
	}{
		{"word", "March", nil, RenderOptions{}, "~~March~~\n"},
		{"lines", "one\ntwo", nil, RenderOptions{}, "~~one~~\n~~two~~\n"},
		{"space at the ends", "in March ", nil, RenderOptions{}, "~~in March~~\n"},
		// Between spaces they open and close nothing.
		{"tildes in it", "a ~~ b", nil, RenderOptions{}, "~~a ~~ b~~\n"},
		{"tildes in a word", "a~~b", nil, RenderOptions{}, "~~a\\~\\~b~~\n"},
		{"bold in it", "in March", []Span{{Start: 3, End: 8, Style: StyleBold}}, RenderOptions{}, "~~in **March**~~\n"},
		{"struck out already", "in March", []Span{{Start: 3, End: 8, Style: StyleStrike}}, RenderOptions{}, "~~in March~~\n"},
		{"no emphasis", "March", nil, RenderOptions{NoEmphasis: true}, "March\n"},
	} {
		b := Block{Kind: KindNote, Text: c.text, Spans: c.spans, Attrs: map[string]string{AttrNoteType: NoteDeletion}}
		d := &Document{Parts: []Part{{Kind: PartBody, Number: 1, Blocks: []Block{b}}}}
		var sb strings.Builder
		if err := d.WriteMarkdown(&sb, &c.opts); err != nil {
			t.Fatal(err)
		}
		if sb.String() != c.want {
			t.Errorf("%s: %q, want %q", c.name, sb.String(), c.want)
		}
		if len(d.Parts[0].Blocks[0].Spans) != len(c.spans) {
			t.Errorf("%s: the document was changed", c.name)
		}
		if got := d.Text(); strings.Contains(got, "~~") != strings.Contains(c.text, "~~") {
			t.Errorf("%s: plain text %q", c.name, got)
		}
	}
	// A comment is not struck out.
	d := &Document{Parts: []Part{{Kind: PartBody, Number: 1, Blocks: []Block{{Kind: KindNote, Text: "why", Attrs: map[string]string{AttrNoteType: NoteComment}}}}}}
	if got := d.Markdown(); got != "why\n" {
		t.Errorf("a comment: %q", got)
	}
}

func TestExcludeNotesFlag(t *testing.T) {
	for _, c := range []struct {
		arg   string
		all   bool
		kinds []string
		err   string
	}{
		{"-exclude-notes", true, nil, ""},
		{"-exclude-notes=all", true, nil, ""},
		{"-exclude-notes=false", false, nil, ""},
		{"-exclude-notes=comment,deletion", false, []string{NoteComment, NoteDeletion}, ""},
		{"-exclude-notes=comment+speaker", false, []string{NoteComment, NoteSpeaker}, ""},
		{"-exclude-notes=macro", false, nil, "deletion"}, // a kind of stored data, not of note
	} {
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		f := AddRenderFlags(fs)
		err := fs.Parse([]string{c.arg})
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: error %v, want the kinds listed", c.arg, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.arg, err)
			continue
		}
		var o RenderOptions
		f.Apply(&o)
		if o.ExcludeNotes != c.all || !slices.Equal(o.ExcludeNoteKinds, c.kinds) || o.Stored || o.StoredKinds != nil {
			t.Errorf("%s: %+v", c.arg, o)
		}
	}
	if !slices.Equal(NoteKindNames(), noteTypeNames) {
		t.Error("NoteKindNames is not the list")
	}
}

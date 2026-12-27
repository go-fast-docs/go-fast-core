// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// RenderFlags are the command-line flags every go-fast command offers for
// RenderOptions, with the same names, values and meaning in each:
//
//	-furniture                  Furniture
//	-stored[=kinds]             Stored, StoredKinds
//	-part-markers               PartMarkers
//	-loc-markers                LocMarkers
//	-exclude-display[=reasons]  ExcludeDisplay
//	-exclude-notes[=kinds]      ExcludeNotes, ExcludeNoteKinds
//	-emphasis[=false]           NoEmphasis (default true)
//	-children[=false|separate]  Children (default true), Separate
//	-fragment                   Fragment
//
// A command defines them with AddRenderFlags and, after parsing, sets its
// RenderOptions with Apply.
type RenderFlags struct {
	fs          *flag.FlagSet
	furniture   bool
	partMarkers bool
	locMarkers  bool
	emphasis    bool
	fragment    bool
	children    childrenFlag
	stored      kindsFlag
	exclude     displayFlag
	notes       kindsFlag
}

// AddRenderFlags defines the shared render flags on fs and returns them.
func AddRenderFlags(fs *flag.FlagSet) *RenderFlags {
	f := &RenderFlags{fs: fs, stored: kindsFlag{names: storedKindNames}, notes: kindsFlag{names: noteTypeNames}}
	fs.BoolVar(&f.furniture, "furniture", false,
		"in Markdown, HTML and text, include running headers and footers")
	fs.Var(&f.stored, "stored",
		"in Markdown, HTML and text, include stored data (data the file keeps but shows nowhere): all of it, or with =kinds only those kinds (such as markup_comment, field_code, macro)")
	fs.BoolVar(&f.partMarkers, "part-markers", false,
		"in Markdown, HTML and text, put a line before each part saying which part it is")
	fs.BoolVar(&f.locMarkers, "loc-markers", false,
		"in Markdown, HTML and text, put a line before each block saying where it is in the source (its part, then page, page label, box, cell range, member, byte offset and length, characters, anchor, as the JSON's loc gives them), so that a chunk keeps its citation; in HTML these are data attributes of the block's element")
	fs.Var(&f.exclude, "exclude-display",
		"in Markdown, HTML and text, leave out what the file declares not displayed: all of it, or with =reasons only those reasons ("+strings.Join(displayNames[:], ", ")+"); JSON always has everything")
	fs.Var(&f.notes, "exclude-notes",
		"in Markdown, HTML and text, leave out the notes: comments, text removed by tracked changes, speaker's notes and the rest, or with =kinds only those kinds (such as comment, deletion, speaker); footnotes stay, and JSON always has everything")
	fs.BoolVar(&f.emphasis, "emphasis", true,
		"in Markdown and HTML, write what is bold, italic, struck out, code, superscript or subscript as such, and in Markdown escape the characters of the text that would be read as markup within a line; -emphasis=false leaves both out and keeps the links")
	fs.BoolVar(&f.fragment, "fragment", false,
		"in HTML, write one <article> to put into another page, not a page of its own")
	f.children.on = true
	fs.Var(&f.children, "children",
		"in Markdown, HTML and text, include embedded documents (attachments, members), each after a line naming it; -children=false leaves them out; -children=separate writes each, in every format, as a document of its own after its parent, its source.origin saying where it stands (Document.Separate)")
	return f
}

// AddUnusedMastersFlag defines -unused-masters on fs, the shared flag of
// the commands that read presentations, and returns its value, for
// Options.UnusedMasters.
func AddUnusedMastersFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("unused-masters", false,
		"in presentations, also read the masters, layouts and master pages that no slide or page uses, into the stored part as stored data of kind master (in Markdown, HTML and text, shown with -stored or -stored=master)")
}

// AddSkipScanImagesFlag defines -skip-scan-images on fs, the flag of
// go-fast-pdf's command, and returns its value, for the field
// SkipScanImages of that library's extractor. It is not in Options: only
// go-fast-pdf has such pages. The command gofast has the flag too, and
// hands it on.
func AddSkipScanImagesFlag(fs *flag.FlagSet) *int {
	return fs.Int("skip-scan-images", 0,
		"with the data of pictures, hold back that of the pictures on scanned pages that hold at least this many characters of text under them, such as 200 (0: hold back none); the pictures are still listed, with no_data. Such text comes from the text recognition of another program and can be wrong, and a figure, an equation or a signature is in the picture alone")
}

// AddSpansFlag defines -spans on fs, the flag every command has for
// Options.Spans. more is what holds for the command's own formats, put
// after the shared words, or "". It returns the flag's value; that for
// Options.Spans is RenderFlags.Spans, which knows whether it was given.
func AddSpansFlag(fs *flag.FlagSet, more string) *bool {
	if more != "" {
		more = "; " + more
	}
	return fs.Bool("spans", false,
		"report bold, italic and the like, and links, as spans"+more+" (in Markdown and HTML, which write them, on unless -spans=false is given)")
}

// Spans returns the value of Options.Spans for a command that writes
// format ("json", "markdown", "html" or "text"), after parsing: that of
// its flag -spans (AddSpansFlag) where it is given, and otherwise whether
// the format is one that writes them, Markdown or HTML.
func (f *RenderFlags) Spans(format string) bool {
	if on, given := f.spansFlag(); given {
		return on
	}
	return format == "markdown" || format == "html"
}

// spansFlag returns the value of -spans, and whether it was given.
func (f *RenderFlags) spansFlag() (on, given bool) {
	f.fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "spans" {
			on, given = fl.Value.String() == "true", true
		}
	})
	return on, given
}

// Apply sets the fields of o that the render flags control, and leaves
// the others.
func (f *RenderFlags) Apply(o *RenderOptions) {
	o.Furniture = f.furniture
	o.Stored = f.stored.all
	o.StoredKinds = slices.Clone(f.stored.kinds)
	o.PartMarkers = f.partMarkers
	o.LocMarkers = f.locMarkers
	// -spans=false asks for a text with no formatting, so none is escaped
	// for either.
	spans, given := f.spansFlag()
	o.Fragment = f.fragment
	o.NoEmphasis = !f.emphasis || given && !spans
	o.ExcludeDisplay = f.exclude.reasons
	o.ExcludeNotes = f.notes.all
	o.ExcludeNoteKinds = slices.Clone(f.notes.kinds)
	o.Children = f.children.on && !f.children.separate
}

// splitNames splits a flag value on "," and "+".
func splitNames(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '+' })
}

// kindsFlag is -stored or -exclude-notes: given alone, =true or =all it
// stands for every kind of stored data or of note, and with =k1,k2 (or
// k1+k2) for the kinds named, which are among names.
type kindsFlag struct {
	all   bool
	kinds []string
	names []string
}

func (s *kindsFlag) IsBoolFlag() bool { return true }

func (s *kindsFlag) String() string {
	if s == nil {
		return ""
	}
	if s.all {
		return "all"
	}
	return strings.Join(s.kinds, ",")
}

func (s *kindsFlag) Set(v string) error {
	switch v {
	case "true", "all":
		s.all, s.kinds = true, nil
		return nil
	case "false", "":
		s.all, s.kinds = false, nil
		return nil
	}
	var kinds []string
	for _, k := range splitNames(v) {
		if !slices.Contains(s.names, k) {
			return fmt.Errorf("unknown kind %q; the kinds are %s", k, strings.Join(s.names, ", "))
		}
		kinds = append(kinds, k)
	}
	if len(kinds) == 0 {
		return fmt.Errorf("no kind in %q; the kinds are %s", v, strings.Join(s.names, ", "))
	}
	s.all, s.kinds = false, kinds
	return nil
}

// displayFlag is -exclude-display: given alone, =true or =all it stands
// for every reason, and with =r1,r2 (or r1+r2) for the reasons named.
type displayFlag struct{ reasons Display }

func (h *displayFlag) IsBoolFlag() bool { return true }

func (h *displayFlag) String() string {
	if h == nil || h.reasons == 0 {
		return ""
	}
	if h.reasons == DisplayAny {
		return "all"
	}
	return h.reasons.String()
}

func (h *displayFlag) Set(v string) error {
	switch v {
	case "true", "all":
		h.reasons = DisplayAny
		return nil
	case "false", "":
		h.reasons = 0
		return nil
	}
	var reasons Display
	for _, name := range splitNames(v) {
		i := slices.Index(displayNames[:], name)
		if i < 0 {
			return fmt.Errorf("unknown reason %q; the reasons are %s", name, strings.Join(displayNames[:], ", "))
		}
		reasons |= 1 << i
	}
	if reasons == 0 {
		return fmt.Errorf("no reason in %q; the reasons are %s", v, strings.Join(displayNames[:], ", "))
	}
	h.reasons = reasons
	return nil
}

// Separate reports whether -children=separate was given: the command
// writes each embedded document as a document of its own
// (Document.Separate), in JSON as in Markdown and text.
func (f *RenderFlags) Separate() bool { return f.children.separate }

// childrenFlag is -children: a boolean, or "separate".
type childrenFlag struct{ on, separate bool }

func (c *childrenFlag) IsBoolFlag() bool { return true }

func (c *childrenFlag) String() string {
	switch {
	case c == nil:
		return ""
	case c.separate:
		return "separate"
	case c.on:
		return "true"
	}
	return "false"
}

func (c *childrenFlag) Set(s string) error {
	if s == "separate" {
		c.on, c.separate = true, true
		return nil
	}
	on, err := strconv.ParseBool(s)
	if err != nil {
		return fmt.Errorf("%q: true, false or separate", s)
	}
	c.on, c.separate = on, false
	return nil
}

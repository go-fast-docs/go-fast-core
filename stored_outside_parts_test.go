// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// The text a multipart message body holds outside its parts, its
// preamble and its epilogue, is stored data, marked outside_parts: it
// validates, Markdown and text leave it out unless asked for by kind or
// with Stored, and JSON keeps it. The notes keep their types and stay
// where they stand, in the message.
func TestStoredOutsideParts(t *testing.T) {
	if !slices.Contains(StoredKindNames(), StoredOutsideParts) {
		t.Fatalf("StoredKindNames lacks %s", StoredOutsideParts)
	}
	if n := StoredKindNames(); n[len(n)-1] != "outside_parts" {
		t.Fatalf("the last kind is %q, want outside_parts", n[len(n)-1])
	}
	const preamble, epilogue = "This is a multi-part message in MIME format.", "After the last part."
	d := New("eml")
	d.Parts = []Part{
		{Kind: PartMessage, Number: 1, Blocks: []Block{
			{Kind: KindNote, Text: preamble, Attrs: map[string]string{AttrNoteType: NoteMIMEPreamble, AttrStored: StoredOutsideParts}},
			{Kind: KindParagraph, Text: "The body."},
			{Kind: KindNote, Text: epilogue, Attrs: map[string]string{AttrNoteType: NoteMIMEEpilogue, AttrStored: StoredOutsideParts}},
			{Kind: KindNote, Text: "HYPERLINK x", Attrs: map[string]string{AttrNoteType: NoteField, AttrStored: StoredFieldCode}},
		}},
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	render := func(opts *RenderOptions) string {
		t.Helper()
		var md, text bytes.Buffer
		if err := d.WriteMarkdown(&md, opts); err != nil {
			t.Fatal(err)
		}
		if err := d.WriteText(&text, opts); err != nil {
			t.Fatal(err)
		}
		return md.String() + "\x00" + text.String()
	}
	// Each count is over the two renderings together.
	check := func(name, got string, body, outside, field int) {
		t.Helper()
		if strings.Count(got, "The body.") != body || strings.Count(got, preamble) != outside ||
			strings.Count(got, epilogue) != outside || strings.Count(got, "HYPERLINK x") != field {
			t.Errorf("%s: %q", name, got)
		}
	}
	check("default", render(nil), 2, 0, 0)
	check("outside_parts", render(&RenderOptions{StoredKinds: []string{StoredOutsideParts}}), 2, 2, 0)
	check("field_code", render(&RenderOptions{StoredKinds: []string{StoredFieldCode}}), 2, 0, 2)
	check("all", render(&RenderOptions{Stored: true}), 2, 2, 2)

	js, err := d.AppendJSON(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(js, []byte(preamble)) || !bytes.Contains(js, []byte(epilogue)) ||
		bytes.Count(js, []byte(`"stored":"outside_parts"`)) != 2 {
		t.Errorf("JSON %s", js)
	}

	// The flag -stored takes the kind by name.
	f := kindsFlag{names: storedKindNames}
	if err := f.Set("outside_parts"); err != nil || f.all || !slices.Equal(f.kinds, []string{StoredOutsideParts}) {
		t.Errorf("-stored=outside_parts: %v, all %v, kinds %q", err, f.all, f.kinds)
	}
}

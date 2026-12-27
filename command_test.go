// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestPointToGofast(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
		hint bool
	}{
		{ErrUnsupported, WarnChildUnsupported, true},
		{ErrMalformed, WarnChildFailed, false},
		{ErrPasswordRequired, WarnChildEncrypted, false},
	} {
		o := &Options{Child: PointToGofast(func(context.Context, string, string, io.ReaderAt, int64, *Options) (*Document, error) {
			return nil, c.err
		})}
		doc := o.ExtractChild(context.Background(), "a.pdf", "application/pdf", strings.NewReader("x"), 1)
		if len(doc.Warnings) != 1 || doc.Warnings[0].Code != c.code || strings.HasSuffix(doc.Warnings[0].Message, "; "+ReadByGofast) != c.hint {
			t.Errorf("%v: %+v", c.err, doc.Warnings)
		}
	}
	o := &Options{Child: PointToGofast(func(context.Context, string, string, io.ReaderAt, int64, *Options) (*Document, error) {
		return New("txt"), nil
	})}
	if doc := o.ExtractChild(context.Background(), "a.txt", "", strings.NewReader("x"), 1); len(doc.Warnings) != 0 {
		t.Errorf("a document read: %+v", doc.Warnings)
	}
}

func TestRemarks(t *testing.T) {
	if got := Remarks(nil); got != "" {
		t.Errorf("none: %q", got)
	}
	ws := []Warning{
		{Severity: SeverityError, Code: "limit.exceeded"},
		{Severity: SeverityWarning, Code: "child.unsupported"},
		{Severity: SeverityError, Code: "child.failed"},
		{Severity: SeverityError, Code: "limit.exceeded"},
		{Severity: SeverityInfo, Code: "text.encoding_detected"},
		{Severity: SeverityError, Code: "limit.exceeded"},
	}
	if got, want := Remarks(ws), "warnings: child.failed, limit.exceeded (3); part of the file was cut or left out at a limit"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := Remarks(ws[1:2]); got != "" {
		t.Errorf("no error: %q", got)
	}
	d := New("txt")
	d.Warnings = ws[:2]
	d.Parts = []Part{{Warnings: ws[2:]}}
	if got, want := d.Remarks(), "warnings: child.failed, limit.exceeded (3); part of the file was cut or left out at a limit"; got != want {
		t.Errorf("Document.Remarks: got %q, want %q", got, want)
	}
}

// Where a limit was reached the remark says so in plain words, and which
// of the command's options raises it: one named in the message of a
// warning, at any depth, and none that the command does not have.
func TestRemarksNameTheOption(t *testing.T) {
	const text, decoded, cells = "-max-text-bytes", "-max-decoded-bytes", "-max-cells=Extractor.MaxCells"
	cut := func(message string) Warning {
		return Warning{Severity: SeverityError, Code: WarnLimitExceeded, Message: message}
	}
	fixed := cut("names longer than 1024 bytes are cut there (1 name)")
	// Two limits of one name: how deeply embedded documents are followed,
	// and how deeply go-fast-html lets elements nest.
	follow := cut("the limit on how deep embedded documents go (Limits.MaxDepth, 4) was reached; this document was not read")
	nest := cut("elements are nested deeper than the limit (Extractor.MaxDepth, 512)")
	const plain = "; part of the file was cut or left out at a limit"
	for _, c := range []struct {
		warnings []Warning
		options  []string
		want     string
	}{
		{[]Warning{cut(TextLimitMessage("the page is cut off there"))}, []string{decoded, text}, "warnings: limit.exceeded" + plain + ": raise -max-text-bytes to read more of it"},
		{[]Warning{cut(TextLimitMessage("")), fixed, cut(TextLimitMessage("")), cut(DecodeLimitMessage(""))}, []string{text, decoded},
			"warnings: limit.exceeded (4)" + plain + ": raise -max-decoded-bytes and -max-text-bytes to read more of it"},
		{[]Warning{cut("the limit on table cells (Extractor.MaxCells, 20 cells) was reached")}, []string{text, cells}, "warnings: limit.exceeded" + plain + ": raise -max-cells to read more of it"},
		{[]Warning{follow}, []string{"-max-depth"}, "warnings: limit.exceeded" + plain + ": raise -max-depth to read more of it"},
		{[]Warning{nest}, []string{"-max-depth"}, "warnings: limit.exceeded" + plain},
		{[]Warning{nest}, []string{"-max-depth=Extractor.MaxDepth"}, "warnings: limit.exceeded" + plain + ": raise -max-depth to read more of it"},
		{[]Warning{follow}, []string{"-max-depth=Extractor.MaxDepth"}, "warnings: limit.exceeded" + plain},
		{[]Warning{fixed}, []string{text, decoded, cells}, "warnings: limit.exceeded" + plain},
		{[]Warning{cut(TextLimitMessage(""))}, nil, "warnings: limit.exceeded" + plain},
		{[]Warning{{Severity: SeverityError, Code: WarnChildFailed, Message: TextLimitMessage("")}}, []string{text}, "warnings: child.failed"},
	} {
		if got := Remarks(c.warnings, c.options...); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
		child := New("txt")
		child.Parts = []Part{{Warnings: c.warnings}}
		d := New("txt")
		d.Children = []*Document{child}
		if got := d.Remarks(c.options...); got != c.want {
			t.Errorf("of a child: got  %q\nwant %q", got, c.want)
		}
	}
}

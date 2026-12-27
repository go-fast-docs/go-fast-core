// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// ReadByGofast ends the message of an embedded file a library's command
// does not read: the umbrella command reads every format of the series.
// A library's command reads its own formats, and those of the extractors
// it imports one way; routing between formats is gofast's
// (docs/conventions.md, Dependencies).
const ReadByGofast = "the command gofast of github.com/go-fast-docs/go-fast reads embedded files of every go-fast format"

// PointToGofast returns child with the message of every embedded file it
// refuses with ErrUnsupported (listed with WarnChildUnsupported by
// ExtractChild) ending "; " and ReadByGofast. Other errors and documents
// are returned as child gives them. A command sets its Options.Child to
// PointToGofast of its own dispatcher.
func PointToGofast(child ChildFunc) ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *Options) (*Document, error) {
		doc, err := child(ctx, name, mime, r, size, opts)
		if errors.Is(err, ErrUnsupported) {
			err = fmt.Errorf("%w; %s", err, ReadByGofast)
		}
		return doc, err
	}
}

// Remarks sums up what the document's warnings, its own, its parts' and
// those of its children at any depth (ExtractChild gives a child that
// failed a warning of its own: child.failed, child.encrypted), say that a
// person running a command would want to know without reading the JSON:
// the codes of the warnings of severity error, sorted, each followed by
// its count when it occurs more than once: "warnings: child.failed,
// limit.exceeded (3)". It is empty when there are none. A command writes
// it on standard error after the file's name. Children nested more than
// 64 deep are not counted, as the renderers do not write them.
//
// Where limit.exceeded is among them it goes on in plain words: "; part
// of the file was cut or left out at a limit", and, when options raise a
// limit that was reached, ": raise -max-text-bytes to read more of it".
// options are the command's options that set a limit. The message of a
// warning that a limit gives names the field that sets it, as
// TextLimitMessage does, and that is how the option is found: an option
// is taken to set the field of Limits it is named after, -max-text-bytes
// Limits.MaxTextBytes, and one that sets another field says which after
// an equals sign: "-max-depth=Extractor.MaxDepth" in a command whose
// option is how deeply elements may nest, not Limits.MaxDepth.
func (d *Document) Remarks(options ...string) string {
	r := remarks{counts: map[string]int{}, options: options}
	r.document(d, 0)
	return r.String()
}

// Remarks is Document.Remarks for warnings a command gathered itself, as
// one that writes a document a part at a time does. It counts the
// warnings given and no others: such a command adds those of the
// children it writes, at any depth, as Document.Remarks counts them.
func Remarks(warnings []Warning, options ...string) string {
	r := remarks{counts: map[string]int{}, options: options}
	for _, w := range warnings {
		r.add(w)
	}
	return r.String()
}

// remarks gathers what Remarks says.
type remarks struct {
	counts  map[string]int // the warnings of severity error, by code
	options []string       // the command's options that set a limit
	raise   []string       // those whose limit was reached
}

func (r *remarks) add(w Warning) {
	if w.Severity != SeverityError {
		return
	}
	r.counts[w.Code]++
	if w.Code != WarnLimitExceeded {
		return
	}
	for _, o := range r.options {
		if name, ok := namesLimit(w.Message, o); ok && !slices.Contains(r.raise, name) {
			r.raise = append(r.raise, name)
		}
	}
}

// document adds the warnings of d and of its children, at depth.
func (r *remarks) document(d *Document, depth int) {
	for _, w := range d.AllWarnings() {
		r.add(w)
	}
	if depth >= maxRenderDepth {
		return
	}
	for _, c := range d.Children {
		if c != nil {
			r.document(c, depth+1)
		}
	}
}

// namesLimit reports whether message names the field that option sets,
// as "(Limits.MaxTextBytes)" does for -max-text-bytes, and returns the
// option without the field it may be given with.
func namesLimit(message, option string) (name string, ok bool) {
	name, field, given := strings.Cut(option, "=")
	if !given {
		field = "Limits."
		for word := range strings.SplitSeq(strings.TrimLeft(name, "-"), "-") {
			if word != "" {
				field += strings.ToUpper(word[:1]) + word[1:]
			}
		}
	}
	return name, strings.Contains(message, "("+field+")") || strings.Contains(message, "("+field+",")
}

func (r *remarks) String() string {
	if len(r.counts) == 0 {
		return ""
	}
	codes := make([]string, 0, len(r.counts))
	for code := range r.counts {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	for i, code := range codes {
		if n := r.counts[code]; n > 1 {
			codes[i] = fmt.Sprintf("%s (%d)", code, n)
		}
	}
	s := "warnings: " + strings.Join(codes, ", ")
	if r.counts[WarnLimitExceeded] == 0 {
		return s
	}
	s += "; part of the file was cut or left out at a limit"
	if len(r.raise) > 0 {
		slices.Sort(r.raise)
		s += ": raise " + strings.Join(r.raise, " and ") + " to read more of it"
	}
	return s
}

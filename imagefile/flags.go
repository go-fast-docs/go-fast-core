// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package imagefile

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Flags are the command-line flags for the pictures of documents, with
// the same names, values and meaning in every go-fast command whose
// formats have pictures:
//
//	-images      meta, data, files or none
//	-images-dir  the folder of -images files
//
// A command defines them with AddFlags and, after parsing, asks Output
// for what they mean for what it writes.
type Flags struct {
	images, dir string
	fs          *flag.FlagSet
}

// AddFlags defines the flags on fs. more is what holds for the pictures
// of the command's own formats, put after the shared words, or "".
func AddFlags(fs *flag.FlagSet, more string) *Flags {
	if more != "" {
		more = "; " + more
	}
	f := &Flags{fs: fs}
	fs.StringVar(&f.images, "images", "meta",
		"pictures: meta (a block for each, with its place, size and alternative text), data (their bytes too, in JSON), files (saved to files, which Markdown, HTML and JSON link to) or none (no block for a picture; its alternative text is kept as a note)"+more)
	fs.StringVar(&f.dir, "images-dir", "",
		"the folder pictures are saved to, which stands for -images files; without it, one beside the output: report.images for -o report.md. A picture has one file, named after its content, and no file there is ever replaced")
	return f
}

// Target is what a command writes to.
type Target struct {
	Format string // json, markdown, html or text
	File   string // the file every document goes to; "" for standard output, or with Dir
	Dir    string // the directory each document goes to a file of its own in; "" without one
}

// Output returns the value of Options.Images, and what saves the pictures:
// nil, whose Save does nothing, where nothing is to be done with them. An error is one of
// usage, said in the words of the flags. render, the command's other
// flags, says which pictures the documents written show: no others are
// saved.
func (f *Flags) Output(out Target, render *gofastcore.RenderFlags) (gofastcore.ImageMode, *Saver, error) {
	given := false
	f.fs.Visit(func(fl *flag.Flag) { given = given || fl.Name == "images" })
	images := f.images
	if f.dir != "" && !given {
		images = "files"
	}
	mode := gofastcore.ImagesData
	switch images {
	case "none":
		mode = gofastcore.ImagesNone
	case "meta":
		mode = gofastcore.ImagesMeta
	case "data", "files":
	default:
		return 0, nil, fmt.Errorf("unknown value %q for -images: none, meta, data or files", images)
	}
	if images != "files" {
		if f.dir != "" {
			return 0, nil, fmt.Errorf("-images-dir is for -images files, not %s", images)
		}
		if images == "data" && out.Format == "html" {
			return mode, &Saver{}, nil // the pictures are in the page
		}
		return mode, nil, nil
	}
	if out.Format == "text" {
		return 0, nil, errors.New("-images files: text shows no pictures; use -format markdown, html or json")
	}
	dir := f.dir
	switch {
	case dir != "":
	case out.Dir != "":
		dir = filepath.Join(out.Dir, "images")
	case out.File != "":
		dir = strings.TrimSuffix(out.File, filepath.Ext(out.File)) + ".images"
	default:
		return 0, nil, errors.New("-images files: say where with -images-dir; without it, the output has to go to a file")
	}
	folder, err := New(dir)
	if err != nil {
		return 0, nil, fmt.Errorf("the folder for pictures: %w", err)
	}
	s := &Saver{folder: folder, each: out.Dir != ""}
	if out.Format == "markdown" || out.Format == "html" {
		var o gofastcore.RenderOptions
		render.Apply(&o)
		s.o = Options{Want: o.Writes, NoChildren: !o.Children && !render.Separate(), Drawings: out.Format == "html"}
	}
	if !s.each {
		from := ""
		if out.File != "" {
			from = filepath.Dir(out.File)
		}
		if s.o.Link, err = folder.Link(from); err != nil {
			return 0, nil, fmt.Errorf("the folder for pictures: %w", err)
		}
	}
	return mode, s, nil
}

// Saver saves the pictures of the documents a command writes. It is safe
// for concurrent use. A nil Saver saves none and changes nothing. One for a
// web page that has its pictures in it saves none either: it makes the
// drawings of Windows SVG (Drawings).
type Saver struct {
	folder *Folder // nil where the pictures are in the page
	o      Options
	each   bool // each document has a file of its own
}

// Save saves the pictures of d, which the command writes to file: a name
// needed only where each document has a file of its own (Target.Dir). Call
// it before anything waits with the document in memory, and before d is
// written: a run cut short then leaves no link to a picture that is not
// there. If it fails, d is not to be written.
func (s *Saver) Save(d *gofastcore.Document, file string) error {
	if s == nil {
		return nil
	}
	p, err := s.Document(file)
	if err == nil {
		err = p.Save(d)
	}
	if err != nil {
		return fmt.Errorf("a picture cannot be saved: %w", err)
	}
	return nil
}

// Document returns the Pictures of a document read and written a part at
// a time, which Save is for one that is held whole.
func (s *Saver) Document(file string) (*Pictures, error) {
	if s.folder == nil {
		return &Pictures{drawings: &Drawings{}}, nil
	}
	o := s.o
	if s.each {
		var err error
		if o.Link, err = s.folder.Link(filepath.Dir(file)); err != nil {
			return nil, err
		}
	}
	return s.folder.Document(o), nil
}

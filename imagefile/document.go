// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package imagefile

import (
	"net/url"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Options says which pictures of a document are saved and how it links to
// them.
type Options struct {
	// Link is what stands before a file's name in the address the
	// document gets (Folder.Link).
	Link string
	// Want chooses the blocks whose picture is saved; nil is every one.
	Want func(*gofastcore.Part, *gofastcore.Block) bool
	// NoChildren saves none of the pictures of embedded documents.
	NoChildren bool
	// Drawings saves a drawing of Windows (a WMF or EMF file) as SVG too,
	// for a web page, as browsers show only that: the block gets the
	// address and the media type of the SVG, and leads to the file as it is
	// stored (Image.Href) where it leads nowhere else.
	Drawings bool
}

// Pictures saves the pictures of one document, read whole or a part at a
// time: it gives each its address (Image.Src) in place of its bytes
// (Image.Data), and takes the bytes of those not wanted away. It is not
// safe for concurrent use; several may save to one Folder at once.
type Pictures struct {
	folder *Folder
	o      Options
	seen   map[string]*picture // by Image.ID
	in     *Pictures           // those of the document this one is in
	depth  int
	// drawings is set where nothing is saved, but the drawings of Windows
	// are made SVG (Saver).
	drawings *Drawings
}

// picture is one that a document has under an ID: its bytes until it is
// saved, then its address.
type picture struct {
	data []byte
	src  string
	svg  string // the address of the drawing as SVG, if there is one
}

// Document returns the Pictures of a document.
func (f *Folder) Document(o Options) *Pictures {
	return &Pictures{folder: f, o: o, seen: map[string]*picture{}}
}

// Save saves the pictures of d, its embedded documents' included.
func (p *Pictures) Save(d *gofastcore.Document) error {
	for i := range d.Parts {
		if err := p.Part(&d.Parts[i]); err != nil {
			return err
		}
	}
	return p.Children(d.Children)
}

// Part saves the pictures of a part. The parts are given in the
// document's order: the bytes of a picture shown more than once come with
// the first block that shows it. If that one is not wanted they are kept
// for one that is.
func (p *Pictures) Part(part *gofastcore.Part) error {
	if p.drawings != nil {
		p.drawings.Part(part)
		return nil
	}
	for i := range part.Blocks {
		b := &part.Blocks[i]
		im := b.Image
		if im == nil {
			continue
		}
		pic := &picture{data: im.Data}
		if im.ID != "" {
			if s := p.seen[im.ID]; s != nil && (len(im.Data) == 0 || s.src != "") {
				pic = s
			} else {
				p.seen[im.ID] = pic
			}
		}
		im.Data = nil
		if pic.src == "" && len(pic.data) > 0 && (p.o.Want == nil || p.o.Want(part, b)) {
			name, err := p.folder.Save(pic.data)
			if err != nil {
				return err
			}
			if p.o.Drawings {
				if svg := drawing(pic.data); svg != nil {
					drawn, err := p.folder.Save(svg)
					if err != nil {
						return err
					}
					pic.svg = p.o.Link + drawn
				}
			}
			pic.src, pic.data = p.o.Link+name, nil
		}
		if pic.svg != "" {
			if im.Src, im.MIME = pic.svg, svgType; im.Href == "" {
				im.Href = pic.src
			}
		} else if pic.src != "" {
			im.Src = pic.src
		} else if src := p.attached(im.ID); src != "" {
			im.Src = src
		}
	}
	return nil
}

// attached returns the address of the picture that a cid: address in an
// embedded document refers to: one attached to the message the document is
// in, its own or, for the HTML in the RTF body of an Outlook message, that
// further out. The address may have percent escapes (RFC 2392), which the
// ID of the attached picture has not. So has an ID made of a hash, which
// go-fast-email gives a picture whose address another one has.
func (p *Pictures) attached(id string) string {
	const scheme = "cid:"
	var names []string
	switch {
	case p.in == nil:
		return ""
	case strings.HasPrefix(id, "sha256-"), strings.HasPrefix(id, "sha256:"):
		names = []string{id}
	case len(id) >= len(scheme) && strings.EqualFold(id[:len(scheme)], scheme):
		names = []string{scheme + id[len(scheme):]}
		if u, err := url.PathUnescape(names[0]); err == nil && u != names[0] {
			names = append(names, u)
		}
	}
	for q := p.in; q != nil; q = q.in {
		for _, name := range names {
			if s := q.seen[name]; s != nil && s.src != "" {
				return s.src
			}
		}
	}
	return ""
}

// Children saves the pictures of the documents embedded in the one whose
// parts were given, to 64 levels deep, as the renderers write them.
func (p *Pictures) Children(children []*gofastcore.Document) error {
	if p.drawings != nil {
		p.drawings.Children(children)
		return nil
	}
	if p.depth >= 64 {
		return nil
	}
	for _, d := range children {
		if d == nil {
			continue
		}
		c := &Pictures{folder: p.folder, o: p.o, seen: map[string]*picture{}, in: p, depth: p.depth + 1}
		if p.o.NoChildren {
			c.o.Want = func(*gofastcore.Part, *gofastcore.Block) bool { return false }
		}
		if err := c.Save(d); err != nil {
			return err
		}
	}
	return nil
}

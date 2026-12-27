// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package imagefile

import (
	"context"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/metafile"
)

const svgType = "image/svg+xml"

// drawing returns a drawing of Windows as SVG, nil for any other bytes and
// for one that cannot be written so.
func drawing(data []byte) []byte {
	svg, _, err := metafile.SVG(context.Background(), data)
	if err != nil {
		return nil
	}
	return svg
}

// Drawings makes the drawings of Windows (WMF and EMF files) that a document
// holds as bytes (Image.Data) SVG, for a web page that has its pictures in
// it: browsers show only that. The bytes and the media type of the picture
// then are those of the SVG, its ID stays. One that cannot be written so
// stays as it is. Options.Drawings does the same for pictures that are saved.
//
// It is for one document, read whole or a part at a time, and is not safe
// for concurrent use. The zero value is ready.
type Drawings struct {
	drawn map[string]bool // whether the picture of an Image.ID is SVG now
	depth int
}

// Document does it for all of d, its embedded documents included.
func (g *Drawings) Document(d *gofastcore.Document) {
	for i := range d.Parts {
		g.Part(&d.Parts[i])
	}
	g.Children(d.Children)
}

// Part does it for a part. The parts are given in the document's order: the
// bytes of a picture shown more than once come with the first block.
func (g *Drawings) Part(part *gofastcore.Part) {
	for i := range part.Blocks {
		im := part.Blocks[i].Image
		if im == nil {
			continue
		}
		if len(im.Data) == 0 {
			if g.drawn[im.ID] {
				im.MIME = svgType
			}
			continue
		}
		svg := drawing(im.Data)
		if svg != nil {
			im.Data, im.MIME = svg, svgType
		}
		if im.ID != "" {
			if g.drawn == nil {
				g.drawn = map[string]bool{}
			}
			g.drawn[im.ID] = svg != nil
		}
	}
}

// Children does it for the documents embedded in the one whose parts were
// given, to 64 levels deep, as the renderers write them.
func (g *Drawings) Children(children []*gofastcore.Document) {
	if g.depth >= 64 {
		return
	}
	for _, d := range children {
		if d != nil {
			(&Drawings{depth: g.depth + 1}).Document(d)
		}
	}
}

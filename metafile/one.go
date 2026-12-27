// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"

	"github.com/go-fast-docs/go-fast-core/picture"
)

// Bounds on what is kept to decide whether a metafile is one picture. Past
// either it is a drawing.
const (
	maxPieces = 1024 // the strips that a bitmap is cut into
	maxShapes = 64   // the shapes around it
)

// one decides whether a metafile paints one bitmap and nothing else that
// is seen. It is a painter.
type one struct {
	pieces []bitmap
	shapes []placed
	not    bool // a drawing, whatever comes
}

type placed struct {
	shape
	before bool // before the first bitmap
}

func (o *one) shape(s shape) {
	if len(o.shapes) == maxShapes {
		o.not = true
	}
	if !o.not {
		o.shapes = append(o.shapes, placed{s, len(o.pieces) == 0})
	}
}

func (o *one) bitmap(b *bitmap) {
	if len(o.pieces) == maxPieces || !b.known || b.askew || b.hidden || b.rop == blends {
		o.not = true
	}
	if !o.not {
		o.pieces = append(o.pieces, *b)
	}
}

// text makes the metafile a drawing, but for text in a path: that is seen
// where the path is painted, which comes as a shape.
func (o *one) text(r *run) { o.not = o.not || !r.path && !r.blank() }

// What is as good as at the same place, in parts of the metafile.
const (
	near = 0.004 // the edges of two strips
	same = 0.015 // a ground and the edges of the bitmap on it
	rim  = 0.03  // a frame around it, and how far from its edge a line is
	thin = 0.02  // a line at its edge
)

// Picture is the one bitmap that a metafile paints: one, the strips it was
// cut into, or colours and their mask. It is told from the records alone,
// and holds no bytes of the file.
type Picture struct {
	pieces []bitmap
	// at is the place of each piece in the picture, in pixels.
	at            []image.Point
	width, height int
	// where is the place of the picture in parts of the metafile.
	where box
}

// picture returns the picture of a metafile with the box whole, nil where
// it is none.
//
// It is one where nothing is painted but the bitmap, seen whole and
// neither askew nor mixed with what is behind it, and beside it no more
// than a ground of one colour under it, which can reach past it and is
// left out, a frame around it or thin lines at its edges. So are two
// bitmaps of one size at one place, of which one says where the other
// paints, and strips that lie edge to edge.
func (o *one) picture(whole box) *Picture {
	if o.not || len(o.pieces) == 0 {
		return nil
	}
	p := &Picture{pieces: o.pieces, where: nowhere}
	if !whole.real() {
		for i := range p.pieces {
			p.where = p.where.union(p.pieces[i].where)
		}
		whole, p.where = p.where, nowhere
	}
	if !whole.real() {
		return nil
	}
	for i := range p.pieces {
		b := &p.pieces[i]
		b.where = b.where.in(whole)
		p.where = p.where.union(b.where)
	}
	if !p.where.real() || !p.single() && !p.masked() && !p.strips() || !p.within() {
		return nil
	}
	ground := int64(0xFFFFFF)
	for _, s := range o.shapes {
		at := s.where.in(whole)
		if at.x1 <= 0 || at.y1 <= 0 || at.x0 >= 1 || at.y0 >= 1 {
			continue // it is not seen
		}
		switch {
		case s.before && s.rect && at.covers(p.where, same) && s.fills && s.colour != none:
			ground = s.colour
		case s.rect && !s.fills && at.covers(p.where, rim):
		case min(at.w(), at.h()) < thin && p.atEdge(at):
		default:
			return nil
		}
	}
	if p.pieces[0].rop != srcCopy && ground != 0xFFFFFF {
		return nil // it is mixed with the colour behind it
	}
	return p
}

// within reports whether the metafile shows a pixel of the picture or more:
// what is beside its box is not seen.
func (p *Picture) within() bool {
	b := p.where.meet(box{0, 0, 1, 1})
	return b.w()*float64(p.width) >= p.where.w() && b.h()*float64(p.height) >= p.where.h()
}

// atEdge reports whether b lies along an edge of the picture: within the
// rim of it, inside or outside.
func (p *Picture) atEdge(b box) bool {
	w, h := rim*p.where.w(), rim*p.where.h()
	around := box{p.where.x0 - w, p.where.y0 - h, p.where.x1 + w, p.where.y1 + h}
	return around.covers(b, 0) && (b.x1 <= p.where.x0+w || b.x0 >= p.where.x1-w || b.y1 <= p.where.y0+h || b.y0 >= p.where.y1-h)
}

// single reports whether the picture is one bitmap, or several of one size
// at one place of which the last covers the others.
func (p *Picture) single() bool {
	last := &p.pieces[len(p.pieces)-1]
	if last.alpha && len(p.pieces) > 1 || last.rop != srcCopy && (last.rop != srcAnd || len(p.pieces) > 1) {
		return false
	}
	for i := range p.pieces {
		if b := &p.pieces[i]; !b.where.covers(last.where, same) || !last.where.covers(b.where, same) || b.w != last.w || b.h != last.h {
			return false
		}
	}
	from, ok := last.shown()
	if !ok {
		return false
	}
	p.pieces = p.pieces[len(p.pieces)-1:]
	p.at = make([]image.Point, 1)
	p.width, p.height = last.turn.Size(from.Dx(), from.Dy())
	return true
}

// masked reports whether the picture is colours and a mask: the mask makes
// the ground white or black where the colours are to be, or everywhere
// else, and the colours are laid over it by AND, OR or XOR. On white paper
// both together give the picture.
func (p *Picture) masked() bool {
	if len(p.pieces) != 2 {
		return false
	}
	a, b := &p.pieces[0], &p.pieces[1]
	switch [2]uint32{a.rop, b.rop} {
	case [2]uint32{srcPaint, srcAnd}, [2]uint32{srcAnd, srcPaint}, [2]uint32{srcAnd, srcInvert}, [2]uint32{srcPaint, srcInvert}:
	default:
		return false
	}
	ra, oka := a.shown()
	rb, okb := b.shown()
	if !oka || !okb || ra.Size() != rb.Size() || a.turn != b.turn || !a.where.covers(b.where, same) || !b.where.covers(a.where, same) {
		return false
	}
	p.at = make([]image.Point, 2)
	p.width, p.height = a.turn.Size(ra.Dx(), ra.Dy())
	return true
}

// strips reports whether the pieces lie edge to edge, side by side or one
// under the other, in one scale: programs cut a large bitmap so.
func (p *Picture) strips() bool {
	for i := range p.pieces {
		if b := &p.pieces[i]; b.rop != srcCopy || b.alpha || b.turn&picture.Swap != 0 {
			return false
		}
	}
	return p.row(false) || p.row(true)
}

// row is strips for one direction.
func (p *Picture) row(down bool) bool {
	// What runs along the row, and across it.
	ends := func(b *bitmap) (from, to, low, high float64) {
		if down {
			return b.where.y0, b.where.y1, b.where.x0, b.where.x1
		}
		return b.where.x0, b.where.x1, b.where.y0, b.where.y1
	}
	pieces := slices.Clone(p.pieces)
	slices.SortStableFunc(pieces, func(a, b bitmap) int {
		x, _, _, _ := ends(&a)
		y, _, _, _ := ends(&b)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	})
	at := make([]image.Point, len(pieces))
	var size image.Point
	for i := range pieces {
		b := &pieces[i]
		r, ok := b.shown()
		if !ok {
			return false
		}
		s := r.Size()
		if down {
			s.X, s.Y = s.Y, s.X
		}
		if i > 0 {
			_, end, low, high := ends(&pieces[i-1])
			from, _, l, h := ends(b)
			if math.Abs(from-end) > near || math.Abs(l-low) > near || math.Abs(h-high) > near || s.Y != size.Y {
				return false
			}
		}
		at[i].X = size.X
		// Below what a picture may have, so that no sum runs over.
		if size = image.Pt(size.X+s.X, s.Y); size.X > picture.MaxPixels {
			return false
		}
	}
	// In one scale: each lies where its pixels are in the whole.
	begin, _, _, _ := ends(&pieces[0])
	_, end, _, _ := ends(&pieces[len(pieces)-1])
	scale := (end - begin) / float64(size.X)
	for i := range pieces {
		from, to, _, _ := ends(&pieces[i])
		next := size.X
		if i+1 < len(at) {
			next = at[i+1].X
		}
		if math.Abs(begin+scale*float64(at[i].X)-from) > near || math.Abs(begin+scale*float64(next)-to) > near {
			return false
		}
	}
	if down {
		for i := range at {
			at[i].X, at[i].Y = at[i].Y, at[i].X
		}
		size.X, size.Y = size.Y, size.X
	}
	p.pieces, p.at, p.width, p.height = pieces, at, size.X, size.Y
	return true
}

// Size returns the size of the picture in pixels.
func (p *Picture) Size() (width, height int) { return p.width, p.height }

// Cut returns what is cut off the picture where c is cut off the metafile:
// a document states a crop of the whole drawing, of which the picture can
// be a part.
//
// A side that the document does not cut, and that reaches past the frame of
// the metafile by about a pixel, is not cut: programs often state a frame
// that is a unit short of what is painted, without its last row and column.
func (p *Picture) Cut(c picture.Cut) picture.Cut {
	side := func(cut, before, size float64, pixels int) float64 {
		part := max(cut-before, 0) / size
		if cut == 0 && part*float64(pixels) < 1.1 {
			return 0
		}
		return part
	}
	w, h := p.where.w(), p.where.h()
	return picture.Cut{
		Left: side(c.Left, p.where.x0, w, p.width), Top: side(c.Top, p.where.y0, h, p.height),
		Right: side(c.Right, 1-p.where.x1, w, p.width), Bottom: side(c.Bottom, 1-p.where.y1, h, p.height),
	}
}

// alone returns the one bitmap that is given with its table of colours,
// nil where the picture is made of colours.
func (p *Picture) alone() *bitmap {
	if b := &p.pieces[0]; len(p.pieces) == 1 && b.depth <= 8 {
		return b
	}
	return nil
}

// Cost is what Pixels goes over and takes (picture.Source, which a
// Picture is).
func (p *Picture) Cost() (read, held int64, size int) {
	most := int64(0)
	for i := range p.pieces {
		b := &p.pieces[i]
		read += int64(b.pixels.size() + b.colours.size())
		// Its rows as numbers where it is compressed, and one as colours.
		n := 8 * int64(b.w)
		if b.compression == biRLE8 || b.compression == biRLE4 {
			n += int64(b.w) * int64(b.h)
			read += int64(b.w) * int64(b.h)
		}
		most = max(most, n)
	}
	if size = 4; p.alone() != nil {
		size = 1
	}
	return read, int64(size)*int64(p.width)*int64(p.height) + most, size
}

// Pixels returns the picture. file is the metafile it was found in.
func (p *Picture) Pixels(ctx context.Context, file []byte) (image.Image, error) {
	for i := range p.pieces {
		if b := &p.pieces[i]; b.pixels.to > len(file) || b.colours.to > len(file) {
			return nil, errors.New("another metafile than the one it was found in")
		}
	}
	if b := p.alone(); b != nil {
		return b.numbered(ctx, file)
	}
	out := image.NewRGBA(image.Rect(0, 0, p.width, p.height))
	if p.pieces[0].rop != srcCopy {
		for rest := out.Pix; len(rest) > 0; {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			row := rest[:min(len(rest), 1<<20)]
			for i := range row {
				row[i] = 0xFF // white paper
			}
			rest = rest[len(row):]
		}
	}
	for i := range p.pieces {
		if err := p.pieces[i].onto(ctx, out, p.at[i].X, p.at[i].Y, file); err != nil {
			return nil, err
		}
	}
	return out, nil
}

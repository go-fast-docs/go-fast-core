// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"context"
	"encoding/binary"
	"math"

	"github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-core/symbol"
)

// painter is told what a metafile paints, one thing after another, as its
// records are played. Nothing keeps the things: a file can have millions.
// The one picture (one) and the text (labels) are two of them; one that
// writes the drawing down, as SVG, would be a third.
type painter interface {
	shape(s shape)
	bitmap(b *bitmap)
	text(r *run)
}

// shape is a line or an area that is painted, but for a bitmap.
type shape struct {
	// where is the box it is in, on the device: everywhere where its
	// record does not say.
	where box
	rect  bool // an area along the axes that fills where
	// fills says that it paints inside, colour with what: 0x00BBGGRR
	// ([MS-WMF] 2.2.2.8), or none for a pattern or another operation.
	fills  bool
	colour int64
}

// none is the colour of what is not one colour.
const none = -1

// matrix is a map of the plane as the XForm object of [MS-EMF] 2.2.28: it
// takes (x, y) to (a*x + c*y + e, b*x + d*y + f).
type matrix struct{ a, b, c, d, e, f float64 }

func (m matrix) at(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

// then returns the map that is m and after it n.
func (m matrix) then(n matrix) matrix {
	return matrix{
		m.a*n.a + m.b*n.c, m.a*n.b + m.b*n.d,
		m.c*n.a + m.d*n.c, m.c*n.b + m.d*n.d,
		m.e*n.a + m.f*n.c + n.e, m.e*n.b + m.f*n.d + n.f,
	}
}

// box is a rectangle along the axes of the device, whose y runs down.
type box struct{ x0, y0, x1, y1 float64 }

func (b box) w() float64 { return b.x1 - b.x0 }
func (b box) h() float64 { return b.y1 - b.y0 }

// real reports whether b has a size.
func (b box) real() bool {
	return b.w() > 0 && b.h() > 0 && !math.IsInf(b.w(), 0) && !math.IsInf(b.h(), 0)
}

func (b box) union(c box) box {
	return box{min(b.x0, c.x0), min(b.y0, c.y0), max(b.x1, c.x1), max(b.y1, c.y1)}
}

func (b box) meet(c box) box {
	return box{max(b.x0, c.x0), max(b.y0, c.y0), min(b.x1, c.x1), min(b.y1, c.y1)}
}

// in returns b in parts of the width and the height of c.
func (b box) in(c box) box {
	return box{(b.x0 - c.x0) / c.w(), (b.y0 - c.y0) / c.h(), (b.x1 - c.x0) / c.w(), (b.y1 - c.y0) / c.h()}
}

// covers reports whether c is in b, or past it by no more than off.
func (b box) covers(c box, off float64) bool {
	return b.x0 <= c.x0+off && b.y0 <= c.y0+off && b.x1 >= c.x1-off && b.y1 >= c.y1-off
}

var (
	nowhere    = box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	everywhere = box{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}
)

// add makes b reach to a point.
func (b *box) add(x, y float64) {
	b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x), max(b.y1, y)
}

// object is what a record creates and another selects: of a pen and a
// brush whether it paints, and the colour of a brush.
type object struct {
	kind   kind
	null   bool
	colour int64
	font   font
	// line is how a pen draws, or of what colour a hatch is, and hatch the
	// pattern of a brush of one colour, from 1: for a drawing that is
	// written down (sketch).
	line  line
	hatch int
	// colours are the entries of a palette, of 4 bytes each, and area the
	// Region object of a WMF file.
	colours, area []byte
}

type kind uint8

const (
	other kind = iota
	pen
	brush
	lettering
	region
	freed // no object
)

// Values of the fields that say whether something is painted.
const (
	penStyles = 0x0F // [MS-WMF] 2.1.1.23: the bits that are the style
	penNull   = 5
	brushNull = 1    // [MS-WMF] 2.1.1.4
	r2NOP     = 0x0B // [MS-WMF] 2.1.1.2: the device stays as it is
)

// solid returns the colour of a brush of a style, none where it has a
// pattern.
func solid(style int, colour uint32) int64 {
	if style != 0 {
		return none
	}
	return int64(colour & 0xFFFFFF)
}

// font is what matters here of the Font object of [MS-WMF] 2.2.1.2 and the
// LogFont object of [MS-EMF] 2.2.13.
type font struct {
	// height is that of the cell of a character, or where it is below zero
	// of its letters, in logical units; 0 is a height the player chooses.
	height float64
	// width is the average of its characters, 0 for what goes with height.
	width float64
	// angle is that of the line of text, counterclockwise, in radians.
	angle   float64
	charset int
	symbol  symbol.Font
	looks   looks // for a drawing that is written down
}

// state is the part of the playback device context that says where things
// are painted and whether they are ([MS-WMF] 3.1.5, [MS-EMF] 3.1.1).
type state struct {
	window, view frame
	mode         int    // the mapping mode, [MS-WMF] 2.1.1.16
	world        matrix // of EMF only
	pen, brush   object
	font         font
	align        int   // [MS-WMF] 2.1.2.3
	ground       int64 // the colour behind text and in patterns
	still        bool  // the mix mode leaves the device as it is
	x, y         float64
	// follows says that x, y is where the text before it ended.
	follows bool
	// clip is the box that the clipping region fills, and bitten that
	// parts of it are cut out, or that the box is not known.
	clip   box
	bitten bool
	ways   ways // for a drawing that is written down
}

// frame is the window or the viewport: an origin and extents.
type frame struct{ x, y, w, h float64 }

// player plays the records of a metafile for its painters.
type player struct {
	ctx      context.Context
	painters []painter
	file     []byte // the metafile
	state
	saved []state
	// deeper counts the states that were saved past maxSaved, and lost
	// says that there was one.
	deeper int
	lost   bool
	// perMM is how many units of the device a hundredth of a millimetre
	// has, across and down.
	perMM [2]float64
	// whole is the box of the metafile on the device: empty where it is
	// not known.
	whole box
	// path says that shapes are collected for a path and not painted, and
	// drawn is the path.
	path  bool
	drawn path
	// sketch is told of each record before it is played, where the drawing
	// is written down (SVG).
	sketch *sketch
	// icons counts the comments iconOnly. pictured says that a bitmap was
	// drawn, and texted that there was text before the first.
	icons            int
	pictured, texted bool
	// damaged says that the records end before the metafile does.
	damaged bool
	records int
	// work is how many bytes of records were gone over, looked what it was
	// when the context was last looked at, and stopped that it had ended.
	work, looked int
	stopped      bool
}

// iconOnly is the comment by which OLE says that a metafile it makes is an
// icon with a label: text of 8 bits in a WMF, UTF-16 in an EMF, with the zero
// that ends it. No specification used here has it: it is in 38 of 1,416
// metafiles taken from Office files. 37 are an icon, drawn before its label,
// with the comment once in a WMF and twice in an EMF. The other is the view of
// a document that shows two embedded files as icons.
const iconOnly = "IconOnly\x00"

// isIcon reports whether the metafile is one icon with its label.
func (p *player) isIcon() bool { return p.icons > 0 && p.icons <= 2 && !p.texted }

// path is what BeginPath to EndPath draw: the box of it, and whether it is
// one rectangle. Of text the box is not known.
type path struct {
	where box
	rect  bool
	parts int
}

// maxSaved bounds the states kept for RestoreDC. A record of 8 bytes saves
// one, of some 400 bytes here. Programs save a few; one that is not kept
// is restored as the last that is.
const maxSaved = 512

func newPlayer(ctx context.Context, file []byte, painters ...painter) *player {
	p := &player{ctx: ctx, file: file, painters: painters, perMM: [2]float64{1, 1}}
	p.state = state{
		window: frame{0, 0, 1, 1}, view: frame{0, 0, 1, 1}, mode: 1, world: matrix{a: 1, d: 1},
		pen: object{kind: pen}, brush: object{kind: brush, colour: 0xFFFFFF}, ground: 0xFFFFFF, clip: everywhere,
	}
	return p
}

// lookEvery is how many bytes of records are gone over between two looks at
// the context. One record counts as recordCost bytes beside its own.
const (
	lookEvery  = 1 << 16
	recordCost = 64
)

// next is called for each record, of size bytes, and reports whether the
// context has ended.
func (p *player) next(size int) bool {
	p.records++
	return p.ended(recordCost + size)
}

// ended is told of n more bytes that are gone over, and reports whether the
// context has ended. What goes over a long record calls it on the way too,
// so that the reading ends soon whatever the records hold.
func (p *player) ended(n int) bool {
	if p.work += n; p.work-p.looked >= lookEvery && !p.stopped {
		p.looked, p.stopped = p.work, p.ctx.Err() != nil
	}
	return p.stopped
}

// page returns the map from the page to the device: from the window to
// the viewport, or by the units of the mapping mode ([MS-WMF] 2.1.1.16).
func (p *player) page() matrix {
	sx, sy := 1.0, 1.0
	unit := func(u float64) { sx, sy = u*p.perMM[0], -u*p.perMM[1] }
	switch p.mode {
	case 2: // MM_LOMETRIC, 0.1 mm
		unit(10)
	case 3: // MM_HIMETRIC, 0.01 mm
		unit(1)
	case 4: // MM_LOENGLISH, 0.01 inch
		unit(25.4)
	case 5: // MM_HIENGLISH, 0.001 inch
		unit(2.54)
	case 6: // MM_TWIPS, 1/1440 inch
		unit(2540.0 / 1440)
	case 7, 8: // MM_ISOTROPIC, MM_ANISOTROPIC
		if p.window.w != 0 && p.window.h != 0 && p.view.w != 0 && p.view.h != 0 {
			sx, sy = p.view.w/p.window.w, p.view.h/p.window.h
		}
	}
	return matrix{a: sx, d: sy, e: p.view.x - p.window.x*sx, f: p.view.y - p.window.y*sy}
}

// toDevice returns the map from logical units to the device.
func (p *player) toDevice() matrix { return p.world.then(p.page()) }

// rect returns the box on the device of a rectangle in logical units, and
// whether it is along the axes there.
func (p *player) rect(x0, y0, x1, y1 float64) (box, bool) {
	m := p.toDevice()
	b := nowhere
	for _, c := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		b.add(m.at(c[0], c[1]))
	}
	return b, m.b == 0 && m.c == 0 || m.a == 0 && m.d == 0
}

// draw gives the painters a shape that the pen draws and, where it can be
// filled, the brush fills. A pen and a brush that do nothing paint nothing.
func (p *player) draw(where box, rect, area bool) {
	if p.path {
		p.drawn.where = p.drawn.where.union(where)
		p.drawn.rect = rect && p.drawn.parts == 0
		p.drawn.parts++
		return
	}
	if p.still || p.pen.null && (!area || p.brush.null) {
		return
	}
	s := shape{where: where, rect: rect, colour: none}
	if area && !p.brush.null {
		s.fills, s.colour = true, p.brush.colour
	}
	p.paint(s)
}

func (p *player) paint(s shape) {
	for _, to := range p.painters {
		to.shape(s)
	}
}

// points returns the box on the device of count points from the start of
// b, of two numbers of 2 bytes each or where wide of 4, and whether they
// are the corners of a rectangle along its axes. Where on is set, the
// point where the pen is is the first of them. There are no more than b
// has bytes for.
func (p *player) points(b []byte, count int, wide, on bool) (box, bool) {
	size := 4
	if wide {
		size = 8
	}
	count = max(min(count, len(b)/size), 0)
	m, where := p.toDevice(), nowhere
	var c [5][2]float64
	n := 0
	add := func(x, y float64) {
		x, y = m.at(x, y)
		where.add(x, y)
		if n < len(c) {
			c[n] = [2]float64{x, y}
		}
		n++
	}
	if on {
		add(p.x, p.y)
	}
	for i := range count {
		if i&0xFFF == 0xFFF && p.ended(0x1000*size) {
			break
		}
		add(point(b[i*size:], wide))
	}
	if n == 5 && c[0] == c[4] {
		n = 4
	}
	return where, n == 4 && (c[0][0] == c[1][0] && c[1][1] == c[2][1] && c[2][0] == c[3][0] && c[3][1] == c[0][1] ||
		c[0][1] == c[1][1] && c[1][0] == c[2][0] && c[2][1] == c[3][1] && c[3][0] == c[0][0])
}

// point is a PointS or, where wide, a PointL object ([MS-WMF] 2.2.2.16 and
// 2.2.2.15).
func point(b []byte, wide bool) (x, y float64) {
	if wide {
		return float64(i32(b, 0)), float64(i32(b, 4))
	}
	return float64(i16(b, 0)), float64(i16(b, 2))
}

func (p *player) save() {
	if len(p.saved) == maxSaved {
		p.deeper, p.lost = p.deeper+1, true
		return
	}
	p.saved = append(p.saved, p.state)
}

// restore is RestoreDC: below zero n counts back from the state now, above
// it from the first saved ([MS-WMF] 2.3.5.10; [MS-EMF] 2.3.11.6 has only
// the first).
func (p *player) restore(n int) {
	depth := len(p.saved) + p.deeper
	if n > 0 {
		n -= depth + 1
	}
	if n >= 0 || -n > depth {
		return // there is none
	}
	depth += n // the states that are left
	if depth < len(p.saved) {
		p.state, p.saved, p.deeper = p.saved[depth], p.saved[:depth], 0
		return
	}
	p.state, p.deeper = p.saved[len(p.saved)-1], depth-len(p.saved)
}

// choose selects an object.
func (p *player) choose(o object) {
	switch o.kind {
	case pen:
		p.pen = o
	case brush:
		p.brush = o
	case lettering:
		p.font = o.font
	}
}

// line is LineTo.
func (p *player) line(x, y float64) {
	b, _ := p.rect(p.x, p.y, x, y)
	p.draw(b, false, false)
	p.moveTo(x, y)
}

// pattern is PatBlt: a rectangle painted with the brush, by the raster
// operation rop, whose third byte says what comes of the brush, the bitmap
// and the device ([MS-WMF] 2.1.1.31).
func (p *player) pattern(rop uint32, x, y, w, h float64) {
	b, along := p.rect(x, y, x+w, y+h)
	s := shape{where: b, rect: along, fills: true, colour: none}
	switch byte(rop >> 16) {
	case ropNothing:
		return
	case patCopy:
		if p.brush.null {
			return
		}
		s.colour = p.brush.colour
	case blackness:
		s.colour = 0
	case whiteness:
		s.colour = 0xFFFFFF
	default:
		s.rect = false // it depends on what is there
	}
	p.paint(s)
}

// The raster operations that are told apart, by the third byte of their
// code ([MS-WMF] 2.1.1.31).
const (
	blackness  = 0x00
	srcInvert  = 0x66 // source XOR device
	srcAnd     = 0x88
	ropNothing = 0xAA // the device stays as it is
	srcCopy    = 0xCC
	srcPaint   = 0xEE // source OR device
	patCopy    = 0xF0
	whiteness  = 0xFF
)

// image gives the painters a bitmap that is drawn in a rectangle in
// logical units.
func (p *player) image(b *bitmap, x, y, w, h float64) {
	if b.rop == ropNothing {
		return
	}
	p.pictured = true
	b.where, _ = p.rect(x, y, x+w, y+h)
	m := p.toDevice()
	// Which way its rows and columns run on the device.
	along, down := math.Copysign(1, w)*math.Copysign(1, b.src.w), math.Copysign(1, h)*math.Copysign(1, b.src.h)
	b.turn = picture.Of(m.a*along, m.b*along, m.c*down, m.d*down)
	b.askew = !(m.b == 0 && m.c == 0 || m.a == 0 && m.d == 0)
	// Of each side no more than the part same of its own length.
	dx, dy := same*b.where.w(), same*b.where.h()
	b.hidden = p.bitten || !p.clip.covers(box{b.where.x0 + dx, b.where.y0 + dy, b.where.x1 - dx, b.where.y1 - dy}, 0)
	for _, to := range p.painters {
		to.bitmap(b)
	}
}

// within makes the clipping region what is in b as well, as
// IntersectClipRect does. Where b is not all of what is in, along is not
// set.
func (p *player) within(b box, along bool) {
	p.clip = p.clip.meet(b)
	p.bitten = p.bitten || !along
}

func (p *player) moveTo(x, y float64) { p.x, p.y, p.follows = x, y, false }

var le = binary.LittleEndian

// u16 to f32 read a number at the byte at, 0 where the record ends before
// it does.
func u16(b []byte, at int) int {
	if at < 0 || at+2 > len(b) {
		return 0
	}
	return int(le.Uint16(b[at:]))
}

func i16(b []byte, at int) int { return int(int16(u16(b, at))) }

func u32(b []byte, at int) uint32 {
	if at < 0 || at+4 > len(b) {
		return 0
	}
	return le.Uint32(b[at:])
}

func i32(b []byte, at int) int { return int(int32(u32(b, at))) }

func f32(b []byte, at int) float64 {
	v := float64(math.Float32frombits(u32(b, at)))
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

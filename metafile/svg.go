// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/symbol"
)

// ErrNoDrawing is returned by SVG for a metafile of which it can write
// nothing: one drawn with records of EMF+ alone, or of no size, or that
// draws nothing that SVG says.
var ErrNoDrawing = errors.New("metafile: no drawing that can be written as SVG")

// ErrLarge is returned by SVG for a drawing that takes far more bytes than
// its metafile: no more than 64 KiB and 16 times as many are written, and no
// more than 64 MiB.
var ErrLarge = errors.New("metafile: the drawing is too large")

// SVG returns the drawing of a metafile as an SVG picture. It has the lines, areas, texts and bitmaps of the metafile in the
// order they are painted, with their colours and clipping, and no script and
// no address. The fonts are named, not given.
//
// exact is false where the metafile paints something that is not in it, or
// not as it is painted: a raster operation that depends on what is there, a
// pattern made of a bitmap, a text whose characters are not known.
//
// Its work and its memory are in step with the size of data.
//
// The error is ErrFormat, ErrNoDrawing, ErrLarge or that of ctx.
func SVG(ctx context.Context, data []byte) (svg []byte, exact bool, err error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	most := min(64<<10+16*min(len(data), 4<<20), 64<<20)
	s := &sketch{most: most, room: 4<<20 + 64*int64(len(data)), exact: true, patterns: map[pattern]int{}, clipped: map[clipping]int{},
		png: png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: new(encoders)}}
	p := newPlayer(ctx, data, s)
	p.sketch, s.player = s, p
	switch {
	case isEMF(data):
		if playEMF(p) {
			return nil, false, ErrNoDrawing
		}
	case isWMF(data):
		if u32(data, 0) == placeable {
			s.inch = u16(data, 14)
		}
		playWMF(p)
	default:
		return nil, false, ErrFormat
	}
	switch {
	case ctx.Err() != nil:
		return nil, false, ctx.Err()
	case s.large():
		return nil, false, ErrLarge
	}
	s.flush()
	s.group(0)
	if !p.whole.real() || s.painted == 0 {
		return nil, false, ErrNoDrawing
	}
	w, h := p.whole.w(), p.whole.h()
	scale := s.scale()
	var out bytes.Buffer
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="%s %s %s %s" preserveAspectRatio="none">`,
		num(w*scale), num(h*scale), num(p.whole.x0), num(p.whole.y0), num(w), num(h))
	for _, d := range s.order {
		d.write(&out, s.patterns[d], max(w, h)/100)
	}
	out.WriteString(`<g fill-rule="evenodd" stroke-linecap="round" stroke-linejoin="round">`)
	out.Write(s.out.Bytes())
	out.WriteString("</g></svg>\n")
	if out.Len() > most {
		return nil, false, ErrLarge
	}
	return out.Bytes(), s.exact && !p.damaged && !p.lost, nil
}

// line is how a pen draws: its style ([MS-WMF] 2.1.1.23), its width in
// logical units and its colour, 0x00BBGGRR.
type line struct {
	style  uint32
	width  float64
	colour uint32
}

// looks is what of a font is not needed to know where its text stands.
type looks struct {
	name                      string
	family                    byte // [MS-WMF] 2.1.1.8, in the upper four bits
	weight                    int
	italic, underline, strike bool
}

// ways is the part of the state that says how things are painted.
type ways struct {
	ink       uint32 // the colour of text
	palette   []byte // the entries of the one selected
	clear     bool   // the ground is not painted behind text and hatches
	winding   bool   // an area has all that its outline goes around
	clockwise bool   // the direction of arcs
	clip      int    // the number of the clipping, 0 for none
}

// hatchOf returns the hatch of a brush of the style given, from 1; 0 for
// none ([MS-WMF] 2.1.1.4 and 2.1.1.12).
func hatchOf(style, hatch int) int {
	if style == 2 && hatch >= 0 && hatch <= 5 {
		return hatch + 1
	}
	return 0
}

// pattern is a hatch in a colour, on a ground, none for no ground.
type pattern struct {
	hatch  int
	colour uint32
	ground int64
}

func (d pattern) write(out *bytes.Buffer, id int, size float64) {
	fmt.Fprintf(out, `<pattern id="p%d" width="%[2]s" height="%[2]s" patternUnits="userSpaceOnUse">`, id, num(size))
	if d.ground != none {
		fmt.Fprintf(out, `<path d="M0 0h%[1]sv%[1]sh-%[1]sz" fill="%[2]s"/>`, num(size), hex(uint32(d.ground)))
	}
	lines := [...]string{"M0 .5h1", "M.5 0v1", "M0 0l1 1", "M0 1l1 -1", "M0 .5h1M.5 0v1", "M0 0l1 1M0 1l1 -1"}[d.hatch-1]
	fmt.Fprintf(out, `<path transform="scale(%s)" d="%s" stroke="%s" stroke-width=".12"/></pattern>`, num(size), lines, hex(d.colour))
}

// clipping is a figure that is clipped to, or where out is set clipped off,
// within the clipping of the number in.
type clipping struct {
	figure string
	in     int
	out    bool
}

// sketch writes a drawing down as it is played. Of each record it is told
// first, with the state before it, and makes what the record draws a path
// (figure); then, as a painter, how it is painted.
type sketch struct {
	*player
	out     bytes.Buffer
	most    int
	room    int64 // pixels of bitmaps that may still be written
	png     png.Encoder
	painted int
	inch    int // units to an inch, of a WMF file that says it
	exact   bool

	figure  []byte // what the record draws, in units of the device
	stroked bool   // it is drawn with the pen, not only filled
	fill    string // its colour, where the brush does not say
	outline []byte // the path between BeginPath and EndPath, and after
	endX    float64
	endY    float64           // where the last line of the outline ends
	going   bool              // it can go on from there
	written bool              // the record is written already
	table   map[uint32]object // the objects of an EMF file

	grouped  int // the clipping of the group open
	clips    int
	clipped  map[clipping]int // the numbers of those written
	patterns map[pattern]int
	order    []pattern
	fills    int // gradients

	// held is a path that is only drawn, not filled: one with the same
	// attributes is joined to it.
	held      []byte
	heldAttrs string
}

func (s *sketch) large() bool { return s.out.Len()+len(s.held)+len(s.outline) > s.most }

// scale is how many pixels of the SVG a unit of the device has: as the
// metafile says, or so that the longer side has 800.
func (s *sketch) scale() float64 {
	switch {
	case s.inch > 0:
		return 96 / float64(s.inch)
	case s.table != nil || !s.whole.real():
		return 1
	}
	return 800 / max(s.whole.w(), s.whole.h())
}

// rgb returns the colour of a ColorRef object ([MS-WMF] 2.2.2.8), whose
// highest byte is 1 where it is the number of an entry of the palette.
func (s *sketch) rgb(c uint32) uint32 {
	if c>>24 == 1 {
		if at := 4 * int(c&0xFFFF); at+4 <= len(s.ways.palette) {
			return u32(s.ways.palette, at) & 0xFFFFFF
		}
		s.exact = false
		return 0
	}
	return c & 0xFFFFFF
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

func hex(c uint32) string { return fmt.Sprintf("#%02x%02x%02x", c&0xFF, c>>8&0xFF, c>>16&0xFF) }

// to adds a command of a path and points in logical units, through m.
func (s *sketch) to(command byte, m matrix, points ...float64) {
	s.figure = append(s.figure, command)
	for i := 0; i+1 < len(points); i += 2 {
		x, y := m.at(points[i], points[i+1])
		if i > 0 {
			s.figure = append(s.figure, ' ')
		}
		s.figure = strconv.AppendFloat(s.figure, x, 'g', 6, 64)
		s.figure = append(s.figure, ' ')
		s.figure = strconv.AppendFloat(s.figure, y, 'g', 6, 64)
		s.endX, s.endY = x, y
	}
}

// from begins a figure at x, y, or goes on with that of the outline that
// ended there.
func (s *sketch) from(x, y float64) {
	m := s.toDevice()
	if s.path && s.going && len(s.figure) == 0 {
		if ax, ay := m.at(x, y); ax == s.endX && ay == s.endY {
			return
		}
	}
	s.to('M', m, x, y)
}

func (s *sketch) rectangle(x0, y0, x1, y1 float64) {
	m := s.toDevice()
	s.to('M', m, x0, y0)
	s.to('L', m, x1, y0, x1, y1, x0, y1)
	s.figure = append(s.figure, 'z')
}

// round is the share of a radius at which the middle points of a curve
// lie that stands for a quarter of a circle.
const round = 0.5522847498

func (s *sketch) ellipse(x0, y0, x1, y1 float64) {
	m, cx, cy, rx, ry := s.toDevice(), (x0+x1)/2, (y0+y1)/2, (x1-x0)/2, (y1-y0)/2
	s.to('M', m, cx+rx, cy)
	s.to('C', m, cx+rx, cy+round*ry, cx+round*rx, cy+ry, cx, cy+ry)
	s.to('C', m, cx-round*rx, cy+ry, cx-rx, cy+round*ry, cx-rx, cy)
	s.to('C', m, cx-rx, cy-round*ry, cx-round*rx, cy-ry, cx, cy-ry)
	s.to('C', m, cx+round*rx, cy-ry, cx+rx, cy-round*ry, cx+rx, cy)
	s.figure = append(s.figure, 'z')
}

// rounded is a rectangle whose corners are quarters of an ellipse of the
// size w, h.
func (s *sketch) rounded(x0, y0, x1, y1, w, h float64) {
	m := s.toDevice()
	x0, x1, y0, y1 = min(x0, x1), max(x0, x1), min(y0, y1), max(y0, y1)
	rx, ry := min(math.Abs(w), x1-x0)/2, min(math.Abs(h), y1-y0)/2
	kx, ky := rx*(1-round), ry*(1-round)
	s.to('M', m, x0+rx, y0)
	s.to('L', m, x1-rx, y0)
	s.to('C', m, x1-kx, y0, x1, y0+ky, x1, y0+ry)
	s.to('L', m, x1, y1-ry)
	s.to('C', m, x1, y1-ky, x1-kx, y1, x1-rx, y1)
	s.to('L', m, x0+rx, y1)
	s.to('C', m, x0+kx, y1, x0, y1-ky, x0, y1-ry)
	s.to('L', m, x0, y0+ry)
	s.to('C', m, x0, y0+ky, x0+kx, y0, x0+rx, y0)
	s.figure = append(s.figure, 'z')
}

// The kinds of arcs: the curve alone, going on from the point where the pen
// is, closed by a line, closed over the centre.
const (
	arcOpen = iota
	arcTo
	arcChord
	arcPie
)

// arc is a part of the ellipse in a box, from the direction of one point
// seen from the centre to that of another.
func (s *sketch) arc(kind int, x0, y0, x1, y1, fromX, fromY, toX, toY float64) {
	cx, cy, rx, ry := (x0+x1)/2, (y0+y1)/2, math.Abs(x1-x0)/2, math.Abs(y1-y0)/2
	if rx == 0 || ry == 0 {
		return
	}
	a, b := math.Atan2((fromY-cy)/ry, (fromX-cx)/rx), math.Atan2((toY-cy)/ry, (toX-cx)/rx)
	m := s.toDevice()
	// Counterclockwise as it is seen: against the angles, where y runs down.
	if back := m.a*m.d-m.b*m.c > 0 != s.ways.clockwise; back {
		for b >= a {
			b -= 2 * math.Pi
		}
	} else {
		for b <= a {
			b += 2 * math.Pi
		}
	}
	s.sweep(kind, cx, cy, rx, ry, a, b)
}

func (s *sketch) sweep(kind int, cx, cy, rx, ry, a, b float64) {
	m := s.toDevice()
	sin, cos := math.Sincos(a)
	switch kind {
	case arcTo:
		s.from(s.x, s.y)
		s.to('L', m, cx+rx*cos, cy+ry*sin)
	case arcPie:
		s.to('M', m, cx, cy)
		s.to('L', m, cx+rx*cos, cy+ry*sin)
	default:
		s.to('M', m, cx+rx*cos, cy+ry*sin)
	}
	n := min(max(int(math.Ceil(math.Abs(b-a)/(math.Pi/2))), 1), 8)
	step := (b - a) / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	for range n {
		a += step
		nsin, ncos := math.Sincos(a)
		s.to('C', m, cx+rx*(cos-k*sin), cy+ry*(sin+k*cos), cx+rx*(ncos+k*nsin), cy+ry*(nsin-k*ncos), cx+rx*ncos, cy+ry*nsin)
		sin, cos = nsin, ncos
	}
	if kind == arcChord || kind == arcPie {
		s.figure = append(s.figure, 'z')
	}
}

// lines adds lines or, where bent, curves through count points of b.
func (s *sketch) lines(b []byte, count int, wide, on, bent, closed bool) {
	size := 4
	if wide {
		size = 8
	}
	count = max(min(count, len(b)/size), 0)
	if count == 0 {
		return
	}
	m, i := s.toDevice(), 0
	if on {
		s.from(s.x, s.y)
	} else {
		x, y := point(b, wide)
		s.to('M', m, x, y)
		i = 1
	}
	if bent {
		for ; i+3 <= count; i += 3 {
			x1, y1 := point(b[i*size:], wide)
			x2, y2 := point(b[(i+1)*size:], wide)
			x3, y3 := point(b[(i+2)*size:], wide)
			s.to('C', m, x1, y1, x2, y2, x3, y3)
			if i&0xFFF == 1 && (s.ended(0x1000*size) || len(s.figure) > s.most) {
				return
			}
		}
	} else {
		for ; i < count; i++ {
			x, y := point(b[i*size:], wide)
			s.to('L', m, x, y)
			if i&0xFFF == 0xFFF && (s.ended(0x1000*size) || len(s.figure) > s.most) {
				return
			}
		}
	}
	if closed {
		s.figure = append(s.figure, 'z')
	}
}

// several adds the figures of a record that has more than one: sizes has
// how many points each has, of 4 bytes in EMF and of 2 in WMF.
func (s *sketch) several(sizes []byte, figures int, b []byte, long, wide, closed bool) {
	size, each := 4, 2
	if wide {
		size = 8
	}
	if long {
		each = 4
	}
	for i := 0; i < figures && (i+1)*each <= len(sizes) && !s.ended(each) && len(s.figure) <= s.most; i++ {
		n := u16(sizes, i*each)
		if long {
			n = int(min(u32(sizes, i*each), math.MaxInt32))
		}
		s.lines(b, n, wide, false, false, closed)
		b = b[min(int64(n)*int64(size), int64(len(b))):]
	}
}

// region adds the rectangles of a RegionData object ([MS-EMF] 2.2.24), in
// the units m is for.
func (s *sketch) region(r []byte, m matrix) {
	n := min(int64(u32(r, 8)), int64(len(r)-32)/16)
	for i := range n {
		q := r[32+16*i:]
		x0, y0, x1, y1 := float64(i32(q, 0)), float64(i32(q, 4)), float64(i32(q, 8)), float64(i32(q, 12))
		s.to('M', m, x0, y0)
		s.to('L', m, x1, y0, x1, y1, x0, y1)
		s.figure = append(s.figure, 'z')
		if i&0xFFF == 0xFFF && (s.ended(0x10000) || len(s.figure) > s.most) {
			return
		}
	}
}

// begin is called before each record.
func (s *sketch) begin() {
	s.figure, s.stroked, s.fill, s.written = s.figure[:0], false, "", false
}

// end is called once the figure of a record is made. In a path it is not
// painted, but part of the outline.
func (s *sketch) end() {
	if s.large() {
		s.stopped = true // nothing more is to come of it
	}
	if s.path && len(s.figure) > 0 {
		s.outline = append(s.outline, s.figure...)
		s.going = s.figure[len(s.figure)-1] != 'z'
		s.figure = s.figure[:0]
	}
}

// clipTo makes the clipping the figure, within what it was where within is
// set, or where out is set what is not in the figure.
func (s *sketch) clipTo(within, out bool) {
	key := clipping{string(s.figure), 0, out}
	if within {
		key.in = s.ways.clip
	}
	if n := s.clipped[key]; n != 0 {
		s.ways.clip, s.figure = n, s.figure[:0]
		return
	}
	s.flush()
	s.group(0)
	s.clips++
	s.clipped[key] = s.clips
	fmt.Fprintf(&s.out, `<clipPath id="c%d"`, s.clips)
	if within && s.ways.clip != 0 {
		fmt.Fprintf(&s.out, ` clip-path="url(#c%d)"`, s.ways.clip)
	}
	s.out.WriteString(`><path clip-rule="evenodd" d="`)
	if out {
		s.out.WriteString("M-1e7 -1e7h2e7v2e7h-2e7z")
	}
	if len(s.figure) == 0 && !out {
		s.out.WriteString("M0 0")
	}
	s.out.Write(s.figure)
	s.out.WriteString(`"/></clipPath>`)
	s.ways.clip = s.clips
	s.figure = s.figure[:0]
}

// group has what follows drawn within the clipping of the number given.
func (s *sketch) group(clip int) {
	if s.grouped == clip {
		return
	}
	if s.grouped != 0 {
		s.out.WriteString("</g>")
	}
	if s.grouped = clip; clip != 0 {
		fmt.Fprintf(&s.out, `<g clip-path="url(#c%d)">`, clip)
	}
}

func (s *sketch) flush() {
	if len(s.held) > 0 {
		s.out.WriteString(`<path d="`)
		s.out.Write(s.held)
		s.out.WriteString(`"` + s.heldAttrs + `/>`)
		s.held = s.held[:0]
	}
	s.heldAttrs = ""
}

// put is called before an element is written.
func (s *sketch) put() {
	s.flush()
	s.group(s.ways.clip)
	s.painted++
}

// shape writes the figure of the record that is played.
func (s *sketch) shape(p shape) {
	if s.written {
		return
	}
	if len(s.figure) == 0 {
		s.exact = false
		return
	}
	fill := "none"
	if p.fills {
		switch {
		case s.fill != "":
			fill = s.fill
		case p.colour != none:
			fill = hex(uint32(p.colour))
			if c := s.brush.line.colour; s.brush.colour == p.colour && c>>24 == 1 {
				fill = hex(s.rgb(c))
			}
		case s.brush.hatch > 0:
			d := pattern{s.brush.hatch, s.rgb(s.brush.line.colour), none}
			if !s.ways.clear {
				d.ground = s.ground
			}
			if s.patterns[d] == 0 {
				s.order = append(s.order, d)
				s.patterns[d] = len(s.order)
			}
			fill = fmt.Sprintf("url(#p%d)", s.patterns[d])
		default:
			s.exact = false
			if !s.stroked && s.brush.colour != none {
				return // an operation on what is there
			}
			fill = "#c0c0c0" // a pattern made of a bitmap
		}
	}
	attrs := ` fill="` + fill + `"`
	if p.fills && s.ways.winding {
		attrs += ` fill-rule="nonzero"`
	}
	if s.stroked && !s.pen.null {
		attrs += s.stroke()
	} else if fill == "none" {
		return
	}
	if fill == "none" {
		if attrs == s.heldAttrs && s.grouped == s.ways.clip {
			s.held = append(s.held, s.figure...)
			return
		}
		s.put()
		s.held, s.heldAttrs = append(s.held, s.figure...), attrs
		return
	}
	s.put()
	s.out.WriteString(`<path d="`)
	s.out.Write(s.figure)
	s.out.WriteString(`"` + attrs + `/>`)
}

// stroke returns the attributes of a line of the pen. One that would be
// thinner than a pixel is a pixel wide, whatever the size it is shown in.
func (s *sketch) stroke() string {
	l := s.pen.line
	out := ` stroke="` + hex(s.rgb(l.colour)) + `"`
	m := s.toDevice()
	width := l.width * math.Sqrt(math.Abs(m.a*m.d-m.b*m.c))
	if width*s.scale() <= 1 {
		width = 1
		out += ` vector-effect="non-scaling-stroke"`
	} else {
		out += ` stroke-width="` + num(width) + `"`
	}
	if dashes := [...]string{1: "4 2", 2: "1 2", 3: "4 2 1 2", 4: "4 2 1 2 1 2"}; int(l.style&penStyles) < len(dashes) && l.style&penStyles != 0 {
		out += ` stroke-linecap="butt" stroke-dasharray="`
		for i, f := range strings.Fields(dashes[l.style&penStyles]) {
			if i > 0 {
				out += " "
			}
			n, _ := strconv.ParseFloat(f, 64)
			out += num(n * width)
		}
		return out + `"`
	}
	switch l.style & 0xF00 {
	case 0x100:
		out += ` stroke-linecap="square"`
	case 0x200:
		out += ` stroke-linecap="butt"`
	}
	switch l.style & 0xF000 {
	case 0x1000:
		out += ` stroke-linejoin="bevel"`
	case 0x2000:
		out += ` stroke-linejoin="miter"`
	}
	return out
}

func (s *sketch) text(r *run) {
	if r.unread {
		s.exact = false
		return
	}
	line := strings.TrimRightFunc(r.text, unicode.IsSpace)
	if r.blank() || r.height <= 0 || !finite(r.x, r.y, r.width, r.height) {
		return
	}
	s.put()
	turn := ""
	if r.uy != 0 || r.ux < 0 {
		turn = fmt.Sprintf(` transform="rotate(%s %s %s)"`, num(math.Atan2(r.uy, r.ux)*180/math.Pi), num(r.x), num(r.y))
	}
	if !s.ways.clear && !r.path {
		fmt.Fprintf(&s.out, `<path d="M%s %sh%sv%sh-%[3]sz" fill="%[5]s"%[6]s/>`, num(r.x), num(r.y-0.9*r.height), num(r.width), num(1.15*r.height), hex(uint32(s.ground)), turn)
	}
	f := s.font.looks
	fmt.Fprintf(&s.out, `<text x="%s" y="%s" font-size="%s"`, num(r.x), num(r.y), num(r.height))
	family := strings.Map(func(c rune) rune {
		if c == '\'' || c == '\\' || c < ' ' || c == utf8.RuneError {
			return -1
		}
		return c
	}, strings.TrimPrefix(f.name, "@"))
	kind := "sans-serif"
	switch f.family {
	case 0x10:
		kind = "serif"
	case 0x30:
		kind = "monospace"
	}
	if s.font.symbol != symbol.None {
		family, kind = "", "serif" // its characters have been made those of Unicode
	}
	s.out.WriteString(` font-family="`)
	if family != "" {
		s.out.WriteString("'" + escape(family) + "',")
	}
	s.out.WriteString(kind + `"`)
	if f.weight >= 600 {
		s.out.WriteString(` font-weight="bold"`)
	}
	if f.italic {
		s.out.WriteString(` font-style="italic"`)
	}
	switch {
	case f.underline && f.strike:
		s.out.WriteString(` text-decoration="underline line-through"`)
	case f.underline:
		s.out.WriteString(` text-decoration="underline"`)
	case f.strike:
		s.out.WriteString(` text-decoration="line-through"`)
	}
	ink := s.ways.ink
	if r.path && s.brush.colour != none {
		ink = uint32(s.brush.colour)
	}
	if ink != 0 {
		s.out.WriteString(` fill="` + hex(ink) + `"`)
	}
	width := r.width
	if n := len(r.text) - len(line); n > 0 {
		width *= breadth(line) / breadth(r.text)
	}
	if width > 0 && r.loose == 0 {
		s.out.WriteString(` textLength="` + num(width) + `" lengthAdjust="spacingAndGlyphs"`)
	}
	s.out.WriteString(turn + ` xml:space="preserve">` + escape(line) + `</text>`)
}

func finite(v ...float64) bool {
	for _, v := range v {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// brackets are the characters of Unicode for the codes from U+F8EB that
// package symbol gives to the parts of brackets.
var brackets = [...]rune{
	0x239B, 0x239C, 0x239D, 0x23A1, 0x23A2, 0x23A3, 0x23A7, 0x23A8, 0x23A9, 0x23AA,
	0x23AE, 0x239E, 0x239F, 0x23A0, 0x23A4, 0x23A5, 0x23A6, 0x23AB, 0x23AC, 0x23AD,
}

// escape returns s as the text of an element or an attribute, without the
// characters that XML does not have.
func escape(s string) string {
	var sb strings.Builder
	for _, c := range s {
		switch {
		case c == '&':
			sb.WriteString("&amp;")
		case c == '<':
			sb.WriteString("&lt;")
		case c == '>':
			sb.WriteString("&gt;")
		case c == '"':
			sb.WriteString("&quot;")
		case c == '\t' || c == '\n' || c == '\r':
			sb.WriteByte(' ')
		case c < ' ' || c >= 0xFFFE && c <= 0xFFFF:
		case c >= 0xF8EB && c <= 0xF8FE: // the parts of large brackets of the Symbol font
			sb.WriteRune(brackets[c-0xF8EB])
		default:
			sb.WriteRune(c)
		}
	}
	return sb.String()
}

// bitmap writes a bitmap as a PNG. Those painted with an operation on what
// is there are blended as is right for black and white, which is what
// programs use them for: a mask, and a picture on black.
func (s *sketch) bitmap(p *bitmap) {
	c := *p
	b := &c
	if b.src.from == unsaid {
		// In files, a mask of twice the height of its icon has the mask in
		// the upper half, and 0 as the first row.
		b.src.from = fromTop
	}
	blend := ""
	switch b.rop {
	case srcCopy, srcAnd, srcPaint, srcInvert:
		blend = map[uint32]string{srcAnd: "multiply", srcPaint: "screen", srcInvert: "difference"}[b.rop]
	default:
		s.exact = false
	}
	from, ok := b.shown()
	if !b.known || !ok || b.askew || !b.where.real() {
		s.exact = false
		return
	}
	size := int64(b.w) * int64(b.h)
	if size > s.room {
		s.exact = false
		return
	}
	s.room -= size
	var m image.Image
	var err error
	if b.depth <= 8 {
		m, err = b.numbered(s.ctx, s.file)
	} else {
		w, h := b.turn.Size(from.Dx(), from.Dy())
		out, c := image.NewRGBA(image.Rect(0, 0, w, h)), *b
		c.rop = srcCopy
		err, m = c.onto(s.ctx, out, 0, 0, s.file), out
	}
	if err != nil {
		s.exact = false
		return
	}
	s.put()
	fmt.Fprintf(&s.out, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none"`, num(b.where.x0), num(b.where.y0), num(b.where.w()), num(b.where.h()))
	if blend != "" {
		s.out.WriteString(` style="mix-blend-mode:` + blend + `"`)
	}
	s.out.WriteString(` href="data:image/png;base64,`)
	e := base64.NewEncoder(base64.StdEncoding, &s.out)
	if err := s.png.Encode(e, m); err != nil {
		s.exact = false
	}
	e.Close()
	s.out.WriteString(`"/>`)
}

// encoders keeps the working memory of the PNG writer from one bitmap to the
// next: it is a great deal more than a small bitmap is.
type encoders struct{ kept *png.EncoderBuffer }

func (e *encoders) Get() *png.EncoderBuffer {
	b := e.kept
	e.kept = nil
	return b
}

func (e *encoders) Put(b *png.EncoderBuffer) { e.kept = b }

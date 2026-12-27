// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"fmt"
	"math"
)

// Records that only a drawing that is written down is told of.
const (
	emrSetBkMode       = 0x12
	emrSetPolyFillMode = 0x13
	emrSetTextColor    = 0x18
	emrSetArcDirection = 0x39
	emrCloseFigure     = 0x3D

	metaSetBkMode       = 0x0102
	metaSetPolyFillMode = 0x0106
	metaSetTextColor    = 0x0209
)

// emf makes the figure of a record of an EMF file, before it is played.
func (s *sketch) emf(kind uint32, r []byte) {
	s.begin()
	defer s.end()
	n := func(at int) float64 { return float64(i32(r, at)) }
	s.stroked = true
	switch kind {
	case emrSetBkMode:
		s.ways.clear = i32(r, 8) == 1
	case emrSetPolyFillMode:
		s.ways.winding = i32(r, 8) == 2
	case emrSetTextColor:
		s.ways.ink = s.rgb(u32(r, 8))
	case emrSelectPalette:
		s.ways.palette = s.table[u32(r, 8)].colours
	case emrSetArcDirection:
		s.ways.clockwise = i32(r, 8) == 2

	case emrLineTo:
		s.from(s.x, s.y)
		s.to('L', s.toDevice(), n(8), n(12))
	case emrRectangle:
		s.rectangle(n(8), n(12), n(16), n(20))
	case emrEllipse:
		s.ellipse(n(8), n(12), n(16), n(20))
	case emrRoundRect:
		s.rounded(n(8), n(12), n(16), n(20), n(24), n(28))
	case emrArc, emrChord, emrPie, emrArcTo:
		s.arc(map[uint32]int{emrArc: arcOpen, emrChord: arcChord, emrPie: arcPie, emrArcTo: arcTo}[kind],
			n(8), n(12), n(16), n(20), n(24), n(28), n(32), n(36))
	case emrAngleArc: // Center, Radius, StartAngle, SweepAngle in degrees, counterclockwise
		a, sweep := -f32(r, 20)*math.Pi/180, -f32(r, 24)*math.Pi/180
		s.sweep(arcTo, n(8), n(12), n(16), n(16), a, a+min(max(sweep, -2*math.Pi), 2*math.Pi))
	case emrPolygon, emrPolyline, emrPolyBezier, emrPolyBezierTo, emrPolylineTo,
		emrPolygon16, emrPolyline16, emrPolyBezier16, emrPolyBezierTo16, emrPolylineTo16:
		if len(r) < 28 {
			return
		}
		on := kind == emrPolyBezierTo || kind == emrPolyBezierTo16 || kind == emrPolylineTo || kind == emrPolylineTo16
		bent := kind == emrPolyBezier || kind == emrPolyBezier16 || kind == emrPolyBezierTo || kind == emrPolyBezierTo16
		s.lines(r[28:], i32(r, 24), kind < emrPolyBezier16, on, bent, kind == emrPolygon || kind == emrPolygon16)
	case emrPolyPolygon, emrPolyPolyline, emrPolyPolygon16, emrPolyPolyline16:
		if at := 32 + 4*int64(u32(r, 24)); at <= int64(len(r)) {
			s.several(r[32:at], int(u32(r, 24)), r[at:], true, kind < emrPolyBezier16, kind == emrPolyPolygon || kind == emrPolyPolygon16)
		}
	case emrPolyDraw, emrPolyDraw16: // Bounds, Count, aPoints, abTypes
		s.polyDraw(r, kind == emrPolyDraw)
	case emrCloseFigure:
		if s.path && s.going {
			s.outline, s.going = append(s.outline, 'z'), false
		}

	case emrSetPixelV: // Pixel, Color
		s.stroked, s.fill = false, hex(s.rgb(u32(r, 16)))
		x, y := s.toDevice().at(n(8), n(12))
		s.to('M', matrix{a: 1, d: 1}, x, y)
		s.figure = append(s.figure, "h1v1h-1z"...)
	case emrFillRgn, emrPaintRgn: // Bounds, RgnDataSize, the brush of FillRgn, RgnData
		s.stroked = false
		at := 28
		if kind == emrFillRgn {
			at = 32
			if o, ok := s.table[u32(r, 28)]; ok && o.colour != none {
				s.fill = hex(uint32(o.colour))
			} else if h := u32(r, 28); h&stock != 0 {
				s.fill = hex(uint32(max(stockObject(h&^stock).colour, 0)))
			}
		} else if s.brush.colour != none {
			s.fill = hex(uint32(s.brush.colour))
		}
		if len(r) >= at+32 {
			s.region(r[at:], s.toDevice())
		}
	case emrGradientFill:
		s.stroked = false
		s.gradient(r)

	case emrBeginPath:
		s.outline, s.going = s.outline[:0], false
	case emrFillPath, emrStrokeAndFillPath, emrStrokePath:
		if s.path { // it was not ended
			return
		}
		s.figure = append(s.figure, s.outline...)
		s.outline = s.outline[:0]
	case emrSelectClipPath:
		s.figure = append(s.figure, s.outline...)
		s.outline = s.outline[:0]
		s.clipBy(i32(r, 8))
	case emrExcludeClipRect:
		s.rectangle(n(8), n(12), n(16), n(20))
		s.clipTo(true, true)
	case emrIntersectClipRect:
		s.rectangle(n(8), n(12), n(16), n(20))
		s.clipTo(true, false)
	case emrExtSelectClipRgn:
		if u32(r, 8) == 0 || len(r) < 48 {
			s.ways.clip = 0
			return
		}
		s.region(r[16:], matrix{a: 1, d: 1})
		s.clipBy(i32(r, 12))

	case emrBitBlt, emrStretchBlt:
		if u32(r, 84) == 0 || u32(r, 88) == 0 { // no bitmap: PatBlt
			s.stroked = false
			s.rectangle(n(24), n(28), n(24)+n(32), n(28)+n(36))
		}
	case emrStretchDIBits:
		if u32(r, 48) == 0 || u32(r, 52) == 0 {
			s.stroked = false
			s.rectangle(n(24), n(28), n(24)+n(72), n(28)+n(76))
		}
	case emrExtTextOutA, emrExtTextOutW:
		if u32(r, 52)&etoOpaque != 0 {
			s.stroked = false
			s.rectangle(n(56), n(60), n(64), n(68))
		}
	}
}

// clipRegion makes the clipping a region of a WMF file. It is in units of the
// device the file was made on, which are not known: the clipping is taken
// away. BoundingRectangle ([MS-WMF] 2.2.1.5) mostly is past all that is drawn.
func (s *sketch) clipRegion(area []byte) {
	s.ways.clip = 0
	b := box{float64(i16(area, 14)), float64(i16(area, 16)), float64(i16(area, 18)), float64(i16(area, 20))}
	s.exact = s.exact && b.covers(s.whole, 1)
}

// clipBy makes the clipping what the figure and it are together in a mode
// ([MS-EMF] 2.1.29).
func (s *sketch) clipBy(mode int) {
	switch mode {
	case rgnAnd:
		s.clipTo(true, false)
	case rgnCopy:
		s.clipTo(false, false)
	case 4: // RGN_DIFF
		s.clipTo(true, true)
	default: // what is in one of the two: the clipping is taken away
		s.exact, s.ways.clip = false, 0
	}
	s.figure = s.figure[:0]
}

// polyDraw adds the points of EMR_POLYDRAW, each of which has a type: a line
// to it, a curve through it and the two after it, or a move there; the lowest
// bit closes the figure.
func (s *sketch) polyDraw(r []byte, wide bool) {
	size, count := 4, int64(u32(r, 24))
	if wide {
		size = 8
	}
	if 28+count*int64(size+1) > int64(len(r)) {
		return
	}
	points, types, m := r[28:], r[28+int(count)*size:], s.toDevice()
	at := func(i int) (x, y float64) { return point(points[i*size:], wide) }
	s.from(s.x, s.y)
	for i := 0; i < int(count) && len(s.figure) <= s.most; i++ {
		x, y := at(i)
		switch types[i] &^ 1 {
		case 2:
			s.to('L', m, x, y)
		case 4:
			if i+2 >= int(count) {
				return
			}
			x2, y2 := at(i + 1)
			x3, y3 := at(i + 2)
			s.to('C', m, x, y, x2, y2, x3, y3)
			i += 2
		case 6:
			s.to('M', m, x, y)
		}
		if types[i]&1 != 0 {
			s.figure = append(s.figure, 'z')
		}
	}
}

// gradient is EMR_GRADIENTFILL ([MS-EMF] 2.3.5.12): Bounds, nVer, nTri,
// ulMode, the vertices, each with its colour, and the numbers of those of
// each rectangle or triangle. A triangle gets the mean of its colours.
func (s *sketch) gradient(r []byte) {
	vertices, shapes, mode := int64(u32(r, 24)), int64(u32(r, 28)), u32(r, 32)
	each := int64(8)
	if mode == 2 {
		each = 12
	}
	first := 36 + 16*vertices
	if first+each*shapes > int64(len(r)) || mode > 2 {
		return
	}
	vertex := func(at int64) (x, y float64, c [3]int, ok bool) {
		i := int64(u32(r, int(at)))
		if i >= vertices {
			return 0, 0, c, false
		}
		v := r[36+16*i:]
		for k := range c {
			c[k] = u16(v, 8+2*k) >> 8
		}
		return float64(i32(v, 0)), float64(i32(v, 4)), c, true
	}
	colour := func(c [3]int) string { return hex(uint32(c[0] | c[1]<<8 | c[2]<<16)) }
	m := s.toDevice()
	for i := range shapes {
		if s.ended(int(each)) || s.large() {
			return
		}
		x0, y0, c0, ok0 := vertex(first + each*i)
		x1, y1, c1, ok1 := vertex(first + each*i + 4)
		if !ok0 || !ok1 {
			continue
		}
		s.figure = s.figure[:0]
		s.put()
		if mode == 2 {
			x2, y2, c2, ok := vertex(first + each*i + 8)
			if !ok {
				continue
			}
			s.exact = false
			for k := range c0 {
				c0[k] = (c0[k] + c1[k] + c2[k]) / 3
			}
			s.to('M', m, x0, y0)
			s.to('L', m, x1, y1, x2, y2)
			fmt.Fprintf(&s.out, `<path d="%sz" fill="%s"/>`, s.figure, colour(c0))
			continue
		}
		s.rectangle(x0, y0, x1, y1)
		s.fills++
		ax, ay := m.at(x0, y0)
		bx, by := m.at(x1, y0)
		if mode == 1 {
			bx, by = m.at(x0, y1)
		}
		fmt.Fprintf(&s.out, `<linearGradient id="g%d" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s"><stop stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient><path d="%s" fill="url(#g%[1]d)"/>`,
			s.fills, num(ax), num(ay), num(bx), num(by), colour(c0), colour(c1), s.figure)
	}
	s.figure, s.written = s.figure[:0], true
}

// wmf makes the figure of a record of a WMF file, before it is played.
func (s *sketch) wmf(w *wmf, function int, r []byte) {
	s.begin()
	defer s.end()
	n := func(i int) float64 { return float64(i16(r, 2*i)) }
	s.stroked = true
	switch function {
	case metaSetBkMode:
		s.ways.clear = u16(r, 0) == 1
	case metaSetPolyFillMode:
		s.ways.winding = u16(r, 0) == 2
	case metaSetTextColor:
		s.ways.ink = s.rgb(u32(r, 0))
	case metaSelectPalette:
		if i := u16(r, 0); i < len(w.objects) {
			s.ways.palette = w.objects[i].colours
		}
	case metaSelectObject: // of a region, it is META_SELECTCLIPREGION
		if i := u16(r, 0); i < len(w.objects) && w.objects[i].kind == region {
			s.clipRegion(w.objects[i].area)
		}

	case metaLineTo:
		s.from(s.x, s.y)
		s.to('L', s.toDevice(), n(1), n(0))
	case metaRectangle:
		s.rectangle(n(3), n(2), n(1), n(0))
	case metaEllipse:
		s.ellipse(n(3), n(2), n(1), n(0))
	case metaRoundRect:
		s.rounded(n(5), n(4), n(3), n(2), n(1), n(0))
	case metaArc, metaPie, metaChord: // YEndArc, XEndArc, YStartArc, XStartArc, the rectangle
		s.arc(map[int]int{metaArc: arcOpen, metaPie: arcPie, metaChord: arcChord}[function],
			n(7), n(6), n(5), n(4), n(3), n(2), n(1), n(0))
	case metaPolygon, metaPolyline:
		if len(r) >= 2 {
			s.lines(r[2:], i16(r, 0), false, false, false, function == metaPolygon)
		}
	case metaPolyPolygon:
		if at := 2 + 2*u16(r, 0); at <= len(r) {
			s.several(r[2:at], u16(r, 0), r[at:], false, false, true)
		}
	case metaSetPixel: // ColorRef, Y, X
		s.stroked, s.fill = false, hex(s.rgb(u32(r, 0)))
		s.rectangle(n(3), n(2), n(3)+1, n(2)+1)
	case metaExcludeClipRect:
		s.rectangle(n(3), n(2), n(1), n(0))
		s.clipTo(true, true)
	case metaIntersectClipRect:
		s.rectangle(n(3), n(2), n(1), n(0))
		s.clipTo(true, false)
	case metaSelectClipRegion:
		s.ways.clip = 0
		if i := u16(r, 0); i < len(w.objects) && w.objects[i].kind == region {
			s.clipRegion(w.objects[i].area)
		}
	case metaPatBlt:
		s.stroked = false
		s.rectangle(n(5), n(4), n(5)+n(3), n(4)+n(2))
	case metaBitBlt, metaDIBBitBlt, metaStretchBlt, metaDIBStretchBlt:
		if len(r)/2+3 != function>>8+3 {
			return
		}
		s.stroked = false
		if function == metaBitBlt || function == metaDIBBitBlt {
			s.rectangle(n(8), n(7), n(8)+n(6), n(7)+n(5))
		} else {
			s.rectangle(n(10), n(9), n(10)+n(8), n(9)+n(7))
		}
	case metaExtTextOut:
		if u16(r, 6)&etoOpaque != 0 {
			s.stroked = false
			s.rectangle(float64(i16(r, 8)), float64(i16(r, 10)), float64(i16(r, 12)), float64(i16(r, 14)))
		}
	}
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/symbol"
)

// The records of an EMF file that are played ([MS-EMF] 2.1.1).
const (
	emrPolyBezier           = 0x02
	emrPolygon              = 0x03
	emrPolyline             = 0x04
	emrPolyBezierTo         = 0x05
	emrPolylineTo           = 0x06
	emrPolyPolyline         = 0x07
	emrPolyPolygon          = 0x08
	emrSetWindowExtEx       = 0x09
	emrSetWindowOrgEx       = 0x0A
	emrSetViewportExtEx     = 0x0B
	emrSetViewportOrgEx     = 0x0C
	emrEOF                  = 0x0E
	emrSetPixelV            = 0x0F
	emrSetMapMode           = 0x11
	emrSetROP2              = 0x14
	emrSetTextAlign         = 0x16
	emrSetBkColor           = 0x19
	emrMoveToEx             = 0x1B
	emrExcludeClipRect      = 0x1D
	emrIntersectClipRect    = 0x1E
	emrScaleViewportExtEx   = 0x1F
	emrScaleWindowExtEx     = 0x20
	emrSaveDC               = 0x21
	emrRestoreDC            = 0x22
	emrSetWorldTransform    = 0x23
	emrModifyWorldTransform = 0x24
	emrSelectObject         = 0x25
	emrCreatePen            = 0x26
	emrCreateBrushIndirect  = 0x27
	emrDeleteObject         = 0x28
	emrAngleArc             = 0x29
	emrEllipse              = 0x2A
	emrRectangle            = 0x2B
	emrRoundRect            = 0x2C
	emrArc                  = 0x2D
	emrChord                = 0x2E
	emrPie                  = 0x2F
	emrExtFloodFill         = 0x35
	emrLineTo               = 0x36
	emrArcTo                = 0x37
	emrPolyDraw             = 0x38
	emrBeginPath            = 0x3B
	emrEndPath              = 0x3C
	emrFillPath             = 0x3E
	emrStrokeAndFillPath    = 0x3F
	emrStrokePath           = 0x40
	emrSelectPalette        = 0x30
	emrCreatePalette        = 0x31
	emrSelectClipPath       = 0x43
	emrAbortPath            = 0x44
	emrComment              = 0x46
	emrFillRgn              = 0x47
	emrFrameRgn             = 0x48
	emrInvertRgn            = 0x49
	emrPaintRgn             = 0x4A
	emrExtSelectClipRgn     = 0x4B
	emrBitBlt               = 0x4C
	emrStretchBlt           = 0x4D
	emrMaskBlt              = 0x4E
	emrPlgBlt               = 0x4F
	emrSetDIBitsToDevice    = 0x50
	emrStretchDIBits        = 0x51
	emrExtCreateFont        = 0x52
	emrExtTextOutA          = 0x53
	emrExtTextOutW          = 0x54
	emrPolyBezier16         = 0x55
	emrPolygon16            = 0x56
	emrPolyline16           = 0x57
	emrPolyBezierTo16       = 0x58
	emrPolylineTo16         = 0x59
	emrPolyPolyline16       = 0x5A
	emrPolyPolygon16        = 0x5B
	emrPolyDraw16           = 0x5C
	emrCreateMonoBrush      = 0x5D
	emrCreateDIBPatternPt   = 0x5E
	emrExtCreatePen         = 0x5F
	emrPolyTextOutA         = 0x60
	emrPolyTextOutW         = 0x61
	emrSmallTextOut         = 0x6C
	emrAlphaBlend           = 0x72
	emrTransparentBlt       = 0x74
	emrGradientFill         = 0x76
)

// Options of text output ([MS-EMF] 2.1.11, [MS-WMF] 2.1.2.2).
const (
	etoOpaque     = 0x0002
	etoClipped    = 0x0004
	etoGlyphIndex = 0x0010
	etoNoRect     = 0x0100
	etoSmallChars = 0x0200
	etoPDY        = 0x2000
)

// emf plays the records of an EMF file.
type emf struct {
	*player
	// objects is the EMF object table: the record that creates an object
	// says its index, which is below maxObjects, as Header.Handles has 16
	// bits for their number.
	objects map[uint32]object
	// plus is set once a record of EMF+ came that says that those of EMF
	// beside it do not draw the picture (dual is not set).
	plus bool
}

// playEMF plays the records of an EMF file. It stops at one that does not
// fit into the file, and says so in damaged. It reports whether the drawing
// is in records of EMF+ alone.
func playEMF(p *player) (plusOnly bool) {
	b := p.file
	e := &emf{player: p, objects: map[uint32]object{}}
	if p.sketch != nil {
		p.sketch.table = e.objects
	}
	// Header object, [MS-EMF] 2.2.9, after Type and Size: Bounds, Frame in
	// hundredths of a millimetre, then from byte 72 Device in pixels and
	// Millimeters.
	var device, mm [2]float64
	for i := range 2 {
		device[i], mm[i] = float64(i32(b, 72+4*i)), float64(i32(b, 80+4*i))
		if device[i] > 0 && mm[i] > 0 {
			p.perMM[i] = device[i] / mm[i] / 100
		}
	}
	p.whole = box{float64(i32(b, 24)) * p.perMM[0], float64(i32(b, 28)) * p.perMM[1], float64(i32(b, 32)) * p.perMM[0], float64(i32(b, 36)) * p.perMM[1]}
	if !p.whole.real() {
		p.whole = box{float64(i32(b, 8)), float64(i32(b, 12)), float64(i32(b, 16)) + 1, float64(i32(b, 20)) + 1}
	}
	for at := 0; at+8 <= len(b); {
		size := u32(b, at+4)
		if size < 8 || size&3 != 0 {
			p.damaged = true
			return false
		}
		if int64(size) > int64(len(b)-at) {
			p.damaged = true
			return false
		}
		if p.next(int(size)) {
			return false
		}
		r := b[at : at+int(size)]
		kind := u32(b, at)
		if kind == emrEOF {
			return false
		}
		if p.sketch != nil {
			p.sketch.emf(kind, r)
		}
		if e.record(kind, r, at); e.plus {
			return true
		}
		at += int(size)
	}
	p.damaged = true
	return false
}

// record plays the record r, which is at the byte at. r is all of it: the
// offsets that a record states are from its Type.
func (e *emf) record(kind uint32, r []byte, at int) {
	n := func(at int) float64 { return float64(i32(r, at)) }
	// Most records that paint have the box of it first (Bounds), in units
	// of the device, whatever [MS-EMF] 2.3.5 says: so they are in files.
	bounds := box{n(8), n(12), n(16) + 1, n(20) + 1}
	switch kind {
	case emrSaveDC:
		e.save()
	case emrRestoreDC:
		e.restore(min(i32(r, 8), 0))
	case emrSetWindowExtEx:
		e.window.w, e.window.h = n(8), n(12)
	case emrSetWindowOrgEx:
		e.window.x, e.window.y = n(8), n(12)
	case emrSetViewportExtEx:
		e.view.w, e.view.h = n(8), n(12)
	case emrSetViewportOrgEx:
		e.view.x, e.view.y = n(8), n(12)
	case emrScaleViewportExtEx, emrScaleWindowExtEx: // xNum, xDenom, yNum, yDenom
		if n(12) != 0 && n(20) != 0 {
			f := &e.window
			if kind == emrScaleViewportExtEx {
				f = &e.view
			}
			f.w, f.h = f.w*n(8)/n(12), f.h*n(16)/n(20)
		}
	case emrSetMapMode:
		e.mode = i32(r, 8)
	case emrSetWorldTransform:
		e.world = xform(r, 8)
	case emrModifyWorldTransform: // Xform, ModifyWorldTransformMode (2.1.24)
		switch i32(r, 32) {
		case 1:
			e.world = matrix{a: 1, d: 1}
		case 2:
			e.world = xform(r, 8).then(e.world)
		case 3:
			e.world = e.world.then(xform(r, 8))
		case 4:
			e.world = xform(r, 8)
		}
	case emrSetROP2:
		e.still = i32(r, 8) == r2NOP
	case emrSetTextAlign:
		e.align = i32(r, 8)
	case emrSetBkColor:
		e.ground = int64(u32(r, 8) & 0xFFFFFF)
	case emrMoveToEx:
		e.moveTo(n(8), n(12))

	case emrSelectObject:
		if h := u32(r, 8); h&stock != 0 {
			e.choose(stockObject(h &^ stock))
		} else {
			e.choose(e.objects[h])
		}
	case emrDeleteObject:
		delete(e.objects, u32(r, 8))
	case emrCreatePen: // LogPen, 2.2.19
		e.create(r, object{kind: pen, null: u32(r, 12)&penStyles == penNull, line: line{style: u32(r, 12), width: math.Abs(n(16)), colour: u32(r, 24)}})
	case emrExtCreatePen: // LogPenEx, 2.2.20, after the place of a bitmap
		e.create(r, object{kind: pen, null: u32(r, 28)&penStyles == penNull, line: line{style: u32(r, 28), width: float64(u32(r, 32)), colour: u32(r, 40)}})
	case emrCreateBrushIndirect: // LogBrushEx, 2.2.12
		e.create(r, object{kind: brush, null: u32(r, 12) == brushNull, colour: solid(i32(r, 12), u32(r, 16)), line: line{colour: u32(r, 16)}, hatch: hatchOf(i32(r, 12), i32(r, 20))})
	case emrCreateMonoBrush, emrCreateDIBPatternPt:
		e.create(r, object{kind: brush, colour: none})
	case emrCreatePalette: // LogPalette, 2.2.17: Version, NumberOfEntries, the entries
		e.create(r, object{colours: r[min(16, len(r)):]})
	case emrExtCreateFont: // LogFont, 2.2.13, from byte 12
		f := font{height: n(12), width: n(16), angle: tenths(i32(r, 20))}
		if len(r) > 40 {
			f.charset = int(r[35])
			name, _, _ := strings.Cut(wide(r[40:min(len(r), 104)]), "\x00")
			f.symbol = symbol.ByName(name)
			f.looks = looks{name: name, family: r[39] & 0xF0, weight: i32(r, 28), italic: r[32] != 0, underline: r[33] != 0, strike: r[34] != 0}
		}
		e.create(r, object{kind: lettering, font: f})

	case emrLineTo:
		e.line(n(8), n(12))
	case emrRectangle, emrEllipse, emrRoundRect, emrArc, emrChord, emrPie, emrArcTo: // Box
		b, along := e.rect(n(8), n(12), n(16), n(20))
		e.draw(b, along && kind == emrRectangle, kind != emrArc && kind != emrArcTo)
	case emrPolygon, emrPolyline, emrPolyBezier, emrPolyBezierTo, emrPolylineTo,
		emrPolygon16, emrPolyline16, emrPolyBezier16, emrPolyBezierTo16, emrPolylineTo16: // Bounds, Count, aPoints
		if len(r) < 28 {
			return
		}
		wide, count := kind < emrPolyBezier16, i32(r, 24)
		on, bent := false, false
		switch kind {
		case emrPolyBezierTo, emrPolyBezierTo16:
			on, bent = true, true
		case emrPolylineTo, emrPolylineTo16:
			on = true
		case emrPolyBezier, emrPolyBezier16:
			bent = true
		}
		b, along := e.points(r[28:], count, wide, on)
		if on {
			size := 4
			if wide {
				size = 8
			}
			if last := min(count, (len(r)-28)/size); last > 0 {
				e.moveTo(point(r[28+(last-1)*size:], wide))
			}
		}
		e.draw(b, along && !bent, kind == emrPolygon || kind == emrPolygon16)
	case emrPolyPolygon, emrPolyPolyline, emrPolyPolygon16, emrPolyPolyline16:
		// Bounds, how many, Count, the points of each, aPoints
		if at := 32 + 4*int64(u32(r, 24)); at <= int64(len(r)) {
			b, _ := e.points(r[at:], i32(r, 28), kind < emrPolyBezier16, false)
			e.draw(b, false, kind == emrPolyPolygon || kind == emrPolyPolygon16)
		}
	case emrAngleArc, emrPolyDraw, emrPolyDraw16:
		e.draw(everywhere, false, false)
	case emrSetPixelV, emrExtFloodFill:
		e.paint(shape{where: everywhere, fills: true, colour: none})
	case emrFillRgn, emrFrameRgn, emrInvertRgn, emrPaintRgn, emrGradientFill:
		e.paint(shape{where: bounds, fills: true, colour: none})

	case emrBeginPath:
		e.path, e.drawn = true, path{where: nowhere}
	case emrEndPath:
		e.path = false
	case emrAbortPath:
		e.path, e.drawn = false, path{where: nowhere}
	case emrFillPath, emrStrokeAndFillPath, emrStrokePath:
		e.path = false
		null := e.pen.null
		e.pen.null = null || kind == emrFillPath
		e.draw(e.drawn.where, e.drawn.rect, kind != emrStrokePath)
		e.pen.null, e.drawn = null, path{where: nowhere}
	case emrSelectClipPath: // RegionMode
		e.path = false
		if i32(r, 8) == rgnCopy {
			e.clip, e.bitten = everywhere, false
		}
		e.within(e.drawn.where, e.drawn.rect && (i32(r, 8) == rgnCopy || i32(r, 8) == rgnAnd))
		e.drawn = path{where: nowhere}

	case emrExcludeClipRect:
		e.bitten = true
	case emrIntersectClipRect:
		e.within(e.rect(n(8), n(12), n(16), n(20)))
	case emrExtSelectClipRgn:
		e.selectRegion(r)

	case emrBitBlt, emrStretchBlt, emrMaskBlt, emrPlgBlt, emrAlphaBlend, emrTransparentBlt, emrSetDIBitsToDevice, emrStretchDIBits:
		e.blt(kind, r, at)

	case emrExtTextOutA, emrExtTextOutW: // Bounds, iGraphicsMode, exScale, eyScale, EmrText
		e.extTextOut(r, 36, kind == emrExtTextOutW, int64(len(r)))
	case emrPolyTextOutA, emrPolyTextOutW: // as before, with cStrings and as many EmrText
		// Objects can share a string: no more is read of all than the bytes
		// of the record, which is what each with its own would come to.
		room := int64(len(r))
		for i, at := 0, 40; i < i32(r, 36) && at+40 <= len(r) && !e.ended(40); i, at = i+1, at+40 {
			room -= e.extTextOut(r, at, kind == emrPolyTextOutW, room)
		}
	case emrSmallTextOut:
		e.smallTextOut(r)
	case emrComment:
		e.comment(r)
	}
}

// create puts an object into the table at the index its record states.
func (e *emf) create(r []byte, o object) {
	if i := u32(r, 8); i < maxObjects {
		e.objects[i] = o
	}
}

// stock is set in the index of an object that no record creates
// ([MS-EMF] 2.1.31).
const stock = 0x80000000

// stockObject returns the object of the StockObject enumeration, [MS-EMF]
// 2.1.31.
func stockObject(i uint32) object {
	switch i {
	case 0, 1, 2, 3, 4: // WHITE_BRUSH to BLACK_BRUSH
		return object{kind: brush, colour: [5]int64{0xFFFFFF, 0xC0C0C0, 0x808080, 0x404040, 0}[i]}
	case 5: // NULL_BRUSH
		return object{kind: brush, null: true}
	case 6: // WHITE_PEN
		return object{kind: pen, line: line{colour: 0xFFFFFF}}
	case 7, 0x13: // BLACK_PEN, DC_PEN
		return object{kind: pen}
	case 8: // NULL_PEN
		return object{kind: pen, null: true}
	case 0x0A, 0x0B, 0x0C, 0x0D, 0x0E, 0x10, 0x11: // the fonts
		return object{kind: lettering}
	case 0x12: // DC_BRUSH
		return object{kind: brush, colour: 0xFFFFFF}
	}
	return object{}
}

func xform(r []byte, at int) matrix {
	return matrix{f32(r, at), f32(r, at+4), f32(r, at+8), f32(r, at+12), f32(r, at+16), f32(r, at+20)}
}

// RegionMode, [MS-EMF] 2.1.29.
const (
	rgnAnd  = 1
	rgnCopy = 5
)

// selectRegion is EMR_EXTSELECTCLIPRGN ([MS-EMF] 2.3.2.2): RgnDataSize,
// RegionMode, RgnData, whose header has the number of rectangles 8 bytes
// from its start and their bounds after 16 (2.2.25). They are in units of
// the device.
func (e *emf) selectRegion(r []byte) {
	mode := i32(r, 12)
	if mode == rgnCopy {
		e.clip, e.bitten = everywhere, false
	}
	if u32(r, 8) == 0 {
		return // no region: with RGN_COPY the clipping is taken away
	}
	b := box{float64(i32(r, 32)), float64(i32(r, 36)), float64(i32(r, 40)), float64(i32(r, 44))}
	e.within(b, (mode == rgnCopy || mode == rgnAnd) && u32(r, 24) == 1)
}

// blt plays the records that paint a bitmap ([MS-EMF] 2.3.1).
func (e *emf) blt(kind uint32, r []byte, at int) {
	n := func(at int) float64 { return float64(i32(r, at)) }
	b := bitmap{rop: u32(r, 40) >> 16 & 0xFF}
	var w, h float64
	offsets := 84 // of offBmiSrc, cbBmiSrc, offBitsSrc, cbBitsSrc
	switch kind {
	case emrSetDIBitsToDevice: // 2.3.1.5
		b.rop, b.usage, offsets = srcCopy, i32(r, 64), 48
		b.src = part{n(32), n(36), n(40), n(44), fromBelow}
		b.scans = [2]int{i32(r, 68), i32(r, 72)}
		w, h = n(40), n(44)
	case emrStretchDIBits: // 2.3.1.7
		b.rop, b.usage, offsets = u32(r, 68)>>16&0xFF, i32(r, 64), 48
		b.src = part{n(32), n(36), n(40), n(44), fromBelow}
		w, h = n(72), n(76)
	default: // 2.3.1.2 and those like it
		w, h = n(32), n(36)
		b.usage = i32(r, 80)
		b.src = part{n(44), n(48), w, h, fromTop}
		switch kind {
		case emrStretchBlt, emrTransparentBlt, emrAlphaBlend:
			b.src.w, b.src.h = n(100), n(104)
		}
		// XformSrc: from the units of the source to its pixels.
		if m := xform(r, 52); m.b == 0 && m.c == 0 && m.a != 0 && m.d != 0 {
			b.src.x, b.src.y = m.at(b.src.x, b.src.y)
			b.src.w, b.src.h = b.src.w*m.a, b.src.h*m.d
		} else {
			b.askew = true
		}
	}
	header, bits := field(r, at, offsets), field(r, at, offsets+8)
	switch kind {
	case emrAlphaBlend: // BLENDFUNCTION in place of the operation, 2.3.1.1
		b.rop = blends
		if f := u32(r, 40); f>>16&0xFF == 0xFF && f&0xFF == 0 {
			b.rop = srcCopy
			b.alpha = f>>24 == 1
		}
	case emrMaskBlt, emrPlgBlt, emrTransparentBlt:
		b.rop = blends // with a mask, in a parallelogram, without a colour
	default:
		if header.size() == 0 {
			e.pattern(b.rop<<16, n(24), n(28), w, h)
			return
		}
	}
	if header.size() != 0 {
		b.readHeader(e.file, header, bits, false)
	}
	e.image(&b, n(24), n(28), w, h)
}

// blends is the operation of what a bitmap is not simply copied with; no
// code of a raster operation has it.
const blends = 0x100

// field returns where the bytes are whose offset in the record r and size
// the record has at its byte i, an empty span where it has none. The record
// is at the byte at of the file.
func field(r []byte, at, i int) span {
	from, size := int64(u32(r, i)), int64(u32(r, i+4))
	if from == 0 || size == 0 || from >= int64(len(r)) {
		return span{}
	}
	return span{at + int(from), at + int(min(from+size, int64(len(r))))}
}

// extTextOut plays the EmrText object at the byte at of the record r
// ([MS-EMF] 2.2.5): Reference, Chars, offString, Options, Rectangle, offDx. It
// returns the bytes it read of strings and distances, which are no more
// than room: a string that has no room is not read.
func (e *emf) extTextOut(r []byte, at int, unicode bool, room int64) int64 {
	options := u32(r, at+16)
	if options&etoOpaque != 0 {
		b, along := e.rect(float64(i32(r, at+20)), float64(i32(r, at+24)), float64(i32(r, at+28)), float64(i32(r, at+32)))
		if b.real() {
			e.paint(shape{where: b, rect: along, fills: true, colour: e.ground})
		}
	}
	size := int64(1)
	if unicode {
		size = 2
	}
	count, from := int64(u32(r, at+8)), int64(u32(r, at+12))
	if count == 0 {
		return 0
	}
	if from+count*size > int64(len(r)) || count*size > room || options&etoGlyphIndex != 0 {
		e.unreadable()
		return 0
	}
	var a advance
	step := int64(4)
	if options&etoPDY != 0 {
		step = 8
	}
	read := count * size
	if dx := int64(u32(r, at+36)); dx != 0 && dx+count*step <= int64(len(r)) && read+count*step <= room {
		a.stated, read = true, read+count*step
		for i := range count {
			if i&0x3FFF == 0x3FFF && e.ended(int(0x4000*step)) {
				return read
			}
			d := i32(r, int(dx+i*step))
			a.sum, a.open = a.sum+float64(d), d == 0
		}
	}
	letters := e.decode
	if unicode {
		letters = e.wide
	}
	e.long(r[from:], int(size), int(count), float64(i32(r, at)), float64(i32(r, at+4)), a, letters)
	return read
}

// smallTextOut is EMR_SMALLTEXTOUT ([MS-EMF] 2.3.5.37): x, y, cChars,
// fuOptions, iGraphicsMode, exScale, eyScale, Bounds, TextString.
func (e *emf) smallTextOut(r []byte) {
	count, options, from := int64(u32(r, 16)), u32(r, 20), int64(36)
	if options&etoNoRect == 0 {
		from += 16
	}
	size := int64(2)
	if options&etoSmallChars != 0 {
		size = 1
	}
	if count == 0 {
		return
	}
	if from+count*size > int64(len(r)) || options&etoGlyphIndex != 0 {
		e.unreadable()
		return
	}
	letters := e.wide
	if size == 1 {
		letters = e.low
	}
	e.long(r[from:], int(size), int(count), float64(i32(r, 8)), float64(i32(r, 12)), advance{}, letters)
}

// wide returns the text of characters of UTF-16, and low of their low
// bytes alone, which are Latin-1.
func (e *emf) wide(b []byte) string { return e.symbols(wide(b)) }

func (e *emf) low(b []byte) string {
	var t strings.Builder
	for _, c := range b {
		t.WriteRune(rune(c))
	}
	return e.symbols(t.String())
}

// symbols returns s, or where the font is one of symbols the characters
// its codes stand for.
func (e *emf) symbols(s string) string {
	if e.font.symbol == symbol.None {
		return s
	}
	t, _ := symbol.Translate(nil, []byte(s), e.font.symbol, e.font.symbol)
	return string(t)
}

// wide returns UTF-16, the low byte of each unit first, as text.
func wide(b []byte) string {
	out := make([]byte, 0, len(b)/2+8)
	for i := 0; i+2 <= len(b); i += 2 {
		c := rune(le.Uint16(b[i:]))
		if utf16.IsSurrogate(c) {
			if c = utf16.DecodeRune(c, rune(u16(b, i+2))); c != utf8.RuneError {
				i += 2
			}
		}
		out = utf8.AppendRune(out, c)
	}
	return string(out)
}

// comment looks at a comment for records of EMF+ ([MS-EMF] 2.3.3.2): the
// first of them, EmfPlusHeader, has Flags at byte 2, whose lowest bit says
// that the records of EMF beside it draw the picture too ([MS-EMFPLUS]
// 2.3.3.3). It looks for the one of an icon too (iconOnly), which is in
// UTF-16 here.
func (e *emf) comment(r []byte) {
	if size := u32(r, 8); size >= 18 && int64(size) <= int64(len(r)-12) && wide(r[12:30]) == iconOnly {
		e.icons++
	}
	const plus, header = 0x2B464D45, 0x4001
	if u32(r, 12) == plus && u16(r, 16) == header && u16(r, 18)&1 == 0 {
		e.plus = true
	}
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"bytes"
	"container/heap"
	"math"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/symbol"
)

// The records of a WMF file that are played, by RecordFunction
// ([MS-WMF] 2.1.1.1).
const (
	metaEOF                   = 0x0000
	metaSaveDC                = 0x001E
	metaCreatePalette         = 0x00F7
	metaSelectPalette         = 0x0234
	metaSetROP2               = 0x0104
	metaRestoreDC             = 0x0127
	metaInvertRegion          = 0x012A
	metaPaintRegion           = 0x012B
	metaSelectClipRegion      = 0x012C
	metaSelectObject          = 0x012D
	metaSetTextAlign          = 0x012E
	metaDIBCreatePatternBrush = 0x0142
	metaDeleteObject          = 0x01F0
	metaCreatePatternBrush    = 0x01F9
	metaSetBkColor            = 0x0201
	metaSetWindowOrg          = 0x020B
	metaSetWindowExt          = 0x020C
	metaOffsetWindowOrg       = 0x020F
	metaLineTo                = 0x0213
	metaMoveTo                = 0x0214
	metaFillRegion            = 0x0228
	metaCreatePen             = 0x02FA
	metaCreateFont            = 0x02FB
	metaCreateBrush           = 0x02FC
	metaPolygon               = 0x0324
	metaPolyline              = 0x0325
	metaScaleWindowExt        = 0x0410
	metaScaleViewportExt      = 0x0412
	metaExcludeClipRect       = 0x0415
	metaIntersectClipRect     = 0x0416
	metaEllipse               = 0x0418
	metaFloodFill             = 0x0419
	metaRectangle             = 0x041B
	metaSetPixel              = 0x041F
	metaFrameRegion           = 0x0429
	metaTextOut               = 0x0521
	metaPolyPolygon           = 0x0538
	metaExtFloodFill          = 0x0548
	metaRoundRect             = 0x061C
	metaPatBlt                = 0x061D
	metaEscape                = 0x0626
	metaCreateRegion          = 0x06FF
	metaArc                   = 0x0817
	metaPie                   = 0x081A
	metaChord                 = 0x0830
	metaBitBlt                = 0x0922
	metaDIBBitBlt             = 0x0940
	metaExtTextOut            = 0x0A32
	metaStretchBlt            = 0x0B23
	metaDIBStretchBlt         = 0x0B41
	metaSetDIBToDev           = 0x0D33
	metaStretchDIB            = 0x0F43
)

// escapeComment is the number of the escape that programs write comments
// with. [MS-WMF] 2.1.1.17 has it for another use, a metafile inside this one.
const escapeComment = 0x000F

// placeable is the Key of META_PLACEABLE ([MS-WMF] 2.3.2.3), a record of 22
// bytes before the header.
const placeable = 0x9AC6CDD7

// wmf plays the records of a WMF file.
type wmf struct {
	*player
	// The WMF object table: an object gets the lowest index that is free
	// ([MS-WMF] 2.3.4).
	objects []object
	free    indices
	// framed says that the size of the metafile is known, from
	// META_PLACEABLE or because something was painted: the window then is
	// changed beside it.
	framed, sized bool
}

// playWMF plays the records of a WMF file. It stops at a record that does
// not fit into the file, and says so in damaged.
func playWMF(p *player) {
	b := p.file
	w := &wmf{player: p}
	// A program that plays a WMF file sets the viewport to the place for
	// it and the mapping mode to MM_ANISOTROPIC, whatever the records say:
	// what is in the window fills that place.
	p.mode = 8
	head := 0
	if u32(b, 0) == placeable && len(b) >= 22 {
		l, t, r, bt := float64(i16(b, 6)), float64(i16(b, 8)), float64(i16(b, 10)), float64(i16(b, 12))
		w.setWindow(frame{l, t, r - l, bt - t})
		w.framed = r != l && bt != t
		head = 22
	}
	// HeaderSize of META_HEADER, in words ([MS-WMF] 2.3.2.2).
	at := head + max(2*u16(b, head+2), 18)
	for at+6 <= len(b) {
		words := u32(b, at)
		if words < 3 {
			p.damaged = true
			return
		}
		if int64(words)*2 > int64(len(b)-at) {
			p.damaged = true
			return
		}
		if p.next(2 * int(words)) {
			return
		}
		function, r := u16(b, at+4), b[at+6:at+2*int(words)]
		if function == metaEOF {
			return
		}
		if p.sketch != nil {
			p.sketch.wmf(w, function, r)
		}
		w.record(function, r, at+6)
		at += 2 * int(words)
	}
	p.damaged = true
}

// setWindow sets the window, and as long as the size of the metafile is
// not known makes that what the window is.
func (w *wmf) setWindow(f frame) {
	w.window = f
	if !w.framed {
		w.view = frame{0, 0, math.Abs(f.w), math.Abs(f.h)}
		w.whole = box{0, 0, w.view.w, w.view.h}
	}
}

// paints is called before something is painted.
func (w *wmf) paints() { w.framed = w.framed || w.sized && w.whole.real() }

// record plays the record whose fields, r, are at the byte at.
func (w *wmf) record(function int, r []byte, at int) {
	// n is the number in the word at the index i: what comes after
	// RecordSize and RecordFunction.
	n := func(i int) float64 { return float64(i16(r, 2*i)) }
	switch function {
	case metaSaveDC:
		w.save()
	case metaRestoreDC:
		w.restore(i16(r, 0))
	case metaSetROP2:
		w.still = u16(r, 0) == r2NOP
	case metaSetTextAlign:
		w.align = u16(r, 0)
	case metaSetBkColor:
		w.ground = int64(u32(r, 0) & 0xFFFFFF)
	case metaSetWindowOrg: // Y, X
		w.setWindow(frame{n(1), n(0), w.window.w, w.window.h})
	case metaSetWindowExt:
		w.sized = true
		w.setWindow(frame{w.window.x, w.window.y, n(1), n(0)})
	case metaOffsetWindowOrg:
		w.setWindow(frame{w.window.x + n(1), w.window.y + n(0), w.window.w, w.window.h})
	case metaScaleWindowExt: // yDenom, yNum, xDenom, xNum
		if n(0) != 0 && n(2) != 0 {
			f := w.window
			f.w, f.h = f.w*n(3)/n(2), f.h*n(1)/n(0)
			w.setWindow(f)
		}
	case metaScaleViewportExt:
		if n(0) != 0 && n(2) != 0 {
			// A window that is set after this one is changed beside the size
			// of the metafile, of which the viewport now is another part.
			w.paints()
			w.view.w, w.view.h = w.view.w*n(3)/n(2), w.view.h*n(1)/n(0)
		}
	case metaSelectObject:
		if i := u16(r, 0); i < len(w.objects) {
			w.choose(w.objects[i])
		}
	case metaDeleteObject:
		w.remove(u16(r, 0))
	case metaCreatePalette:
		w.create(object{colours: r[min(4, len(r)):]}) // [MS-WMF] 2.2.1.3, after Start and NumberOfEntries
	case metaCreateRegion:
		w.create(object{kind: region, area: r})
	case metaCreatePatternBrush, metaDIBCreatePatternBrush:
		w.create(object{kind: brush, colour: none})
	case metaCreatePen: // [MS-WMF] 2.2.1.4: PenStyle, Width, ColorRef
		w.create(object{kind: pen, null: u16(r, 0)&penStyles == penNull, line: line{style: uint32(u16(r, 0)), width: math.Abs(n(1)), colour: u32(r, 6)}})
	case metaCreateBrush: // [MS-WMF] 2.2.2.10: BrushStyle, ColorRef, BrushHatch
		w.create(object{kind: brush, null: u16(r, 0) == brushNull, colour: solid(u16(r, 0), u32(r, 2)), line: line{colour: u32(r, 2)}, hatch: hatchOf(u16(r, 0), u16(r, 6))})
	case metaCreateFont:
		w.create(object{kind: lettering, font: fontOf(r)})
	case metaMoveTo: // Y, X
		w.moveTo(n(1), n(0))
	case metaLineTo:
		w.paints()
		w.line(n(1), n(0))
	case metaRectangle, metaEllipse: // BottomRect, RightRect, TopRect, LeftRect
		w.paints()
		b, along := w.rect(n(3), n(2), n(1), n(0))
		w.draw(b, along && function == metaRectangle, true)
	case metaRoundRect: // Height, Width, then as META_RECTANGLE
		w.paints()
		b, _ := w.rect(n(5), n(4), n(3), n(2))
		w.draw(b, false, true)
	case metaArc, metaPie, metaChord: // two points, then as META_RECTANGLE
		w.paints()
		b, _ := w.rect(n(7), n(6), n(5), n(4))
		w.draw(b, false, function != metaArc)
	case metaPolygon, metaPolyline: // NumberOfPoints, aPoints
		if len(r) >= 2 {
			w.paints()
			b, along := w.points(r[2:], i16(r, 0), false, false)
			w.draw(b, along, function == metaPolygon)
		}
	case metaPolyPolygon: // [MS-WMF] 2.2.2.17: how many, the points of each, the points
		if at := 2 + 2*u16(r, 0); at <= len(r) {
			w.paints()
			b, _ := w.points(r[at:], math.MaxInt, false, false)
			w.draw(b, false, true)
		}
	case metaSetPixel, metaFloodFill, metaExtFloodFill, metaFillRegion, metaFrameRegion, metaInvertRegion, metaPaintRegion:
		w.paints()
		w.paint(shape{where: everywhere, fills: true, colour: none})
	case metaExcludeClipRect:
		w.bitten = true
	case metaIntersectClipRect: // Bottom, Right, Top, Left
		w.within(w.rect(n(3), n(2), n(1), n(0)))
	case metaSelectClipRegion:
		// A region is in units of the device the file was made on. An index
		// that names none takes the clipping away: programs write 0.
		i := u16(r, 0)
		w.clip, w.bitten = everywhere, i < len(w.objects) && w.objects[i].kind == region
	case metaPatBlt: // RasterOperation, Height, Width, YLeft, XLeft
		w.paints()
		w.pattern(u32(r, 0), n(5), n(4), n(3), n(2))
	case metaTextOut:
		w.paints()
		w.textOut(r)
	case metaExtTextOut:
		w.paints()
		w.extTextOut(r)
	case metaEscape: // [MS-WMF] 2.3.6.1: EscapeFunction, ByteCount, EscapeData
		if n := u16(r, 2); u16(r, 0) == escapeComment && n >= len(iconOnly) && n <= len(r)-4 && string(r[4:4+len(iconOnly)]) == iconOnly {
			w.icons++
		}
	case metaBitBlt, metaStretchBlt, metaDIBBitBlt, metaDIBStretchBlt, metaSetDIBToDev, metaStretchDIB:
		w.paints()
		w.blt(function, r, at)
	}
}

// blt plays the records that paint a bitmap ([MS-WMF] 2.3.1). Where it is
// and what of the bitmap is painted stand in front of it, the last number
// first.
func (w *wmf) blt(function int, r []byte, at int) {
	n := func(i int) float64 { return float64(i16(r, 2*i)) }
	rop, words := u32(r, 0), len(r)/2+3
	b := bitmap{rop: rop >> 16 & 0xFF}
	var bits int // where the bitmap is
	var x, y, cx, cy float64
	switch function {
	case metaStretchDIB: // 2.3.1.6
		b.usage, bits = u16(r, 4), 22
		b.src = part{n(6), n(5), n(4), n(3), fromBelow}
		x, y, cx, cy = n(10), n(9), n(8), n(7)
	case metaSetDIBToDev: // 2.3.1.4
		b.rop, b.usage, bits = srcCopy, u16(r, 0), 18
		b.src = part{n(4), n(3), n(6), n(5), fromBelow}
		b.scans = [2]int{u16(r, 4), u16(r, 2)}
		x, y, cx, cy = n(8), n(7), n(6), n(5)
	case metaDIBStretchBlt, metaStretchBlt: // 2.3.1.3 and 2.3.1.5
		if words == function>>8+3 {
			w.pattern(rop, n(10), n(9), n(8), n(7))
			return
		}
		bits = 20
		b.src = part{n(5), n(4), n(3), n(2), unsaid}
		x, y, cx, cy = n(9), n(8), n(7), n(6)
	default: // META_DIBBITBLT and META_BITBLT, 2.3.1.2 and 2.3.1.1
		if words == function>>8+3 {
			w.pattern(rop, n(8), n(7), n(6), n(5))
			return
		}
		bits = 16
		b.src = part{n(3), n(2), n(5), n(4), unsaid}
		x, y, cx, cy = n(7), n(6), n(5), n(4)
	}
	if function != metaBitBlt && function != metaStretchBlt && bits < len(r) {
		// A packed bitmap: the header, the colours, the pixels.
		b.readHeader(w.file, span{at + bits, at + len(r)}, span{}, true)
	}
	// else a Bitmap16 object, whose colours are those of some device: it
	// is something that is painted.
	w.image(&b, x, y, cx, cy)
}

// textOut is META_TEXTOUT ([MS-WMF] 2.3.3.20): StringLength, String, YStart,
// XStart.
func (w *wmf) textOut(r []byte) {
	n := i16(r, 0)
	at := 2 + (n+1)&^1
	if n == 0 {
		return
	}
	if n < 0 || at+4 > len(r) {
		w.unreadable()
		return
	}
	w.write(w.decode(r[2:2+n]), n, float64(i16(r, at+2)), float64(i16(r, at)), advance{})
}

// extTextOut is META_EXTTEXTOUT ([MS-WMF] 2.3.3.5): Y, X, StringLength,
// fwOpts, Rectangle, String, Dx.
func (w *wmf) extTextOut(r []byte) {
	n, options, at := i16(r, 4), u16(r, 6), 8
	if options&(etoOpaque|etoClipped) != 0 {
		if options&etoOpaque != 0 {
			b, along := w.rect(float64(i16(r, 8)), float64(i16(r, 10)), float64(i16(r, 12)), float64(i16(r, 14)))
			w.paint(shape{where: b, rect: along, fills: true, colour: w.ground})
		}
		at = 16
	}
	if n == 0 {
		return
	}
	if n < 0 || at+n > len(r) || options&etoGlyphIndex != 0 {
		w.unreadable()
		return
	}
	var a advance
	if dx := at + (n+1)&^1; dx+2*n <= len(r) {
		a.stated = true
		for i := range n {
			d := i16(r, dx+2*i)
			a.sum, a.open = a.sum+float64(d), d == 0
		}
	}
	w.write(w.decode(r[at:at+n]), n, float64(i16(r, 2)), float64(i16(r, 0)), a)
}

// fontOf reads a Font object ([MS-WMF] 2.2.1.2).
func fontOf(r []byte) font {
	f := font{height: float64(i16(r, 0)), width: float64(i16(r, 2)), angle: tenths(i16(r, 4))}
	if len(r) > 18 {
		f.charset = int(r[13])
		name, _, _ := bytes.Cut(r[18:min(len(r), 50)], []byte{0})
		f.symbol = symbol.ByName(string(name))
		f.looks = looks{name: string(name), family: r[17] & 0xF0, weight: i16(r, 8), italic: r[10] != 0, underline: r[11] != 0, strike: r[12] != 0}
	}
	return f
}

func tenths(v int) float64 { return float64(v%3600) / 1800 * math.Pi }

// decode returns text of 8-bit characters in the encoding of the font.
func (p *player) decode(b []byte) string {
	if p.font.symbol != symbol.None {
		wide := make([]byte, 0, 2*len(b))
		for _, c := range b {
			wide = utf8.AppendRune(wide, rune(c))
		}
		s, _ := symbol.Translate(nil, wide, p.font.symbol, p.font.symbol)
		return string(s)
	}
	page := charset.ForCharset(p.font.charset)
	if page <= 0 {
		// No code page: the one of the system, or a font of symbols that
		// is not known, whose codes are given as they are typed.
		page = 1252
	}
	s, _ := charset.DecodeCodePage(page, b)
	return s
}

// maxObjects is how many objects an index of 16 bits can name.
const maxObjects = 1 << 16

// create puts an object at the lowest index that is free.
func (w *wmf) create(o object) {
	if len(w.free) > 0 {
		w.objects[heap.Pop(&w.free).(int)] = o
	} else if len(w.objects) < maxObjects {
		w.objects = append(w.objects, o)
	}
}

// remove frees an index that has an object.
func (w *wmf) remove(i int) {
	if i < len(w.objects) && w.objects[i].kind != freed {
		w.objects[i] = object{kind: freed}
		heap.Push(&w.free, i)
	}
}

// indices is a heap of those that are free, the lowest first.
type indices []int

func (h indices) Len() int           { return len(h) }
func (h indices) Less(i, j int) bool { return h[i] < h[j] }
func (h indices) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *indices) Push(v any)        { *h = append(*h, v.(int)) }
func (h *indices) Pop() any {
	last := len(*h) - 1
	v := (*h)[last]
	*h = (*h)[:last]
	return v
}

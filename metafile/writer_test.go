// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"unicode/utf16"
)

// wmfFile writes a WMF file, a record at a time.
type wmfFile struct {
	box  [4]int16 // of META_PLACEABLE: left, top, right, bottom; none where it is empty
	recs []byte
}

// rec adds a record of words, the first of the record first, and after
// them tail.
func (w *wmfFile) rec(function int, words []int, tail ...byte) *wmfFile {
	if len(tail)%2 != 0 {
		tail = append(tail, 0)
	}
	w.recs = binary.LittleEndian.AppendUint32(w.recs, uint32(3+len(words)+len(tail)/2))
	w.recs = binary.LittleEndian.AppendUint16(w.recs, uint16(function))
	for _, v := range words {
		w.recs = binary.LittleEndian.AppendUint16(w.recs, uint16(v))
	}
	w.recs = append(w.recs, tail...)
	return w
}

// window sets the window from (x, y) to (x+cx, y+cy).
func (w *wmfFile) window(x, y, cx, cy int) *wmfFile {
	return w.rec(metaSetWindowOrg, []int{y, x}).rec(metaSetWindowExt, []int{cy, cx})
}

// font creates a font, which takes the index i, and selects it.
func (w *wmfFile) font(i, height, angle, charset int, name string) *wmfFile {
	b := append([]byte(name), 0)
	return w.rec(metaCreateFont, []int{height, 0, angle, angle, 400, 0, charset << 8, 0, 0}, b...).rec(metaSelectObject, []int{i})
}

// text writes META_EXTTEXTOUT, or where dx is nil META_TEXTOUT.
func (w *wmfFile) text(x, y int, s string, dx []int) *wmfFile {
	b := []byte(s)
	if len(b)%2 != 0 {
		b = append(b, 0)
	}
	if dx == nil {
		return w.rec(metaTextOut, []int{len(s)}, append(b, byte(y), byte(y>>8), byte(x), byte(x>>8))...)
	}
	for _, d := range dx {
		b = binary.LittleEndian.AppendUint16(b, uint16(d))
	}
	return w.rec(metaExtTextOut, []int{y, x, len(s), 0}, b...)
}

func (w *wmfFile) bytes() []byte {
	var b []byte
	if w.box != [4]int16{} {
		b = binary.LittleEndian.AppendUint32(b, placeable)
		b = append(b, 0, 0)
		for _, v := range w.box {
			b = binary.LittleEndian.AppendUint16(b, uint16(v))
		}
		b = append(b, 96, 0, 0, 0, 0, 0)
		sum := uint16(0)
		for i := 0; i < len(b); i += 2 {
			sum ^= binary.LittleEndian.Uint16(b[i:])
		}
		b = binary.LittleEndian.AppendUint16(b, sum)
	}
	recs := append(w.recs[:len(w.recs):len(w.recs)], 3, 0, 0, 0, 0, 0)
	b = append(b, 1, 0, 9, 0, 0, 3)
	b = binary.LittleEndian.AppendUint32(b, uint32(9+len(recs)/2))
	b = append(b, 16, 0)
	most := 0
	for i := 0; i < len(recs); i += 2 * int(binary.LittleEndian.Uint32(recs[i:])) {
		most = max(most, int(binary.LittleEndian.Uint32(recs[i:])))
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(most))
	b = append(b, 0, 0)
	return append(b, recs...)
}

// emfFile writes an EMF file of w by h pixels of a device of 100 pixels to
// 25.4 mm.
type emfFile struct {
	w, h int
	recs []byte
	n    int
}

func long(b []byte, v ...int) []byte {
	for _, v := range v {
		b = binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return b
}

func (e *emfFile) rec(kind int, fields []int, tail ...byte) *emfFile {
	for len(tail)%4 != 0 {
		tail = append(tail, 0)
	}
	e.recs = long(e.recs, kind, 8+4*len(fields)+len(tail))
	e.recs = append(long(e.recs, fields...), tail...)
	e.n++
	return e
}

// text writes EMR_EXTTEXTOUTW.
func (e *emfFile) text(x, y int, s string, dx []int) *emfFile {
	u := utf16.Encode([]rune(s))
	var b []byte
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	off := 0
	if dx != nil {
		off = 76 + len(b)
		b = long(b, dx...)
	}
	one := int(math.Float32bits(1))
	return e.rec(emrExtTextOutW, []int{0, 0, e.w, e.h, 1, one, one, x, y, len(u), 76, 0, 0, 0, -1, -1, off}, b...)
}

// font creates a font with the handle i and selects it.
func (e *emfFile) font(i, height, angle, charset int, name string) *emfFile {
	b := long(nil, height, 0, angle, angle, 400)
	b = append(b, 0, 0, 0, byte(charset), 0, 0, 0, 0)
	for _, c := range utf16.Encode([]rune(name)) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	b = append(b, make([]byte, 92-len(b))...)
	return e.rec(emrExtCreateFont, []int{i}, b...).rec(emrSelectObject, []int{i})
}

func (e *emfFile) bytes() []byte {
	recs := append(e.recs[:len(e.recs):len(e.recs)], long(nil, emrEOF, 20, 0, 0, 20)...)
	size := 100 + len(recs)
	b := long(nil, emrHeader, 100, 0, 0, e.w-1, e.h-1, 0, 0, e.w*2540/100, e.h*2540/100, 0x464D4520, 0x10000, size, e.n+2, 16, 0, 0, 0)
	b = long(b, 1000, 1000, 254, 254, 0, 0, 0)
	return append(b, recs...)
}

const emrHeader = 1

// dib returns a bitmap of m, its header with the table of colours and its
// pixels. Colours are told by depth: m is a Paletted image up to 8 bits.
func dib(m image.Image, depth int, topDown bool) (header, pixels []byte) {
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	stated := h
	if topDown {
		stated = -h
	}
	header = long(nil, 40, w, stated)
	header = binary.LittleEndian.AppendUint16(header, 1)
	header = binary.LittleEndian.AppendUint16(header, uint16(depth))
	header = long(header, 0, 0, 0, 0, 0, 0)
	if p, ok := m.(*image.Paletted); ok {
		for i := range 1 << depth {
			c := color.RGBA{}
			if i < len(p.Palette) {
				c = color.RGBAModel.Convert(p.Palette[i]).(color.RGBA)
			}
			header = append(header, c.B, c.G, c.R, 0)
		}
	}
	stride := (w*depth + 31) / 32 * 4
	for i := range h {
		y := h - 1 - i
		if topDown {
			y = i
		}
		row := make([]byte, stride)
		for x := range w {
			switch {
			case depth <= 8:
				v := m.(*image.Paletted).ColorIndexAt(x, y)
				row[x*depth/8] |= v << (8 - depth - x*depth%8)
			default:
				c := color.NRGBAModel.Convert(m.At(x, y)).(color.NRGBA)
				switch depth {
				case 16:
					binary.LittleEndian.PutUint16(row[2*x:], uint16(c.R>>3)<<10|uint16(c.G>>3)<<5|uint16(c.B>>3))
				case 24:
					row[3*x], row[3*x+1], row[3*x+2] = c.B, c.G, c.R
				case 32:
					row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = c.B, c.G, c.R, c.A
				}
			}
		}
		pixels = append(pixels, row...)
	}
	return header, pixels
}

// scene is a picture of which no part looks like another, in colours that
// 16 bits to a pixel have too.
func scene(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := func(n int) uint8 { c := uint8(n&31) << 3; return c | c>>5 }
			m.SetRGBA(x, y, color.RGBA{v(x * 31 / w), v(y * 31 / h), v((x/3 + y/2) * 7), 0xFF})
		}
	}
	return m
}

// numbered is scene in n colours.
func numbered(w, h, n int) *image.Paletted {
	p := make(color.Palette, n)
	for i := range p {
		p[i] = color.RGBA{uint8(i * 255 / (n - 1)), uint8(255 - i*255/(n-1)), uint8(i * 37), 0xFF}
	}
	m := image.NewPaletted(image.Rect(0, 0, w, h), p)
	for i := range m.Pix {
		x, y := i%w, i/w
		m.Pix[i] = uint8((x*x + 3*y + x*y/5) % n)
	}
	return m
}

// stretch writes META_STRETCHDIB of m at (x, y) with the size (cx, cy), of
// the part of it that src says: x, y, cx, cy.
func (w *wmfFile) stretch(m image.Image, depth int, src [4]int, x, y, cx, cy int) *wmfFile {
	head, pix := dib(m, depth, false)
	return w.rec(metaStretchDIB, []int{0x20, 0xCC, 0, src[3], src[2], src[1], src[0], cy, cx, y, x}, append(head, pix...)...)
}

// stretch writes EMR_STRETCHDIBITS with the operation rop.
func (e *emfFile) stretch(m image.Image, depth int, topDown bool, rop int, src [4]int, x, y, cx, cy int) *emfFile {
	head, pix := dib(m, depth, topDown)
	return e.rec(emrStretchDIBits, []int{0, 0, e.w - 1, e.h - 1, x, y, src[0], src[1], src[2], src[3],
		80, len(head), 80 + len(head), len(pix), 0, rop, cx, cy}, append(head, pix...)...)
}

const copies = 0x00CC0020 // SRCCOPY

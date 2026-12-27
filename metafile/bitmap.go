// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"math/bits"

	"github.com/go-fast-docs/go-fast-core/picture"
)

// bitmap is a device-independent bitmap that a record paints
// ([MS-WMF] 2.2.2.9).
type bitmap struct {
	rop   uint32 // the raster operation, the third byte of its code, or blends
	usage int    // what the table of colours holds, [MS-WMF] 2.1.1.6
	src   part   // what of it is painted
	scans [2]int // the first row that is there, and how many, where those are said
	where box    // where it is painted
	turn  picture.Turn
	askew bool // in another position than one of the eight
	// hidden says that clipping leaves less of it than where.
	hidden bool
	alpha  bool // its pixels have a transparency, and colours multiplied by it

	known bool // its header can be read and its pixels are there
	w, h  int
	depth int // bits to a pixel
	// topDown says that its first row is the upper one.
	topDown     bool
	compression uint32
	masks       [3]uint32 // of red, green and blue in a pixel of 16 or 32 bits
	colours     span      // the table of colours
	entry       int       // the bytes of one
	pixels      span
}

// span is a piece of the metafile. What is found of it holds no bytes, so
// that the file can be let go.
type span struct{ from, to int }

func (s span) size() int { return s.to - s.from }

func (s span) of(b []byte) []byte { return b[s.from:s.to] }

// part is a rectangle of a bitmap, in pixels.
type part struct {
	x, y, w, h float64
	from       origin
}

// origin is the row that the y of a part counts from.
type origin uint8

const (
	fromTop origin = iota
	// fromBelow is that of records of StretchDIBits and SetDIBitsToDevice,
	// for a bitmap stored from the bottom up.
	fromBelow
	// unsaid is where the specification does not say it and programs do
	// not agree: all rows are known, a part of them is not.
	unsaid
)

// The values of Compression ([MS-WMF] 2.1.1.7) that are read.
const (
	biRGB       = 0
	biRLE8      = 1
	biRLE4      = 2
	biBitFields = 3
)

// readHeader reads a BitmapCoreHeader or a BitmapInfoHeader, and what
// follows it ([MS-WMF] 2.2.2.2 and 2.2.2.3), at header in the metafile.
// Where the bitmap is packed, with no place for its pixels of its own,
// they come after the table of colours.
func (b *bitmap) readHeader(file []byte, header, pixels span, packed bool) {
	r := header.of(file)
	size, used := int64(u32(r, 0)), int64(0)
	switch {
	case size == 12 && len(r) >= 12:
		b.w, b.h, b.depth, b.entry = u16(r, 4), u16(r, 6), u16(r, 10), 3
	case size >= 40 && len(r) >= 40:
		b.w, b.h, b.depth, b.entry = i32(r, 4), i32(r, 8), u16(r, 14), 4
		b.compression, used = u32(r, 16), int64(u32(r, 32))
		if b.topDown = b.h < 0; b.topDown {
			b.h = -b.h
		}
	default:
		return
	}
	b.masks = [3]uint32{0xFF0000, 0xFF00, 0xFF}
	if b.depth == 16 {
		b.masks = [3]uint32{0x7C00, 0x3E0, 0x1F}
	}
	at := size
	if b.compression == biBitFields {
		// After a header of 40 bytes, or inside a longer one
		// ([MS-WMF] 2.2.2.4).
		for i := range b.masks {
			b.masks[i] = u32(r, 40+4*i)
		}
		at = max(at, 52)
	}
	if b.depth <= 8 {
		if most := int64(1) << b.depth; used == 0 || used > most {
			used = most
		}
	}
	end := at + used*int64(b.entry)
	if at > int64(len(r)) {
		return
	}
	b.colours = span{header.from + int(at), header.from + int(min(end, int64(len(r))))}
	if packed {
		if end > int64(len(r)) {
			return
		}
		pixels = span{header.from + int(end), header.to}
	}
	b.pixels = pixels
	b.known = b.usage == 0 && b.whole()
}

// whole reports whether b is of a kind that is decoded and all its pixels
// are there. So no more is made of one than the file has bytes for, but of
// one that is compressed, whose size package picture bounds.
func (b *bitmap) whole() bool {
	if b.w <= 0 || b.h <= 0 || b.w > maxSide || b.h > picture.MaxPixels/b.w {
		return false
	}
	switch b.compression {
	case biRGB:
		switch b.depth {
		case 1, 4, 8, 16, 24, 32:
		default:
			return false
		}
	case biBitFields:
		if b.depth != 16 && b.depth != 32 {
			return false
		}
	case biRLE8, biRLE4:
		return b.depth == 8 && b.compression == biRLE8 && !b.topDown || b.depth == 4 && b.compression == biRLE4 && !b.topDown
	default:
		return false
	}
	if b.scans != ([2]int{}) && (b.scans[0] != 0 || b.scans[1] < b.h) {
		return false
	}
	return int64(b.h) <= int64(b.pixels.size())/b.stride()
}

// maxSide bounds the width of a bitmap, a row of which is made at once. No
// device is as wide.
const maxSide = 1 << 16

// stride is the bytes of a row: each begins at a multiple of 4
// ([MS-WMF] 2.2.2.9).
func (b *bitmap) stride() int64 { return (int64(b.w)*int64(b.depth) + 31) / 32 * 4 }

// slack is by how many pixels the rectangle that is painted may be larger
// than the bitmap: some programs count one or two too many.
const slack = 4

// shown returns the pixels of the bitmap that are painted, counted from
// its upper left corner, and whether that is known.
func (b *bitmap) shown() (image.Rectangle, bool) {
	s := b.src
	if s.from == fromBelow && (b.topDown || s.h < 0) {
		s.from = unsaid
	}
	if s.w < 0 {
		s.x, s.w = s.x+s.w, -s.w
	}
	if s.h < 0 {
		s.y, s.h = s.y+s.h, -s.h
	}
	if s.from == fromBelow {
		s.y = float64(b.h) - s.y - s.h
	}
	if !(s.x >= -slack && s.y >= -slack && s.x+s.w <= float64(b.w)+slack && s.y+s.h <= float64(b.h)+slack) {
		return image.Rectangle{}, false
	}
	near := func(v float64) int { return int(math.Round(v)) }
	r := image.Rect(near(s.x), near(s.y), near(s.x+s.w), near(s.y+s.h)).Intersect(image.Rect(0, 0, b.w, b.h))
	return r, !r.Empty() && (s.from != unsaid || r.Dy() == b.h)
}

var errBitmap = errors.New("a bitmap whose bytes are not there")

// palette returns the colours of a bitmap of up to 8 bits to a pixel. One
// that the table does not have is black.
func (b *bitmap) palette(file []byte) color.Palette {
	t, p := b.colours.of(file), make(color.Palette, 1<<b.depth)
	for i := range p {
		c := color.RGBA{A: 0xFF}
		if at := i * b.entry; at+3 <= len(t) {
			c.B, c.G, c.R = t[at], t[at+1], t[at+2] // RGBQuad, [MS-WMF] 2.2.2.20
		}
		p[i] = c
	}
	return p
}

// indices writes the numbers of the colours in the row y, counted from
// the upper one, to row. rows is what expand made of a compressed bitmap.
func (b *bitmap) indices(row []byte, rows []byte, pixels []byte, y int) {
	if rows != nil {
		copy(row, rows[y*b.w:][:b.w])
		return
	}
	in := b.row(pixels, y)
	switch b.depth {
	case 8:
		copy(row, in)
	case 4:
		for x := range row {
			row[x] = in[x/2] >> (4 * (1 - x&1)) & 15
		}
	case 1:
		for x := range row {
			row[x] = in[x/8] >> (7 - x&7) & 1
		}
	}
}

// row returns the bytes of the row y, counted from the upper one.
func (b *bitmap) row(pixels []byte, y int) []byte {
	if !b.topDown {
		y = b.h - 1 - y
	}
	stride := int(b.stride())
	return pixels[y*stride:][:stride]
}

// expand returns the numbers of the colours of a compressed bitmap
// ([MS-WMF] 3.1.6), a byte to each, the upper row first. A pixel that the
// codes pass over is 0.
func (b *bitmap) expand(ctx context.Context, in []byte) ([]byte, error) {
	out := make([]byte, b.w*b.h)
	nibbles := b.compression == biRLE4
	x, y := 0, 0
	for i, since := 0, 0; i+2 <= len(in) && y < b.h; since++ {
		if since&4095 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		count, v := int(in[i]), in[i+1]
		i += 2
		row := out[(b.h-1-y)*b.w:][:b.w]
		switch {
		case count > 0:
			for k := 0; k < count && x < b.w; k, x = k+1, x+1 {
				switch {
				case !nibbles:
					row[x] = v
				case k&1 == 0:
					row[x] = v >> 4
				default:
					row[x] = v & 15
				}
			}
		case v == 0:
			x, y = 0, y+1
		case v == 1:
			return out, nil
		case v == 2:
			if i+2 > len(in) {
				return out, nil
			}
			x, y = x+int(in[i]), y+int(in[i+1])
			i += 2
		default:
			size := int(v)
			if nibbles {
				size = (size + 1) / 2
			}
			for k := 0; k < int(v) && x < b.w; k, x = k+1, x+1 {
				at := i + k
				if nibbles {
					at = i + k/2
				}
				if at >= len(in) {
					return out, nil
				}
				switch {
				case !nibbles:
					row[x] = in[at]
				case k&1 == 0:
					row[x] = in[at] >> 4
				default:
					row[x] = in[at] & 15
				}
			}
			i += (size + 1) &^ 1
		}
	}
	return out, nil
}

// channel returns the part of v that mask has, as 8 bits: fewer are filled
// up with the first of them again, so that all of them set is 255.
func channel(v, mask uint32) byte {
	if mask == 0 {
		return 0
	}
	low := bits.TrailingZeros32(mask)
	n := bits.Len32(mask >> low)
	v = v & mask >> low << (32 - n)
	for ; n < 8; n *= 2 {
		v |= v >> n
	}
	return byte(v >> 24)
}

// rgba writes the colours of the row y, counted from the upper one, to
// row, 4 bytes each.
func (b *bitmap) rgba(row []byte, pixels []byte, y int) {
	in := b.row(pixels, y)
	plain := b.masks == [3]uint32{0xFF0000, 0xFF00, 0xFF}
	for x := range b.w {
		p := row[4*x:][:4:4]
		p[3] = 0xFF
		switch {
		case b.depth == 24:
			c := in[3*x:][:3:3]
			p[0], p[1], p[2] = c[2], c[1], c[0]
		case b.depth == 32 && plain:
			c := in[4*x:][:4:4]
			p[0], p[1], p[2] = c[2], c[1], c[0]
			if b.alpha {
				// The colours are no more than the transparency, as
				// image.RGBA has them.
				p[0], p[1], p[2], p[3] = min(c[2], c[3]), min(c[1], c[3]), min(c[0], c[3]), c[3]
			}
		default:
			v := uint32(le.Uint16(in[b.depth/8*x:]))
			if b.depth == 32 {
				v = le.Uint32(in[4*x:])
			}
			p[0], p[1], p[2] = channel(v, b.masks[0]), channel(v, b.masks[1]), channel(v, b.masks[2])
		}
	}
}

// onto paints b on the part at (left, top) of a picture of which out holds
// the rows, with its raster operation.
func (b *bitmap) onto(ctx context.Context, out *image.RGBA, left, top int, file []byte) error {
	from, ok := b.shown()
	if !ok {
		return errBitmap
	}
	pixels := b.pixels.of(file)
	var colours color.Palette
	var rows []byte
	if b.depth <= 8 {
		colours = b.palette(file)
		if b.compression != biRGB {
			var err error
			if rows, err = b.expand(ctx, pixels); err != nil {
				return err
			}
		}
	}
	first, right, down := steps(b.turn, from.Dx(), from.Dy(), out.Stride/4)
	first += top*(out.Stride/4) + left
	row, numbers := make([]byte, 4*b.w), []byte(nil)
	if colours != nil {
		numbers = make([]byte, b.w)
	}
	for y := from.Min.Y; y < from.Max.Y; y++ {
		if (y-from.Min.Y)&15 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if colours != nil {
			b.indices(numbers, rows, pixels, y)
			for x, v := range numbers {
				c := colours[v].(color.RGBA)
				p := row[4*x:][:4:4]
				p[0], p[1], p[2], p[3] = c.R, c.G, c.B, c.A
			}
		} else {
			b.rgba(row, pixels, y)
		}
		at := 4 * (first + (y-from.Min.Y)*down)
		for x := from.Min.X; x < from.Max.X; x, at = x+1, at+4*right {
			s, d := row[4*x:][:4:4], out.Pix[at:][:4:4]
			switch b.rop {
			case srcCopy:
				copy(d, s)
			case srcAnd:
				d[0], d[1], d[2] = d[0]&s[0], d[1]&s[1], d[2]&s[2]
			case srcPaint:
				d[0], d[1], d[2] = d[0]|s[0], d[1]|s[1], d[2]|s[2]
			case srcInvert:
				d[0], d[1], d[2] = d[0]^s[0], d[1]^s[1], d[2]^s[2]
			}
		}
	}
	return nil
}

// steps is Turn.Steps where the rows of the picture shown are stride
// pixels apart.
func steps(t picture.Turn, w, h, stride int) (first, right, down int) {
	sw, sh := t.Size(w, h)
	right, down = 1, stride
	if t&picture.Left != 0 {
		first, right = sw-1, -1
	}
	if t&picture.Up != 0 {
		first, down = first+(sh-1)*stride, -stride
	}
	if t&picture.Swap != 0 {
		right, down = down, right
	}
	return first, right, down
}

// numbered returns b as a picture of a table of colours, for one that is
// painted alone.
func (b *bitmap) numbered(ctx context.Context, file []byte) (image.Image, error) {
	from, ok := b.shown()
	if !ok {
		return nil, errBitmap
	}
	pixels := b.pixels.of(file)
	var rows []byte
	if b.compression != biRGB {
		var err error
		if rows, err = b.expand(ctx, pixels); err != nil {
			return nil, err
		}
	}
	w, h := b.turn.Size(from.Dx(), from.Dy())
	out := image.NewPaletted(image.Rect(0, 0, w, h), b.palette(file))
	first, right, down := steps(b.turn, from.Dx(), from.Dy(), w)
	row := make([]byte, b.w)
	for y := from.Min.Y; y < from.Max.Y; y++ {
		if (y-from.Min.Y)&63 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		b.indices(row, rows, pixels, y)
		at := first + (y-from.Min.Y)*down
		for _, v := range row[from.Min.X:from.Max.X] {
			out.Pix[at] = v
			at += right
		}
	}
	return out, nil
}

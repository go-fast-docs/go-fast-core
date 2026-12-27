// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"encoding/binary"
	"errors"
	"image"
	"io"
	"math"
	"math/bits"
)

// Writing JPEG.
//
// Pictures of many pages are written as JPEG, and most of the time that
// making one took was image/jpeg's. This writer does the same (baseline,
// the tables of ITU-T T.81, Annex K, scaled to Quality, one pair of colour
// samples for four pixels) in less than half the time, and its bytes do not
// depend on the version of Go: image/jpeg's changed between two of them.
//
//   - The transform is that of Arai, Agui and Nakajima, which leaves a
//     factor on each coefficient that goes into the division by the table.
//   - The colour samples are made of the sums of four pixels, not of four
//     colour samples.
//   - A block of one tone, as blank paper is, is not transformed.
//
// Each product is converted to float32 by name before it is added to
// anything: without that, Go may do both in one step on the processors that
// can, and the bytes would not be the same on all of them.

// jpegQuants are the tables for brightness and for colour (K.1), in the
// order of the zigzag.
var jpegQuants = [2][64]uint8{
	{
		16, 11, 12, 14, 12, 10, 16, 14, 13, 14, 18, 17, 16, 19, 24, 40,
		26, 24, 22, 22, 24, 49, 35, 37, 29, 40, 58, 51, 61, 60, 57, 51,
		56, 55, 64, 72, 92, 78, 64, 68, 87, 69, 55, 56, 80, 109, 81, 87,
		95, 98, 103, 104, 103, 62, 77, 113, 121, 112, 100, 120, 92, 101, 103, 99,
	},
	{
		17, 18, 18, 24, 21, 24, 47, 26, 26, 47, 99, 66, 56, 66, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99,
		99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99,
	},
}

// jpegCodes are the Huffman codes (K.3): for brightness those of the first
// coefficient and of the others, then the same for colour.
var jpegCodes = [4]struct {
	count [16]uint8 // how many codes have each length, from 1 bit
	value []uint8   // what they stand for, in their order
}{
	{[16]uint8{0, 1, 5, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0}, []uint8{
		0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b,
	}},
	{[16]uint8{0, 2, 1, 3, 3, 2, 4, 3, 5, 5, 4, 4, 0, 0, 1, 125}, []uint8{
		0x01, 0x02, 0x03, 0x00, 0x04, 0x11, 0x05, 0x12, 0x21, 0x31, 0x41, 0x06, 0x13, 0x51, 0x61, 0x07,
		0x22, 0x71, 0x14, 0x32, 0x81, 0x91, 0xa1, 0x08, 0x23, 0x42, 0xb1, 0xc1, 0x15, 0x52, 0xd1, 0xf0,
		0x24, 0x33, 0x62, 0x72, 0x82, 0x09, 0x0a, 0x16, 0x17, 0x18, 0x19, 0x1a, 0x25, 0x26, 0x27, 0x28,
		0x29, 0x2a, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3a, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48, 0x49,
		0x4a, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58, 0x59, 0x5a, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68, 0x69,
		0x6a, 0x73, 0x74, 0x75, 0x76, 0x77, 0x78, 0x79, 0x7a, 0x83, 0x84, 0x85, 0x86, 0x87, 0x88, 0x89,
		0x8a, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97, 0x98, 0x99, 0x9a, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7,
		0xa8, 0xa9, 0xaa, 0xb2, 0xb3, 0xb4, 0xb5, 0xb6, 0xb7, 0xb8, 0xb9, 0xba, 0xc2, 0xc3, 0xc4, 0xc5,
		0xc6, 0xc7, 0xc8, 0xc9, 0xca, 0xd2, 0xd3, 0xd4, 0xd5, 0xd6, 0xd7, 0xd8, 0xd9, 0xda, 0xe1, 0xe2,
		0xe3, 0xe4, 0xe5, 0xe6, 0xe7, 0xe8, 0xe9, 0xea, 0xf1, 0xf2, 0xf3, 0xf4, 0xf5, 0xf6, 0xf7, 0xf8,
		0xf9, 0xfa,
	}},
	{[16]uint8{0, 3, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0}, []uint8{
		0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b,
	}},
	{[16]uint8{0, 2, 1, 2, 4, 4, 3, 4, 7, 5, 4, 4, 0, 1, 2, 119}, []uint8{
		0x00, 0x01, 0x02, 0x03, 0x11, 0x04, 0x05, 0x21, 0x31, 0x06, 0x12, 0x41, 0x51, 0x07, 0x61, 0x71,
		0x13, 0x22, 0x32, 0x81, 0x08, 0x14, 0x42, 0x91, 0xa1, 0xb1, 0xc1, 0x09, 0x23, 0x33, 0x52, 0xf0,
		0x15, 0x62, 0x72, 0xd1, 0x0a, 0x16, 0x24, 0x34, 0xe1, 0x25, 0xf1, 0x17, 0x18, 0x19, 0x1a, 0x26,
		0x27, 0x28, 0x29, 0x2a, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3a, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48,
		0x49, 0x4a, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58, 0x59, 0x5a, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68,
		0x69, 0x6a, 0x73, 0x74, 0x75, 0x76, 0x77, 0x78, 0x79, 0x7a, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87,
		0x88, 0x89, 0x8a, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97, 0x98, 0x99, 0x9a, 0xa2, 0xa3, 0xa4, 0xa5,
		0xa6, 0xa7, 0xa8, 0xa9, 0xaa, 0xb2, 0xb3, 0xb4, 0xb5, 0xb6, 0xb7, 0xb8, 0xb9, 0xba, 0xc2, 0xc3,
		0xc4, 0xc5, 0xc6, 0xc7, 0xc8, 0xc9, 0xca, 0xd2, 0xd3, 0xd4, 0xd5, 0xd6, 0xd7, 0xd8, 0xd9, 0xda,
		0xe2, 0xe3, 0xe4, 0xe5, 0xe6, 0xe7, 0xe8, 0xe9, 0xea, 0xf2, 0xf3, 0xf4, 0xf5, 0xf6, 0xf7, 0xf8,
		0xf9, 0xfa,
	}},
}

// jpegZigzag is where the coefficients stand in a block, by rows, in the
// order they are written in.
var jpegZigzag = [64]uint8{
	0, 1, 8, 16, 9, 2, 3, 10, 17, 24, 32, 25, 18, 11, 4, 5,
	12, 19, 26, 33, 40, 48, 41, 34, 27, 20, 13, 6, 7, 14, 21, 28,
	35, 42, 49, 56, 57, 50, 43, 36, 29, 22, 15, 23, 30, 37, 44, 51,
	58, 59, 52, 45, 38, 31, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63,
}

// jpegCode is a Huffman code: its bits, and in the lowest eight how many
// they are.
type jpegCode uint32

// jpegTables is what follows from the tables above.
var jpegTables = func() (t struct {
	quant [2][64]uint8   // scaled, in the order of the zigzag
	by    [2][64]float32 // what a coefficient is multiplied by, by rows
	codes [4][256]jpegCode
}) {
	var factor [8]float64 // that the transform leaves on a row or a column
	for i := range factor {
		factor[i] = 1
		if i > 0 {
			factor[i] = math.Sqrt2 * math.Cos(float64(i)*math.Pi/16)
		}
	}
	for i := range t.quant {
		for k, at := range jpegZigzag {
			q := min(max((int(jpegQuants[i][k])*(200-2*Quality)+50)/100, 1), 255)
			t.quant[i][k] = uint8(q)
			t.by[i][at] = float32(1 / (8 * float64(q) * factor[at/8] * factor[at%8]))
		}
	}
	for i, c := range jpegCodes {
		code, k := uint32(0), 0
		for n, count := range c.count {
			for range count {
				t.codes[i][c.value[k]] = jpegCode(code<<8 | uint32(n+1))
				code++
				k++
			}
			code <<= 1
		}
	}
	return t
}()

// jpegWriter writes one picture.
type jpegWriter struct {
	w    io.Writer
	err  error
	buf  []byte
	acc  uint64 // bits not yet in buf, the last written lowest
	n    uint   // how many
	last [3]int32
	// The samples of 16 by 16 pixels: the brightness of four blocks, and
	// the colours.
	y      [4][64]float32
	cb, cr [64]float32
	// edge is those pixels where they reach past the picture, which ends
	// with its last row and column again.
	edge [16 * 16 * 4]uint8
}

// WriteJPEG writes the picture as a JPEG of Quality: of one component for an
// *image.Gray, and else of three, with one pair of colour samples for four
// pixels. The opacity of a picture is not looked at. Its bytes are the same
// on every processor and with every version of Go. The error is w's, or says
// that the picture has more than 65,535 columns or rows, or none; w is
// written to at least once for every 16 rows, so that one that gives an
// error ends it.
func WriteJPEG(w io.Writer, img image.Image) error {
	b := img.Bounds()
	if b.Dx() >= 1<<16 || b.Dy() >= 1<<16 {
		return errors.New("a JPEG has at most 65,535 columns and rows")
	}
	if b.Empty() {
		return errors.New("a picture of no pixels")
	}
	e := &jpegWriter{w: w, buf: make([]byte, 0, 16<<10)}
	gray, isGray := img.(*image.Gray)
	e.header(b.Dx(), b.Dy(), isGray)
	if isGray {
		e.gray(gray)
	} else {
		e.colour(img)
	}
	// The last byte is filled with ones.
	e.put(0x7F, 7)
	e.drain()
	e.buf = append(e.buf, 0xFF, 0xD9)
	e.flush()
	return e.err
}

// header writes what stands before the samples: the markers, in the order
// image/jpeg has them in.
func (e *jpegWriter) header(w, h int, gray bool) {
	n, ids := 3, "\x22\x11\x11"
	if gray {
		n, ids = 1, "\x11"
	}
	marker := func(m byte, size int) {
		e.buf = append(e.buf, 0xFF, m, byte((size+2)>>8), byte(size+2))
	}
	e.buf = append(e.buf, 0xFF, 0xD8)
	marker(0xDB, 2*65)
	for i, q := range jpegTables.quant {
		e.buf = append(append(e.buf, byte(i)), q[:]...)
	}
	marker(0xC0, 6+3*n)
	e.buf = append(e.buf, 8, byte(h>>8), byte(h), byte(w>>8), byte(w), byte(n))
	for i := range n {
		e.buf = append(e.buf, byte(i+1), ids[i], byte(min(i, 1)))
	}
	codes, size := jpegCodes[:min(2*n, 4)], 0
	for _, c := range codes {
		size += 17 + len(c.value)
	}
	marker(0xC4, size)
	for i, c := range codes {
		e.buf = append(append(append(e.buf, "\x00\x10\x01\x11"[i]), c.count[:]...), c.value...)
	}
	marker(0xDA, 4+2*n)
	e.buf = append(e.buf, byte(n))
	for i := range n {
		e.buf = append(e.buf, byte(i+1), byte(min(i, 1)*0x11))
	}
	e.buf = append(e.buf, 0, 63, 0)
}

// flush gives w what is written.
func (e *jpegWriter) flush() {
	if e.err == nil {
		_, e.err = e.w.Write(e.buf)
	}
	e.buf = e.buf[:0]
}

// put writes the n lowest bits of v, which has no others; n is at most 32.
func (e *jpegWriter) put(v uint32, n uint) {
	if e.n+n > 64 {
		e.drain()
	}
	e.acc = e.acc<<n | uint64(v)
	e.n += n
}

// drain moves the whole bytes of acc into buf: with a 0 after each 0xFF.
func (e *jpegWriter) drain() {
	for e.n >= 32 {
		v := uint32(e.acc >> (e.n - 32))
		e.n -= 32
		if !hasFF(v) {
			e.buf = binary.BigEndian.AppendUint32(e.buf, v)
			continue
		}
		for s := 24; s >= 0; s -= 8 {
			if e.buf = append(e.buf, byte(v>>s)); byte(v>>s) == 0xFF {
				e.buf = append(e.buf, 0)
			}
		}
	}
	for e.n >= 8 {
		e.n -= 8
		if v := byte(e.acc >> e.n); v == 0xFF {
			e.buf = append(e.buf, v, 0)
		} else {
			e.buf = append(e.buf, v)
		}
	}
}

// hasFF reports whether one of the bytes of v is 0xFF.
func hasFF(v uint32) bool {
	v = ^v // whether one is 0
	return (v-0x01010101)&^v&0x80808080 != 0
}

// gray writes the samples of a picture of one component.
func (e *jpegWriter) gray(m *image.Gray) {
	b := m.Rect
	block := &e.y[0]
	for y := b.Min.Y; y < b.Max.Y && e.err == nil; y += 8 {
		for x := b.Min.X; x < b.Max.X; x += 8 {
			src, stride := m.Pix[m.PixOffset(x, y):], m.Stride
			if x+8 > b.Max.X || y+8 > b.Max.Y {
				for j := range 8 {
					row := m.Pix[m.PixOffset(b.Min.X, min(y+j, b.Max.Y-1)):]
					for i := range 8 {
						e.edge[8*j+i] = row[min(x+i, b.Max.X-1)-b.Min.X]
					}
				}
				src, stride = e.edge[:], 8
			}
			first := binary.LittleEndian.Uint64(src)
			same := first == uint64(src[0])*0x0101010101010101
			for j := range 8 {
				row := src[j*stride:][:8]
				same = same && binary.LittleEndian.Uint64(row) == first
				d := block[8*j:][:8]
				for i, v := range row {
					d[i] = float32(int32(v) - 128)
				}
			}
			e.block(block, 0, 0, same)
			if len(e.buf) >= 15<<10 {
				e.flush()
			}
		}
		e.flush()
	}
}

// colour writes the samples of a picture of three components.
func (e *jpegWriter) colour(img image.Image) {
	b := img.Bounds()
	rgba, _ := img.(*image.RGBA)
	ycc, _ := img.(*image.YCbCr)
	for y := b.Min.Y; y < b.Max.Y && e.err == nil; y += 16 {
		for x := b.Min.X; x < b.Max.X; x += 16 {
			var same [6]bool
			switch {
			case ycc != nil:
				e.loadYCC(ycc, x, y)
			case rgba != nil && x+16 <= b.Max.X && y+16 <= b.Max.Y:
				same = e.load(rgba.Pix[rgba.PixOffset(x, y):], rgba.Stride)
			default:
				for j := range 16 {
					sy := min(y+j, b.Max.Y-1)
					for i := range 16 {
						sx, d := min(x+i, b.Max.X-1), e.edge[4*(16*j+i):][:4]
						if rgba != nil {
							copy(d, rgba.Pix[rgba.PixOffset(sx, sy):][:3])
							continue
						}
						cr, cg, cb, _ := img.At(sx, sy).RGBA()
						d[0], d[1], d[2] = uint8(cr>>8), uint8(cg>>8), uint8(cb>>8)
					}
				}
				same = e.load(e.edge[:], 16*4)
			}
			for i := range e.y {
				e.block(&e.y[i], 0, 0, same[i])
			}
			e.block(&e.cb, 1, 1, same[4])
			e.block(&e.cr, 1, 2, same[5])
			if len(e.buf) >= 12<<10 {
				e.flush()
			}
		}
		e.flush()
	}
}

// load makes the samples of 16 by 16 pixels of four bytes each, the first
// three of which are the colour: the brightness of each and, of each four,
// the colour of their mean. It says which of the blocks are of one tone:
// all of them, or none is said to be.
func (e *jpegWriter) load(pix []byte, stride int) (same [6]bool) {
	const rgb = 0x00FFFFFF
	first := binary.LittleEndian.Uint32(pix) & rgb
	other := uint32(0)
	for j := 0; j < 16; j += 2 {
		r0, r1 := pix[j*stride:][:64], pix[(j+1)*stride:][:64]
		c0, c1 := e.cb[4*j:][:8], e.cr[4*j:][:8]
		for half := range 2 {
			d := e.y[j>>3<<1|half][j&7*8:][:16]
			s0, s1 := r0[32*half:][:32], r1[32*half:][:32]
			for i := 0; i < 8; i += 2 {
				p, q := binary.LittleEndian.Uint64(s0[4*i:]), binary.LittleEndian.Uint64(s1[4*i:])
				a, b, c, g := uint32(p)&rgb, uint32(p>>32)&rgb, uint32(q)&rgb, uint32(q>>32)&rgb
				other |= (a ^ first) | (b ^ first) | (c ^ first) | (g ^ first)
				d[i], d[i+1], d[i+8], d[i+9] = bright(a), bright(b), bright(c), bright(g)
				// The sums of the four, of red and of blue in one number.
				rb := a&0xFF00FF + b&0xFF00FF + c&0xFF00FF + g&0xFF00FF
				sr, sb := int32(rb&0xFFFF), int32(rb>>16)
				sg := int32(a>>8&0xFF + b>>8&0xFF + c>>8&0xFF + g>>8&0xFF)
				k := half*4 + i/2
				c0[k] = float32((-11056*sr - 21712*sg + 32768*sb + 1<<17) >> 18)
				c1[k] = float32((32768*sr - 27440*sg - 5328*sb + 1<<17) >> 18)
			}
		}
	}
	if other == 0 {
		same = [6]bool{true, true, true, true, true, true}
	}
	return same
}

// bright is the brightness of a colour, red lowest, less 128.
func bright(c uint32) float32 {
	return float32(int32((19595*(c&0xFF)+38470*(c>>8&0xFF)+7471*(c>>16)+1<<15)>>16) - 128)
}

// loadYCC makes the samples of 16 by 16 pixels of a picture that has its
// brightness and colours already.
func (e *jpegWriter) loadYCC(m *image.YCbCr, x, y int) {
	right, bottom := m.Rect.Max.X-1, m.Rect.Max.Y-1
	for j := range 16 {
		sy := min(y+j, bottom)
		row := m.Y[m.YOffset(m.Rect.Min.X, sy):]
		for i := range 16 {
			e.y[j>>3<<1|i>>3][j&7*8+i&7] = float32(int32(row[min(x+i, right)-m.Rect.Min.X]) - 128)
		}
	}
	for j := range 8 {
		for i := range 8 {
			var cb, cr int32
			for k := range 4 {
				at := m.COffset(min(x+2*i+k&1, right), min(y+2*j+k>>1, bottom))
				cb += int32(m.Cb[at])
				cr += int32(m.Cr[at])
			}
			e.cb[8*j+i], e.cr[8*j+i] = float32((cb+2)>>2-128), float32((cr+2)>>2-128)
		}
	}
}

// block writes the block b, which is changed, with the tables of kind (0
// for brightness, 1 for colour) as one of component c. same says that its
// samples are all the same.
func (e *jpegWriter) block(b *[64]float32, kind, c int, same bool) {
	first, rest := &jpegTables.codes[2*kind], &jpegTables.codes[2*kind+1]
	by := &jpegTables.by[kind]
	var q [64]int32
	var some uint64 // which coefficients are not 0, by the zigzag
	if same {
		q[0] = nearest(float32(64 * b[0] * by[0]))
	} else {
		transform(b)
		for k, at := range jpegZigzag {
			v := nearest(float32(b[at&63] * by[at&63]))
			q[k] = v
			some |= uint64(uint32(v|-v)>>31) << k
		}
	}
	// The first is written as what it is more than that of the block
	// before.
	d := q[0] - e.last[c]
	e.last[c] = q[0]
	e.code(first, 0, d)
	some &^= 1
	at := 0
	for ; some != 0; some &= some - 1 {
		k := bits.TrailingZeros64(some)
		run := k - at - 1
		for ; run > 15; run -= 16 {
			z := rest[0xF0]
			e.put(uint32(z>>8), uint(z&0xFF))
		}
		e.code(rest, uint32(run), q[k&63])
		at = k
	}
	if at < 63 {
		z := rest[0]
		e.put(uint32(z>>8), uint(z&0xFF))
	}
}

// code writes a coefficient after run others that are 0: the code of that
// and of how many bits it has, and those.
func (e *jpegWriter) code(codes *[256]jpegCode, run uint32, v int32) {
	sign := v >> 31
	n := uint(bits.Len32(uint32((v ^ sign) - sign)))
	c := codes[(run<<4|uint32(n))&0xFF]
	e.put(uint32(c>>8)<<n|uint32(v+sign)&(1<<n-1), uint(c&0xFF)+n)
}

// nearest is the whole number nearest to v, for a v of a coefficient.
func nearest(v float32) int32 { return int32(v+(1<<14+0.5)) - 1<<14 }

// transform is the cosine transform of a block, of its rows and then of its
// columns, with a factor left on each coefficient (jpegTables.by).
func transform(b *[64]float32) {
	for i := 0; i < 64; i += 8 {
		r := b[i:][:8:8]
		r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7] = transform8(r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7])
	}
	for i := range 8 {
		c := b[i:][:57:57]
		c[0], c[8], c[16], c[24], c[32], c[40], c[48], c[56] = transform8(c[0], c[8], c[16], c[24], c[32], c[40], c[48], c[56])
	}
}

func transform8(a0, a1, a2, a3, a4, a5, a6, a7 float32) (_, _, _, _, _, _, _, _ float32) {
	const (
		c4    = 0.707106781186547524 // cos(4 pi/16)
		c6    = 0.382683432365089772 // cos(6 pi/16)
		c2sc6 = 0.541196100146196985 // cos(2 pi/16) - cos(6 pi/16)
		c2pc6 = 1.306562964876376527 // cos(2 pi/16) + cos(6 pi/16)
	)
	s0, d0 := a0+a7, a0-a7
	s1, d1 := a1+a6, a1-a6
	s2, d2 := a2+a5, a2-a5
	s3, d3 := a3+a4, a3-a4
	// The even ones.
	p, r := s0+s3, s0-s3
	q, s := s1+s2, s1-s2
	z := float32(c4 * float32(s+r))
	// The odd ones.
	u, v, w := d3+d2, d2+d1, d1+d0
	z5 := float32(c6 * float32(u-w))
	z2 := float32(c2sc6*u) + z5
	z4 := float32(c2pc6*w) + z5
	z3 := float32(c4 * v)
	e, f := d0+z3, d0-z3
	return p + q, e + z4, r + z, f - z2, p - q, f + z2, r - z, e - z4
}

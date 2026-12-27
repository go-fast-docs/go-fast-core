// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import "bytes"

// JPEG is what a JPEG says of itself before its first scan: enough to
// know what decoding it costs before anything is allocated for it.
type JPEG struct {
	Width, Height int
	Components    int
	IDs           [4]byte // of the components
	Progressive   bool
	JFIF          bool      // it has JFIF's marker
	Adobe         int       // the transformation of Adobe's marker, -1 for none
	Scan          int       // where the first scan is in the data
	Scans         int       // how many there are
	size          int       // the bytes of the whole file
	maxH, maxV    int       // the greatest sampling factors
	factors       [4][2]int // the sampling factors of each component, across and down
}

// Bounds on the pictures that are decoded.
const (
	// MaxPixels bounds the pixels of one picture.
	MaxPixels = 1 << 28
	// MaxBytes bounds the memory that making one picture takes.
	MaxBytes = 1 << 30
	// MaxScans bounds the scans of a JPEG. Each goes over the whole
	// picture however few bytes it has; a progressive JPEG has about 10.
	MaxScans = 100
)

// ReadJPEG reads the header of a JPEG; ok is false where it has none that
// can be read.
func ReadJPEG(data []byte) (h JPEG, ok bool) {
	h.Adobe = -1
	h.Scan = JPEGSegments(data, func(marker byte, p []byte) {
		switch {
		case marker == 0xE0 && bytes.HasPrefix(p, []byte("JFIF\x00")):
			h.JFIF = true
		case marker == 0xEE && len(p) >= 12 && bytes.HasPrefix(p, []byte("Adobe")):
			h.Adobe = int(p[11])
		case isFrame(marker) && h.Components == 0 && len(p) >= 6 && int(p[5]) <= 4 && len(p) >= 6+3*int(p[5]):
			h.Height, h.Width, h.Components = int(p[1])<<8|int(p[2]), int(p[3])<<8|int(p[4]), int(p[5])
			h.Progressive = marker == 0xC2
			for c := range h.Components {
				h.IDs[c] = p[6+3*c]
				h.factors[c] = [2]int{int(p[7+3*c] >> 4), int(p[7+3*c] & 15)}
				h.maxH, h.maxV = max(h.maxH, h.factors[c][0]), max(h.maxV, h.factors[c][1])
			}
		}
	})
	if h.Scan == 0 || h.Components == 0 || h.Width == 0 || h.Height == 0 || h.maxH == 0 || h.maxV == 0 {
		return h, false
	}
	// The coded pixels cannot hold the marker of a scan.
	h.Scans, h.size = bytes.Count(data[h.Scan:], []byte{0xFF, 0xDA}), len(data)
	return h, true
}

// isFrame reports whether a marker begins a frame: SOF0 to SOF15, but for
// DHT, JPG and DAC.
func isFrame(m byte) bool { return m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC }

// JPEGSegments calls each with the marker and the content of every
// segment of a JPEG before its first scan, and returns where that is, 0
// for none.
func JPEGSegments(data []byte, each func(marker byte, p []byte)) (scan int) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return 0
	}
	for i := 2; i+4 <= len(data); {
		m := data[i+1]
		switch {
		case data[i] != 0xFF, m == 0xFF:
			i++ // not a marker, which decoders pass over, or a fill byte
			continue
		case m == 0, m == 1, m >= 0xD0 && m <= 0xD8:
			i += 2 // no segment
			continue
		case m == 0xD9:
			return 0
		case m == 0xDA:
			return i
		}
		n := int(data[i+2])<<8 | int(data[i+3])
		if n < 2 || i+2+n > len(data) {
			return 0
		}
		each(m, data[i+4:i+2+n])
		i += 2 + n
	}
	return 0
}

// Floor is what each picture that is made counts for beside its size: one
// of a single pixel takes its decoder, its encoder and the bytes around
// it.
//
// What a picture counts for against the room for pictures
// (gofastcore's DecodeBudget.TakePicture) is the same in all the
// libraries, and known from its header before it is made:
//
//	a JPEG  Floor + file + max(blocks, made) + blocks*(scans-1)/4
//	a PNG   Floor + 8*file + 16*rows + size*px, size 1 with a table of
//	        colours, 8 of 16 bits, else 4
//	a Source  Floor + read + 16*rows + size*px, read and size as
//	        Source.Cost has them
//
//	file    the bytes of the file. They are gone over each time, whatever
//	        they hold. Those of a PNG can be the codes of a compressor and
//	        nothing that is coded, at 60 ns a byte, where a pixel takes 3
//	        to 10
//	px      its pixels, also where only a part of them is given: all are
//	        decoded
//	blocks  the samples of the blocks of a JPEG: its width and its height
//	        each rounded up to whole blocks (8 times the greatest sampling
//	        factor), times its components
//	made    the bytes of the pixels made: the components times px for one
//	        that is only turned or mirrored (File)
//	rows    those of a PNG as it is stored, and as it is written in the
//	        position that has the most, each of which takes its time with
//	        one pixel in it
//
// Beside that each file counts once for Floor and its bytes, for reading
// its header (Open), also where it is then refused.
const Floor = 1024

// Cost returns what decoding the JPEG takes, and making of it a picture
// of made bytes of pixels: held is the most memory at once, and counts
// what it counts for (Floor): what one scan and the encoder take, and a
// quarter of it for every scan after the first. All follows from the
// header, so what is left for the pictures after it is the same whether
// it can be decoded or not.
func (h *JPEG) Cost(made int64) (held, counts int64) {
	mw, mh := 8*h.maxH, 8*h.maxV
	// The decoder makes whole blocks, of each component as if none had
	// fewer samples than another.
	blocks := int64((h.Width+mw-1)/mw*mw) * int64((h.Height+mh-1)/mh*mh) * int64(h.Components)
	planes := blocks
	if h.Progressive {
		planes *= 5 // four bytes more for each coefficient, until the end
	}
	px := int64(h.Width) * int64(h.Height)
	counts = Floor + int64(h.size) + max(blocks, made) + blocks*int64(max(h.Scans-1, 0))/4
	// The samples side by side, and the picture.
	return max(planes+px*int64(h.Components)+made, counts), counts
}

// planes returns the bytes of the samples as image/jpeg decodes them, and
// of their coefficients, which a progressive one has beside them until its
// end.
func (h *JPEG) planes() int64 {
	mw, mh := 8*h.maxH, 8*h.maxV
	whole := int64((h.Width+mw-1)/mw*mw) * int64((h.Height+mh-1)/mh*mh)
	n := whole * int64(h.Components)
	f := &h.factors
	if h.Components >= 3 && f[0] == [2]int{h.maxH, h.maxV} && f[1] == [2]int{1, 1} && f[2] == f[1] &&
		(h.maxH == 1 || h.maxH == 2 || h.maxH == 4) && h.maxV <= 2 {
		// Colour of fewer samples than the brightness has is kept so; any
		// other is spread out.
		n = whole*int64(h.Components-2) + 2*whole/int64(h.maxH*h.maxV)
	}
	if h.Progressive {
		n *= 5
	}
	return n
}

// Fits reports whether the JPEG is within the bounds on one picture, for
// a picture of made bytes.
func (h *JPEG) Fits(made int64) bool {
	held, _ := h.Cost(made)
	return int64(h.Width)*int64(h.Height) <= MaxPixels && h.Scans <= MaxScans && held <= MaxBytes
}

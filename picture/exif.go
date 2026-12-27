// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// tagOrientation is the entry of EXIF data that says how the picture is
// shown.
const tagOrientation = 0x0112

// orientations is the position that each value of it states, by where it
// says the first row and the first column stored are shown.
var orientations = [9]Turn{
	1: 0,                // at the top, at the left
	2: Left,             // at the top, at the right
	3: Left | Up,        // at the bottom, at the right
	4: Up,               // at the bottom, at the left
	5: Swap,             // at the left, at the top
	6: Swap | Left,      // at the right, at the top
	7: Swap | Left | Up, // at the right, at the bottom
	8: Swap | Up,        // at the left, at the bottom
}

// Orientation returns the position that the EXIF data of a JPEG or PNG asks
// for, and the zero Turn for one that states none, or that is upright, and
// for any other data. A camera held on its side stores the picture lying
// and states there how to turn it.
//
// Whether a picture is shown so depends on what shows the document: web
// browsers turn it, while Word, PowerPoint and what shows a PDF do not. So
// nothing in this package looks at it unasked: a library whose documents
// are shown so gives it to Marks.Place, or to PlaceWeb.
//
// It is read as Chromium reads it, which Firefox mostly does too: of the
// EXIF segments of a JPEG before its first scan, or the eXIf chunks of a
// PNG before its pixels whose checksum is right, the first decides, and in
// its first directory the first entry of one value of 16 bits that is 1 to
// 8. Neither browser turns a WebP file.
//
// Only what stands before the pixels says it. whole reports whether data
// has all of that: if not, more of the file can give another answer. All
// of that is gone over, which takes as long as it is large: a library asks
// once for each picture, and keeps the Stored for the blocks that show it.
func Orientation(data []byte) (t Turn, whole bool) {
	read := false
	first := func(p []byte) {
		if read {
			return
		}
		read = true
		found := false
		eachOrientation(p, func(order binary.ByteOrder, kind uint16, count uint32, value []byte) {
			if v := order.Uint16(value); !found && kind == exifShort && count == 1 && v >= 1 && v <= 8 {
				t, found = orientations[v], true
			}
		})
	}
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		whole = JPEGSegments(data, func(m byte, p []byte) {
			if isEXIF(m, p) {
				first(p[6:])
			}
		}) > 0
	case isPNG(data):
		whole = exifChunks(data, false, func(chunk []byte) { first(chunk[8 : len(chunk)-4]) })
	default:
		whole = len(data) >= len(pngSignature)
	}
	return t, whole
}

// Upright returns the JPEG or PNG with the orientation that its EXIF data
// states made 1, upright, for a picture that its document shows as it is
// stored: a program that is given the picture alone then does not turn it.
// That is data itself where none is stated but 1, else a copy that differs
// from it in nothing else, but for the checksum of the chunk in a PNG. What
// is made of a picture (File.Shown) has no EXIF data and needs this not.
func Upright(data []byte) []byte {
	var out []byte
	// set sets what p, a piece of data, states, and reports whether it did.
	set := func(p []byte) (done bool) {
		eachOrientation(p, func(order binary.ByteOrder, kind uint16, count uint32, value []byte) {
			// Some programs follow also what Orientation does not: each
			// entry of any EXIF data is set.
			var one [4]byte
			switch {
			case kind == exifShort && count == 1:
				order.PutUint16(one[:], 1)
				copy(one[2:], value[2:])
			case kind == exifShort && count == 2:
				order.PutUint16(one[:], 1)
				order.PutUint16(one[2:], 1)
			case kind == exifLong && count == 1:
				order.PutUint32(one[:], 1)
			default:
				return // not a value that stands here
			}
			if bytes.Equal(value, one[:]) {
				return
			}
			if out == nil {
				out = bytes.Clone(data)
			}
			copy(out[offset(data, value):], one[:])
			done = true
		})
		return done
	}
	if isPNG(data) {
		exifChunks(data, true, func(chunk []byte) {
			p := chunk[8 : len(chunk)-4]
			// Before that of a JPEG it has six bytes more, which some
			// programs take here too.
			if p = bytes.TrimPrefix(p, []byte("Exif\x00\x00")); set(p) {
				made := out[offset(data, chunk):][:len(chunk)]
				binary.BigEndian.PutUint32(made[len(made)-4:], crc32.ChecksumIEEE(made[4:len(made)-4]))
			}
		})
	} else {
		JPEGSegments(data, func(m byte, p []byte) {
			if isEXIF(m, p) {
				set(p[6:])
			}
		})
	}
	if out == nil {
		return data
	}
	return out
}

// offset returns where in data p begins, which is a piece of it: that
// follows from how much of it is left after its beginning.
func offset(data, p []byte) int { return cap(data) - cap(p) }

func isPNG(data []byte) bool { return bytes.HasPrefix(data, []byte(pngSignature)) }

// exifChunks calls each with every chunk of EXIF data of a PNG, from its
// length to its checksum, that is all there and whose checksum is right:
// programs pass over the others. It goes from the length of a chunk to the
// next one, once, up to the first chunk of pixels, which it reports to have
// come to, or with all to the end.
func exifChunks(data []byte, all bool, each func(chunk []byte)) (pixels bool) {
	for p := data[len(pngSignature):]; len(p) >= 8; {
		size, kind := int64(binary.BigEndian.Uint32(p))+12, string(p[4:8])
		if kind == "IDAT" && !all {
			return true
		}
		if size > int64(len(p)) {
			return false // cut short, or no length
		}
		if kind == "eXIf" && crc32.ChecksumIEEE(p[4:size-4]) == binary.BigEndian.Uint32(p[size-4:]) {
			each(p[:size])
		}
		p = p[size:]
	}
	return false
}

// The types of the values of EXIF data that an orientation has.
const (
	exifShort = 3 // 16 bits
	exifLong  = 4 // 32 bits
)

func isEXIF(marker byte, p []byte) bool {
	// Four letters, a zero, and one more byte, which is to be zero.
	return marker == 0xE1 && len(p) > 6 && bytes.HasPrefix(p, []byte("Exif\x00"))
}

// eachOrientation calls each for every entry of an orientation in the
// first directory of EXIF data, a TIFF file: the type of its values, how
// many there are, and the four bytes where those stand that fit there. The
// directory ends where p does, whatever it states, and is gone over once.
func eachOrientation(p []byte, each func(order binary.ByteOrder, kind uint16, count uint32, value []byte)) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(p, []byte("MM\x00*")):
		order = binary.BigEndian
	case bytes.HasPrefix(p, []byte("II*\x00")):
		order = binary.LittleEndian
	default:
		return
	}
	if len(p) < 8 {
		return
	}
	at := int64(order.Uint32(p[4:]))
	if at+2 > int64(len(p)) {
		return
	}
	p = p[at:]
	entries := int(order.Uint16(p))
	for p = p[2:]; entries > 0 && len(p) >= 12; entries, p = entries-1, p[12:] {
		if order.Uint16(p) == tagOrientation {
			each(order, order.Uint16(p[2:]), order.Uint32(p[4:]), p[8:12])
		}
	}
}

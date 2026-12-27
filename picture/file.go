// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"sync"
)

// Quality is the quality JPEG is written at.
const Quality = 92

// ErrLimit is a picture that is not decoded because of the bounds on one
// (MaxPixels, MaxBytes, MaxScans) or on all of a document.
var ErrLimit = errors.New("decoding it would take more than the limits allow")

// File is a PNG or JPEG file that is to be given in another position or
// colours, or a picture inside a file of another kind.
type File struct {
	head
	data []byte
	src  Source // the picture, where it is not the file
}

// Source is a picture that a file of another kind holds, such as the
// bitmap of a metafile, for Marks.PlaceSource. What it says before Pixels
// is called follows from headers. Its data is written as a PNG.
type Source interface {
	// Size is the width and the height of the picture in pixels, both
	// above zero.
	Size() (width, height int)
	// Cost is how many bytes of its file Pixels goes over, the most memory
	// that it takes, with the pixels it returns, and how many bytes a pixel
	// of those has: 1 to 4.
	Cost() (read, held int64, size int)
	// Pixels returns the picture: an image of package image that the
	// standard library's PNG encoder writes, with the bounds
	// (0, 0)-(width, height). file is the
	// file that holds it, the data of the image it was placed on. It ends
	// soon after ctx does, with its error, and may be called by several
	// goroutines at once.
	Pixels(ctx context.Context, file []byte) (image.Image, error)
}

// open is Open, or the same for src where that is not nil.
func open(data []byte, src Source) (*File, error) {
	if src == nil {
		return Open(data)
	}
	w, h := src.Size()
	if w <= 0 || h <= 0 {
		return nil, errors.New("a picture of no size")
	}
	if int64(h) > MaxPixels/int64(w) {
		return nil, ErrLimit
	}
	read, held, size := src.Cost()
	// As for a PNG: what is turned and written beside what Pixels takes.
	pixels, side := int64(size)*int64(w)*int64(h), int64(max(w, h))
	f := &File{data: data, src: src}
	f.width, f.height, f.bytes = w, h, len(data)
	f.decoded, f.turned, f.written = held, pixels, pixels+8*(int64(size)*side+1)
	f.counts = Floor + read + 16*(int64(h)+side) + pixels
	if f.held = f.decoded + f.turned + f.written; f.held > MaxBytes {
		return nil, ErrLimit
	}
	return f, nil
}

// head is what the header of a file says, for as long as the file itself
// is needed no more.
type head struct {
	jpeg          bool
	gray          bool // the file is of gray pixels
	profile       bool // the JPEG's colour profile fits the one written
	bare          bool // of four inks, and nothing says how they are stored
	width, height int
	bytes         int
	held, counts  int64
	// Of the memory making a picture takes (takes): what is decoded, what
	// turning all of it takes beside that, and the most of its file.
	decoded, turned, written int64
}

// Open reads the header of a PNG or JPEG file. The error says why it
// cannot be decoded; it is ErrLimit for one past the bounds on one
// picture.
//
// It goes over the file: a caller counts that before (Floor), and opens a
// file once, however often it is shown. A File may be used by several
// goroutines at once.
func Open(data []byte) (*File, error) {
	var h head
	var err error
	switch {
	case bytes.HasPrefix(data, []byte(pngSignature)):
		h, err = openPNG(data)
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		h, err = openJPEG(data)
	default:
		err = errors.New("not a PNG or JPEG file")
	}
	if err != nil {
		return nil, err
	}
	h.bytes = len(data)
	return &File{head: h, data: data}, nil
}

func openJPEG(data []byte) (h head, err error) {
	j, ok := ReadJPEG(data)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return h, err
	}
	if !ok || j.Width != cfg.Width || j.Height != cfg.Height {
		return h, errors.New("a JPEG whose header cannot be read")
	}
	// Made as it is decoded, which takes as much again; of four inks, four
	// bytes of RGB.
	made := int64(j.Components) * int64(j.Width) * int64(j.Height)
	if !j.Fits(made) {
		return h, ErrLimit
	}
	h = head{jpeg: true, gray: j.Components == 1, profile: j.Components != 4, bare: j.Components == 4 && j.Adobe < 0, width: j.Width, height: j.Height}
	h.held, h.counts = j.Cost(made)
	px := int64(j.Width) * int64(j.Height)
	h.decoded, h.turned, h.written = j.planes(), made, min(made, 2*px)
	if j.Components == 4 {
		// The inks side by side, after which the planes are let go.
		h.decoded, h.turned = h.decoded+4*px, max(made-h.decoded, 0)
	}
	if h.profile {
		// By itself, and in the file.
		profile := 2 * int64(profileSize(data))
		h.held, h.written = h.held+profile, h.written+profile
	}
	return h, nil
}

// adobe is the start of a JPEG with the marker of Adobe's programs, which
// image/jpeg asks for to decode four inks. It says that they are stored
// inverted, and those of a file without it are taken to be so: Pillow,
// Firefox and Chromium all take them so, with the marker or without it.
const adobe = "\xFF\xD8\xFF\xEE\x00\x0EAdobe\x00\x64\x00\x00\x00\x00\x00"

const pngSignature = "\x89PNG\r\n\x1a\n"

func openPNG(data []byte) (h head, err error) {
	if len(data) < pngColoursAt || string(data[12:16]) != "IHDR" {
		if _, err = png.DecodeConfig(bytes.NewReader(data)); err == nil {
			err = io.ErrUnexpectedEOF
		}
		return h, err
	}
	// As numbers of 64 bits: image/png reads a size past the bounds as a
	// fault on a processor of 32.
	w, ht := int64(binary.BigEndian.Uint32(data[16:])), int64(binary.BigEndian.Uint32(data[20:]))
	if w > 0 && ht > MaxPixels/w {
		return h, ErrLimit
	}
	if w == 0 || ht == 0 {
		return h, errors.New("a picture of no size")
	}
	if _, err = png.DecodeConfig(bytes.NewReader(data)); err != nil {
		return h, err
	}
	// The bytes of a pixel as it is decoded, at the most: by bit depth and
	// colour type, which stand after the size (gray and colour get alpha
	// where one value is declared transparent).
	size := int64(4)
	depth, colour := data[24], data[25]
	switch {
	case colour == 3:
		size = 1
	case depth == 16:
		size = 8
	}
	pixels, rows := size*w*ht, ht+max(w, ht)
	h = head{gray: colour&2 == 0, width: int(w), height: int(ht)}
	h.counts = Floor + 8*int64(len(data)) + 16*rows + pixels
	// Decoded, and beside that the passes of an interlaced one, or turned,
	// and then the file written. The decoder holds two rows, and the
	// encoder six of those written, as wide as the picture is high for one
	// laid on its side.
	row := 8 * (size*max(w, ht) + 1)
	h.written = pixels
	for _, chunk := range pngColours(data) {
		h.written += int64(len(chunk))
	}
	if h.held = 2*pixels + row + h.written; h.held > MaxBytes {
		return h, ErrLimit
	}
	h.decoded, h.turned = pixels+row, pixels
	if data[28] != 0 {
		h.decoded += pixels // interlaced: its passes
	}
	return h, nil
}

// Bounds returns the box of all the pixels of the picture.
func (f *File) Bounds() image.Rectangle { return image.Rect(0, 0, f.width, f.height) }

// Cost returns what making another picture of the file takes: the most
// memory held at once, and what it counts for against the room for
// pictures (Floor).
func (f *File) Cost() (held, counts int64) { return f.held, f.counts }

// takes returns the most memory that making the picture in box takes at
// once, in the position t: nearer to it than what Cost says, which is the
// same for all that is made of a file.
func (f *File) takes(box image.Rectangle, t Turn) int64 {
	n := f.decoded + f.written
	if t != 0 {
		n += f.turned / (int64(f.width) * int64(f.height)) * int64(box.Dx()) * int64(box.Dy())
	}
	return n
}

// Shown returns the pixels in the box of the picture, which is inside it,
// in the position t as a file of the same format: a PNG with the same
// pixels, or a JPEG of Quality. What the file says of its colours goes
// with it where they are of the same kind (JPEGProfile, pngColours); one
// of four inks is made RGB (Inks). Nothing else the file holds besides its
// pixels (EXIF, the resolution, text) is in the file returned.
//
// The error is ctx's where that ended, else it says why the file cannot
// be decoded.
func (f *File) Shown(ctx context.Context, box image.Rectangle, t Turn) (data []byte, err error) {
	if box.Empty() || !box.In(f.Bounds()) {
		return nil, errors.New("pixels it has not")
	}
	defer func() {
		if r := recover(); r != nil {
			data, err = nil, fmt.Errorf("decoding it failed: %v", r)
		}
	}()
	var img image.Image
	if f.src != nil {
		img, err = f.src.Pixels(ctx, f.data)
	} else if f.jpeg {
		// An end is put after it: a JPEG that has all its pixels and no
		// end is whole.
		start, rest := []byte(nil), f.data
		if f.bare {
			start, rest = []byte(adobe), f.data[2:]
		}
		img, err = jpeg.Decode(&contextReader{ctx, io.MultiReader(bytes.NewReader(start), bytes.NewReader(rest), bytes.NewReader([]byte{0xFF, 0xD9}))})
	} else {
		img, err = png.Decode(&contextReader{ctx, bytes.NewReader(f.data)})
	}
	if err == nil {
		img, err = t.image(ctx, img, f.Bounds(), box)
	}
	if err != nil {
		return nil, err
	}
	out := &pieces{ctx: ctx}
	if f.jpeg {
		if err = WriteJPEG(out, img); err != nil {
			return nil, err
		}
		if f.profile {
			return out.join(2, JPEGProfile(f.data)), nil
		}
		return out.join(0), nil
	}
	err = encodePNG(out, img)
	gray := isGray(img)
	letGo(img)
	if err != nil {
		return nil, err
	}
	if f.src == nil && f.gray == gray {
		return out.join(pngColoursAt, pngColours(f.data)...), nil
	}
	return out.join(0), nil
}

// encodePNG writes a PNG. The state of a compressor, under a megabyte
// with the rows of a small picture, is kept for the next one, as a
// document can have thousands of small ones; that of a large one is not.
func encodePNG(w io.Writer, img image.Image) error {
	if b := img.Bounds(); b.Dx() > 1<<10 || b.Dy() > 1<<10 {
		return png.Encode(w, img)
	}
	return smallPNG.Encode(w, img)
}

var smallPNG = png.Encoder{BufferPool: &pngBuffers{}}

type pngBuffers struct{ p sync.Pool }

func (b *pngBuffers) Get() *png.EncoderBuffer {
	buf, _ := b.p.Get().(*png.EncoderBuffer)
	return buf
}

func (b *pngBuffers) Put(buf *png.EncoderBuffer) { b.p.Put(buf) }

// letGo takes the pixels away from a picture that was written: the state
// that is kept for the next one holds it.
func letGo(img image.Image) {
	switch m := img.(type) {
	case *image.Gray:
		m.Pix = nil
	case *image.Gray16:
		m.Pix = nil
	case *image.Paletted:
		m.Pix = nil
	case *image.RGBA:
		m.Pix = nil
	case *image.NRGBA:
		m.Pix = nil
	case *image.RGBA64:
		m.Pix = nil
	case *image.NRGBA64:
		m.Pix = nil
	}
}

func isGray(img image.Image) bool {
	m := img.ColorModel()
	return m == color.GrayModel || m == color.Gray16Model
}

// image returns the box of img, as image/png or image/jpeg decoded it, in
// the position t: of the same kind, so that the encoders write it as it
// was, but for four inks, which are made RGB. The header of its file says
// its bounds are whole.
func (t Turn) image(ctx context.Context, img image.Image, whole, box image.Rectangle) (image.Image, error) {
	if img.Bounds() != whole {
		return nil, errors.New("a picture of another size than its header says")
	}
	tw, th := t.Size(box.Dx(), box.Dy())
	r := image.Rect(0, 0, tw, th)
	rows := &rows{ctx: ctx}
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok && t == 0 {
		// The encoders write a part of a picture from where it is.
		if img = s.SubImage(box); img.ColorModel() != color.CMYKModel {
			return img, ctx.Err()
		}
		m := img.(*image.CMYK)
		made := &image.RGBA{Pix: m.Pix, Stride: m.Stride, Rect: r}
		inksToRGBA(made, rows)
		return made, ctx.Err()
	}
	var out image.Image
	switch m := img.(type) {
	case *image.Gray:
		out = &image.Gray{Pix: t.turned(m.Pix, m.Stride, 1, box, rows), Stride: tw, Rect: r}
	case *image.Gray16:
		out = &image.Gray16{Pix: t.turned(m.Pix, m.Stride, 2, box, rows), Stride: 2 * tw, Rect: r}
	case *image.Paletted:
		out = &image.Paletted{Pix: t.turned(m.Pix, m.Stride, 1, box, rows), Stride: tw, Rect: r, Palette: m.Palette}
	case *image.RGBA:
		out = &image.RGBA{Pix: t.turned(m.Pix, m.Stride, 4, box, rows), Stride: 4 * tw, Rect: r}
	case *image.NRGBA:
		out = &image.NRGBA{Pix: t.turned(m.Pix, m.Stride, 4, box, rows), Stride: 4 * tw, Rect: r}
	case *image.RGBA64:
		out = &image.RGBA64{Pix: t.turned(m.Pix, m.Stride, 8, box, rows), Stride: 8 * tw, Rect: r}
	case *image.NRGBA64:
		out = &image.NRGBA64{Pix: t.turned(m.Pix, m.Stride, 8, box, rows), Stride: 8 * tw, Rect: r}
	case *image.CMYK:
		made := &image.RGBA{Pix: t.turned(m.Pix, m.Stride, 4, box, rows), Stride: 4 * tw, Rect: r}
		inksToRGBA(made, rows)
		out = made
	case *image.YCbCr:
		out = t.ycbcr(m, box, rows)
	default:
		return nil, errors.New("a picture of pixels that are not known")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// inksToRGBA makes the pixels of m, which are four inks each, RGB.
func inksToRGBA(m *image.RGBA, rows *rows) {
	inks := InkColours()
	w := 4 * m.Rect.Dx()
	for y := range m.Rect.Dy() {
		if rows.ended(w) {
			return
		}
		row := m.Pix[y*m.Stride:][:w]
		for ; len(row) >= 4; row = row[4:] {
			p := row[:4:4]
			p[0], p[1], p[2] = inks.RGB(p[0], p[1], p[2], p[3])
			p[3] = 255
		}
	}
}

// ycbcr turns a picture of luminance and chrominance without making
// colours of them. Each pixel gets its own chrominance: pixels that share
// one stored side by side can be shown one above the other.
func (t Turn) ycbcr(m *image.YCbCr, box image.Rectangle, rows *rows) *image.YCbCr {
	w, h := box.Dx(), box.Dy()
	tw, th := t.Size(w, h)
	out := &image.YCbCr{
		Y: t.turned(m.Y, m.YStride, 1, box, rows), Cb: make([]byte, w*h), Cr: make([]byte, w*h),
		YStride: tw, CStride: tw, SubsampleRatio: image.YCbCrSubsampleRatio444, Rect: image.Rect(0, 0, tw, th),
	}
	wide := 1 // the pixels along a row that share their chrominance
	switch m.SubsampleRatio {
	case image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420:
		wide = 2
	case image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410:
		wide = 4
	}
	first, right, down := t.Steps(w, h)
	for y := range h {
		if rows.ended(2 * w) {
			break
		}
		c, at := m.COffset(0, box.Min.Y+y), first+y*down
		cb, cr := m.Cb[c:], m.Cr[c:]
		for x := range w {
			sx := (box.Min.X + x) / wide
			out.Cb[at], out.Cr[at] = cb[sx], cr[sx]
			at += right
		}
	}
	return out
}

// rows looks at the end of the context while rows of pixels are gone
// over: before a row, once for 64 KB of them.
type rows struct {
	ctx   context.Context
	since int
	over  bool
}

// ended reports whether the context has ended before a row of n bytes.
func (r *rows) ended(n int) bool {
	if r.since -= n; r.since < 0 && !r.over {
		r.since = 1 << 16
		r.over = r.ctx.Err() != nil
	}
	return r.over
}

// turned returns the pixels in the box of a picture, in the position t,
// row after row. A pixel is size bytes of pix, whose rows are stride
// bytes apart.
func (t Turn) turned(pix []byte, stride, size int, box image.Rectangle, rows *rows) []byte {
	w, h := box.Dx(), box.Dy()
	out := make([]byte, w*h*size)
	first, right, down := t.Steps(w, h)
	for y := range h {
		if rows.ended(w * size) {
			break
		}
		row, at := pix[(box.Min.Y+y)*stride+box.Min.X*size:][:w*size], first+y*down
		if size == 1 {
			for _, v := range row {
				out[at] = v
				at += right
			}
			continue
		}
		for x := 0; x < len(row); x += size {
			copy(out[at*size:][:size], row[x:])
			at += right
		}
	}
	return out
}

// maxProfile bounds the colour profile that goes with a picture. Every
// picture made of a file has it, however small it is; those of printers
// take half a megabyte to two.
const maxProfile = 4 << 20

// JPEGProfile returns the segments of a JPEG that hold its colour
// profile, which go after the first two bytes of one written from its
// pixels: none where they take more than 4 MiB.
func JPEGProfile(from []byte) []byte {
	size := profileSize(from)
	if size == 0 {
		return nil
	}
	profile := make([]byte, 0, size)
	JPEGSegments(from, func(m byte, p []byte) {
		if isProfile(m, p) {
			n := len(p) + 2
			profile = append(append(profile, 0xFF, m, byte(n>>8), byte(n)), p...)
		}
	})
	return profile
}

func profileSize(from []byte) int {
	size := 0
	JPEGSegments(from, func(m byte, p []byte) {
		if isProfile(m, p) {
			size += 4 + len(p)
		}
	})
	if size > maxProfile {
		return 0
	}
	return size
}

func isProfile(m byte, p []byte) bool {
	return m == 0xE2 && bytes.HasPrefix(p, []byte("ICC_PROFILE\x00"))
}

// pngColoursAt is where the chunks of pngColours go: after the header.
const pngColoursAt = 33

// pngColours returns the chunks of a PNG that say what its colours are,
// the first of each kind, but for a profile of more than maxProfile. They
// stand before its palette and its pixels, and it was decoded: they are
// whole. They are pieces of from.
func pngColours(from []byte) (chunks [][]byte) {
	var gamma, chroma, srgb, profile bool
	for i := pngColoursAt; i+12 <= len(from); {
		n := int64(binary.BigEndian.Uint32(from[i:]))
		if n > int64(len(from)-i-12) {
			break
		}
		var had *bool
		switch string(from[i+4 : i+8]) {
		case "PLTE", "IDAT", "IEND":
			return chunks
		case "gAMA":
			had = &gamma
		case "cHRM":
			had = &chroma
		case "sRGB":
			had = &srgb
		case "iCCP":
			had = &profile
		}
		end := i + 12 + int(n)
		if had != nil && !*had {
			if *had = true; n <= maxProfile {
				chunks = append(chunks, from[i:end])
			}
		}
		i = end
	}
	return chunks
}

// contextReader ends the decoding of a picture when the context ends, and
// pieces its writing.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// pieces takes the bytes of a file in pieces, which are put together once
// it is whole: a buffer that grows holds up to three times as much.
type pieces struct {
	ctx  context.Context
	p    [][]byte
	size int
}

func (w *pieces) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n := len(b)
	for len(b) > 0 {
		last := len(w.p) - 1
		if last < 0 || len(w.p[last]) == cap(w.p[last]) {
			w.p = append(w.p, make([]byte, 0, min(max(w.size, 512), 1<<20)))
			last++
		}
		k := min(len(b), cap(w.p[last])-len(w.p[last]))
		w.p[last] = append(w.p[last], b[:k]...)
		b = b[k:]
		w.size += k
	}
	return n, nil
}

// join returns what was written, with what is in put before the byte at.
func (w *pieces) join(at int, in ...[]byte) []byte {
	size := w.size
	for _, p := range in {
		size += len(p)
	}
	out := make([]byte, 0, size)
	for _, p := range w.p {
		if len(in) > 0 && len(out)+len(p) >= at {
			k := at - len(out)
			out = append(out, p[:k]...)
			for _, b := range in {
				out = append(out, b...)
			}
			p, in = p[k:], nil
		}
		out = append(out, p...)
	}
	return out
}

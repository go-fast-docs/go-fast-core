// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
)

func read(t testing.TB, name string, data []byte) *Info {
	t.Helper()
	i, err := Read(context.Background(), data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return i
}

// shows checks that data holds the one picture want.
func shows(t *testing.T, name string, data []byte, want image.Image) {
	t.Helper()
	p := read(t, name, data).Picture
	if p == nil {
		t.Errorf("%s: no picture", name)
		return
	}
	got, err := p.Pixels(context.Background(), data)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	w, h := p.Size()
	if got.Bounds() != image.Rect(0, 0, w, h) || got.Bounds().Size() != want.Bounds().Size() {
		t.Errorf("%s: %v, said to be %dx%d, want %v", name, got.Bounds(), w, h, want.Bounds())
		return
	}
	o := want.Bounds().Min
	for y := range h {
		for x := range w {
			a, b := color.NRGBAModel.Convert(got.At(x, y)), color.NRGBAModel.Convert(want.At(o.X+x, o.Y+y))
			if a != b {
				t.Errorf("%s: (%d, %d) is %v, want %v", name, x, y, a, b)
				return
			}
		}
	}
}

// turned is m seen from behind: mirrored left to right, or upside down.
func turned(m image.Image, left, up bool) image.Image {
	b := m.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			fx, fy := x, y
			if left {
				fx = b.Dx() - 1 - x
			}
			if up {
				fy = b.Dy() - 1 - y
			}
			out.Set(x, y, m.At(b.Min.X+fx, b.Min.Y+fy))
		}
	}
	return out
}

func drawing() *emfFile   { return &emfFile{w: 120, h: 80} }
func placedWMF() *wmfFile { return (&wmfFile{box: [4]int16{0, 0, 120, 80}}).window(0, 0, 120, 80) }

// TestPicture: a bitmap that is all a metafile paints is its picture, the
// right way up and the part that is painted. Wine's GDI draws the same from
// every one of these files.
func TestPicture(t *testing.T) {
	m := scene(60, 40)
	all, part := [4]int{0, 0, 60, 40}, [4]int{5, 4, 40, 20}
	// The rows of a part count from the lowest, or from the upper one.
	below, top := m.SubImage(image.Rect(5, 16, 45, 36)), m.SubImage(image.Rect(5, 4, 45, 24))
	for _, c := range []struct {
		name string
		data []byte
		want image.Image
	}{
		{"whole", drawing().stretch(m, 24, false, copies, all, 0, 0, 120, 80).bytes(), m},
		{"upper row first", drawing().stretch(m, 24, true, copies, all, 0, 0, 120, 80).bytes(), m},
		{"32 bits", drawing().stretch(m, 32, false, copies, all, 0, 0, 120, 80).bytes(), m},
		{"16 bits", drawing().stretch(m, 16, false, copies, all, 0, 0, 120, 80).bytes(), m},
		{"part", drawing().stretch(m, 24, false, copies, part, 0, 0, 120, 80).bytes(), below},
		{"a part said two pixels too large", drawing().stretch(m, 24, false, copies, [4]int{0, 0, 62, 40}, 0, 0, 120, 80).bytes(), m},
		{"mirrored up", drawing().stretch(m, 24, false, copies, all, 0, 80, 120, -80).bytes(), turned(m, false, true)},
		{"mirrored left", drawing().stretch(m, 24, false, copies, all, 120, 0, -120, 80).bytes(), turned(m, true, false)},
		{"mirrored by its part", drawing().stretch(m, 24, false, copies, [4]int{0, 40, 60, -40}, 0, 0, 120, 80).bytes(), turned(m, false, true)},
		{"SetDIBitsToDevice", (&emfFile{w: 60, h: 40}).set(m, all).bytes(), m},
		{"SetDIBitsToDevice, part", (&emfFile{w: 40, h: 20}).set(m, part).bytes(), below},
		{"StretchBlt", drawing().blt(m, false, all).bytes(), m},
		{"StretchBlt, part", drawing().blt(m, false, part).bytes(), top},
		{"StretchBlt, part, upper row first", drawing().blt(m, true, part).bytes(), top},
		{"WMF", placedWMF().stretch(m, 24, all, 0, 0, 120, 80).bytes(), m},
		{"WMF, part", placedWMF().stretch(m, 24, part, 0, 0, 120, 80).bytes(), below},
		{"WMF, window up", (&wmfFile{box: [4]int16{0, 0, 120, 80}}).window(0, 80, 120, -80).stretch(m, 24, all, 0, 80, 120, -80).bytes(), m},
		{"WMF, window up, bitmap down", (&wmfFile{box: [4]int16{0, 0, 120, 80}}).window(0, 80, 120, -80).stretch(m, 24, all, 0, 0, 120, 80).bytes(), turned(m, false, true)},
		{"WMF of no stated size", new(wmfFile).window(10, 10, 120, 80).stretch(m, 24, all, 10, 10, 120, 80).bytes(), m},
		{"DIBBITBLT", (&wmfFile{box: [4]int16{0, 0, 60, 40}}).window(0, 0, 60, 40).dib(metaDIBBitBlt, m, []int{0x20, 0xCC, 0, 0, 40, 60, 0, 0}).bytes(), m},
		{"DIBSTRETCHBLT", placedWMF().dib(metaDIBStretchBlt, m, []int{0x20, 0xCC, 40, 60, 0, 0, 80, 120, 0, 0}).bytes(), m},
		{"SETDIBTODEV", (&wmfFile{box: [4]int16{0, 0, 40, 20}}).window(0, 0, 40, 20).dib(metaSetDIBToDev, m, []int{0, 40, 0, 4, 5, 20, 40, 0, 0}).bytes(), below},
	} {
		shows(t, c.name, c.data, c.want)
	}
	for depth, n := range map[int]int{1: 2, 4: 16, 8: 200} {
		m := numbered(61, 40, n)
		data := drawing().stretch(m, depth, false, copies, [4]int{0, 0, 61, 40}, 0, 0, 120, 80).bytes()
		shows(t, "numbered", data, m)
		got, err := read(t, "numbered", data).Picture.Pixels(context.Background(), data)
		if p, ok := got.(*image.Paletted); !ok || len(p.Palette) != 1<<depth {
			t.Errorf("%d bits: not a picture of its table of colours (%T, %v)", depth, got, err)
		}
	}
}

// set writes EMR_SETDIBITSTODEVICE of the part src of m at (0, 0).
func (e *emfFile) set(m image.Image, src [4]int) *emfFile {
	head, pix := dib(m, 24, false)
	return e.rec(emrSetDIBitsToDevice, []int{0, 0, e.w - 1, e.h - 1, 0, 0, src[0], src[1], src[2], src[3],
		76, len(head), 76 + len(head), len(pix), 0, 0, m.Bounds().Dy()}, append(head, pix...)...)
}

// blt writes EMR_STRETCHBLT of the part src of m over all of e.
func (e *emfFile) blt(m image.Image, topDown bool, src [4]int) *emfFile {
	head, pix := dib(m, 24, topDown)
	const one = 0x3F800000
	return e.rec(emrStretchBlt, []int{0, 0, e.w - 1, e.h - 1, 0, 0, e.w, e.h, copies, src[0], src[1], one, 0, 0, one, 0, 0,
		0xFFFFFF, 0, 108, len(head), 108 + len(head), len(pix), src[2], src[3]}, append(head, pix...)...)
}

// dib writes a record with m packed after its words.
func (w *wmfFile) dib(function int, m image.Image, words []int) *wmfFile {
	head, pix := dib(m, 24, false)
	return w.rec(function, words, append(head, pix...)...)
}

// rect selects a brush and a pen and paints a rectangle: colour is below
// zero for no brush, and lines says that the pen draws.
func (e *emfFile) rect(colour int, lines bool, x0, y0, x1, y1 int) *emfFile {
	style, p := 0, 5
	if colour < 0 {
		style, colour = 1, 0
	}
	if lines {
		p = 0
	}
	return e.rec(emrCreateBrushIndirect, []int{1, style, colour, 0}).rec(emrSelectObject, []int{1}).
		rec(emrCreatePen, []int{2, p, 1, 0, 0}).rec(emrSelectObject, []int{2}).rec(emrRectangle, []int{x0, y0, x1, y1})
}

// points writes EMR_POLYLINETO16 or another record of points.
func (e *emfFile) points(kind int, xy ...int) *emfFile {
	var b []byte
	for _, v := range xy {
		b = append(b, byte(v), byte(v>>8))
	}
	return e.rec(kind, []int{0, 0, e.w, e.h, len(xy) / 2}, b...)
}

// TestAround: what is beside the bitmap and not seen, or is a frame of it,
// leaves it the picture; anything else that is painted makes a drawing.
func TestAround(t *testing.T) {
	m := scene(60, 40)
	all := [4]int{0, 0, 60, 40}
	put := func(e *emfFile) *emfFile { return e.stretch(m, 24, false, copies, all, 0, 0, 120, 80) }
	for name, e := range map[string]*emfFile{
		"a ground":                put(drawing().rect(0xFFFFFF, false, 0, 0, 120, 80)),
		"a ground of a path":      put(drawing().rect(0xFF, false, 0, 0, 0, 0).rec(emrBeginPath, nil).rec(emrMoveToEx, []int{0, 0}).points(emrPolylineTo16, 120, 0, 120, 80, 0, 80).rec(emrEndPath, nil).rec(emrFillPath, []int{0, 0, 119, 79})),
		"a frame":                 put(drawing()).rect(-1, true, 0, 0, 120, 80),
		"a line at the edge":      put(drawing()).rec(emrMoveToEx, []int{0, 79}).rec(emrLineTo, []int{120, 79}),
		"what paints nothing":     put(drawing()).rect(-1, false, 10, 10, 60, 60),
		"what is outside":         put(drawing()).rect(0xFF, true, 200, 10, 260, 60),
		"blank text":              put(drawing()).text(20, 20, " \u00A0", nil),
		"a clip as large":         put(drawing().rec(emrIntersectClipRect, []int{0, 0, 120, 80})),
		"a clip that is undone":   put(drawing().rec(emrSaveDC, nil).rec(emrIntersectClipRect, []int{0, 0, 20, 20}).rec(emrRestoreDC, []int{-1})),
		"a clip of a path":        put(drawing().rec(emrBeginPath, nil).rec(emrMoveToEx, []int{0, 0}).points(emrPolylineTo16, 120, 0, 120, 80, 0, 80).rec(emrEndPath, nil).rec(emrSelectClipPath, []int{5})),
		"a region":                put(drawing().region(0, 0, 120, 80)),
		"text of a path given up": put(drawing()).font(1, -20, 0, 0, "Arial").rec(emrBeginPath, nil).text(20, 20, "label", nil).rec(emrAbortPath, nil),
		"a ground that is larger": drawing().rect(0xFF, false, -60, -80, 240, 160).stretch(m, 24, false, copies, all, 40, 30, 40, 20),
		"the same before":         put(put(drawing())),
		"an operation of no use":  put(drawing()).stretch(m, 24, false, 0x00AA0029, all, 0, 0, 120, 80),
	} {
		shows(t, name, e.bytes(), m)
	}
	head, pix := dib(m, 24, false)
	short := drawing().rec(emrStretchDIBits, []int{0, 0, 119, 79, 0, 0, 0, 0, 60, 40, 80, len(head), 80 + len(head), len(pix) - 400, 0, copies, 120, 80},
		append(head, pix[:len(pix)-400]...)...)
	last := put(drawing()).bytes()
	for name, data := range map[string][]byte{
		"text":                       put(drawing()).text(20, 20, "label", nil).bytes(),
		"text of a path":             put(drawing()).rec(emrBeginPath, nil).text(20, 20, "label", nil).rec(emrEndPath, nil).rec(emrFillPath, []int{0, 0, 119, 79}).bytes(),
		"a clip of text":             put(drawing().rec(emrBeginPath, nil).text(20, 20, "label", nil).rec(emrEndPath, nil).rec(emrSelectClipPath, []int{rgnCopy})).bytes(),
		"text of glyph numbers":      put(drawing()).glyphs(20, 20, "label").bytes(),
		"glyph numbers of a path":    put(drawing()).rec(emrBeginPath, nil).glyphs(20, 20, "label").rec(emrEndPath, nil).rec(emrFillPath, []int{0, 0, 119, 79}).bytes(),
		"glyph numbers, WMF":         placedWMF().stretch(m, 24, all, 0, 0, 120, 80).rec(metaExtTextOut, []int{20, 20, 4, etoGlyphIndex}, 'a', 'b', 'c', 'd').bytes(),
		"a string past its record":   put(drawing()).past(20, 20, "label").bytes(),
		"one past its record, WMF":   placedWMF().stretch(m, 24, all, 0, 0, 120, 80).rec(metaTextOut, []int{900}, 'a', 'b', 'c', 'd').bytes(),
		"a clip of most of a side":   drawing().rec(emrIntersectClipRect, []int{0, 0, 120, 1}).stretch(m, 24, false, copies, all, 0, 0, 120, 2).bytes(),
		"lines away from it":         drawing().stretch(m, 24, false, copies, all, 0, 0, 40, 40).rec(emrMoveToEx, []int{70, 60}).rec(emrLineTo, []int{71, 61}).bytes(),
		"beside the box":             drawing().stretch(m, 24, false, copies, all, 150, 0, 120, 80).bytes(),
		"an area":                    put(drawing()).rect(0xFF, false, 10, 10, 60, 60).bytes(),
		"a line across":              put(drawing()).rec(emrMoveToEx, []int{0, 40}).rec(emrLineTo, []int{120, 40}).bytes(),
		"a circle before":            put(drawing().rect(0xFF, false, 0, 0, 1, 1).rec(emrEllipse, []int{-20, -20, 140, 100})).bytes(),
		"a clip of half":             put(drawing().rec(emrIntersectClipRect, []int{0, 0, 60, 80})).bytes(),
		"a hole":                     put(drawing().rec(emrExcludeClipRect, []int{10, 10, 60, 60})).bytes(),
		"a region of two":            put(drawing().region(0, 0, 60, 80, 60, 0, 120, 80)).bytes(),
		"two beside each other":      drawing().stretch(m, 24, false, copies, all, 0, 0, 50, 80).stretch(m, 24, false, copies, all, 60, 0, 60, 80).bytes(),
		"askew":                      put(drawing().rec(emrSetWorldTransform, []int{0x3F800000, 0x3F000000, 0, 0x3F800000, 0, 0})).bytes(),
		"pixels that are missing":    short.bytes(),
		"an unsaid part":             drawing().stretch(m, 24, true, copies, [4]int{5, 4, 40, 20}, 0, 0, 120, 80).bytes(),
		"a part past the bitmap":     drawing().stretch(m, 24, false, copies, [4]int{0, 0, 90, 40}, 0, 0, 120, 80).bytes(),
		"mixed with a ground":        drawing().rect(0xFF, false, 0, 0, 120, 80).stretch(m, 24, false, 0x008800C6, all, 0, 0, 120, 80).bytes(),
		"more states than are kept":  put(many(drawing(), maxSaved+1, func(e *emfFile) { e.rec(emrSaveDC, nil) })).bytes(),
		"a last record that is gone": last[:len(last)-30],
	} {
		if p := read(t, name, data).Picture; p != nil {
			t.Errorf("%s: a picture", name)
		}
	}
}

func many(e *emfFile, n int, each func(*emfFile)) *emfFile {
	for range n {
		each(e)
	}
	return e
}

// region writes EMR_EXTSELECTCLIPRGN with RGN_COPY and the rectangles r.
func (e *emfFile) region(r ...int) *emfFile {
	whole := image.Rectangle{}
	for i := 0; i < len(r); i += 4 {
		whole = whole.Union(image.Rect(r[i], r[i+1], r[i+2], r[i+3]))
	}
	f := append([]int{32 + 4*len(r), rgnCopy, 32, 1, len(r) / 4, 4 * len(r), whole.Min.X, whole.Min.Y, whole.Max.X, whole.Max.Y}, r...)
	return e.rec(emrExtSelectClipRgn, f)
}

// TestMask: colours and the mask that says where they are, in the four
// ways programs write them, are the picture on white paper.
func TestMask(t *testing.T) {
	const and, or, xor = 0x008800C6, 0x00EE0086, 0x00660046
	size := image.Rect(0, 0, 60, 40)
	m := scene(60, 40)
	inside := func(x, y int) bool { return (x-30)*(x-30)+(y-20)*(y-20) < 300 }
	// out returns the colours with another one outside, and mask a picture
	// of two colours.
	out := func(c color.Color) *image.RGBA {
		o := image.NewRGBA(size)
		for y := range 40 {
			for x := range 60 {
				if o.Set(x, y, c); inside(x, y) {
					o.Set(x, y, m.At(x, y))
				}
			}
		}
		return o
	}
	mask := func(in, off color.Color) *image.Paletted {
		p := image.NewPaletted(size, color.Palette{off, in})
		for y := range 40 {
			for x := range 60 {
				if inside(x, y) {
					p.SetColorIndex(x, y, 1)
				}
			}
		}
		return p
	}
	want := out(color.White)
	all := [4]int{0, 0, 60, 40}
	pair := func(a image.Image, depth, ropA int, b image.Image, ropB int) []byte {
		return drawing().stretch(a, depth, false, ropA, all, 0, 0, 120, 80).stretch(b, 24, false, ropB, all, 0, 0, 120, 80).bytes()
	}
	shows(t, "or, and", pair(mask(color.White, color.Black), 1, or, want, and), want)
	shows(t, "and, or", pair(mask(color.Black, color.White), 1, and, out(color.Black), or), want)
	shows(t, "and, xor", pair(mask(color.Black, color.White), 1, and, out(color.Black), xor), want)
	shows(t, "and alone", drawing().stretch(want, 24, false, and, all, 0, 0, 120, 80).bytes(), want)
	if read(t, "other", pair(mask(color.Black, color.White), 1, xor, want, and)).Picture != nil {
		t.Error("a pair that is no mask is a picture")
	}
}

// TestStrips: a bitmap cut into strips is one picture, in whatever order
// they are painted; strips with room between them are not.
func TestStrips(t *testing.T) {
	m := scene(60, 40)
	strip := func(r image.Rectangle) image.Image {
		s := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(s, s.Bounds(), m, r.Min, draw.Src)
		return s
	}
	down, across := drawing(), placedWMF()
	for _, y := range []int{20, 0, 30, 10} {
		down.stretch(strip(image.Rect(0, y, 60, y+10)), 24, false, copies, [4]int{0, 0, 60, 10}, 0, 2*y, 120, 20)
	}
	for _, x := range []int{0, 20, 40} {
		across.stretch(strip(image.Rect(x, 0, x+20, 40)), 24, [4]int{0, 0, 20, 40}, 2*x, 0, 40, 80)
	}
	shows(t, "down", down.bytes(), m)
	shows(t, "across", across.bytes(), m)
	apart := drawing()
	for _, y := range []int{0, 20} {
		apart.stretch(strip(image.Rect(0, y, 60, y+20)), 24, false, copies, [4]int{0, 0, 60, 20}, 0, 2*y+y/10, 120, 36)
	}
	if read(t, "apart", apart.bytes()).Picture != nil {
		t.Error("strips with room between them are one picture")
	}
	// Of two of as many pixels one is nine times as wide.
	scales := drawing().stretch(strip(image.Rect(0, 0, 30, 40)), 24, false, copies, [4]int{0, 0, 30, 40}, 0, 0, 12, 80).
		stretch(strip(image.Rect(30, 0, 60, 40)), 24, false, copies, [4]int{0, 0, 30, 40}, 12, 0, 108, 80)
	if read(t, "scales", scales.bytes()).Picture != nil {
		t.Error("strips in two scales are one picture")
	}
	long := &emfFile{w: 1200, h: 80}
	for i := range maxPieces + 1 {
		long.stretch(strip(image.Rect(0, 0, 1, 1)), 24, false, copies, [4]int{0, 0, 1, 1}, i, 0, 1, 80)
	}
	if read(t, "many", long.bytes()).Picture != nil {
		t.Errorf("more than %d strips are kept", maxPieces)
	}
}

// TestRunLength decodes the two examples of [MS-WMF] 3.1.6, with pixels
// that the codes pass over 0.
func TestRunLength(t *testing.T) {
	grey := make(color.Palette, 256)
	for i := range grey {
		grey[i] = color.RGBA{uint8(i), uint8(i), uint8(i), 0xFF}
	}
	for _, c := range []struct {
		depth, kind, w int
		codes, rows    []byte
	}{
		{4, biRLE4, 32, []byte{0x03, 0x04, 0x05, 0x06, 0x00, 0x06, 0x45, 0x56, 0x67, 0x00, 0x04, 0x78, 0x00, 0x02, 0x05, 0x01,
			0x04, 0x78, 0x00, 0x00, 0x09, 0x1E, 0x00, 0x01}, []byte{
			0x04, 0x00, 0x60, 0x60, 0x45, 0x56, 0x67, 0x78, 0x78, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
			0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07, 0x87, 0x80, 0x00, 0x00,
			0x1E, 0x1E, 0x1E, 0x1E, 0x10, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
			0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{8, biRLE8, 20, []byte{0x03, 0x04, 0x05, 0x06, 0x00, 0x03, 0x45, 0x56, 0x67, 0x00, 0x02, 0x78, 0x00, 0x02, 0x05, 0x01,
			0x02, 0x78, 0x00, 0x00, 0x09, 0x1E, 0x00, 0x01}, append([]byte{
			0x04, 0x04, 0x04, 0x06, 0x06, 0x06, 0x06, 0x06, 0x45, 0x56, 0x67, 0x78, 0x78, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x78, 0x78,
			0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E}, make([]byte, 31)...)},
	} {
		h := len(c.rows) * 8 / c.depth / c.w
		m := image.NewPaletted(image.Rect(0, 0, c.w, h), grey[:1<<c.depth])
		// The first row is the lowest.
		for i := range m.Pix {
			v := c.rows[i*c.depth/8] >> (8 - c.depth - i*c.depth%8) & (1<<c.depth - 1)
			m.Pix[(h-1-i/c.w)*c.w+i%c.w] = v
		}
		head, _ := dib(m, c.depth, false)
		head[16] = byte(c.kind)
		data := drawing().rec(emrStretchDIBits, []int{0, 0, 119, 79, 0, 0, 0, 0, c.w, h, 80, len(head), 80 + len(head), len(c.codes), 0, copies, 120, 80},
			append(head, c.codes...)...).bytes()
		shows(t, "run length", data, m)
	}
}

// TestMasksOfColours: the bits of a pixel are those its masks say, and the
// transparency of AlphaBlend is that of the picture.
func TestMasksOfColours(t *testing.T) {
	m := scene(60, 40)
	head, pix := dib(m, 32, false)
	head[16] = biBitFields
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i] // red is the low byte
	}
	head = long(head, 0xFF, 0xFF00, 0xFF0000)
	shows(t, "masks", drawing().rec(emrStretchDIBits, []int{0, 0, 119, 79, 0, 0, 0, 0, 60, 40, 80, len(head), 80 + len(head), len(pix), 0, copies, 120, 80},
		append(head, pix...)...).bytes(), m)

	clear := image.NewNRGBA(image.Rect(0, 0, 60, 40))
	for i := range clear.Pix {
		clear.Pix[i] = 0xFF
		if i/4%7 == 0 {
			clear.Pix[i] = 0
		}
	}
	head, pix = dib(clear, 32, false)
	const one = 0x3F800000
	e := drawing().rec(emrAlphaBlend, []int{0, 0, 119, 79, 0, 0, 120, 80, 0x01FF0000, 0, 0, one, 0, 0, one, 0, 0,
		0xFFFFFF, 0, 108, len(head), 108 + len(head), len(pix), 60, 40}, append(head, pix...)...)
	shows(t, "transparent", e.bytes(), clear)
}

// TestPlace: the picture of a metafile goes through package picture: its ID
// and size are those of the bitmap, what the document cuts off the metafile
// is cut off the bitmap in it, and what cannot be made is as it was stored.
func TestPlace(t *testing.T) {
	m := scene(60, 40)
	// The bitmap is the right half of the drawing and all of its height.
	at := func(x, y, w, h int) []byte {
		return drawing().stretch(m, 24, false, copies, [4]int{0, 0, 60, 40}, x, y, w, h).bytes()
	}
	data := at(60, 0, 60, 80)
	whole := func(mode bool, data []byte, c picture.Cut, turn picture.Turn) (*gofastcore.Image, []gofastcore.Warning) {
		i := read(t, "place", data)
		img := &gofastcore.Image{ID: "word/media/image3.emf", MIME: "image/x-emf", Width: 120, Height: 80}
		if mode {
			img.Data = data
		}
		marks := &picture.Marks{}
		part := &gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: img}}}
		i.Place(marks, &part.Blocks[0], img.ID, c, turn)
		d := picture.NewDelivery(context.Background(), 2)
		defer d.Close()
		d.Part(part, marks, nil)
		d.End()
		return part.Blocks[0].Image, part.Warnings
	}
	for _, c := range []struct {
		name string
		data []byte
		cut  picture.Cut
		turn picture.Turn
		id   string
		want image.Image
	}{
		{"whole", data, picture.Cut{}, 0, "word/media/image3.emf-bitmap", m},
		{"cut beside it", data, picture.Cut{Left: 0.4}, 0, "word/media/image3.emf-bitmap", m},
		{"cut into it", data, picture.Cut{Left: 0.6, Right: 0.1, Bottom: 0.25}, 0, "word/media/image3.emf-bitmap", m}, // stated, not done
		{"turned", data, picture.Cut{}, picture.Left, "word/media/image3.emf-bitmap-m", turned(m, true, false)},
		// The frame is 120 by 80 units.
		{"a frame one unit short", at(60, 0, 61, 81), picture.Cut{}, 0, "word/media/image3.emf-bitmap", m},
		{"a frame that begins one unit late", at(-1, -1, 121, 81), picture.Cut{}, 0, "word/media/image3.emf-bitmap", m},
		{"a frame three pixels short", at(60, 0, 63, 80), picture.Cut{}, 0, "word/media/image3.emf-bitmap", m},
		{"a frame one unit short, cut", at(60, 0, 61, 80), picture.Cut{Right: 0.1}, 0, "word/media/image3.emf-bitmap", m},
	} {
		img, warnings := whole(true, c.data, c.cut, c.turn)
		got, err := png.Decode(bytes.NewReader(img.Data))
		if err != nil || img.MIME != "image/png" || c.id != "" && img.ID != c.id || len(warnings) != 0 {
			t.Errorf("%s: %s, %s, %v, %v", c.name, img.ID, img.MIME, err, warnings)
			continue
		}
		o := c.want.Bounds()
		if got.Bounds().Size() != o.Size() || img.Width != o.Dx() || img.Height != o.Dy() {
			t.Errorf("%s: %v, want %v", c.name, got.Bounds(), o)
			continue
		}
		for y := range o.Dy() {
			for x := range o.Dx() {
				if a, b := color.NRGBAModel.Convert(got.At(x, y)), color.NRGBAModel.Convert(c.want.At(o.Min.X+x, o.Min.Y+y)); a != b {
					t.Fatalf("%s: (%d, %d) is %v, want %v", c.name, x, y, a, b)
				}
			}
		}
		meta, _ := whole(false, c.data, c.cut, c.turn)
		if meta.ID != img.ID || meta.MIME != img.MIME || meta.Width != img.Width || meta.Height != img.Height {
			t.Errorf("%s: without data %s %s %dx%d", c.name, meta.ID, meta.MIME, meta.Width, meta.Height)
		}
	}
	// All of it cut off: the bitmap all the same, with the crop stated; and
	// a drawing that is none.
	img, warnings := whole(true, data, picture.Cut{Right: 0.5}, 0)
	if img.ID != "word/media/image3.emf-bitmap" || img.MIME != "image/png" || img.Crop == nil || len(warnings) != 0 {
		t.Errorf("all cut off: %s %s, %+v, %v", img.ID, img.MIME, img.Crop, warnings)
	}
	lines := drawing().rect(0xFF, true, 10, 10, 60, 60).bytes()
	if img, warnings = whole(true, lines, picture.Cut{}, 0); img.ID != "word/media/image3.emf" || img.MIME != "image/emf" || img.Data == nil || len(warnings) != 0 {
		t.Errorf("a drawing: %s %s, %v", img.ID, img.MIME, warnings)
	}
}

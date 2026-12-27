// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// matrices are the eight positions as the map from the picture to the
// page (Of), each with what it adds to the ID.
var matrices = []struct {
	suffix     string
	a, b, c, d float64
}{
	{"", 1, 0, 0, 1},
	{"-r90", 0, 1, -1, 0},
	{"-r180", -1, 0, 0, -1},
	{"-r270", 0, -1, 1, 0},
	{"-m", -1, 0, 0, 1},
	{"-m90", 0, -1, -1, 0},
	{"-m180", 1, 0, 0, -1},
	{"-m270", 0, 1, 1, 0},
}

// TestOf: the eight positions are found, also where the picture is drawn
// wider than high, and up to 40 degrees off, and where a pixel is shown is
// where the matrix takes it.
func TestOf(t *testing.T) {
	for _, m := range matrices {
		got := Of(m.a, m.b, m.c, m.d)
		if got.Suffix() != m.suffix {
			t.Errorf("%v: %q, want %q", m, got.Suffix(), m.suffix)
		}
		for _, off := range []float64{-40, -3, 3, 40} {
			sin, cos := math.Sincos(off * math.Pi / 180)
			a, b := cos*m.a-sin*m.b, sin*m.a+cos*m.b
			c, d := cos*m.c-sin*m.d, sin*m.c+cos*m.d
			if near := Of(5*a, 5*b, 0.2*c, 0.2*d); near != got {
				t.Errorf("%q drawn %v degrees askew is given as %q", m.suffix, off, near.Suffix())
			}
		}
		const w, h = 3, 2
		first, right, down := got.Steps(w, h)
		tw, _ := got.Size(w, h)
		for y := range h {
			for x := range w {
				// The middle of the pixel, about the middle of the picture.
				px, py := float64(x)+.5-w/2., float64(y)+.5-h/2.
				gw, gh := got.Size(w, h)
				sx := int(m.a*px + m.c*py + float64(gw)/2)
				sy := int(m.b*px + m.d*py + float64(gh)/2)
				if at := first + x*right + y*down; at != sy*tw+sx {
					t.Errorf("%q: pixel %d,%d is at %d, want %d,%d", m.suffix, x, y, at, sx, sy)
				}
				if fx, fy := got.From(sx, sy, w, h); fx != x || fy != y {
					t.Errorf("%q: From(%d,%d) = %d,%d, want %d,%d", m.suffix, sx, sy, fx, fy, x, y)
				}
			}
		}
	}
	for _, none := range [][4]float64{{}, {math.NaN(), 0, 0, math.NaN()}, {math.Inf(1), 0, 0, 1}} {
		if got := Of(none[0], none[1], none[2], none[3]); got != 0 {
			t.Errorf("%v has no direction and is given as %q", none, got.Suffix())
		}
	}
}

// TestOfNeverMirrors: a picture is given mirrored exactly where the page
// mirrors it, however it is slanted and stretched.
func TestOfNeverMirrors(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 100000 {
		a, b, c, d := r.NormFloat64(), r.NormFloat64(), r.NormFloat64(), r.NormFloat64()
		det := a*d - b*c
		if math.Abs(det) < 1e-3 {
			continue
		}
		if m := strings.HasPrefix(Of(a, b, c, d).Suffix(), "-m"); m != (det < 0) {
			t.Fatalf("%v %v %v %v: mirrored %v, determinant %v", a, b, c, d, m, det)
		}
	}
}

// paint fills a picture with colours that differ from pixel to pixel.
func paint(img interface {
	image.Image
	Set(x, y int, c color.Color)
}) image.Image {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.Set(x, y, color.NRGBA64{uint16(x * 9001), uint16(y * 7001), uint16((x + y) * 5003), uint16(0xFFFF - x*y*1999)})
		}
	}
	return img
}

func pngOf(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestPNG: a PNG of each kind of pixel keeps every pixel and its kind.
func TestPNG(t *testing.T) {
	r := image.Rect(0, 0, 7, 4)
	palette := color.Palette{color.NRGBA{1, 2, 3, 255}, color.NRGBA{200, 100, 0, 255}, color.NRGBA{0, 0, 0, 0}}
	pal := image.NewPaletted(r, palette)
	for i := range pal.Pix {
		pal.Pix[i] = uint8(i % 3)
	}
	opaque := image.NewRGBA(r)
	paint(opaque)
	for i := 3; i < len(opaque.Pix); i += 4 {
		opaque.Pix[i] = 255
	}
	deep := image.NewRGBA64(r)
	paint(deep)
	for i := 6; i < len(deep.Pix); i += 8 {
		deep.Pix[i], deep.Pix[i+1] = 255, 255
	}
	for name, img := range map[string]image.Image{
		"gray": paint(image.NewGray(r)), "gray16": paint(image.NewGray16(r)), "paletted": pal,
		"rgb": opaque, "rgb16": deep, "rgba": paint(image.NewNRGBA(r)), "rgba16": paint(image.NewNRGBA64(r)),
	} {
		data := pngOf(t, img)
		stored, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for i := 1; i < 24; i++ {
			turn, box := Turn(i%8), [3]image.Rectangle{r, image.Rect(2, 1, 6, 4), image.Rect(5, 2, 7, 3)}[i/8]
			f, err := Open(data)
			if err != nil {
				t.Fatal(name, err)
			}
			out, err := f.Shown(context.Background(), box, turn)
			if err != nil {
				t.Fatal(name, err)
			}
			if !bytes.Equal(out[24:26], data[24:26]) {
				t.Errorf("%s%s: depth and colour type %v, stored %v", name, turn.Suffix(), out[24:26], data[24:26])
			}
			same(t, name+turn.Suffix(), stored, out, box, turn, 0)
		}
	}
}

// same checks that out is the box of stored in the position t, each value
// of a pixel within tolerance of 255.
func same(t *testing.T, name string, stored image.Image, out []byte, box image.Rectangle, turn Turn, tolerance int) {
	t.Helper()
	got, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(name, err)
	}
	w, h := box.Dx(), box.Dy()
	tw, th := turn.Size(w, h)
	if got.Bounds() != image.Rect(0, 0, tw, th) {
		t.Fatalf("%s: %v, want %d by %d", name, got.Bounds(), tw, th)
	}
	for y := range th {
		for x := range tw {
			sx, sy := turn.From(x, y, w, h)
			sx, sy = box.Min.X+sx, box.Min.Y+sy
			r0, g0, b0, a0 := stored.At(sx, sy).RGBA()
			r1, g1, b1, a1 := got.At(x, y).RGBA()
			for _, v := range [][2]uint32{{r0, r1}, {g0, g1}, {b0, b1}, {a0, a1}} {
				if diff := int(v[0]) - int(v[1]); max(diff, -diff) > tolerance*257 {
					t.Fatalf("%s: pixel %d,%d is %v, stored %v", name, x, y, got.At(x, y), stored.At(sx, sy))
				}
			}
		}
	}
}

// photo is a smooth picture, as JPEG keeps one.
func photo(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{uint8(255 * x / w), uint8(255 * y / h), uint8(128 * (x + y) / (w + h)), 255})
		}
	}
	return img
}

func jpegOf(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestJPEG: a JPEG in colour and in gray is turned, gray stays gray, its
// colour profile stays with it and its EXIF does not, whose orientation
// would turn it again. One without an end is whole.
func TestJPEG(t *testing.T) {
	img := photo(45, 30)
	gray := image.NewGray(img.Rect)
	for y := range 30 {
		for x := range 45 {
			gray.Set(x, y, img.At(x, y))
		}
	}
	profile := "\xFF\xE2\x00\x16ICC_PROFILE\x00\x01\x01abcdef"
	exif := "\xFF\xE1\x00\x22Exif\x00\x00MM\x00\x2A\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	for name, img := range map[string]image.Image{"colour": img, "gray": gray} {
		plain := jpegOf(t, img)
		stored, err := jpeg.Decode(bytes.NewReader(plain))
		if err != nil {
			t.Fatal(err)
		}
		data := slices.Concat(plain[:2], []byte(exif), []byte(profile), plain[2:len(plain)-2])
		for i := 1; i < 24; i++ {
			turn, box := Turn(i%8), [3]image.Rectangle{img.Bounds(), image.Rect(3, 5, 40, 29), image.Rect(17, 0, 45, 9)}[i/8]
			f, err := Open(data)
			if err != nil {
				t.Fatal(name, err)
			}
			out, err := f.Shown(context.Background(), box, turn)
			if err != nil {
				t.Fatal(name, err)
			}
			tolerance := 12
			if box != img.Bounds() {
				// The pairs of pixels that share their chrominance are
				// others than those stored.
				tolerance = 16
			}
			same(t, name+turn.Suffix(), stored, out, box, turn, tolerance)
			was, _ := ReadJPEG(data)
			if is, ok := ReadJPEG(out); !ok || is.Components != was.Components {
				t.Errorf("%s: %d components, stored with %d", name, is.Components, was.Components)
			}
			if !bytes.Contains(out, []byte(profile)) || bytes.Contains(out, []byte("Exif")) {
				t.Errorf("%s: profile %v, EXIF %v; want only the profile", name, bytes.Contains(out, []byte(profile)), bytes.Contains(out, []byte("Exif")))
			}
		}
	}
}

// TestSubsampled: each pixel keeps its chrominance, however many pixels
// share one.
func TestSubsampled(t *testing.T) {
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420,
		image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410} {
		img := image.NewYCbCr(image.Rect(0, 0, 11, 7), ratio)
		for i := range img.Y {
			img.Y[i] = uint8(i)
		}
		for i := range img.Cb {
			img.Cb[i], img.Cr[i] = uint8(3*i), uint8(200-i)
		}
		for i := range 16 {
			turn, box := Turn(i%8), [2]image.Rectangle{img.Rect, image.Rect(3, 1, 10, 6)}[i/8]
			got, err := turn.image(context.Background(), img, img.Rect, box)
			if err != nil {
				t.Fatal(err)
			}
			tw, th := turn.Size(box.Dx(), box.Dy())
			at := got.Bounds().Min
			if got.Bounds().Size() != image.Pt(tw, th) {
				t.Fatalf("%v", got.Bounds())
			}
			for y := range th {
				for x := range tw {
					if sx, sy := turn.From(x, y, box.Dx(), box.Dy()); got.At(at.X+x, at.Y+y) != img.At(box.Min.X+sx, box.Min.Y+sy) {
						t.Fatalf("%v%s %v: pixel %d,%d is %v, stored %v", ratio, turn.Suffix(), box, x, y, got.At(at.X+x, at.Y+y), img.At(box.Min.X+sx, box.Min.Y+sy))
					}
				}
			}
		}
	}
}

// pngHeader is a PNG that says it has w by h pixels and has none.
func pngHeader(w, h uint32, depth, colour byte) []byte {
	ihdr := append([]byte("IHDR"), 0, 0, 0, 0, 0, 0, 0, 0, depth, colour, 0, 0, 0)
	binary.BigEndian.PutUint32(ihdr[4:], w)
	binary.BigEndian.PutUint32(ihdr[8:], h)
	out := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

// jpegHeader is a JPEG that says it has w by h pixels and a number of
// scans.
func jpegHeader(sof byte, w, h uint16, scans int) []byte {
	out := []byte{0xFF, 0xD8, 0xFF, sof, 0, 17, 8, byte(h >> 8), byte(h), byte(w >> 8), byte(w), 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0}
	for range scans {
		out = append(out, 0xFF, 0xDA, 0, 12, 3, 1, 0, 2, 0, 3, 0, 0, 63, 0)
	}
	return out
}

// TestBounds: what a file would take is known from its header, and one
// past a bound is refused before anything is allocated for it.
func TestBounds(t *testing.T) {
	for name, data := range map[string][]byte{
		"pixels of a PNG":     pngHeader(1<<15, 1<<13+1, 8, 3), // 771 MiB of memory
		"size of a PNG":       pngHeader(1<<31, 1<<31, 1, 0),   // past 64 bits in bytes
		"memory of a PNG":     pngHeader(1<<13, 1<<13, 16, 6),
		"pixels of a JPEG":    jpegHeader(0xC0, 65000, 65000, 1),
		"pixels of gray":      []byte("\xFF\xD8\xFF\xC0\x00\x0B\x08\x40\x01\x40\x01\x01\x01\x11\x00\xFF\xDA\x00\x08\x01\x01\x00\x00\x3F\x00"), // 768 MiB of memory
		"memory of a JPEG":    jpegHeader(0xC2, 9000, 9000, 1),
		"scans of a JPEG":     jpegHeader(0xC2, 64, 64, MaxScans+1),
		"samples of the scan": jpegHeader(0xC2, 8000, 8000, 99),
	} {
		var err error
		if allocs := testing.AllocsPerRun(1, func() { _, err = Open(data) }); allocs > 100 {
			t.Errorf("%s: %v allocations", name, allocs)
		}
		if !errors.Is(err, ErrLimit) {
			t.Errorf("%s: %v, want ErrLimit", name, err)
		}
	}
	for name, data := range map[string][]byte{
		"nothing":            nil,
		"another format":     []byte("GIF89a"),
		"a PNG cut short":    pngHeader(4, 4, 8, 0)[:25],
		"a JPEG with no end": jpegHeader(0xC0, 4, 4, 0),
		"five components":    []byte("\xFF\xD8\xFF\xC0\x00\x17\x08\x00\x04\x00\x04\x05\x01\x11\x00\x02\x11\x00\x03\x11\x00\x04\x11\x00\x05\x11\x00\xFF\xDA\x00\x02"),
	} {
		if _, err := Open(data); err == nil || errors.Is(err, ErrLimit) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestHeld: the memory reckoned is no less than what is taken.
func TestHeld(t *testing.T) {
	img := photo(1000, 800)
	for name, data := range map[string][]byte{
		"png": pngOf(t, img), "jpeg": jpegOf(t, img),
		// The rows of the encoder are then as large as the picture.
		"png of a row":     pngOf(t, image.NewNRGBA64(image.Rect(0, 0, 1<<20, 1))),
		"png of a column":  pngOf(t, image.NewNRGBA64(image.Rect(0, 0, 1, 1<<18))),
		"jpeg of a column": jpegOf(t, image.NewNRGBA(image.Rect(0, 0, 1, 65535))),
		"png of noise":     pngOf(t, noise(1000, 800)),
	} {
		f, err := Open(data)
		if err != nil {
			t.Fatal(err)
		}
		held, counts := f.Cost()
		if held <= 0 || counts <= int64(len(data)) {
			t.Errorf("%s: held %d, counts %d", name, held, counts)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err = f.Shown(context.Background(), f.Bounds(), Swap)
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatal(err)
		}
		// What is allocated in all is more than is held at once: the
		// pixels are let go before the file is put together. The state of a
		// compressor and the buffers of a fixed size take under 2 MiB.
		if got := int64(after.TotalAlloc - before.TotalAlloc); got > held+2*int64(len(data))+2<<20 {
			t.Errorf("%s: %d bytes allocated, %d reckoned", name, got, held)
		}
	}
}

// TestEnded: the end of the context ends the decoding and the writing.
func TestEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, data := range map[string][]byte{"png": pngOf(t, photo(20, 20)), "jpeg": jpegOf(t, photo(20, 20))} {
		f, err := Open(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Shown(ctx, f.Bounds(), Up); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", name, err)
		}
	}
	marks, img := &Marks{}, &gofastcore.Image{ID: "a.png", Data: pngOf(t, photo(20, 10)), Width: 20, Height: 10}
	marks.Place(img, "png", Cut{}, Swap)
	part := gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: img}}}
	deliver(ctx, &part, marks)
	if len(part.Warnings) != 0 {
		t.Errorf("a picture left because the context ended is reported: %v", part.Warnings)
	}
	// No picture is begun once it has ended, and one it ended in is not
	// said to be damaged.
	for looks := range 4 {
		ended, budget := gofastcore.WithDecodeBudget(&endsAfter{Context: context.Background(), looks: looks}, gofastcore.Limits{MaxDecodedBytes: 1 << 20}, 0)
		b := block("a.png", "png", pngOf(t, photo(20, 10)), 20, 10, marks, Up)
		part := gofastcore.Part{Blocks: []gofastcore.Block{b}}
		deliver(ended, &part, marks)
		if took := gofastcore.PictureWork<<20 - budget.PictureLeft(); len(part.Warnings) != 0 || (took == 0) != (looks == 0) {
			t.Errorf("ended at look %d: %d taken, %v", looks+1, took, part.Warnings)
		}
	}
}

// deliver gives the pictures of a part, one at a time.
func deliver(ctx context.Context, part *gofastcore.Part, marks *Marks) {
	d := NewDelivery(ctx, 1)
	defer d.Close()
	d.Part(part, marks, nil)
	d.End()
}

// block makes an image block that shows data, stored as id.
func block(id, format string, data []byte, w, h int, marks *Marks, t Turn) gofastcore.Block {
	img := &gofastcore.Image{ID: id, MIME: "image/" + format, Data: data, Width: w, Height: h}
	marks.Place(img, format, Cut{}, t)
	return gofastcore.Block{Kind: gofastcore.KindImage, Image: img}
}

// TestDelivery: each position of a picture is a picture with an ID of its
// own, whose first block has its data; what cannot be turned is given as
// it is stored, and the part says so.
func TestDelivery(t *testing.T) {
	data := pngOf(t, photo(6, 4))
	marks := &Marks{}
	shown := func(turn Turn) gofastcore.Block { return block("a.png", "png", data, 6, 4, marks, turn) }
	first := shown(Swap | Left)
	again := gofastcore.Block{Kind: gofastcore.KindImage, Image: marks.Copy(first.Image)}
	damaged := func() gofastcore.Block { return block("b.png", "png", data[:60], 6, 4, marks, Swap) }
	gif := func(turn Turn) gofastcore.Block {
		return block("c.gif", "gif", []byte("GIF89a"), 5, 3, marks, turn)
	}
	// On a page before the one that has the picture as it is stored.
	one := gofastcore.Part{Blocks: []gofastcore.Block{first, shown(0), again, gif(Up)}}
	two := gofastcore.Part{Blocks: []gofastcore.Block{shown(0), shown(Swap | Left), damaged(), damaged(), gif(0), gif(Left),
		{Kind: gofastcore.KindImage, Image: &gofastcore.Image{}}, {Kind: gofastcore.KindParagraph, Text: "text"}}}
	d := NewDelivery(context.Background(), 1)
	defer d.Close()
	d.Part(&one, marks, nil)
	d.Part(&two, marks, nil)
	type want struct {
		id     string
		w, h   int
		stored bool // it has the data as it is stored
		data   bool
	}
	check := func(part *gofastcore.Part, wants []want, warning string) {
		t.Helper()
		for i, want := range wants {
			img := part.Blocks[i].Image
			if img.ID != want.id || img.Width != want.w || img.Height != want.h || (img.Data != nil) != want.data {
				t.Errorf("block %d: %s %dx%d, data %v; want %+v", i, img.ID, img.Width, img.Height, img.Data != nil, want)
			}
			if img.Data != nil && want.stored != (bytes.Equal(img.Data, data) || len(img.Data) == 60 || len(img.Data) == 6) {
				t.Errorf("block %d: the stored bytes: %v", i, !want.stored)
			}
		}
		if len(part.Warnings) != 1 || part.Warnings[0].Code != gofastcore.WarnImageAsStored || !strings.HasPrefix(part.Warnings[0].Message, warning) {
			t.Errorf("warnings %v, want %q", part.Warnings, warning)
		}
	}
	check(&one, []want{{"a.png-r90", 4, 6, false, true}, {"a.png", 6, 4, true, true}, {"a.png-r90", 4, 6, false, false}, {"c.gif", 5, 3, true, true}},
		"the data of 1 image is not as the document shows it: the document turns or mirrors it, and its format is not decoded here: image/gif")
	check(&two, []want{{"a.png", 6, 4, false, false}, {"a.png-r90", 4, 6, false, false}, {"b.png", 6, 4, true, true}, {"b.png", 6, 4, false, false}, {"c.gif", 5, 3, false, false}, {"c.gif", 5, 3, false, false}},
		"the data of 3 images is not as the document shows them; of the first: the document turns or mirrors it, and it is not decoded: png: ")
	if len(marks.m) != 0 {
		t.Errorf("%d marks are left", len(marks.m))
	}
	got, err := png.Decode(bytes.NewReader(one.Blocks[0].Image.Data))
	if err != nil || got.Bounds() != image.Rect(0, 0, 4, 6) {
		t.Errorf("the picture turned: %v", err)
	}
}

// TestDeliveryMeta: without data the size and the ID are the same, and
// nothing is kept.
func TestDeliveryMeta(t *testing.T) {
	marks := &Marks{}
	b := block("a.png", "png", nil, 6, 4, marks, Swap|Up)
	if b.Image.ID != "a.png-r270" || b.Image.Width != 4 || b.Image.Height != 6 || marks.m != nil {
		t.Errorf("%+v, marks %v", b.Image, marks.m)
	}
	var none *Marks
	b = block("a.png", "png", []byte("x"), 6, 4, none, Up)
	if b.Image.ID != "a.png-m180" || none.Copy(b.Image).ID != "a.png-m180" {
		t.Errorf("%+v", b.Image)
	}
	part := gofastcore.Part{Blocks: []gofastcore.Block{block("a.png", "png", nil, 6, 4, marks, Swap|Up)}}
	deliver(context.Background(), &part, nil)
	if len(part.Warnings) != 0 {
		t.Errorf("warnings without data: %v", part.Warnings)
	}
}

// TestCost: what a picture counts for is the same in all the libraries
// (Floor).
func TestCost(t *testing.T) {
	table := pngOf(t, image.NewPaletted(image.Rect(0, 0, 100, 10), color.Palette{color.Black, color.White}))
	for name, c := range map[string]struct {
		data         []byte
		held, counts int64 // counts beside its bytes
	}{
		"a PNG":                   {pngHeader(100, 10, 8, 2), 12000 + 8*401, 4000},
		"a PNG with a table":      {table, 3000 + 8*101, 1000},
		"a PNG of 16 bits":        {pngHeader(100, 10, 16, 0), 24000 + 8*801, 8000},
		"a high PNG":              {pngHeader(10, 100, 8, 2), 12000 + 8*401, 4000},
		"a JPEG":                  {jpegHeader(0xC0, 100, 10, 1), 4992 + 3000 + 3000, 4992},
		"a JPEG of 9 scans":       {jpegHeader(0xC0, 100, 10, 9), 0, 3 * 4992},
		"a JPEG in 9 refinements": {jpegHeader(0xC2, 100, 10, 9), 5*4992 + 6000, 3 * 4992},
	} {
		f, err := Open(c.data)
		if err != nil {
			t.Fatal(name, err)
		}
		if f.jpeg {
			c.counts += 1024 + int64(len(c.data))
		} else {
			rows := int64(10 + 100) // as stored, and laid on its side
			if name == "a high PNG" {
				rows = 100 + 100
			}
			c.counts += 1024 + 8*int64(len(c.data)) + 16*rows
		}
		c.held = max(c.held, map[bool]int64{true: c.counts}[f.jpeg])
		if held, counts := f.Cost(); held != c.held || counts != c.counts {
			t.Errorf("%s: held %d, counts %d; want %d, %d", name, held, counts, c.held, c.counts)
		}
	}
	data := jpegHeader(0xC0, 100, 10, 1)
	h, _ := ReadJPEG(data)
	if _, counts := h.Cost(5 * 1000); counts != 1024+int64(len(data))+5000 {
		t.Errorf("a JPEG made 5 bytes a pixel counts for %d", counts)
	}
}

// noise is a picture that does not compress.
func noise(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		img.Pix[i] = byte(rng.Uint32()) | 1
	}
	return img
}

// TestRoom: what making the pictures of a document and of those embedded
// in it may take is PictureWork times the limit on decoded bytes, and a picture past
// it is given as it is stored.
func TestRoom(t *testing.T) {
	data := pngOf(t, image.NewNRGBA(image.Rect(0, 0, 10, 10)))
	counts := 1024 + int64(len(data)) + 1024 + 8*int64(len(data)) + 16*20 + 400 // opened, and made
	limits := gofastcore.Limits{MaxDecodedBytes: (2*counts + 1000) / gofastcore.PictureWork}
	ctx, budget := gofastcore.WithDecodeBudget(context.Background(), limits, 0)
	child, own := gofastcore.WithDecodeBudget(ctx, limits, 0)
	marks := &Marks{}
	turned := func(ctx context.Context, id string) gofastcore.Part {
		part := gofastcore.Part{Blocks: []gofastcore.Block{block(id, "png", data, 10, 10, marks, Up)}}
		deliver(ctx, &part, marks)
		return part
	}
	if p := turned(ctx, "a"); len(p.Warnings) != 0 {
		t.Error(p.Warnings)
	}
	if p := turned(child, "b"); len(p.Warnings) != 0 {
		t.Error(p.Warnings)
	}
	left := budget.PictureLeft()
	if want := limits.MaxDecodedBytes*gofastcore.PictureWork - 2*counts; left != want {
		t.Errorf("%d left of the room, want %d", Left, want)
	}
	p := turned(ctx, "c")
	if img := p.Blocks[0].Image; !p.Has(gofastcore.WarnLimitExceeded) || !p.Has(gofastcore.WarnImageAsStored) || !bytes.Equal(img.Data, data) || img.ID != "c" {
		t.Errorf("a third picture is past the room: %s %v", img.ID, p.Warnings)
	}
	if budget.PictureLeft() != left {
		t.Error("a picture there is no room for takes of it")
	}
	if budget.Left() != limits.MaxDecodedBytes || own.Left() != limits.MaxDecodedBytes {
		t.Errorf("pictures are counted with the decoded bytes: %d and %d left", budget.Left(), own.Left())
	}
}

// TestDataRoom: the data of pictures besides that of each as it is stored
// is bounded by the limit on decoded bytes. Past it a picture is given as
// it is stored, once, and nothing more is made.
func TestDataRoom(t *testing.T) {
	// Written again, a JPEG of a low quality is larger.
	var b bytes.Buffer
	gray := image.NewGray(image.Rect(0, 0, 100, 100))
	copy(gray.Pix, noise(100, 100).Pix)
	if err := jpeg.Encode(&b, gray, &jpeg.Options{Quality: 20}); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	f, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	made, err := f.Shown(context.Background(), f.Bounds(), Left)
	if err != nil || len(made) < 2*len(data) {
		t.Fatalf("%d bytes made of %d: %v", len(made), len(data), err)
	}
	limit := int64(len(made)) * 5 / 2
	ctx, budget := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: limit}, 0)
	marks := &Marks{}
	var part gofastcore.Part
	for turn := range Turn(7) {
		part.Blocks = append(part.Blocks, block("a", "jpeg", data, 100, 100, marks, turn+1))
	}
	part.Blocks = append(part.Blocks, block("a", "jpeg", data, 100, 100, marks, 1), block("a", "jpeg", data, 100, 100, marks, 4),
		block("a", "jpeg", data, 100, 100, marks, 0), block("c", "jpeg", data, 100, 100, marks, 0), block("c", "jpeg", data, 100, 100, marks, Up))
	deliver(ctx, &part, marks)
	var got []string
	for _, b := range part.Blocks {
		id := b.Image.ID
		switch {
		case b.Image.Data == nil:
			id += " -"
		case bytes.Equal(b.Image.Data, data):
			id += " stored"
		}
		got = append(got, id)
	}
	// a in seven positions, two of them and the stored one again; then c
	// as it is stored and turned.
	want := []string{"a-m", "a-m180", "a stored", "a -", "a -", "a -", "a -", "a-m -", "a -", "a -", "c stored", "c -"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if _, counts := f.Cost(); gofastcore.PictureWork*limit-budget.PictureLeft() != 1024+int64(len(data))+3*counts {
		t.Errorf("not three were made: %d taken, %d each", gofastcore.PictureWork*limit-budget.PictureLeft(), counts)
	}
	if len(part.Warnings) != 2 || part.Warnings[0].Code != gofastcore.WarnImageAsStored || !strings.HasPrefix(part.Warnings[0].Message, "the data of 7 images is not") ||
		part.Warnings[1].Code != gofastcore.WarnLimitExceeded || !strings.HasSuffix(part.Warnings[1].Message, "(7 images)") {
		t.Errorf("warnings: %v", part.Warnings)
	}
}

// TestOpenedOnce: the bytes of a stored picture are gone over once to read
// its header, however often it is shown, are counted for that, and are
// counted again each time it is decoded, until it proves damaged.
func TestOpenedOnce(t *testing.T) {
	scans := append(jpegHeader(0xC0, 10, 10, MaxScans+1), make([]byte, 100000)...)
	damaged := append(jpegHeader(0xC0, 10, 10, 1), make([]byte, 100000)...)
	for name, c := range map[string]struct {
		data  []byte
		after int64
	}{"refused": {scans, 1024 + int64(len(scans))}, "damaged": {damaged, 2*(1024+int64(len(damaged))) + 3*256}} {
		ctx, budget := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: 1 << 20}, 0)
		marks := &Marks{}
		var part gofastcore.Part
		for turn := range Turn(7) {
			part.Blocks = append(part.Blocks, block("a", "jpeg", c.data, 10, 10, marks, turn+1))
		}
		deliver(ctx, &part, marks)
		if took := gofastcore.PictureWork<<20 - budget.PictureLeft(); took != c.after {
			t.Errorf("%s: %d taken, want %d", name, took, c.after)
		}
	}
}

// TestIDs: equal IDs are one picture, shown one way, whatever the names
// of the pictures are.
func TestIDs(t *testing.T) {
	names := []string{"a", "a.png", "a-r0", "a.png-crop", "a-crop1-2-3", "a-crop1-2-3-", "-r90", "-crop1-2-3-4", "a-1", "a-m9", "a-r", "é-m"}
	for _, n := range names[:6] {
		for _, s := range append([]string{"-r0", "-crop1-2-3-4", "-crop1-2-3-4-m270", "-crop10-2-3-4-r0", "-crop1-2-3-123456789"}, suffixes[1:]...) {
			names = append(names, n+s, n+s+"-r90", n+s+"-r0")
		}
	}
	slices.Sort(names)
	seen := map[string]string{}
	for _, n := range slices.Compact(names) {
		for turn := range Turn(8) {
			// A crop is stated, not done: it does not change the ID.
			var uncut string
			for i, c := range []Cut{{}, {Left: .1, Top: .2, Right: .6, Bottom: .4}, {Left: .1, Top: .2, Right: .6, Bottom: .3}} {
				img := &gofastcore.Image{ID: n, Width: 10, Height: 10}
				(&Marks{}).Place(img, "png", c, turn)
				how := fmt.Sprint(n, " ", turn, " ", i)
				if i > 0 {
					if img.ID != uncut {
						t.Errorf("%s: %s, want %s", how, img.ID, uncut)
					}
					continue
				}
				uncut = img.ID
				if was, ok := seen[img.ID]; ok {
					t.Errorf("%s is %s and %s", img.ID, was, how)
				}
				seen[img.ID] = how
			}
		}
	}
	// A long one is one string for all the blocks of a document.
	marks, long := &Marks{}, strings.Repeat("n", 2*maxID)+"-r90"
	var first string
	for range 2 {
		img := gofastcore.Image{ID: long}
		if marks.Place(&img, "png", Cut{}, 0); img.ID != long+"-r0" {
			t.Errorf("%.20s...", img.ID)
		}
		if first == "" {
			first = img.ID
		} else if unsafe.StringData(first) != unsafe.StringData(img.ID) {
			t.Error("a string of its own")
		}
	}
	for name, want := range map[string]string{
		"a.png": "a.png", "image12-3.jpeg": "image12-3.jpeg", "a.png-r180": "a.png-r180-r0", "a-crop1-2-3-4": "a-crop1-2-3-4-r0", "a-crop1234567890-2-3-4": "a-crop1234567890-2-3-4-r0", "a-crop12345678901-2-3-4": "a-crop12345678901-2-3-4", "obj-12": "obj-12",
		"https://example.com/a-r90": "https://example.com/a-r90",
	} {
		img := &gofastcore.Image{ID: name}
		(&Marks{}).Place(img, "png", Cut{}, 0)
		if img.ID != want {
			t.Errorf("%s as it is stored is %s, want %s", name, img.ID, want)
		}
		img = &gofastcore.Image{ID: name}
		if (&Marks{}).Keep(img, "why"); img.ID != want {
			t.Errorf("%s kept as it is stored is %s, want %s", name, img.ID, want)
		}
	}
}

// TestNames: a picture whose name is that of another and a position loses
// nothing, and one whose name is long is given as it is stored, so that
// no block has a long ID of its own.
func TestNames(t *testing.T) {
	one, two := pngOf(t, photo(6, 4)), pngOf(t, photo(4, 6))
	long := strings.Repeat("n", maxID+1)
	marks := &Marks{}
	part := gofastcore.Part{Blocks: []gofastcore.Block{
		block("a.png", "png", one, 6, 4, marks, Left|Up), block("a.png-r180", "png", two, 4, 6, marks, 0),
		block(long, "png", one, 6, 4, marks, Up), block(long[1:], "png", one, 6, 4, marks, Up),
	}}
	deliver(context.Background(), &part, marks)
	for i, id := range []string{"a.png-r180", "a.png-r180-r0", long, long[1:] + "-m180"} {
		if img := part.Blocks[i].Image; img.ID != id || img.Data == nil || bytes.Equal(img.Data, two) != (i == 1) || bytes.Equal(img.Data, one) != (i == 2) {
			t.Errorf("block %d: %s, %d bytes", i, img.ID, len(img.Data))
		}
	}
	if len(part.Warnings) != 1 || !strings.HasSuffix(part.Warnings[0].Message, "the document turns or mirrors it, and its name is too long to say so in its ID") {
		t.Errorf("warnings: %v", part.Warnings)
	}
}

// TestStoredTwice: what a block is given that cannot be made: the data of
// its own, where a block before had another under the ID, and a warning
// that does not repeat a media type of any length.
func TestStoredTwice(t *testing.T) {
	one := pngOf(t, photo(6, 4))
	marks := &Marks{}
	part := gofastcore.Part{Blocks: []gofastcore.Block{
		block("a.png", "png", one, 6, 4, marks, Left), block("a.png", "png", one[:len(one)-1], 6, 4, marks, Up),
	}}
	deliver(context.Background(), &part, marks)
	if img := part.Blocks[1].Image; img.ID != "a.png" || len(img.Data) != len(one)-1 || len(part.Warnings) != 1 || !strings.Contains(part.Warnings[0].Message, "another length") {
		t.Errorf("%s, %d bytes, %v", img.ID, len(img.Data), part.Warnings)
	}
	part = gofastcore.Part{Blocks: []gofastcore.Block{block("a", strings.Repeat("x", 5000), one, 6, 4, marks, Up)}}
	deliver(context.Background(), &part, marks)
	if len(part.Warnings) != 1 || len(part.Warnings[0].Message) > 300 {
		t.Errorf("a warning of %d bytes", len(part.Warnings[0].Message))
	}
}

// TestLetGo: the state that is kept for the next picture does not hold the
// pixels of the last.
func TestLetGo(t *testing.T) {
	box := image.Rect(0, 0, 2, 2)
	for _, img := range []image.Image{image.NewGray(box), image.NewGray16(box), image.NewPaletted(box, color.Palette{color.Black}), image.NewRGBA(box), image.NewNRGBA(box), image.NewRGBA64(box), image.NewNRGBA64(box)} {
		letGo(img)
		if pix := reflect.ValueOf(img).Elem().FieldByName("Pix"); !pix.IsNil() {
			t.Errorf("%T holds %d bytes", img, pix.Len())
		}
	}
}

func shownWhole(t *testing.T, data []byte) ([]byte, error) {
	t.Helper()
	f, err := Open(data)
	if err != nil {
		return nil, err
	}
	return f.Shown(context.Background(), f.Bounds(), 0)
}

// TestInksAsShown: a JPEG of four inks is made RGB also where the document
// neither crops nor turns it, with the ID and the size it has without its
// data, and is given as it is stored, once and said, where it cannot be.
func TestInksAsShown(t *testing.T) {
	nothing := Cut{Left: .5, Right: .5}
	for _, name := range []string{"cmyk.jpg", "ycck.jpg", "rgb.jpg"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		inks := name != "rgb.jpg"
		if format = Format(format, cfg); (format == CMYK) != inks || !inks && format != "jpeg" {
			t.Errorf("%s is %s", name, format)
		}
		// The file without the marker that says how the inks are stored.
		bare := append(slices.Clone(data[:2]), data[2:]...)
		if i := bytes.Index(bare, []byte("Adobe")); i > 0 {
			bare = slices.Delete(bare, i-4, i+12)
		}
		if name == "cmyk.jpg" {
			// Its inks are taken to be stored as those of one with it.
			marked, _ := shownWhole(t, data)
			if unmarked, err := shownWhole(t, bare); err != nil || !bytes.Equal(marked, unmarked) {
				t.Errorf("without Adobe's marker it has other colours, %v", err)
			}
		}
		for what, c := range map[string]struct {
			data   []byte
			cuts   []Cut
			turns  []Turn
			want   string // IDs after the name, + for those with data
			why    string
			stored bool
		}{
			"shown twice":     {data, make([]Cut, 2), []Turn{0, 0}, "+ ", "", false},
			"turned, upright": {data, make([]Cut, 3), []Turn{Up, 0, Up}, "-m180+ + -m180", "", false},
			"cropped away":    {data, []Cut{nothing, {}}, []Turn{Left, 0}, "-m+ +", "", false}, // a crop is stated, not done
			"cut short":       {data[:len(data)/2], make([]Cut, 3), []Turn{0, Up, 0}, "+  ", ofInks + ", and it is not decoded: ", true},
			"turned first":    {data[:len(data)/2], make([]Cut, 3), []Turn{Up, 0, 0}, "+  ", "the document turns or mirrors it, and it is not decoded: ", true},
			"no marker":       {bare, make([]Cut, 1), []Turn{0}, "+", "", false},
		} {
			if !inks && what != "shown twice" {
				continue
			}
			part, marks := gofastcore.Part{}, &Marks{}
			for i, turn := range c.turns {
				img := &gofastcore.Image{ID: "a", MIME: "image/jpeg", Data: c.data, Width: 23, Height: 17}
				meta := *img
				meta.Data = nil
				marks.Place(img, format, c.cuts[i], turn)
				marks.Place(&meta, format, c.cuts[i], turn)
				if meta.ID != img.ID || meta.Width != img.Width || meta.Height != img.Height {
					t.Errorf("%s, %s: without data %s", name, what, meta.ID)
				}
				part.Blocks = append(part.Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: img})
			}
			deliver(context.Background(), &part, marks)
			var got []string
			for _, b := range part.Blocks {
				id := strings.TrimPrefix(b.Image.ID, "a")
				if b.Image.Data != nil {
					id += "+"
					if h, _ := ReadJPEG(b.Image.Data); bytes.Equal(b.Image.Data, c.data) != (c.stored || !inks) || !c.stored && h.Components != 3 {
						t.Errorf("%s, %s: %d components", name, what, h.Components)
					}
				}
				got = append(got, id)
			}
			if got := strings.Join(got, " "); got != c.want {
				t.Errorf("%s, %s: %q, want %q", name, what, got, c.want)
			}
			switch {
			case c.why == "" && len(part.Warnings) == 0:
			case c.why == "" || len(part.Warnings) != 1 || !strings.Contains(part.Warnings[0].Message, c.why):
				t.Errorf("%s, %s: %v", name, what, part.Warnings)
			case c.stored && len(c.turns) > 1 && !strings.HasPrefix(part.Warnings[0].Message, "the data of 3 images"):
				t.Errorf("%s, %s: %v", name, what, part.Warnings)
			}
		}
	}
}

// TestRowsEnd: the end of the context is seen between the rows, by what
// reads the file, what moves the pixels, what makes inks RGB and what
// writes.
func TestRowsEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&contextReader{ctx, strings.NewReader("x")}).Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("reading: %v", err)
	}
	if _, err := (&pieces{ctx: ctx}).Write([]byte("x")); !errors.Is(err, context.Canceled) {
		t.Errorf("writing: %v", err)
	}
	box := image.Rect(0, 0, 300, 300)
	for _, img := range []image.Image{image.NewGray(box), image.NewNRGBA(box), image.NewCMYK(box), image.NewYCbCr(box, image.YCbCrSubsampleRatio420)} {
		// It ends while the rows are gone over, at each look at it.
		for after := 0; ; after++ {
			ctx := &endsAfter{Context: context.Background(), looks: after}
			_, err := Swap.image(ctx, img, box, box)
			if err == nil {
				if most := 300 * 300 * 8 >> 16; after < 2 || after > most+2 {
					t.Errorf("%T: %d looks at the context", img, after)
				}
				break
			}
			if ctx.looks < -2 || !errors.Is(err, context.Canceled) {
				t.Errorf("%T: went on for %d looks after the end: %v", img, -ctx.looks, err)
			}
		}
	}
	if _, err := Swap.image(context.Background(), image.NewGray(box), image.Rect(0, 0, 300, 200), image.Rect(0, 0, 1, 1)); err == nil {
		t.Error("a picture of another size than its header says")
	}
}

// endsAfter is a context that ends when it was looked at so many times.
type endsAfter struct {
	context.Context
	looks int
}

func (c *endsAfter) Err() error {
	if c.looks--; c.looks < 0 {
		return context.Canceled
	}
	return nil
}

// TestReadJPEG: what a JPEG says before its first scan.
func TestReadJPEG(t *testing.T) {
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if at := JPEGSegments([]byte("\xFF\xD8\xFF\xD9\x00\x02\xFF\xDA\x00\x02"), func(byte, []byte) {}); at != 0 {
		t.Errorf("a scan at %d, after the end", at)
	}
	for name, want := range map[string]JPEG{
		"ycbcr.jpg":       {Components: 3, JFIF: true, Adobe: -1, Scans: 1},
		"rgb.jpg":         {Components: 3, Adobe: 0, Scans: 1},
		"progressive.jpg": {Components: 3, JFIF: true, Adobe: -1, Progressive: true, Scans: 10},
		"cmyk.jpg":        {Components: 4, Adobe: 0, Scans: 1},
		"ycck.jpg":        {Components: 4, Adobe: 2, Scans: 1},
	} {
		data := read(name)
		h, ok := ReadJPEG(data)
		if !ok || h.Width != 23 || h.Height != 17 || h.Components != want.Components || h.JFIF != want.JFIF || h.Adobe != want.Adobe || h.Scans != want.Scans || h.Progressive != want.Progressive || h.size != len(data) {
			t.Errorf("%s: %+v", name, h)
		}
		// Fill bytes may stand before any marker.
		filled := append([]byte{0xFF, 0xD8, 0xFF, 0xFF, 0xFF}, data[2:]...)
		if f, ok := ReadJPEG(filled); !ok || f.Scan != h.Scan+3 || f.Components != h.Components {
			t.Errorf("%s with fill bytes: %+v", name, f)
		}
	}
}

// TestAgainstPillow: the pixels of small files of many kinds are those
// that Pillow reads in them, in every position and cropped
// (testdata/make.py), and what a file says of its colours goes with them
// where they are of the same kind.
func TestAgainstPillow(t *testing.T) {
	box := image.Rect(3, 2, 19, 13)
	for name, c := range map[string]struct {
		within  float64 // of each value in the mean, 0 for the same
		colours string  // the chunks or segments that go with it
	}{
		"ycbcr.jpg": {4, "ICC_PROFILE"}, "halved.jpg": {4, ""}, "progressive.jpg": {4, ""}, "rgb.jpg": {4, ""}, "gray.jpg": {2, "ICC_PROFILE"},
		"cmyk.jpg": {3, ""}, "ycck.jpg": {5, ""},
		"rgb.png": {0, "gAMA cHRM"}, "profile.png": {0, "iCCP"}, "rgb-trns.png": {}, "rgba.png": {}, "interlaced.png": {},
		"gray.png": {0, "gAMA cHRM"}, "gray-trns.png": {}, "gray-alpha.png": {}, "bits.png": {}, "table.png": {0, "gAMA cHRM"},
	} {
		_, format, _ := strings.Cut(name, ".")
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		pixels, err := os.ReadFile(filepath.Join("testdata", name+".rgba"))
		inks := false
		if strings.HasPrefix(name, "cmyk") || strings.HasPrefix(name, "ycck") {
			pixels, err = os.ReadFile(filepath.Join("testdata", name+".cmyk"))
			inks = true
		}
		if err != nil {
			t.Fatal(err)
		}
		f, err := Open(data)
		if err != nil {
			t.Fatal(name, err)
		}
		for turn := range Turn(8) {
			out, err := f.Shown(context.Background(), box, turn)
			if err != nil {
				t.Fatal(name, err)
			}
			got, kind, err := image.Decode(bytes.NewReader(out))
			w, h := turn.Size(box.Dx(), box.Dy())
			if err != nil || got.Bounds() != image.Rect(0, 0, w, h) || (kind == "png") != (format == "png") {
				t.Fatalf("%s: %v %s %v", name, got.Bounds(), kind, err)
			}
			sum := 0.0
			for y := range h {
				for x := range w {
					sx, sy := turn.From(x, y, box.Dx(), box.Dy())
					p := pixels[4*((sy+box.Min.Y)*23+sx+box.Min.X):][:4]
					want := color.NRGBA{p[0], p[1], p[2], p[3]}
					if inks {
						want.R, want.G, want.B = InkColours().RGB(p[0], p[1], p[2], p[3])
						want.A = 255
					}
					is := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
					if want.A == 0 && is.A == 0 {
						continue // Pillow gives it a colour
					}
					for _, v := range [4][2]uint8{{is.R, want.R}, {is.G, want.G}, {is.B, want.B}, {is.A, want.A}} {
						sum += math.Abs(float64(v[0]) - float64(v[1]))
					}
				}
			}
			if mean := sum / float64(4*w*h); mean > c.within {
				t.Errorf("%s%s: %.2f from Pillow's in the mean", name, turn.Suffix(), mean)
			}
			for _, what := range []string{"ICC_PROFILE", "iCCP", "gAMA", "cHRM", "sRGB"} {
				if has, want := bytes.Count(out, []byte(what)), strings.Count(c.colours, what); has != want {
					t.Errorf("%s%s: %s %d times, want %d", name, turn.Suffix(), what, has, want)
				}
			}
		}
	}
}

// TestPNGColours: the chunks before the palette and the pixels that say
// what the colours are, the first of each, and nothing past the end of a
// file cut short.
func TestPNGColours(t *testing.T) {
	chunk := func(kind, data string) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(len(data)))) + kind + data + "crc."
	}
	head := string(pngHeader(1, 1, 8, 3)[:pngColoursAt])
	gamma, srgb := chunk("gAMA", "1234"), chunk("sRGB", "1")
	for _, c := range []struct{ file, want string }{
		{head + gamma + chunk("tEXt", "gAMA") + srgb + chunk("gAMA", "5678") + chunk("PLTE", "123") + chunk("iCCP", "late"), gamma + srgb},
		{head + gamma + srgb[:len(srgb)-1], gamma},
		{head + chunk("IDAT", "") + gamma, ""},
		{head + "\xFF\xFF\xFF\xFFgAMA1234crc.", ""},
		{head, ""},
	} {
		if got := string(bytes.Join(pngColours([]byte(c.file)), nil)); got != c.want {
			t.Errorf("%q: %q, want %q", c.file[len(head):], got, c.want)
		}
	}
}

// TestHalfway: a picture drawn at 45 degrees is as it is stored, also
// where the numbers are a little past it, as a product of matrices leaves
// them.
func TestHalfway(t *testing.T) {
	for _, d := range []float64{0, 1e-12, -1e-12, 1e-15} {
		if got := Of(1, 1+d, -1-d, 1); got != 0 {
			t.Errorf("%g past halfway: %s", d, got.Suffix())
		}
	}
	if got := Of(1, 1.001, -1.001, 1); got != Swap|Left {
		t.Errorf("past halfway: %q", got.Suffix())
	}
}

// TestPieces: what is written is put together whatever the pieces, and
// takes no more than its length.
func TestPieces(t *testing.T) {
	for _, n := range []int{0, 1, 2, 511, 512, 513, 5000, 3 << 20} {
		all := make([]byte, n)
		for i := range all {
			all[i] = byte(i * 7 >> 3)
		}
		w := &pieces{ctx: context.Background()}
		for at, k := 0, 1; at < n; at, k = at+k, k*3 {
			w.Write(all[at:min(at+k, n)])
		}
		room := 0
		for _, p := range w.p {
			room += cap(p)
		}
		if room > 2*n+512 || room > n+1<<20+512 {
			t.Errorf("%d bytes take %d", n, room)
		}
		at := min(n, 2)
		for _, in := range []string{"", "in"} {
			got := w.join(at, []byte(in))
			if want := string(all[:at]) + in + string(all[at:]); n > 0 && (string(got) != want || cap(got) > len(got)+len(got)/8+16) {
				t.Errorf("%d bytes: %d of %d", n, len(got), cap(got))
			}
		}
	}
}

// FuzzShown: a file that is cropped and turned has the size of the box, and
// nothing panics or allocates more than is reckoned.
func FuzzShown(f *testing.F) {
	img := photo(9, 5)
	f.Add(pngOf(f, img), uint8(5), uint16(0))
	f.Add(jpegOf(f, img), uint8(6), uint16(0x1213))
	f.Add(pngOf(f, image.NewPaletted(image.Rect(0, 0, 3, 3), color.Palette{color.Black, color.White})), uint8(4), uint16(0x0100))
	f.Add(jpegHeader(0xC2, 64, 64, 3), uint8(1), uint16(0))
	f.Add(with(jpegOf(f, img), oriented(6)), uint8(0), uint16(0))
	f.Add(chunked(pngOf(f, img), exifChunk(oriented(6))), uint8(0), uint16(0))
	f.Fuzz(func(t *testing.T, data []byte, turn uint8, cut uint16) {
		was := bytes.Clone(data)
		if up := Upright(data); len(up) != len(data) || orientation(up) != 0 || !bytes.Equal(data, was) {
			t.Fatalf("%q after Upright", orientation(up).Suffix())
		}
		p, err := Open(data)
		if err != nil {
			return
		}
		if held, _ := p.Cost(); held > 32<<20 {
			return
		}
		// Up to 15 sixteenths off one side of the width and of the height.
		box := Cut{Left: float64(cut&15) / 16, Top: float64(cut>>4&15) / 16}.box(p.width, p.height)
		if cut>>8&1 != 0 {
			box = Cut{Right: float64(cut&15) / 16, Bottom: float64(cut>>4&15) / 16}.box(p.width, p.height)
		}
		if box.Empty() {
			return
		}
		out, err := p.Shown(context.Background(), box, Turn(turn&7))
		if err != nil {
			if strings.Contains(err.Error(), "decoding it failed") {
				t.Fatal(err)
			}
			return
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
		if w, h := Turn(turn&7).Size(box.Dx(), box.Dy()); err != nil || cfg.Width != w || cfg.Height != h {
			t.Fatalf("%d by %d, %v; want %d by %d", cfg.Width, cfg.Height, err, w, h)
		}
	})
}

// BenchmarkShown is a photograph of 8 megapixels.
func BenchmarkShown(b *testing.B) {
	img := photo(3264, 2448)
	r := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		if i%4 != 3 {
			img.Pix[i] += uint8(r.Intn(12))
		}
	}
	for name, data := range map[string][]byte{"png": pngOf(b, img), "jpeg": jpegOf(b, img)} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				f, err := Open(data)
				if err == nil {
					_, err = f.Shown(context.Background(), f.Bounds(), Swap|Left)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

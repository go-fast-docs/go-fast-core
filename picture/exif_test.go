// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

// entry is one of a directory of EXIF data.
type entry struct {
	tag, kind uint16
	count     uint32
	value     uint32
}

// exifOf returns an EXIF segment whose first directory has these entries.
func exifOf(order byteOrder, entries ...entry) []byte {
	magic := "MM\x00*"
	if order.Uint16([]byte{1, 0}) == 1 {
		magic = "II*\x00"
	}
	p := []byte("Exif\x00\x00" + magic)
	p = order.AppendUint16(order.AppendUint32(p, 8), uint16(len(entries)))
	for _, e := range entries {
		p = order.AppendUint32(order.AppendUint16(order.AppendUint16(p, e.tag), e.kind), e.count)
		if e.kind == exifShort {
			p = order.AppendUint16(order.AppendUint16(p, uint16(e.value)), uint16(e.value>>16))
		} else {
			p = order.AppendUint32(p, e.value)
		}
	}
	return segment(0xE1, order.AppendUint32(p, 0))
}

func segment(marker byte, p []byte) []byte {
	return append([]byte{0xFF, marker, byte((len(p) + 2) >> 8), byte(len(p) + 2)}, p...)
}

// with returns a JPEG with segments put after its first two bytes.
func with(data []byte, segments ...[]byte) []byte {
	return bytes.Join([][]byte{data[:2], bytes.Join(segments, nil), data[2:]}, nil)
}

func oriented(v uint32) []byte {
	return exifOf(binary.BigEndian, entry{tagOrientation, exifShort, 1, v})
}

func orientation(data []byte) Turn {
	t, _ := Orientation(data)
	return t
}

// corners is a picture of w by h with red, green, blue and yellow in its
// corners, left to right and then down.
func corners(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := 0
			if 2*x >= w {
				i = 1
			}
			if 2*y >= h {
				i += 2
			}
			img.SetRGBA(x, y, []color.RGBA{{220, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 220, 255}, {230, 230, 40, 255}}[i])
		}
	}
	return img
}

// cornersOf returns the colours in the corners of a picture, as letters, and
// its size.
func cornersOf(t *testing.T, data []byte) (string, int, int) {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var s []byte
	for _, p := range []image.Point{{4, 4}, {w - 5, 4}, {4, h - 5}, {w - 5, h - 5}} {
		r, g, _, _ := img.At(p.X, p.Y).RGBA()
		switch r, g = r>>15, g>>15; {
		case r == 1 && g == 1:
			s = append(s, 'y')
		case r == 1:
			s = append(s, 'r')
		case g == 1:
			s = append(s, 'g')
		default:
			s = append(s, 'b')
		}
	}
	return string(s), w, h
}

// TestOrientation: a picture turned by each orientation is the one that
// Chromium 159, Firefox 162 and Pillow 13 show for it. The letters are what
// they were seen to show.
func TestOrientation(t *testing.T) {
	plain := jpegOf(t, corners(64, 32))
	for v, want := range []struct{ suffix, corners string }{
		{"", "rgby"}, {"", "rgby"}, {"-m", "gryb"}, {"-r180", "ybgr"}, {"-m180", "byrg"},
		{"-m270", "rbgy"}, {"-r90", "bryg"}, {"-m90", "ygbr"}, {"-r270", "gyrb"}, {"", "rgby"},
	} {
		for _, order := range []byteOrder{binary.BigEndian, binary.LittleEndian} {
			data := with(plain, exifOf(order, entry{0x010F, 2, 3, 0}, entry{tagOrientation, exifShort, 1, uint32(v)}))
			turn, whole := Orientation(data)
			f, err := Open(data)
			if err != nil {
				t.Fatal(err)
			}
			out, err := f.Shown(context.Background(), f.Bounds(), turn)
			if err != nil {
				t.Fatal(err)
			}
			got, w, h := cornersOf(t, out)
			if ww, wh := turn.Size(64, 32); !whole || turn.Suffix() != want.suffix || got != want.corners || w != ww || h != wh {
				t.Errorf("%v %d: %q, %s, %d by %d; want %q, %s", order, v, turn.Suffix(), got, w, h, want.suffix, want.corners)
			}
			// No program turns it a second time.
			JPEGSegments(out, func(m byte, _ []byte) {
				if m == 0xE1 {
					t.Errorf("%v %d: what is made has EXIF data", order, v)
				}
			})
		}
	}
}

// TestOrientationBroken: which of several counts, and what is none, as
// Chromium 159 was seen to show them, and data that ends or points
// anywhere.
func TestOrientationBroken(t *testing.T) {
	be := binary.BigEndian
	plain := jpegOf(t, corners(64, 32))
	six := entry{tagOrientation, exifShort, 1, 6}
	point := func(at uint32) []byte {
		p := oriented(6)
		be.PutUint32(p[14:], at)
		return p
	}
	entries := func(n uint16) []byte {
		p := oriented(6)
		be.PutUint16(p[18:], n)
		return p
	}
	scan := bytes.Index(plain, []byte{0xFF, 0xDA})
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"no EXIF":            {plain, ""},
		"of 32 bits":         {with(plain, exifOf(be, entry{tagOrientation, exifLong, 1, 6})), ""},
		"two values":         {with(plain, exifOf(be, entry{tagOrientation, exifShort, 2, 6})), ""},
		"no value":           {with(plain, exifOf(be, entry{tagOrientation, exifShort, 0, 6})), ""},
		"two entries":        {with(plain, exifOf(be, six, entry{tagOrientation, exifShort, 1, 3})), "-r90"},
		"upright first":      {with(plain, exifOf(be, entry{tagOrientation, exifShort, 1, 1}, six)), ""},
		"9 and then 3":       {with(plain, exifOf(be, entry{tagOrientation, exifShort, 1, 9}, entry{tagOrientation, exifShort, 1, 3})), "-r180"},
		"two segments":       {with(plain, oriented(6), oriented(3)), "-r90"},
		"none in the first":  {with(plain, exifOf(be, entry{0x010F, exifShort, 1, 1}), oriented(6)), ""},
		"after XMP":          {with(plain, segment(0xE1, []byte("http://ns.adobe.com/xap/1.0/\x00<x/>")), oriented(6)), "-r90"},
		"last before a scan": {append(append(bytes.Clone(plain[:scan]), oriented(6)...), plain[scan:]...), "-r90"},
		"after a scan":       {append(bytes.Clone(plain), oriented(6)...), ""},
		"not a TIFF file":    {with(plain, bytes.Replace(oriented(6), []byte("MM\x00*"), []byte("MM\x00+"), 1)), ""},
		"more entries said":  {with(plain, entries(500)), "-r90"},
		"fewer entries said": {with(plain, entries(0)), ""},
		"at the end":         {with(plain, point(26)), ""},
		"past the end":       {with(plain, point(27)), ""},
		"far past the end":   {with(plain, point(0xFFFFFFFF)), ""},
		"inside the header":  {with(plain, point(0)), ""},
		"empty":              {nil, ""},
	} {
		if got := orientation(c.data).Suffix(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// Cut anywhere, the header says what it says once the segment is there.
	data := with(plain, oriented(6))
	whole := 2 + len(oriented(6))
	for n := range scan + whole + 8 {
		got, all := Orientation(data[:n])
		if want := n >= whole; (got == Swap|Left) != want || !want && got != 0 || all != (n >= scan+len(oriented(6))+4) {
			t.Errorf("of %d bytes: %q, all that is before the scan %v", n, got.Suffix(), all)
		}
		Upright(data[:n])
	}
	// The largest segment, all entries, is gone over once.
	full := make([]entry, 5000)
	for i := range full {
		full[i] = entry{tagOrientation, exifShort, 1, 9}
	}
	full[len(full)-1].value = 8
	if got := orientation(with(plain, exifOf(be, full...))); got != Swap|Up {
		t.Errorf("the last of %d entries: %q", len(full), got.Suffix())
	}
}

// chunk returns a chunk of a PNG.
func chunk(kind string, p []byte) []byte {
	b := append(binary.BigEndian.AppendUint32(nil, uint32(len(p))), kind+string(p)...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

// chunked returns a PNG with chunks put before its pixels.
func chunked(data []byte, chunks ...[]byte) []byte {
	at := bytes.Index(data, []byte("IDAT")) - 4
	return bytes.Join([][]byte{data[:at], bytes.Join(chunks, nil), data[at:]}, nil)
}

// exifChunk is the chunk of a PNG with the EXIF data of a segment.
func exifChunk(segment []byte) []byte { return chunk("eXIf", segment[10:]) }

// TestOrientationPNG: the eXIf chunk of a PNG turns it as the segment of a
// JPEG does. The letters, and which chunk counts, are what Chromium 159 and
// Firefox 162 were seen to show, but where Chromium alone is named.
func TestOrientationPNG(t *testing.T) {
	plain := pngOf(t, corners(64, 32))
	for v, want := range []struct{ suffix, corners string }{
		{"", "rgby"}, {"", "rgby"}, {"-m", "gryb"}, {"-r180", "ybgr"}, {"-m180", "byrg"},
		{"-m270", "rbgy"}, {"-r90", "bryg"}, {"-m90", "ygbr"}, {"-r270", "gyrb"}, {"", "rgby"},
	} {
		for _, order := range []byteOrder{binary.BigEndian, binary.LittleEndian} {
			data := chunked(plain, exifChunk(exifOf(order, entry{0x010F, 2, 3, 0}, entry{tagOrientation, exifShort, 1, uint32(v)})))
			turn, whole := Orientation(data)
			f, err := Open(data)
			if err != nil {
				t.Fatal(err)
			}
			out, err := f.Shown(context.Background(), f.Bounds(), turn)
			if err != nil {
				t.Fatal(err)
			}
			if got, _, _ := cornersOf(t, out); !whole || turn.Suffix() != want.suffix || got != want.corners || bytes.Contains(out, []byte("eXIf")) {
				t.Errorf("%v %d: %q, %s; want %q, %s", order, v, turn.Suffix(), got, want.suffix, want.corners)
			}
		}
	}

	six, three := exifChunk(oriented(6)), exifChunk(oriented(3))
	bad := bytes.Clone(three)
	bad[len(bad)-1]++
	long := func(n uint32) []byte {
		c := bytes.Clone(three)
		binary.BigEndian.PutUint32(c, n)
		return c
	}
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"none":                         {plain, ""},
		"two":                          {chunked(plain, six, three), "-r90"},
		"a wrong checksum":             {chunked(plain, bad), ""},
		"a wrong checksum, then right": {chunked(plain, bad, six), "-r90"},
		"none in the first":            {chunked(plain, exifChunk(exifOf(binary.BigEndian, entry{0x010F, exifShort, 1, 1})), six), ""},
		"none in the first (Chromium)": {chunked(plain, chunk("eXIf", nil), six), ""},
		"after the pixels":             {append(plain[:len(plain)-12:len(plain)-12], append(bytes.Clone(six), plain[len(plain)-12:]...)...), ""},
		"after the end":                {append(bytes.Clone(plain), six...), ""},
		"as in a JPEG":                 {chunked(plain, chunk("eXIf", oriented(6)[4:])), ""},
		"of 32 bits":                   {chunked(plain, exifChunk(exifOf(binary.BigEndian, entry{tagOrientation, exifLong, 1, 6}))), ""},
		"a length past the end":        {chunked(plain, long(1<<31-1), six), ""},
		"the greatest length":          {chunked(plain, long(1<<32-1), six), ""},
		"the signature alone":          {plain[:8], ""},
	} {
		if got := orientation(c.data).Suffix(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}

	data := chunked(plain, six)
	at := bytes.Index(data, []byte("IDAT"))
	for n := range at + 8 {
		got, whole := Orientation(data[:n])
		if want := n >= at-4; (got == Swap|Left) != want || !want && got != 0 || whole != (n >= at+4) {
			t.Errorf("of %d bytes: %q, all that is before the pixels %v", n, got.Suffix(), whole)
		}
		Upright(data[:n])
	}

	// Upright: every chunk, also those after the pixels and those that begin
	// as the data of a JPEG does, and their checksums; a chunk whose checksum
	// is wrong stays as it is.
	end := append(plain[:len(plain)-12:len(plain)-12], append(chunk("eXIf", oriented(8)[4:]), plain[len(plain)-12:]...)...)
	data = chunked(end, six, bad, three)
	was := bytes.Clone(data)
	one := exifChunk(oriented(1))
	want := bytes.Replace(chunked(end, one, bad, one), chunk("eXIf", oriented(8)[4:]), chunk("eXIf", oriented(1)[4:]), 1)
	if got := Upright(data); !bytes.Equal(got, want) || !bytes.Equal(data, was) {
		t.Error("not upright, or more than that differs")
	} else if again := Upright(got); &again[0] != &got[0] {
		t.Error("a copy of what is upright")
	} else if _, _, err := image.Decode(bytes.NewReader(Upright(chunked(plain, six)))); err != nil {
		t.Error(err)
	}
}

// TestUpright: what is set to upright, and that nothing else changes, the
// data given included.
func TestUpright(t *testing.T) {
	plain := jpegOf(t, corners(64, 32))
	for _, order := range []byteOrder{binary.BigEndian, binary.LittleEndian} {
		make := func(v uint32) []byte {
			first := exifOf(order, entry{0x010F, 2, 3, 6}, entry{tagOrientation, exifShort, 1, v | 7<<16}, entry{tagOrientation, exifShort, 2, v | v<<16}, entry{tagOrientation, exifLong, 1, v}, entry{tagOrientation, exifShort, 3, 30})
			return with(plain, first, exifOf(order, entry{tagOrientation, exifShort, 1, v}))
		}
		data := make(6)
		data = append(data, 0xFF)[:len(data)] // room after it
		was := bytes.Clone(data)
		out := Upright(data)
		if want := make(1); !bytes.Equal(out, want) {
			t.Errorf("%v: not upright, or more than that differs", order)
		}
		if !bytes.Equal(data, was) {
			t.Errorf("%v: the data given is written to", order)
		}
		if got := Upright(out); &got[0] != &out[0] {
			t.Errorf("%v: a copy of what is upright", order)
		}
	}
	if got := Upright(plain); &got[0] != &plain[0] {
		t.Error("a copy of a JPEG with no EXIF data")
	}
}

// TestPlaceWeb: a picture of a web page is turned by its EXIF data, the
// size the page gives it stays, and an ID that is an address of the web
// leads there still, also where the picture is not made.
func TestPlaceWeb(t *testing.T) {
	const address = "https://example.com/a.jpg"
	plain := jpegOf(t, corners(64, 32))
	turned := with(plain, oriented(6))
	short := turned[:len(turned)-len(plain)/2]
	stored := Stored{Format: "jpeg", Width: 64, Height: 32, Orientation: orientation(turned)}
	inks := stored
	inks.Format, inks.Orientation = CMYK, 0
	for name, c := range map[string]struct {
		id        string
		data      []byte
		s         Stored
		untouched bool
		wantID    string
		wantSrc   string
		same      bool // the data is c.data
		why       string
	}{
		"as stored":       {"a.jpg", plain, Stored{Format: "jpeg", Width: 64, Height: 32}, false, "a.jpg", "", true, ""},
		"an address":      {address, plain, Stored{Format: "jpeg", Width: 64, Height: 32}, false, address, "", true, ""},
		"turned":          {"a.jpg", turned, stored, false, "a.jpg-r90", "", false, ""},
		"turned, address": {address, turned, stored, false, address + "-r90", address, false, ""},
		"inks, address":   {address, plain, inks, false, address, "", false, ""},
		"named so":        {address + "-r90", plain, Stored{}, false, address + "-r90-r0", address + "-r90", true, ""},
		"not decoded":     {address, short, stored, false, address, "", true, "the document turns or mirrors it, and it is not decoded: "},
		"no header":       {address, turned, Stored{Orientation: Swap}, false, address, "", true, "the document turns or mirrors it, and its format is not decoded here: image/jpeg"},
		"untouched":       {"a.jpg", turned, stored, true, "a.jpg", "", false, ""},
	} {
		marks := &Marks{}
		one := gofastcore.Image{ID: c.id, MIME: "image/jpeg", Width: 300, Data: c.data}
		two := one
		two.Width, two.Height = 10, 20
		meta := one
		meta.Data = nil
		marks.PlaceWeb(&one, c.s, c.untouched)
		marks.PlaceWeb(&two, c.s, c.untouched)
		marks.PlaceWeb(&meta, c.s, c.untouched)
		if meta.ID != one.ID || meta.Src != one.Src || meta.Data != nil {
			t.Errorf("%s: without data %s, %s", name, meta.ID, meta.Src)
		}
		part := gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: &one}, {Kind: gofastcore.KindImage, Image: &two}}}
		deliver(context.Background(), &part, marks)
		for _, img := range []*gofastcore.Image{&one, &two} {
			if img.ID != c.wantID || img.Src != c.wantSrc {
				t.Errorf("%s: %s, %q; want %s, %q", name, img.ID, img.Src, c.wantID, c.wantSrc)
			}
		}
		if one.Width != 300 || one.Height != 0 || two.Width != 10 || two.Height != 20 {
			t.Errorf("%s: the sizes of the page are now %d by %d and %d by %d", name, one.Width, one.Height, two.Width, two.Height)
		}
		if two.Data != nil || one.Data == nil || bytes.Equal(one.Data, c.data) != c.same {
			t.Errorf("%s: %d bytes, then %d", name, len(one.Data), len(two.Data))
		}
		switch {
		case c.why == "" && len(part.Warnings) == 0:
		case c.why == "" || len(part.Warnings) != 1 || !strings.Contains(part.Warnings[0].Message, c.why):
			t.Errorf("%s: %v", name, part.Warnings)
		}
	}
}

// TestPlaceWebBoth: one picture that the page shows turned and, in another
// block, as it is stored. Where it can be decoded they are two pictures.
// Where not they are one, with one ID and one data, which says upright, in
// either order: the block that the page turns is warned of, the other is
// what the page shows. Of four inks both are warned of.
func TestPlaceWebBoth(t *testing.T) {
	inks, err := os.ReadFile("testdata/cmyk.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for format, plain := range map[string][]byte{"jpeg": jpegOf(t, corners(64, 32)), CMYK: inks, "png": pngOf(t, corners(64, 32))} {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(plain))
		if err != nil {
			t.Fatal(err)
		}
		full := with(plain, oriented(6))
		if format == "png" {
			full = chunked(plain, exifChunk(oriented(6)))
		}
		for _, data := range [][]byte{full, full[:len(full)-len(plain)/2]} {
			for _, parts := range []int{1, 2} {
				for _, first := range []bool{true, false} {
					was := bytes.Clone(data)
					marks, doc := &Marks{}, make([]gofastcore.Part, parts)
					var img [4]*gofastcore.Image
					for i := range img {
						img[i] = &gofastcore.Image{ID: "a", Width: i, Data: data}
						marks.PlaceWeb(img[i], Stored{Format: format, Width: cfg.Width, Height: cfg.Height, Orientation: orientation(data)}, (i%2 == 0) == first)
						p := &doc[i*parts/len(img)]
						p.Blocks = append(p.Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: img[i]})
					}
					deliverAll(doc, marks)
					said := ""
					for _, p := range doc {
						for _, w := range p.Warnings {
							said += w.Message + "\n"
						}
					}
					name := fmt.Sprintf("%s, %d bytes of %d, %d parts, first untouched %v", format, len(data), len(full), parts, first)
					turned, stored := img[1], img[0]
					if !first {
						turned, stored = stored, turned
					}
					if len(data) == len(full) {
						if turned.ID != "a-r90" || stored.ID != "a" || said != "" || img[2].Data != nil || img[3].Data != nil || orientation(stored.Data) != 0 || (format != CMYK) != (len(stored.Data) == len(data)) {
							t.Errorf("%s: %s, %s, %s", name, turned.ID, stored.ID, said)
						} else if got, w, h := cornersOf(t, turned.Data); got != "bryg" && format != CMYK || w != cfg.Height || h != cfg.Width {
							t.Errorf("%s: turned %s, %d by %d", name, got, w, h)
						} else if got, w, h := cornersOf(t, stored.Data); got != "rgby" && format != CMYK || w != cfg.Width || h != cfg.Height {
							t.Errorf("%s: untouched %s, %d by %d", name, got, w, h)
						}
						continue
					}
					for i, im := range img {
						if im.ID != "a" || im.Width != i || (im.Data != nil) != (i == 0) {
							t.Errorf("%s: %d has ID %s, %d bytes", name, i, im.ID, len(im.Data))
						}
					}
					if len(img[0].Data) != len(data) || orientation(img[0].Data) != 0 || !bytes.Equal(data, was) {
						t.Errorf("%s: the data says %q", name, orientation(img[0].Data).Suffix())
					}
					n := strings.Count(said, " 1 image is") + 2*strings.Count(said, " 2 images ") + 4*strings.Count(said, " 4 images ")
					if want := map[bool]int{false: 2, true: 4}[format == CMYK]; n != want {
						t.Errorf("%s: warned of %d, want %d: %s", name, n, want, said)
					}
				}
			}
		}
	}
}

// TestPlaceWebNoData: a block that shows a picture as it is stored and has
// no data, since that could not be read, still counts: the one data of the
// picture, which another block has that turns it, says upright.
func TestPlaceWebNoData(t *testing.T) {
	plain := jpegOf(t, corners(64, 32))
	data := with(plain, oriented(6))
	data = data[:len(data)-len(plain)/2]
	for _, first := range []bool{true, false} {
		marks, doc := &Marks{}, make([]gofastcore.Part, 1)
		img := []*gofastcore.Image{{ID: "a"}, {ID: "a", Data: data}}
		if !first {
			img[0], img[1] = img[1], img[0]
		}
		for _, im := range img {
			marks.PlaceWeb(im, Stored{Format: "jpeg", Width: 64, Height: 32, Orientation: Swap | Left}, im.Data == nil)
			doc[0].Blocks = append(doc[0].Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: im})
		}
		deliverAll(doc, marks)
		turned, untouched := img[1], img[0]
		if !first {
			turned, untouched = untouched, turned
		}
		if turned.ID != "a" || untouched.ID != "a" || untouched.Data != nil || len(turned.Data) != len(data) || orientation(turned.Data) != 0 || len(doc[0].Warnings) != 1 {
			t.Errorf("no data first %v: %s and %s, %q, %v", first, turned.ID, untouched.ID, orientation(turned.Data).Suffix(), doc[0].Warnings)
		}
	}
}

func deliverAll(doc []gofastcore.Part, marks *Marks) {
	d := NewDelivery(context.Background(), 2)
	defer d.Close()
	for i := range doc {
		d.Part(&doc[i], marks, nil)
	}
	d.End()
}

// TestPlaceWebCopies: a picture that a page shows many times as it is
// stored, against its EXIF data, is copied once.
func TestPlaceWebCopies(t *testing.T) {
	data := append(with(jpegOf(t, corners(64, 32)), oriented(6)), make([]byte, 1<<20)...)
	marks, part := &Marks{}, gofastcore.Part{}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 300 {
		img := &gofastcore.Image{ID: "a.jpg", Data: data}
		marks.PlaceWeb(img, Stored{Format: "jpeg", Width: 64, Height: 32, Orientation: Swap | Left}, true)
		part.Blocks = append(part.Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: img})
	}
	deliver(context.Background(), &part, marks)
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 2<<20 {
		t.Errorf("%d bytes for 300 blocks that show a picture of 1 MiB", n)
	}
	if orientation(part.Blocks[0].Image.Data) != 0 || part.Blocks[299].Image.Data != nil || len(part.Warnings) != 0 {
		t.Errorf("%v", part.Warnings)
	}
}

// TestPlaceWebLong: an address of the web up to the length that
// go-fast-html gives is turned, and what shows it shares one string.
func TestPlaceWebLong(t *testing.T) {
	data := with(jpegOf(t, corners(64, 32)), oriented(6))
	for n, want := range map[int]string{maxID + 1: "-r90", maxWebID: "-r90", maxWebID + 1: ""} {
		id := "https://example.com/" + strings.Repeat("a", n-20)
		marks, part := &Marks{}, gofastcore.Part{}
		for range 2 {
			img := &gofastcore.Image{ID: id, Data: data}
			marks.PlaceWeb(img, Stored{Format: "jpeg", Width: 64, Height: 32, Orientation: Swap | Left}, false)
			part.Blocks = append(part.Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: img})
		}
		deliver(context.Background(), &part, marks)
		one, two := part.Blocks[0].Image, part.Blocks[1].Image
		if one.ID != id+want || two.ID != one.ID || unsafe.StringData(one.ID) != unsafe.StringData(two.ID) || (one.Src == id) != (want != "") || len(part.Warnings) != map[string]int{"": 1}[want] {
			t.Errorf("%d: ...%s, %v", n, one.ID[len(one.ID)-5:], part.Warnings)
		}
	}
}

// TestPlaceWebStored: a picture that the page has shown as it is stored
// says so to every other program.
func TestPlaceWebStored(t *testing.T) {
	turned := with(jpegOf(t, corners(64, 32)), oriented(6))
	marks := &Marks{}
	img := &gofastcore.Image{ID: "a.jpg", MIME: "image/jpeg", Data: turned}
	marks.PlaceWeb(img, Stored{Format: "jpeg", Width: 64, Height: 32, Orientation: orientation(turned)}, true)
	part := gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: img}}}
	deliver(context.Background(), &part, marks)
	if len(img.Data) != len(turned) || orientation(img.Data) != 0 || orientation(turned) != Swap|Left || len(part.Warnings) != 0 {
		t.Errorf("%d bytes of %d, %q, %v", len(img.Data), len(turned), orientation(img.Data).Suffix(), part.Warnings)
	}
}

// TestPlaceWebKept: a library that knows why a turned picture of a web page
// is given as it is stored says so, and the warning image.as_stored gives
// that reason, where it said that the format is not decoded.
func TestPlaceWebKept(t *testing.T) {
	const kept = "what stands before its pixels is more than 4 MiB"
	turned := with(jpegOf(t, corners(64, 32)), oriented(6))
	turn := orientation(turned)
	place := func(id string, s Stored, untouched bool) (img *gofastcore.Image, part *gofastcore.Part) {
		marks := &Marks{}
		img = &gofastcore.Image{ID: id, MIME: "image/jpeg", Data: turned}
		marks.PlaceWeb(img, s, untouched)
		part = &gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: img}}}
		deliver(context.Background(), part, marks)
		return img, part
	}
	const want = "the data of 1 image is not as the document shows it: the document turns or mirrors it, and " + kept
	keptImg, keptPart := place("a.jpg", Stored{Orientation: turn, Kept: kept}, false)
	plainImg, _ := place("a.jpg", Stored{Orientation: turn}, false)
	if keptImg.ID != plainImg.ID || keptImg.Width != plainImg.Width || keptImg.Height != plainImg.Height || keptImg.Src != plainImg.Src || !bytes.Equal(keptImg.Data, plainImg.Data) {
		t.Errorf("kept %q, %d by %d, %q, %d bytes; without %q, %d by %d, %q, %d bytes",
			keptImg.ID, keptImg.Width, keptImg.Height, keptImg.Src, len(keptImg.Data),
			plainImg.ID, plainImg.Width, plainImg.Height, plainImg.Src, len(plainImg.Data))
	}
	if len(keptPart.Warnings) != 1 || keptPart.Warnings[0].Code != gofastcore.WarnImageAsStored || keptPart.Warnings[0].Message != want {
		t.Errorf("%v", keptPart.Warnings)
	}
	_, addrPart := place("https://example.com/a.jpg", Stored{Orientation: turn, Kept: kept}, false)
	if len(addrPart.Warnings) != 1 || addrPart.Warnings[0].Message != want {
		t.Errorf("%v", addrPart.Warnings)
	}
	_, untouchedPart := place("a.jpg", Stored{Orientation: turn, Kept: kept}, true)
	if len(untouchedPart.Warnings) != 0 {
		t.Errorf("%v", untouchedPart.Warnings)
	}
	zeroImg, zeroPart := place("a.jpg", Stored{Kept: kept}, false)
	if len(zeroPart.Warnings) != 0 || zeroImg.ID != "a.jpg" {
		t.Errorf("%q, %v", zeroImg.ID, zeroPart.Warnings)
	}
}

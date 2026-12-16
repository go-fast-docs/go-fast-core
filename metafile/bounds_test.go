package metafile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	"github.com/go-fast-docs/go-fast-core/picture"
)

// hostile returns metafiles of about size bytes, each full of one thing
// that costs more than its bytes if it is not bounded.
func hostile(size int) map[string][]byte {
	fill := func(head, rec []byte) []byte {
		return append(head, bytes.Repeat(rec, (size-len(head))/len(rec))...)
	}
	emfHead := (&emfFile{w: 120, h: 80}).font(1, -20, 0, 0, "Arial").bytes()
	emfHead = emfHead[:len(emfHead)-20]
	wmfHead := placedWMF().font(0, -20, 0, 0, "Arial").bytes()
	wmfHead = wmfHead[:len(wmfHead)-6]
	inEMF := func(e *emfFile) []byte { return fill(bytes.Clone(emfHead), e.recs) }
	inWMF := func(w *wmfFile) []byte { return fill(bytes.Clone(wmfHead), w.recs) }
	dot := image.NewPaletted(image.Rect(0, 0, 1, 1), numbered(1, 1, 2).Palette)
	// Each at another place, so that none is drawn again.
	apart := bytes.Clone(emfHead)
	for i := 0; len(apart) < size; i++ {
		apart = append(apart, new(emfFile).text(i*40, i%7*50, "ab", nil).recs...)
	}
	letters := strings.Repeat("\x80", size)
	points := make([]int, size/4)
	for i := range points {
		points[i] = i
	}
	poly := []int{0, 0, 1, 1, 1, 0, 0, size / 40}
	for i := range size / 40 {
		poly = append(poly, i, 0, size/2, 40, 0, 0, 0, 0, 0, 0)
	}
	// The table of one color of 1024 pieces that say they are vast.
	vast := func() []byte {
		head, _ := dib(dot, 8, false)
		copy(head[4:], long(nil, 8000, 8000))
		head[16] = biRLE8
		return drawing().rec(emrStretchDIBits, []int{0, 0, 1, 1, 0, 0, 0, 0, 8000, 8000, 80, len(head), 80 + len(head), 4, 0, copies, 120, 80},
			append(head, 0, 1, 0, 1)...).recs
	}()
	return map[string][]byte{
		"states saved":         inEMF(new(emfFile).rec(emrSaveDC, nil)),
		"states saved, WMF":    inWMF(new(wmfFile).rec(metaSaveDC, nil)),
		"restored and saved":   inEMF(new(emfFile).rec(emrSaveDC, nil).rec(emrSaveDC, nil).rec(emrRestoreDC, []int{-1})),
		"objects":              inWMF(new(wmfFile).rec(metaCreatePen, []int{0, 0, 0, 0, 0})),
		"objects, removed":     inWMF(new(wmfFile).rec(metaCreatePen, []int{0, 0, 0, 0, 0}).rec(metaCreatePen, []int{0, 0, 0, 0, 0}).rec(metaDeleteObject, []int{0})),
		"shapes":               inEMF(new(emfFile).rec(emrLineTo, []int{1, 1})),
		"paths":                inEMF(new(emfFile).rec(emrBeginPath, nil).rec(emrLineTo, []int{1, 1}).rec(emrEndPath, nil).rec(emrFillPath, []int{0, 0, 0, 0})),
		"bitmaps":              inEMF(new(emfFile).stretch(dot, 1, false, copies, [4]int{0, 0, 1, 1}, 0, 0, 1, 1)),
		"vast bitmaps":         fill(bytes.Clone(emfHead), vast),
		"letters":              inEMF(new(emfFile).text(10, 10, "a", nil)),
		"letters apart":        apart,
		"letters, WMF":         inWMF(new(wmfFile).text(10, 10, "a", nil)),
		"one long text":        append(bytes.Clone(emfHead), new(emfFile).rec(emrExtTextOutA, []int{0, 0, 1, 1, 1, 0, 0, 0, 0, size, 76, 0, 0, 0, 0, 0, 0}, []byte(letters)...).recs...),
		"one long wide text":   append(bytes.Clone(emfHead), new(emfFile).text(0, 0, strings.Repeat("€", size/2), nil).recs...),
		"texts that share one": append(bytes.Clone(emfHead), new(emfFile).rec(emrPolyTextOutA, poly).recs...),
		"points":               append(bytes.Clone(emfHead), new(emfFile).rec(emrPolyline, append([]int{0, 0, 1, 1, size / 8}, points...)).recs...),
		"polygons":             append(bytes.Clone(emfHead), new(emfFile).rec(emrPolyPolygon16, append([]int{0, 0, 1, 1, 0, size / 4}, points...)).recs...),
	}
}

// TestWork: what reading a metafile keeps and gives is bounded by its size
// or by a fixed number, whatever its records say.
func TestWork(t *testing.T) {
	const size = 1 << 20
	for name, data := range hostile(size) {
		o, l := &one{}, &labels{}
		p := newPlayer(context.Background(), data, o, l)
		if isEMF(data) {
			playEMF(p)
		} else {
			playWMF(p)
		}
		if p.records > len(data)/6 {
			t.Errorf("%s: %d records in %d bytes", name, p.records, len(data))
		}
		if len(p.saved) > maxSaved || len(o.pieces) > maxPieces || len(o.shapes) > maxShapes || len(l.seen) > maxSeen {
			t.Errorf("%s: %d states, %d bitmaps, %d shapes, %d runs are kept", name, len(p.saved), len(o.pieces), len(o.shapes), len(l.seen))
		}
		// A byte of a code page is at most 3 of UTF-8.
		if n := l.out.Len(); n > 3*len(data) {
			t.Errorf("%s: %d bytes of text from %d", name, n, len(data))
		}
	}
}

// TestStops: the reading ends within 50 ms of its context, whatever it is
// at, and so does the making of the picture.
func TestStops(t *testing.T) {
	stops := func(name string, run func(ctx context.Context) error) {
		t.Helper()
		const within = 50 * time.Millisecond
		var took time.Duration
		for range 3 { // another program can have the processor for a while
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Millisecond)
			err := run(ctx)
			deadline, _ := ctx.Deadline()
			took = time.Since(deadline)
			cancel()
			if err == nil {
				return // it was done before
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%s: %v", name, err)
				return
			}
			if took < within {
				return
			}
		}
		t.Errorf("%s: ended %v late", name, took)
	}
	for name, data := range hostile(16 << 20) {
		stops(name, func(ctx context.Context) error { _, err := Read(ctx, data); return err })
	}
	for name, data := range vastPictures() {
		p := read(t, name, data).Picture
		if p == nil {
			t.Errorf("%s: no picture", name)
			continue
		}
		stops(name, func(ctx context.Context) error { _, err := p.Pixels(ctx, data); return err })
	}
}

// vastPictures are metafiles of a few bytes with pictures of 25 million
// pixels, which only a compressed bitmap has.
func vastPictures() map[string][]byte {
	const side = 5000
	flat := image.NewPaletted(image.Rect(0, 0, 1, 1), numbered(1, 1, 200).Palette)
	piece := func(e *emfFile, rop int) *emfFile {
		head, _ := dib(flat, 8, false)
		copy(head[4:], long(nil, side, side))
		head[16] = biRLE8
		codes := bytes.Repeat([]byte{255, 7}, 400)
		return e.rec(emrStretchDIBits, []int{0, 0, 1, 1, 0, 0, 0, 0, side, side, 80, len(head), 80 + len(head), len(codes), 0, rop, 120, 80}, append(head, codes...)...)
	}
	return map[string][]byte{
		"one":    piece(drawing(), copies).bytes(),
		"masked": piece(piece(drawing(), 0x008800C6), 0x00660046).bytes(),
	}
}

// TestMemory: a document of metafiles that say they hold vast pictures
// takes no more memory than its limit allows, and reading one that is full
// of records no more than some times its size.
func TestMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	const files = 70 // of 25 MB of pixels
	for name, data := range vastPictures() {
		limittest.Check(t, limittest.Case{Name: name, Stands: files * 25e6, Run: func(limit int64) error {
			ctx, _ := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: limit}, 0)
			d := picture.NewDelivery(ctx, 2)
			defer d.Close()
			marks, given, stored := &picture.Marks{}, 0, 0
			for n := range files {
				i, err := Read(ctx, data)
				if err != nil {
					return err
				}
				img := &gofastcore.Image{ID: strconv.Itoa(n) + ".emf", MIME: "image/emf", Data: data}
				i.Place(marks, img, picture.Cut{}, 0)
				part := &gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: img}}}
				d.Part(part, marks, func() bool {
					if given++; len(part.Warnings) > 0 && img.MIME == "image/emf" {
						stored++
					}
					img.Data = nil
					return true
				})
			}
			if d.End(); given != files || stored == 0 {
				return fmt.Errorf("%d pictures given, %d of them as they are stored", given, stored)
			}
			return nil
		}})
	}
	const size = 16 << 20
	for name, data := range hostile(size) {
		u := limittest.Measure(func() { read(t, name, data) })
		t.Logf("%s: %d MiB of records: %v", name, len(data)>>20, u)
		if u.Peak > limittest.Ceiling(size) {
			t.Errorf("%s: %d MiB held", name, u.Peak>>20)
		}
	}
}

// FuzzRead: no file ends the program, makes a picture of another size than
// it says, or gives more text than its bytes can hold.
func FuzzRead(f *testing.F) {
	m := scene(6, 4)
	all := [4]int{0, 0, 6, 4}
	f.Add(drawing().stretch(m, 24, false, copies, all, 0, 0, 120, 80).bytes())
	f.Add(drawing().blt(m, true, [4]int{1, 1, 3, 2}).bytes())
	f.Add(drawing().font(1, -20, 900, 2, "Symbol").text(10, 10, "label", nil).rect(0xFF, true, 1, 1, 9, 9).bytes())
	f.Add(drawing().region(0, 0, 9, 9).rec(emrSaveDC, nil).rec(emrRestoreDC, []int{-1}).bytes())
	f.Add(placedWMF().stretch(m, 24, all, 0, 0, 120, 80).bytes())
	f.Add(placedWMF().font(0, -20, 0, 128, "x").text(10, 10, "\x93\xFA", []int{9, 0}).text(1, 1, "ab", nil).bytes())
	f.Add(placedWMF().dib(metaDIBStretchBlt, m, []int{0x20, 0xCC, 4, 6, 0, 0, 80, 120, 0, 0}).bytes())
	for _, name := range []string{"one", "masked"} {
		f.Add(vastPictures()[name])
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		ctx := context.Background()
		i, err := Read(ctx, data)
		if err != nil {
			return
		}
		if len(i.Text) > 3*len(data) || strings.ToValidUTF8(i.Text, "") != i.Text {
			t.Fatalf("%d bytes of text from %d, or not UTF-8", len(i.Text), len(data))
		}
		if i.Picture == nil {
			return
		}
		w, h := i.Picture.Size()
		if w <= 0 || h <= 0 {
			t.Fatalf("%dx%d", w, h)
		}
		if cost, held, size := i.Picture.Cost(); cost < 0 || held < int64(size)*int64(w)*int64(h) {
			t.Fatalf("%dx%d costs %d, %d", w, h, cost, held)
		} else if int64(w)*int64(h) > 1<<20 || cost > 1<<22 {
			return
		}
		got, err := i.Picture.Pixels(ctx, data)
		if err != nil || got.Bounds() != image.Rect(0, 0, w, h) {
			t.Fatalf("%dx%d: %v, %v", w, h, got, err)
		}
	})
}

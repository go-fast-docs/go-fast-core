// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// inside is a picture inside a file of another kind.
type inside struct {
	m    image.Image
	w, h int
	err  error
	held int64
}

func (s *inside) Size() (int, int)                                    { return s.w, s.h }
func (s *inside) Cost() (read, held int64, size int)                  { return 100, s.held, 4 }
func (s *inside) Pixels(context.Context, []byte) (image.Image, error) { return s.m, s.err }

// TestPlaceSource: the picture inside a file is given as a PNG with an ID
// of its own, turned as one that is the file and whole, its Crop stating
// what the document cuts off; where it cannot
// be given, the file is, with all that was said of it.
func TestPlaceSource(t *testing.T) {
	file := []byte("a drawing")
	m := photo(60, 40)
	good := &inside{m: m, w: 60, h: 40, held: 9600}
	long := strings.Repeat("a", maxID-4) + "b.wmf"
	for _, c := range []struct {
		name    string
		id      string
		src     *inside
		cut     Cut
		turn    Turn
		shownID string // without data: what the document shows
		givenID string // with data
		w, h    int
		why     string
	}{
		{"whole", "a.wmf", good, Cut{}, 0, "a.wmf-bitmap", "a.wmf-bitmap", 60, 40, ""},
		{"turned", "a.wmf", good, Cut{}, Swap | Left, "a.wmf-bitmap-r90", "a.wmf-bitmap-r90", 40, 60, ""},
		{"cropped", "a.wmf", good, Cut{Left: 0.5}, 0, "a.wmf-bitmap", "a.wmf-bitmap", 60, 40, ""},
		{"all cut off", "a.wmf", good, Cut{Left: 1}, 0, "a.wmf-bitmap", "a.wmf-bitmap", 60, 40, ""},
		{"a name that is too long", long, good, Cut{}, 0, long, long, 120, 80, "too long"},
		{"a name that ends so", "a-bitmap", good, Cut{}, 0, "a-bitmap-r0-bitmap", "a-bitmap-r0-bitmap", 60, 40, ""},
		{"damaged", "a.wmf", &inside{w: 60, h: 40, err: errors.New("no pixels")}, Cut{}, 0, "a.wmf-bitmap", "a.wmf", 120, 80, "no pixels"},
		{"more than is held", "a.wmf", &inside{w: 60, h: 40, held: MaxBytes + 1}, Cut{}, 0, "a.wmf-bitmap", "a.wmf", 120, 80, "limits"},
		{"more pixels than are made", "a.wmf", &inside{w: 1 << 20, h: 1 << 20}, Cut{}, 0, "a.wmf-bitmap", "a.wmf", 120, 80, "limits"},
	} {
		for _, workers := range []int{1, 3} {
			marks := &Marks{}
			img := &gofastcore.Image{ID: c.id, MIME: "image/wmf", Width: 120, Height: 80, Data: file}
			marks.PlaceSource(img, c.src, c.cut, c.turn)
			again := marks.Copy(img)
			if img.ID != c.shownID {
				t.Errorf("%s: %q is shown, want %q", c.name, img.ID, c.shownID)
			}
			if (img.Crop != nil) != (c.cut != Cut{}) {
				t.Errorf("%s: crop %+v", c.name, img.Crop)
			}
			part := &gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: img}, {Kind: gofastcore.KindImage, Image: again}}}
			d := NewDelivery(context.Background(), workers)
			d.Part(part, marks, nil)
			d.End()
			d.Close()
			mime := "image/png"
			if c.why != "" {
				mime = "image/wmf"
			}
			for i, b := range part.Blocks {
				if b.Image.ID != c.givenID || b.Image.MIME != mime || b.Image.Width != c.w || b.Image.Height != c.h || (b.Image.Data != nil) != (i == 0) {
					t.Errorf("%s, block %d: %s %s %dx%d, data %v", c.name, i, b.Image.ID, b.Image.MIME, b.Image.Width, b.Image.Height, b.Image.Data != nil)
				}
			}
			said := false
			for _, w := range part.Warnings {
				said = said || w.Code == gofastcore.WarnImageAsStored && c.why != "" && strings.Contains(w.Message, c.why)
			}
			if said != (c.why != "") {
				t.Errorf("%s: %v", c.name, part.Warnings)
			}
			if c.why != "" {
				if !bytes.Equal(img.Data, file) {
					t.Errorf("%s: not the file", c.name)
				}
			} else if got, err := png.Decode(bytes.NewReader(img.Data)); err != nil || got.Bounds() != image.Rect(0, 0, c.w, c.h) {
				t.Errorf("%s: %v", c.name, err)
			}
		}
	}
}

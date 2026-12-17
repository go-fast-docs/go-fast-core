package picture

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestCutRounds: each side is measured from its own edge, so a crop that
// is the same at both sides leaves the middle.
func TestCutRounds(t *testing.T) {
	if got := (Cut{Left: .5, Right: .1}).box(5, 1); got != image.Rect(3, 0, 4, 1) {
		t.Errorf("%v", got)
	}
	if got := (Cut{Top: .1, Bottom: .1}).box(1, 5); got != image.Rect(0, 1, 1, 4) {
		t.Errorf("%v", got)
	}
	if got := (Cut{Left: 1.0 / 3, Top: 5, Right: -1, Bottom: math.NaN()}).clean(); got != (Cut{Left: .33333, Top: 1}) {
		t.Errorf("%v", got)
	}
}

// TestPlaceCut: what each crop leaves of a picture of 200 by 100 pixels,
// what its ID, its size and its Crop say, and which crops are none.
func TestPlaceCut(t *testing.T) {
	inf, nan := math.Inf(1), math.NaN()
	for _, c := range []struct {
		name  string
		cut   Cut
		turn  Turn
		id    string
		w, h  int
		state *gofastcore.ImageCrop
	}{
		{"none", Cut{}, 0, "a.png", 200, 100, nil},
		{"each side", Cut{.1, .2, .3, .4}, 0, "a.png-crop20-20-120-40", 120, 40, &gofastcore.ImageCrop{Left: .1, Top: .2, Right: .3, Bottom: .4, Width: 200, Height: 100}},
		{"then turned", Cut{Left: .5}, Swap | Left, "a.png-crop100-0-100-100-r90", 100, 100, &gofastcore.ImageCrop{Left: .5, Width: 200, Height: 100}},
		{"size turned", Cut{Top: .5}, Swap | Left, "a.png-crop0-50-200-50-r90", 50, 200, &gofastcore.ImageCrop{Top: .5, Width: 200, Height: 100}},
		{"to the nearest pixel", Cut{Left: .0125, Right: .0124}, 0, "a.png-crop3-0-195-100", 195, 100, &gofastcore.ImageCrop{Left: .0125, Right: .0124, Width: 200, Height: 100}},
		{"less than half a pixel", Cut{Left: .0024, Top: .0049}, 0, "a.png", 200, 100, nil},
		{"less than half a pixel, turned", Cut{Left: .0024}, Left, "a.png-m", 200, 100, nil},
		{"a border", Cut{-.1, -.2, -3, -inf}, 0, "a.png", 200, 100, nil},
		{"a border and a crop", Cut{-.1, .5, 0, 0}, 0, "a.png-crop0-50-200-50", 200, 50, &gofastcore.ImageCrop{Top: .5, Width: 200, Height: 100}},
		{"no numbers", Cut{nan, nan, nan, nan}, 0, "a.png", 200, 100, nil},
		{"everything", Cut{.6, .7, .4, .3}, 0, "a.png", 200, 100, &gofastcore.ImageCrop{Left: .6, Top: .7, Right: .4, Bottom: .3, Width: 200, Height: 100}},
		{"past the edge", Cut{Right: 12}, Up, "a.png", 200, 100, &gofastcore.ImageCrop{Right: 1, Width: 200, Height: 100}},
		{"beyond all", Cut{Left: inf, Bottom: 1e300}, 0, "a.png", 200, 100, &gofastcore.ImageCrop{Left: 1, Bottom: 1, Width: 200, Height: 100}},
		{"five decimals", Cut{Left: 24211.0 / 65536}, 0, "a.png-crop74-0-126-100", 126, 100, &gofastcore.ImageCrop{Left: .36943, Width: 200, Height: 100}},
	} {
		img := &gofastcore.Image{ID: "a.png", Width: 200, Height: 100}
		(&Marks{}).Place(img, "png", c.cut, c.turn)
		if img.ID != c.id || img.Width != c.w || img.Height != c.h {
			t.Errorf("%s: %s %dx%d, want %s %dx%d", c.name, img.ID, img.Width, img.Height, c.id, c.w, c.h)
		}
		if (img.Crop == nil) != (c.state == nil) || c.state != nil && *img.Crop != *c.state {
			t.Errorf("%s: crop %+v, want %+v", c.name, img.Crop, c.state)
		}
	}
}

// TestCutOf: for every size and crop Cut.Of says what Marks.Place makes of
// them, and what it says of no crop and of nothing left.
func TestCutOf(t *testing.T) {
	sides := []float64{0, -.5, .0024, .004, .01, .1, 1.0 / 3, .5, .51, .995, 1, 7, math.NaN(), math.Inf(1), math.Inf(-1)}
	var none, nothing, part int
	for _, size := range [][2]int{{0, 0}, {0, 9}, {9, 0}, {1, 1}, {2, 3}, {7, 5}, {200, 100}, {4032, 3024}} {
		w, h := size[0], size[1]
		for i := range len(sides) * len(sides) * len(sides) * len(sides) {
			n := len(sides)
			c := Cut{sides[i%n], sides[i/n%n], sides[i/n/n%n], sides[i/n/n/n]}
			box, crop, suffix := c.Of(w, h)
			img := &gofastcore.Image{ID: "a.png", Width: w, Height: h}
			(&Marks{}).Place(img, "png", c, Swap)
			shownW, shownH := box.Dy(), box.Dx()
			id := "a.png" + suffix + Swap.Suffix()
			whole := image.Rect(0, 0, w, h)
			switch {
			case crop == nil:
				none++
				if box != whole || suffix != "" {
					t.Fatalf("%v of %v: no crop, %v, %q", c, size, box, suffix)
				}
				if box.Empty() {
					id, shownW, shownH = "a.png", w, h // no size known, so not decoded
				}
			case box.Empty():
				nothing++
				if suffix != "" {
					t.Fatalf("%v of %v: nothing left, %q", c, size, suffix)
				}
				id, shownW, shownH = "a.png", w, h
			default:
				part++
				if want := fmt.Sprintf("-crop%d-%d-%d-%d", box.Min.X, box.Min.Y, box.Dx(), box.Dy()); suffix != want || !box.In(whole) || box == whole {
					t.Fatalf("%v of %v: %v, %q", c, size, box, suffix)
				}
			}
			if img.ID != id || img.Width != shownW || img.Height != shownH || (img.Crop == nil) != (crop == nil) || crop != nil && *img.Crop != *crop {
				t.Fatalf("%v of %v: %v, %+v, %q; Place has %s, %d by %d, %+v", c, size, box, crop, suffix, img.ID, img.Width, img.Height, img.Crop)
			}
		}
	}
	if none == 0 || nothing == 0 || part == 0 {
		t.Errorf("%d not cropped, %d with nothing left, %d cropped", none, nothing, part)
	}
}

// TestDeliveryCut: a cropped picture has its own data, once for each
// crop, also beside the whole one; one that cannot be cropped is given
// whole, still says what is cut off, and the part says that there is more
// in its data than the document shows.
func TestDeliveryCut(t *testing.T) {
	data := pngOf(t, photo(20, 10))
	marks := &Marks{}
	show := func(id, format string, data []byte, w, h int, c Cut, turn Turn) gofastcore.Block {
		img := &gofastcore.Image{ID: id, MIME: "image/" + format, Data: data, Width: w, Height: h}
		marks.Place(img, format, c, turn)
		return gofastcore.Block{Kind: gofastcore.KindImage, Image: img}
	}
	half := Cut{Right: .5}
	part := gofastcore.Part{Blocks: []gofastcore.Block{
		show("a.png", "png", data, 20, 10, half, 0),
		show("a.png", "png", data, 20, 10, Cut{}, 0),
		show("a.png", "png", data, 20, 10, Cut{Right: .50001}, 0), // the same pixels
		show("a.png", "png", data, 20, 10, half, Swap|Left),
		show("b.png", "png", data[:60], 20, 10, half, Swap|Left),
		show("c.emf", "", []byte("emf"), 0, 0, half, 0),
		show("d.gif", "gif", []byte("gif"), 20, 10, half, 0),
		show("e.png", "png", data, 20, 10, Cut{Left: .5, Right: .5}, 0),
	}}
	deliver(context.Background(), &part, marks)
	for i, want := range []struct {
		id    string
		w, h  int
		bytes int // of the data as it is stored, 0 for other data, -1 for none
	}{
		{"a.png-crop0-0-10-10", 10, 10, 0}, {"a.png", 20, 10, len(data)}, {"a.png-crop0-0-10-10", 10, 10, -1}, {"a.png-crop0-0-10-10-r90", 10, 10, 0},
		{"b.png", 20, 10, 60}, {"c.emf", 0, 0, 3}, {"d.gif", 20, 10, 3}, {"e.png", 20, 10, len(data)},
	} {
		img := part.Blocks[i].Image
		if img.ID != want.id || img.Width != want.w || img.Height != want.h || (img.Crop == nil) != (i == 1) {
			t.Errorf("block %d: %s %dx%d, crop %+v; want %+v", i, img.ID, img.Width, img.Height, img.Crop, want)
		}
		switch {
		case want.bytes > 0 && len(img.Data) != want.bytes, want.bytes < 0 && img.Data != nil:
			t.Errorf("block %d: %d bytes of data, want %d", i, len(img.Data), want.bytes)
		case want.bytes == 0:
			got, err := png.Decode(bytes.NewReader(img.Data))
			if err != nil || got.Bounds() != image.Rect(0, 0, want.w, want.h) {
				t.Errorf("block %d: %v", i, err)
			}
		}
	}
	if len(part.Warnings) != 1 || !strings.HasPrefix(part.Warnings[0].Message, "the data of 4 images is not as the document shows them; of the first: the document crops it, so that its data holds more than the document shows, and turns or mirrors it, and it is not decoded: png: ") {
		t.Errorf("warnings: %v", part.Warnings)
	}
}

// TestDeliveryKeep: an image whose library cannot tell what is cut off it
// keeps its data, and the part says why it is not what is shown.
func TestDeliveryKeep(t *testing.T) {
	marks := &Marks{}
	part := gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindImage, Image: &gofastcore.Image{ID: "a.svm", Data: []byte("svm")}}}}
	marks.Keep(part.Blocks[0].Image, "the document crops it, and its size is not known")
	deliver(context.Background(), &part, marks)
	if img := part.Blocks[0].Image; img.ID != "a.svm" || string(img.Data) != "svm" || img.Crop != nil {
		t.Errorf("%+v", img)
	}
	if len(part.Warnings) != 1 || part.Warnings[0].Code != gofastcore.WarnImageAsStored || part.Warnings[0].Message != "the data of 1 image is not as the document shows it: the document crops it, and its size is not known" {
		t.Errorf("warnings: %v", part.Warnings)
	}
}

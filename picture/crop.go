package picture

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Cut is how much of a picture its document cuts off at each side: parts
// of the width and the height of the picture as it is stored, so that the
// left side is the first pixel of each row, however the picture is then
// turned. The zero Cut cuts nothing.
type Cut struct {
	Left, Top, Right, Bottom float64
}

// clean returns c with every side from 0 to 1, to five decimals, the unit
// of Office Open XML. A side below 0, with which a document adds a border
// to a picture, cuts nothing, and neither does one that is no number.
func (c Cut) clean() Cut {
	side := func(v float64) float64 {
		if !(v > 0) {
			return 0
		}
		return math.Round(min(v, 1)*1e5) / 1e5
	}
	return Cut{side(c.Left), side(c.Top), side(c.Right), side(c.Bottom)}
}

// box returns the pixels that a clean c leaves of a picture of w by h,
// each edge at the pixel nearest to it. It is empty where none is left.
func (c Cut) box(w, h int) image.Rectangle {
	at := func(part float64, n int) int { return int(math.Round(part * float64(n))) }
	b := image.Rectangle{
		Min: image.Pt(at(c.Left, w), at(c.Top, h)),
		Max: image.Pt(w-at(c.Right, w), h-at(c.Bottom, h)),
	}
	if b.Min.X >= b.Max.X || b.Min.Y >= b.Max.Y {
		return image.Rectangle{}
	}
	return b
}

// Of returns what Marks.Place makes of c for a picture of w by h pixels,
// for a library whose pictures do not go through Marks: the pixels that
// are left, what Image.Crop states, and what goes after the ID of the
// picture, before its position (Turn.Suffix). Where the name of the picture
// itself ends as a crop or a position does, its ID is first what
// Marks.StoredID makes of it: two pictures could have one ID otherwise.
//
// Look first at box.Empty(), where there is nothing to crop, then at crop:
// suffix is "" in both cases below.
//
//   - A c that cuts nothing, or less than half a pixel at each side, is
//     no crop: box is all of the picture, crop is nil and suffix "".
//   - A c that leaves nothing has an empty box. There is no picture to
//     give, so suffix is "", and crop states what is cut off all the same.
//     So it is for a picture whose size is not known, 0.
func (c Cut) Of(w, h int) (box image.Rectangle, crop *gofastcore.ImageCrop, suffix string) {
	whole := image.Rect(0, 0, w, h)
	if c = c.clean(); c == (Cut{}) {
		return whole, nil, ""
	}
	if box = c.box(w, h); w > 0 && h > 0 && box == whole {
		return whole, nil, ""
	}
	if !box.Empty() {
		suffix = cropSuffix(box)
	}
	return box, c.crop(w, h), suffix
}

// crop returns c as it is stated on an image of w by h pixels.
func (c Cut) crop(w, h int) *gofastcore.ImageCrop {
	return &gofastcore.ImageCrop{Left: c.Left, Top: c.Top, Right: c.Right, Bottom: c.Bottom, Width: w, Height: h}
}

// cropSuffix is what a crop adds to the ID of a picture, before its
// position: the first pixel that is left, across and down, and how many
// are, so that two crops that leave the same pixels have one ID.
func cropSuffix(box image.Rectangle) string {
	b := append(make([]byte, 0, 32), "-crop"...)
	for i, v := range [4]int{box.Min.X, box.Min.Y, box.Dx(), box.Dy()} {
		if i > 0 {
			b = append(b, '-')
		}
		b = strconv.AppendInt(b, int64(v), 10)
	}
	return string(b)
}

// bitmapSuffix is what the ID of a bitmap has after that of the file that
// holds it (Marks.PlaceSource).
const bitmapSuffix = "-bitmap"

// asStored is what the ID of a picture has that is shown as it is stored,
// where the name of the resource itself ends as a crop or a position
// does: "a.png-r180" is then "a.png-r180-r0", and what "a.png" is turned
// by 180 degrees is "a.png-r180". So two pictures never have one ID.
const asStored = "-r0"

// maxID bounds the name of a resource, in bytes, that a crop or a position
// is put after. Each shown otherwise is a string of its own, where those
// shown as stored share one, and a name can be of 64 KB.
const maxID = 256

// maxWebID is maxID for a picture of a web page (PlaceWeb), whose name is
// often an address of the web: go-fast-html gives those up to this length.
// Equal ones that are turned share one string.
const maxWebID = 2048

// StoredID returns the ID of a picture shown as it is stored, whose
// resource is id: what Place makes of it where nothing is cut or turned,
// for what names the picture beside its block.
func (m *Marks) StoredID(id string) string {
	if !endsAsShown(id) {
		return id
	}
	if m == nil || len(id) <= maxID {
		return id + asStored
	}
	// Those of one document share a long one.
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.long[id]
	if !ok {
		if m.long == nil {
			m.long = map[string]string{}
		}
		s = id + asStored
		m.long[id] = s
	}
	return s
}

// endsAsShown reports whether a name ends in what a bitmap, a crop, a
// position or asStored adds to an ID.
func endsAsShown(id string) bool {
	if strings.HasSuffix(id, bitmapSuffix) {
		return true
	}
	// "-m270" is the longest; nearly every name ends in ".png" or so.
	for i := len(id) - 1; i >= 0 && i >= len(id)-5; i-- {
		if c := id[i]; c == '-' {
			end := id[i:]
			return end == asStored || slices.Contains(suffixes[1:], end) || endsInCrop(id)
		} else if c == '.' {
			return false
		}
	}
	return endsInCrop(id)
}

// endsInCrop reports whether a name ends in "-crop1-2-3-4".
func endsInCrop(id string) bool {
	for n := range 4 {
		end := len(id)
		for end > 0 && len(id)-end < 10 && id[end-1] >= '0' && id[end-1] <= '9' {
			end--
		}
		if end == len(id) {
			return false
		}
		if id = id[:end]; n == 3 {
			return strings.HasSuffix(id, "-crop")
		}
		if !strings.HasSuffix(id, "-") {
			return false
		}
		id = id[:len(id)-1]
	}
	return false
}

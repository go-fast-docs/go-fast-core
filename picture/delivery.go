package picture

import (
	"fmt"
	"image"
	"image/color"
	"sync"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Marks keeps, for the image blocks of a document that is being read,
// which of them show their picture otherwise than it is stored, until
// Delivery gives them their data. It holds nothing for the others. The
// zero Marks is ready for use, and is safe for concurrent use; a nil one
// keeps nothing.
type Marks struct {
	mu   sync.Mutex
	m    map[*gofastcore.Image]mark
	long map[string]string // storedID
}

// mark is the part of a picture that is shown, its position, and what it
// is as it is stored.
type mark struct {
	id            string // as it is stored
	width, height int
	// make is set where its data is to be made: the box of it in the
	// position turn, and of inks in the colours of the screen.
	make bool
	inks bool
	box  image.Rectangle
	turn Turn
	does string // what the document does to it, "" where that is in why
	// src is the picture inside the file of the picture as it is stored,
	// whose media type is as, and nil where the file is the picture.
	src Source
	as  string
	// why says why its data is not as it is shown, "" where that is to be
	// made, and mime is put after it.
	why, mime string
}

// CMYK is the format of a JPEG of four inks, in place of "jpeg" (Format).
const CMYK = "cmyk"

// Format returns the format of a stored picture for Place: name, as
// image.DecodeConfig calls it, and CMYK for a JPEG that cfg says is of
// four inks.
func Format(name string, cfg image.Config) string {
	if name == "jpeg" && cfg.ColorModel == color.CMYKModel {
		return CMYK
	}
	return name
}

// ofInks is what is said of a JPEG of four inks that is not decoded and
// that the document neither crops nor turns.
const ofInks = "it is a JPEG of printing inks (CMYK), which the document shows in the colours of a screen"

// Place makes img, which describes a picture as it is stored, describe it
// as the document shows it: what c leaves of it, in the position t. Its
// ID has the pixels that are left (cropSuffix) and the position
// (Turn.Suffix) after it, its size is that of what is shown, and its Crop
// states c. format is that of the stored picture (Format), "" where its
// header cannot be read.
//
// A JPEG of four inks (CMYK) is made RGB also where c and t are zero: few
// programs show its colours, and some show them inverted. Its ID is then
// that of the picture as it is stored, whose bytes a block has only where
// they cannot be made RGB.
//
// It is called for every picture a document holds, also where c and t are
// zero: one whose name ends as a crop or a position does has "-r0" after
// it, so that equal IDs are equal pictures.
//
// A crop that takes less than half a pixel at each side is none. A
// picture that is neither PNG nor JPEG is not decoded here, and of one
// that c leaves nothing of there is nothing to give: img then keeps the
// ID and the size of the data it has, and Crop is stated all the same.
//
// Where img has data, it is the data as it is stored, and what is shown of
// it is kept for Delivery.
func (m *Marks) Place(img *gofastcore.Image, format string, c Cut, t Turn) {
	if img.ID == "" || img.Address() != "" {
		return // a picture outside the document keeps its address
	}
	long := len(img.ID) > maxID
	img.ID = m.storedID(img.ID)
	k := mark{id: img.ID, inks: format == CMYK, width: img.Width, height: img.Height}
	k.cut(img, c, t)
	switch {
	case img.Crop == nil && t == 0 && !k.inks:
		return
	case img.Crop == nil && t == 0:
		k.does = ofInks
	case t == 0:
		k.does = "the document crops it, so that its data holds more than the document shows"
	case img.Crop == nil:
		k.does = "the document turns or mirrors it"
	default:
		k.does = "the document crops it, so that its data holds more than the document shows, and turns or mirrors it"
	}
	switch {
	case format != "png" && format != "jpeg" && !k.inks:
		k.why, k.mime = ", and its format is not decoded here", img.MIME
	case k.box.Empty():
		k.does, k.why = "the document crops it", " and leaves nothing of it"
	case long && k.does != ofInks:
		k.why = ", and its name is too long to say so in its ID"
	default:
		k.shown(img)
	}
	if k.why != "" {
		// The whole picture, as it is stored but for inks.
		k.make, k.box, k.turn = k.inks, image.Rect(0, 0, k.width, k.height), 0
	}
	m.mark(img, k)
}

// cut states on img, whose size is that of the whole picture, what c cuts
// off it, and keeps for k the box that is left and the position.
func (k *mark) cut(img *gofastcore.Image, c Cut, t Turn) {
	w, h := img.Width, img.Height
	k.make, k.box, k.turn = true, image.Rect(0, 0, w, h), t
	if c = c.clean(); c != (Cut{}) {
		if box := c.box(w, h); w <= 0 || h <= 0 || box != k.box {
			k.box = box
			img.Crop = c.crop(w, h)
		}
	}
}

// shown gives img the ID and the size of what k leaves of it.
func (k *mark) shown(img *gofastcore.Image) {
	if img.Crop != nil {
		img.ID += cropSuffix(k.box)
	}
	img.ID += k.turn.Suffix()
	img.Width, img.Height = k.turn.Size(k.box.Dx(), k.box.Dy())
}

// PlaceSource is Place for a picture whose file is a drawing that holds
// nothing but one bitmap, src (package metafile): img, which describes the
// file as it is stored, then describes the bitmap as the document shows
// it. Its ID is that of the file with "-bitmap" after it, before the crop
// and the position, its media type image/png, the format its data is
// written in, and its size that of the bitmap. c is what is cut off the
// bitmap, not off the drawing.
//
// Where the bitmap cannot be given, Delivery gives the file as it is
// stored, with the ID, the media type and the size that img came with. So
// does PlaceSource where c leaves nothing of it, or where the name is too
// long for an ID.
func (m *Marks) PlaceSource(img *gofastcore.Image, src Source, c Cut, t Turn) {
	if img.ID == "" || img.Address() != "" {
		return
	}
	long := len(img.ID) > maxID
	img.ID = m.storedID(img.ID)
	k := mark{id: img.ID, as: img.MIME, width: img.Width, height: img.Height, src: src, does: ofBitmap}
	img.Width, img.Height = src.Size()
	k.cut(img, c, t)
	if img.Crop != nil {
		k.does = ofBitmap + ", of which the document shows a part"
	}
	if !k.box.Empty() && !long {
		img.ID += bitmapSuffix
		img.MIME = "image/png"
		k.shown(img)
		m.mark(img, k)
		return
	}
	why := ofBitmap + ", and its name is too long to say so in its ID"
	if k.box.Empty() {
		why = ofBitmap + ", and the document crops it and leaves nothing of it"
	}
	img.Width, img.Height = k.width, k.height
	m.mark(img, mark{id: k.id, width: k.width, height: k.height, why: why})
}

// ofBitmap is what is said of a drawing that is given as it is stored and
// not as the bitmap it holds.
const ofBitmap = "it is a drawing that holds nothing but a bitmap"

// Keep says of img, whose data is the picture as it is stored, that the
// document does not show it so, and why its data and what img says of it
// stay as they are. It is for a library that cannot tell what Place is to
// be given.
func (m *Marks) Keep(img *gofastcore.Image, why string) {
	if img.ID == "" || img.Address() != "" {
		return
	}
	img.ID = m.storedID(img.ID)
	m.mark(img, mark{id: img.ID, width: img.Width, height: img.Height, why: why})
}

// mark keeps k for an image that has data.
func (m *Marks) mark(img *gofastcore.Image, k mark) {
	if m == nil || img.Data == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.m == nil {
		m.m = map[*gofastcore.Image]mark{}
	}
	m.m[img] = k
}

// Copy returns a copy of img, for another block that shows the picture
// the same way.
func (m *Marks) Copy(img *gofastcore.Image) *gofastcore.Image {
	c := *img
	if m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		if k, ok := m.m[img]; ok {
			m.m[&c] = k
		}
	}
	return &c
}

// take returns the mark of img and lets go of it.
func (m *Marks) take(img *gofastcore.Image) mark {
	if m == nil {
		return mark{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.m[img]
	if ok {
		delete(m.m, img)
	}
	return k
}

// AsStored counts the images of a part whose data is not the picture as
// the document shows it, for the warning that says so.
type AsStored struct {
	n   int
	why string
	// limited counts those that a limit left as they are stored.
	limited int
}

// Add counts one image, and why.
func (s *AsStored) Add(why string) {
	if s.n++; s.n == 1 {
		s.why = why
	}
}

// add counts one image that was never to be made. Its media type, which a
// file can state at any length, is looked at for the first only.
func (s *AsStored) add(k mark) {
	if s.n++; s.n > 1 {
		return
	}
	if s.why = k.does + k.why; k.mime != "" && len(k.mime) <= 100 {
		s.why += ": " + k.mime
	}
}

// Warn says on the part how many there are, and why the first is one:
// WarnImageAsStored, and limit.exceeded for those that a limit left.
func (s *AsStored) Warn(part *gofastcore.Part) {
	if s.n == 0 {
		return
	}
	what := "the data of 1 image is not as the document shows it: "
	if s.n > 1 {
		what = fmt.Sprintf("the data of %d images is not as the document shows them; of the first: ", s.n)
	}
	part.Warn(gofastcore.SeverityWarning, gofastcore.WarnImageAsStored, what+s.why)
	if s.limited > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, limitMessage(s.limited))
	}
}

// limitMessage is the message of limit.exceeded for n images that the
// bounds on decoding left as they are stored.
func limitMessage(n int) string {
	return fmt.Sprintf("images were given as the file holds them, not as the document shows them: one is decoded only up to %d pixels, %d scans and %d bytes of memory, and all of them only as far as the limit on decoded bytes allows (%d images)",
		MaxPixels, MaxScans, MaxBytes, n)
}

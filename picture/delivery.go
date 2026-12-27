// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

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
	long map[string]string // StoredID
	// web has the long IDs of turned pictures (PlaceWeb), and untouched
	// the IDs of those that a page also shows as they are stored.
	web       map[string]string
	untouched map[string]bool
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
	// stated is set where the size of the image is the one its page gives
	// it, which stays whatever its data is (PlaceWeb).
	stated bool
	// upright is set where the data as it is stored is to say that it is
	// upright: here, or where another block shows it, the page has the
	// picture shown as it is stored against its EXIF data (PlaceWeb).
	upright bool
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
// as the document shows it, in the position t: its ID has the position
// (Turn.Suffix) after it and its size is that of what is shown. A crop is
// stated and not done: the picture is given whole, and Crop states what c
// cuts off it (Cut.Of), so that whoever reads it decides what to do. format is that of the stored picture (Format), "" where its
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
// picture that is neither PNG nor JPEG is not decoded here: img then keeps
// the ID and the size of the data it has, and Crop is stated all the same.
//
// Where img has data, it is the data as it is stored, and what is shown of
// it is kept for Delivery.
func (m *Marks) Place(img *gofastcore.Image, format string, c Cut, t Turn) {
	if img.ID == "" || img.Address() != "" {
		return // a picture outside the document keeps its address
	}
	m.place(img, format, c, t, mark{}, maxID)
}

// place is Place for an image that has an ID, whose mark is made of k, and
// that is shown otherwise only if its name has no more than most bytes.
func (m *Marks) place(img *gofastcore.Image, format string, c Cut, t Turn, k mark, most int) {
	long := len(img.ID) > most
	img.ID = m.StoredID(img.ID)
	k.id, k.inks, k.width, k.height = img.ID, format == CMYK, img.Width, img.Height
	suffix := k.cut(img, c, t)
	switch {
	case t == 0 && !k.inks:
		if k.upright {
			k.make = false
			m.mark(img, k)
		}
		return
	case t == 0:
		k.does = ofInks
	default:
		k.does = "the document turns or mirrors it"
	}
	switch {
	case k.why != "": // the library has said why
	case format != "png" && format != "jpeg" && !k.inks:
		k.why, k.mime = ", and its format is not decoded here", img.MIME
	case k.box.Empty():
		k.why = ", and its size is not known"
	case long && k.does != ofInks:
		k.why = ", and its name is too long to say so in its ID"
	default:
		k.shown(img, suffix)
	}
	if k.why != "" {
		// The whole picture, as it is stored but for inks.
		k.make, k.box, k.turn = k.inks, image.Rect(0, 0, k.width, k.height), 0
	}
	m.mark(img, k)
}

// Stored is what a picture says of itself before its pixels, for PlaceWeb:
// what Format returns, "" where its header cannot be read, its size in
// pixels, and for a JPEG or PNG its Orientation. With Kept, a picture that
// Orientation turns is given as it is stored, and Kept says why.
type Stored struct {
	Format        string
	Width, Height int
	Orientation   Turn
	// Kept says why a picture that Orientation turns is given as it is
	// stored all the same, where the library knows the reason: a clause
	// that follows "the document turns or mirrors it, and ", such as "what
	// stands before its pixels is more than 4 MiB". It is "" otherwise.
	Kept string
}

// PlaceWeb is Place for a picture that a web page shows and that is in the
// file of the page (a data: address, a page saved with its pictures, an
// EPUB). A browser shows it as s says, turned by its EXIF data, unless the
// page has it shown as it is stored (untouched, CSS's image-orientation:
// none); its data is then Upright, so that no other program turns it.
// Browsers follow that for a picture of the page's own origin, of a data:
// address or of the archive that a page was saved in (MHTML), and turn one
// from elsewhere all the same: the caller says untouched only for the
// former. It differs from Place in three things:
//
//   - The size of img is the one that the page gives it, not one in pixels,
//     and stays as it is.
//   - Its ID can be an address of the web. Where something is put after
//     that, so that it leads nowhere, Src is the address.
//   - So its name can be longer, up to 2,048 bytes.
//
// All the pictures of a document are placed before Delivery goes through
// its first part: where one block turns a picture that cannot be decoded,
// and another shows it untouched, both have the picture as it is stored,
// with one ID and so one data, which is then Upright for both. With Kept,
// a picture that is turned keeps its ID, its size and its data as they are
// stored, and the warning image.as_stored gives that reason.
func (m *Marks) PlaceWeb(img *gofastcore.Image, s Stored, untouched bool) {
	if img.ID == "" {
		return
	}
	k := mark{stated: true, upright: untouched && s.Orientation != 0}
	if k.upright {
		s.Orientation = 0 // Delivery sets it in the data, once for all blocks
	}
	format := s.Format
	if s.Kept != "" && !k.upright {
		k.why = ", and " + s.Kept
		format = ""
	}
	id, address := img.ID, img.Address()
	width, height := img.Width, img.Height
	img.Width, img.Height = s.Width, s.Height
	m.place(img, format, Cut{}, s.Orientation, k, maxWebID)
	img.Width, img.Height = width, height
	if len(img.ID) > maxID && img.ID != id {
		img.ID = m.shared(img.ID)
	}
	if img.ID != id && img.Src == "" {
		img.Src = address
	}
}

// cut states on img, whose size is that of the whole picture, what c cuts
// off it, and keeps for k the box that is given, all of it, and the
// position. It returns what the crop adds to the ID (Cut.Of), nothing.
func (k *mark) cut(img *gofastcore.Image, c Cut, t Turn) (suffix string) {
	k.make, k.turn = true, t
	box, crop, suffix := c.Of(img.Width, img.Height)
	if k.box = box; crop != nil {
		img.Crop = crop
	}
	return suffix
}

// shown gives img the ID and the size of what k leaves of it. suffix is
// what cut returned.
func (k *mark) shown(img *gofastcore.Image, suffix string) {
	img.ID += suffix + k.turn.Suffix()
	img.Width, img.Height = k.turn.Size(k.box.Dx(), k.box.Dy())
}

// PlaceSource is Place for a picture whose file is a drawing that holds
// nothing but one bitmap, src (package metafile): img, which describes the
// file as it is stored, then describes the bitmap as the document shows
// it. Its ID is that of the file with "-bitmap" after it, before the
// position, its media type image/png, the format its data is written in,
// and its size that of the bitmap. c is what is cut off the bitmap, not off
// the drawing: it is stated in Crop, and the bitmap is given whole.
//
// Where the bitmap cannot be given, Delivery gives the file as it is
// stored, with the ID, the media type and the size that img came with. So
// does PlaceSource where the name is too long for an ID.
func (m *Marks) PlaceSource(img *gofastcore.Image, src Source, c Cut, t Turn) {
	if img.ID == "" || img.Address() != "" {
		return
	}
	long := len(img.ID) > maxID
	img.ID = m.StoredID(img.ID)
	k := mark{id: img.ID, as: img.MIME, width: img.Width, height: img.Height, src: src, does: ofBitmap}
	img.Width, img.Height = src.Size()
	suffix := k.cut(img, c, t)
	if !k.box.Empty() && !long {
		img.ID += bitmapSuffix
		img.MIME = "image/png"
		k.shown(img, suffix)
		m.mark(img, k)
		return
	}
	why := ofBitmap + ", and its name is too long to say so in its ID"
	if k.box.Empty() {
		why = ofBitmap + ", and its size is not known"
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
	img.ID = m.StoredID(img.ID)
	m.mark(img, mark{id: img.ID, width: img.Width, height: img.Height, why: why})
}

// mark keeps k for an image that has data. That the picture is shown as it
// is stored counts for the other blocks that show it also where this one
// has none.
func (m *Marks) mark(img *gofastcore.Image, k mark) {
	if m == nil || img.Data == nil && !k.upright {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if k.upright {
		if m.untouched == nil {
			m.untouched = map[string]bool{}
		}
		m.untouched[k.id] = true
	}
	if img.Data == nil {
		return
	}
	if m.m == nil {
		m.m = map[*gofastcore.Image]mark{}
	}
	m.m[img] = k
}

// shared returns id, one string for all the images that have it.
func (m *Marks) shared(id string) string {
	if m == nil {
		return id
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.web[id]; ok {
		return s
	}
	if m.web == nil {
		m.web = map[string]string{}
	}
	m.web[id] = id
	return id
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
		k.upright = m.untouched[k.id]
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

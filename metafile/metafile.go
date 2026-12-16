// Package metafile reads what a drawing of Windows holds besides lines: the
// Windows Metafile Format (WMF) and the Enhanced Metafile Format (EMF), as
// [MS-WMF], [MS-EMF] and [MS-EMFPLUS] of Microsoft describe them.
//
// Office files are full of them: the picture of an embedded object, a chart
// that was pasted, a photograph that some program wrapped in a drawing. Two
// things are read:
//
//   - The one picture. Where a metafile paints one bitmap and nothing else
//     that is seen, that is the picture (Picture), for
//     picture.Marks.PlaceSource.
//   - The text it draws, for a note beside the picture (Info.Note).
//
// A library keeps the Files of a document, reads each metafile through it,
// and calls Place and Note for each place that shows one. Once the parts
// are put in order, Texts leaves the text of each at the first place.
//
// The drawing is not made into a picture of pixels or of lines. Records of
// EMF+ are not read: most files that have them hold the same drawing as EMF
// too, and one that does not is counted in Files.Unread. Nor are compressed
// files (WMZ, EMZ): the caller opens them.
package metafile

import (
	"context"
	"errors"
	"strings"
	"sync"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
)

// ErrFormat is returned for what is neither a WMF nor an EMF file.
var ErrFormat = errors.New("metafile: not a Windows metafile")

// Info is what Read finds. It holds no bytes of the file.
type Info struct {
	// Picture is the one bitmap that the metafile paints, nil where it
	// paints something else too.
	Picture *Picture
	// Text is the text it draws, a line for each line drawn and in the
	// order they are drawn. Runs that go on in the same line are joined,
	// with a space where the room between them is that of one, and a text
	// drawn again at its place is there once.
	Text string
	// PlusOnly says that it is drawn with records of EMF+ alone, which
	// are not read, and Damaged that its records end before its end.
	PlusOnly, Damaged bool
}

// Read plays the records of a metafile. Its work and its memory are in step
// with the size of data. The error is ErrFormat, or that of ctx, which ends
// it soon.
func Read(ctx context.Context, data []byte) (*Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	o, l := &one{}, &labels{}
	p := newPlayer(ctx, data, o, l)
	info := &Info{}
	switch {
	case isEMF(data):
		info.PlusOnly = playEMF(p)
	case isWMF(data):
		playWMF(p)
	default:
		return nil, ErrFormat
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info.Damaged = p.damaged
	if info.PlusOnly {
		return info, nil
	}
	info.Text = strings.Clone(l.out.String())
	if !p.damaged && !p.lost {
		info.Picture = o.picture(p.whole)
	}
	return info, nil
}

// isEMF looks for the first record, EMR_HEADER, and its signature " EMF"
// ([MS-EMF] 2.2.9).
func isEMF(b []byte) bool { return u32(b, 0) == 1 && u32(b, 40) == 0x464D4520 }

// isWMF looks for META_PLACEABLE or META_HEADER, whose Type is 1 or 2 and
// whose HeaderSize is 9 words ([MS-WMF] 2.3.2.2).
func isWMF(b []byte) bool {
	if u32(b, 0) == placeable {
		return len(b) >= 40
	}
	return len(b) >= 18 && (u16(b, 0) == 1 || u16(b, 0) == 2) && u16(b, 2) == 9
}

// Place is marks.Place for an image block that shows the metafile, or
// marks.PlaceSource where it holds one picture. c is what the document cuts
// off the metafile.
func (i *Info) Place(marks *picture.Marks, img *gofastcore.Image, c picture.Cut, t picture.Turn) {
	if i == nil || i.Picture == nil {
		marks.Place(img, "", c, t)
		return
	}
	marks.PlaceSource(img, i.Picture, i.Picture.Cut(c), t)
}

// Note returns the block with the text of the metafile, to stand after b,
// the block that shows it (with ImagesNone, that would), and whether there
// is text. id is the ID of the metafile as it is stored, the one b had
// before Place. No Note is asked for where b stands for an embedded
// document and Options.ReadsChild says that this is read.
func (i *Info) Note(b *gofastcore.Block, id string) (gofastcore.Block, bool) {
	if i == nil || i.Text == "" {
		return gofastcore.Block{}, false
	}
	attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NotePictureText}
	if id != "" {
		attrs[gofastcore.AttrPicture] = id
	}
	if s := b.Attrs[gofastcore.AttrStored]; s != "" {
		attrs[gofastcore.AttrStored] = s
	}
	return gofastcore.Block{Kind: gofastcore.KindNote, Text: i.Text, Loc: b.Loc, Display: b.Display, Attrs: attrs}, true
}

// Files are the metafiles of one document. Each is read once, however many
// places show it. Its methods may be called by several goroutines at once.
type Files struct {
	mu   sync.Mutex
	byID map[string]*file
}

type file struct {
	once sync.Once
	info *Info
}

// Read returns what Read finds in the metafile of an ID, whose bytes data
// returns: nil where there are none, where they are no metafile, or where
// ctx has ended. data is called once for an ID.
func (f *Files) Read(ctx context.Context, id string, data func() []byte) *Info {
	f.mu.Lock()
	e := f.byID[id]
	if e == nil {
		if f.byID == nil {
			f.byID = map[string]*file{}
		}
		e = &file{}
		f.byID[id] = e
	}
	f.mu.Unlock()
	e.once.Do(func() { e.info, _ = Read(ctx, data()) })
	return e.info
}

// Unread returns what was not read of the metafiles, for the warning
// input.unread_content (gofastcore.UnreadContentMessage).
func (f *Files) Unread() []gofastcore.Unread {
	plus := gofastcore.Unread{One: "drawing of EMF+ records", Many: "drawings of EMF+ records"}
	damaged := gofastcore.Unread{One: "damaged drawing (WMF or EMF)", Many: "damaged drawings (WMF or EMF)"}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range f.byID {
		if e.info != nil && e.info.PlusOnly {
			plus.N++
		} else if e.info != nil && e.info.Damaged {
			damaged.N++
		}
	}
	return []gofastcore.Unread{plus, damaged}
}

// Texts leaves the text of a metafile at the first place that shows it.
type Texts struct{ given map[string]bool }

// Part takes the notes of Info.Note out of a part whose text a part before
// it has, or a block before in it. It is called for each part in the order
// of the document, before picture.Delivery.Part and Part.Finish.
func (t *Texts) Part(part *gofastcore.Part) {
	for i := range part.Blocks {
		if !t.again(&part.Blocks[i]) {
			continue
		}
		kept := part.Blocks[:i]
		for j := i + 1; j < len(part.Blocks); j++ {
			if !t.again(&part.Blocks[j]) {
				kept = append(kept, part.Blocks[j])
			}
		}
		clear(part.Blocks[len(kept):])
		part.Blocks = kept
		return
	}
}

// again reports whether b is the text of a metafile that was there before.
func (t *Texts) again(b *gofastcore.Block) bool {
	if b.Kind != gofastcore.KindNote || b.Attrs[gofastcore.AttrNoteType] != gofastcore.NotePictureText {
		return false
	}
	id := b.Attrs[gofastcore.AttrPicture]
	if id == "" || t.given[id] {
		return id != ""
	}
	if t.given == nil {
		t.given = map[string]bool{}
	}
	t.given[id] = true
	return false
}

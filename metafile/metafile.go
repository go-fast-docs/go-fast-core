// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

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
//   - The text it draws, for a note beside the picture.
//
// A library keeps the Files of a document, reads each metafile through it,
// and calls Info.Place for each place that shows one. Once the parts are
// put in order, Texts leaves the text of each at one place and takes
// it from the text that the document may hold.
//
// The drawing is not made into a picture of pixels or of lines. Records of
// EMF+ are not read: most files that have them hold the same drawing as EMF
// too, and one that does not is counted in Remarks.Unread. Nor are compressed
// files (WMZ, EMZ): the caller opens them.
package metafile

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
)

// ErrFormat is returned for what is neither a WMF nor an EMF file.
var ErrFormat = errors.New("metafile: not a Windows metafile")

// Info is what Read finds. It holds no bytes of the file.
type Info struct {
	// MIME is image/emf or image/wmf. Files state several others.
	MIME string
	// Picture is the one bitmap that the metafile paints, nil where it
	// paints something else too.
	Picture *Picture
	// Text is the text it draws, a line for each line drawn and in the
	// order they are drawn. Runs that go on in the same line are joined,
	// with a space where the room between them is that of one, and a text
	// drawn again at its place is there once. Text whose outlines are put
	// into a path is there too, whatever the path is used for.
	Text string
	// Left is how many characters it draws after the first MiB of text, at
	// which Text ends: those that are drawn again at their place, which Text
	// would not have twice, are counted too.
	Left int
	// Unreadable says that it draws text that cannot be read: numbers of
	// glyphs, whose meaning only the font has, or a string that is not in
	// its record.
	Unreadable bool
	// Icon says that it is the icon of an embedded file with a label under
	// it, and no view of what the file holds: the metafile has the comment
	// that OLE writes into such a one (iconOnly), and its text is drawn after
	// the icon. Text is then the label, a name of the file or of its kind.
	// The view of a document that shows embedded files as icons is none.
	Icon bool
	// Over says that it draws text that was let go, as the document holds
	// as much of such text already as it may have text
	// (gofastcore.TextBudget.Hold). Text is then empty; Place gives an empty
	// note, which Texts.Part leaves out and says so.
	Over bool
	// PlusOnly says that it is drawn with records of EMF+ alone, which
	// are not read, and Damaged that its records end before its end.
	PlusOnly, Damaged bool
}

// Read plays the records of a metafile. Its work and its memory are in step
// with the size of data. The error is ErrFormat, or that of ctx, which ends
// it soon. The text is held against the text budget that ctx carries
// (Info.Over).
func Read(ctx context.Context, data []byte) (*Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	o, l := &one{}, &labels{}
	p := newPlayer(ctx, data, o, l)
	info := &Info{MIME: "image/wmf"}
	switch {
	case isEMF(data):
		info.MIME, info.PlusOnly = "image/emf", playEMF(p)
	case isWMF(data):
		playWMF(p)
	default:
		return nil, ErrFormat
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info.Damaged, info.Icon = p.damaged, p.isIcon()
	if info.PlusOnly {
		return info, nil
	}
	if text := strings.TrimSuffix(l.out.String(), "\n"); gofastcore.TextBudgetFrom(ctx).Hold(len(text)) {
		info.Text = strings.Clone(text)
	} else {
		info.Over = true
	}
	info.Left, info.Unreadable = l.left, l.unread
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

// Place makes b, a block that shows the metafile, describe it as the
// document shows it, and returns the note with its text, to stand after b,
// and whether there is one.
//
// id is the ID of the metafile as it is stored, and the one that b.Image
// has. The image is placed by marks.Place, or by marks.PlaceSource where
// the metafile holds one picture; c is what the document cuts off the
// metafile. Its media type is first made that of the metafile. Where i is
// nil, the file is none, and is placed as it is. Where b has no image, as
// with ImagesNone, there is only the note.
//
// Where b stands for an embedded document of which Options.ReadsChild says
// that it is read, the caller leaves the note out, as the document has the
// text; but not the label of an icon (Icon), which the document does not
// have.
func (i *Info) Place(marks *picture.Marks, b *gofastcore.Block, id string, c picture.Cut, t picture.Turn) (note gofastcore.Block, ok bool) {
	if b.Image != nil {
		if i != nil {
			b.Image.MIME = i.MIME
		}
		if i == nil || i.Picture == nil {
			marks.Place(b.Image, "", c, t)
		} else {
			marks.PlaceSource(b.Image, i.Picture, i.Picture.Cut(c), t)
		}
	}
	if i == nil || i.Text == "" && !i.Over {
		return gofastcore.Block{}, false
	}
	attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NotePictureText}
	if id != "" {
		attrs[gofastcore.AttrPicture] = marks.StoredID(id)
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
	mu   sync.Mutex
	read bool
	info *Info
	err  error
}

// Read returns what Read finds in the metafile of an ID, whose bytes data
// returns: nil where they are no metafile. data is called once for an ID. An
// error of it, such as a limit that was reached, is returned for every place
// that shows the metafile, so that each knows that its text is not there. The
// error of ctx is not kept: the metafile is read again for the next that asks.
func (f *Files) Read(ctx context.Context, id string, data func() ([]byte, error)) (*Info, error) {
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
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.read {
		return e.info, e.err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b, err := data()
	if ended := ctx.Err(); ended != nil {
		return nil, ended // the bytes can be short for that
	}
	if err == nil {
		if e.info, err = Read(ctx, b); err == ErrFormat {
			err = nil
		} else if err != nil {
			return nil, err
		}
	}
	e.err, e.read = err, true
	return e.info, e.err
}

// Remarks gathers what is to be said of the metafiles that a document shows:
// each once, however many places show it. A library that reads parts beside
// one another has one for each part, and joins those of the parts it hands
// on, so that what is said does not depend on what was read ahead. A nil
// *Remarks has none.
type Remarks struct{ of map[string]*Info }

// Add adds the metafile of an ID, if there is something to say of it. A nil
// *Remarks keeps nothing.
func (r *Remarks) Add(id string, i *Info) {
	if r == nil || i == nil || !i.PlusOnly && !i.Damaged && !i.Unreadable && i.Left == 0 {
		return
	}
	if r.of == nil {
		r.of = map[string]*Info{}
	}
	r.of[id] = i
}

// Join adds what o has.
func (r *Remarks) Join(o *Remarks) {
	if o != nil {
		for id, i := range o.of {
			r.Add(id, i)
		}
	}
}

// Empty reports whether there is nothing to say.
func (r *Remarks) Empty() bool { return r == nil || len(r.of) == 0 }

// Unread returns what was not read of the metafiles, for the warning
// input.unread_content (gofastcore.UnreadContentMessage).
func (r *Remarks) Unread() []gofastcore.Unread {
	if r.Empty() {
		return nil
	}
	plus := gofastcore.Unread{One: "drawing of EMF+ records", Many: "drawings of EMF+ records"}
	damaged := gofastcore.Unread{One: "damaged drawing (WMF or EMF)", Many: "damaged drawings (WMF or EMF)"}
	text := gofastcore.Unread{One: "drawing (WMF or EMF) with text that cannot be read", Many: "drawings (WMF or EMF) with text that cannot be read"}
	for _, i := range r.of {
		switch {
		case i.PlusOnly:
			plus.N++
		case i.Damaged:
			damaged.N++
		case i.Unreadable:
			text.N++
		}
	}
	return []gofastcore.Unread{plus, damaged, text}
}

// Limited returns the warning of the document that the bound on the text
// of one metafile was reached, and whether it was.
func (r *Remarks) Limited() (gofastcore.Warning, bool) {
	if r.Empty() {
		return gofastcore.Warning{}, false
	}
	files, left := 0, 0
	for _, i := range r.of {
		if i.Left > 0 {
			files, left = files+1, left+i.Left
		}
	}
	if files == 0 {
		return gofastcore.Warning{}, false
	}
	of, characters := "1 drawing", "characters"
	if files > 1 {
		of = strconv.Itoa(files) + " drawings"
	}
	if left == 1 {
		characters = "character"
	}
	return gofastcore.Warning{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError,
		Message: "the limit on the text of a drawing (WMF or EMF), 1 MiB, was reached in " + of + "; up to " + strconv.Itoa(left) + " " + characters + " after it are left out"}, true
}

// Texts leaves the text of a metafile at the first place that shows it, and
// at those that a renderer can give without the ones before.
// It is for one reading of the parts in their order.
type Texts struct {
	// given has the places that have the text of each metafile, by its ID:
	// of more than one only where a renderer can leave out each without the
	// others, so no more than there are reasons and stored kinds.
	given map[string][]spot
}

// spot is why a renderer can leave out a block: the reasons of it and of
// its part, and the kind of stored data that it is, "" for none.
type spot struct {
	display gofastcore.Display
	stored  string
}

// shownWith reports whether a renderer that gives q gives p too.
func (p spot) shownWith(q spot) bool {
	return p.display&^q.display == 0 && (p.stored == "" || p.stored == q.stored)
}

// Part takes the notes of Info.Place out of a part whose text a part before
// it has, or a block before in it. A note stays all the same where a renderer
// can leave out each of those before it and give this one: where each has a
// Display reason that this one lacks, of its own or of its part, or is stored
// data (AttrStored, or a stored part) of another kind.
//
// Each note that stays takes BlockCost and its bytes from the text that the
// document may hold, the TextBudget that ctx carries. One for which there
// is too little is left out, with those after it, and so is one whose text
// was let go (Info.Over); the part has the warning limit.exceeded, and Part
// then returns false.
//
// It is called for each part in the order of the document, before
// picture.Delivery.Part and Part.Finish, and by one goroutine. Where parts
// are read beside one another, how much is left when it is called depends
// on how far they are read ahead. So a library that gets false from it then
// does what it does where a part met the limit: it reads the parts again
// one after another, with the budget given back, calls Part with new Texts
// for each, those it has handed on among them, and the notes end at the
// same place whatever the number of workers. It does so too where the budget
// says that text was let go (TextBudget.HeldOver): of which metafile depends
// on how the parts were read.
func (t *Texts) Part(ctx context.Context, part *gofastcore.Part) bool {
	room, left := gofastcore.TextBudgetFrom(ctx), 0
	drop := func(b *gofastcore.Block) bool {
		if b.Kind != gofastcore.KindNote || b.Attrs[gofastcore.AttrNoteType] != gofastcore.NotePictureText {
			return false
		}
		id := b.Attrs[gofastcore.AttrPicture]
		at := spot{b.Display | part.Display, b.Attrs[gofastcore.AttrStored]}
		if at.stored == "" && part.Kind == gofastcore.PartStored {
			at.stored = "of no kind" // the name of none
		}
		if id != "" && slices.ContainsFunc(t.given[id], func(p spot) bool { return p.shownWith(at) }) {
			return true
		}
		if b.Text == "" {
			room.Exhaust()
		}
		if !room.Take(gofastcore.BlockCost + len(b.Text)) {
			left++
			return true
		}
		if t.given == nil {
			t.given = map[string][]spot{}
		}
		t.given[id] = append(t.given[id], at)
		return false
	}
	n := 0
	for i := range part.Blocks {
		if drop(&part.Blocks[i]) {
			continue
		}
		if n < i {
			part.Blocks[n] = part.Blocks[i]
		}
		n++
	}
	clear(part.Blocks[n:])
	part.Blocks = part.Blocks[:n]
	if left == 0 {
		return true
	}
	of := "1 drawing (WMF or EMF)"
	if left > 1 {
		of = strconv.Itoa(left) + " drawings (WMF or EMF)"
	}
	part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.TextLimitMessage("the text of "+of+" is left out"))
	return false
}

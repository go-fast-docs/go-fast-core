// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
)

// each returns n distances of d.
func each(n, d int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = d
	}
	return out
}

// TestText: what is drawn in one line is one line of text, with a space
// where there is room for one.
func TestText(t *testing.T) {
	emf := func(height, angle int) *emfFile { return drawing().font(1, height, angle, 0, "Arial") }
	wmf := func(height int) *wmfFile { return placedWMF().font(0, height, 0, 0, "Arial") }
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"one run", emf(-20, 0).text(10, 10, "Receiver depth", nil).bytes(), "Receiver depth"},
		// With stated distances a space is put in from 0.18 of the height
		// of the letters on.
		{"letters", emf(-20, 0).text(10, 10, "Am", []int{13, 17}).text(40, 10, "plitude", each(7, 10)).bytes(), "Amplitude"},
		{"kerned apart", emf(-20, 0).text(10, 10, "Am", []int{13, 17}).text(43, 10, "plitude", each(7, 10)).bytes(), "Amplitude"},
		{"words", emf(-20, 0).text(10, 10, "Noise", each(5, 10)).text(65, 10, "level", each(5, 10)).bytes(), "Noise level"},
		{"a space is there", emf(-20, 0).text(10, 10, "Noise ", each(6, 10)).text(70, 10, "level", each(5, 10)).bytes(), "Noise level"},
		{"blank run", emf(-20, 0).text(10, 10, "Noise", each(5, 10)).text(60, 10, " ", []int{5}).text(65, 10, "level", each(5, 10)).bytes(), "Noise level"},
		// Without them only where the gap is wider than the estimate can
		// be off.
		{"no distances, letters", wmf(-20).text(10, 10, "Ampli", nil).text(60, 10, "tude", nil).bytes(), "Amplitude"},
		{"no distances, words", wmf(-20).text(10, 10, "Noise", nil).text(74, 10, "level", nil).bytes(), "Noise level"},
		// Numbers are apart from as much on in both.
		{"numbers", emf(-20, 0).text(10, 10, "4500", each(4, 11)).text(58, 10, "4600", each(4, 11)).bytes(), "4500 4600"},
		{"digits of one", emf(-20, 0).text(10, 10, "45", each(2, 11)).text(34, 10, "00", each(2, 11)).bytes(), "4500"},
		{"no distances, numbers", wmf(-20).text(10, 10, "4500", nil).text(58, 10, "4600", nil).bytes(), "4500 4600"},
		{"no distances, digits of one", wmf(-20).text(10, 10, "45", nil).text(34, 10, "00", nil).bytes(), "4500"},
		{"no distances, a number and a word", wmf(-20).text(10, 10, "4500", nil).text(58, 10, "m", nil).bytes(), "4500m"},
		{"a path", emf(-20, 0).rec(emrBeginPath, nil).text(10, 10, "Receiver", nil).rec(emrEndPath, nil).rec(emrFillPath, []int{0, 0, 99, 99}).bytes(), "Receiver"},
		// Some programs state 0 for the last character.
		{"last distance 0", emf(-20, 0).text(10, 10, "No", []int{14, 0}).text(35, 10, "ise", each(3, 10)).bytes(), "Noise"},
		{"lines", emf(-20, 0).text(10, 10, "Receiver", each(8, 10)).text(10, 34, "depth", each(5, 10)).bytes(), "Receiver\ndepth"},
		{"columns", emf(-20, 0).text(10, 10, "left", each(4, 10)).text(100, 10, "right", each(5, 10)).bytes(), "left\nright"},
		{"as drawn", emf(-20, 0).text(10, 60, "second", each(6, 10)).text(10, 10, "first", each(5, 10)).bytes(), "second\nfirst"},
		{"index and power", emf(-20, 0).text(10, 20, "m", []int{16}).font(2, -12, 0, 0, "Arial").text(26, 15, "3", []int{6}).rec(emrSelectObject, []int{1}).text(32, 20, "/s", each(2, 8)).bytes(), "m3/s"},
		{"bold by drawing twice", emf(-20, 0).text(10, 10, "Title", each(5, 10)).text(11, 10, "Title", each(5, 10)).bytes(), "Title"},
		{"a word twice in a row", emf(-20, 0).text(10, 10, "l", []int{4}).text(14, 10, "l", []int{4}).bytes(), "ll"},
		{"turned", emf(-20, 900).text(10, 70, "up", each(2, 10)).text(10, 44, "wards", each(5, 10)).bytes(), "up wards"},
		{"turned and not", emf(-20, 900).text(10, 70, "up", each(2, 10)).font(2, -20, 0, 0, "Arial").text(10, 50, "right", each(5, 10)).bytes(), "up\nright"},
		{"turned by the world", emf(-20, 0).rec(emrSetWorldTransform, []int{0, -0x40800000, 0x3F800000, 0, 0, 0}).text(-70, 10, "up", each(2, 10)).text(-49, 10, "wards", each(5, 10)).bytes(), "upwards"},
		{"at the pen", emf(-20, 0).rec(emrSetTextAlign, []int{taUpdateCP}).rec(emrMoveToEx, []int{10, 10}).text(0, 0, "Am", nil).text(0, 0, "pli", nil).rec(emrMoveToEx, []int{10, 60}).text(0, 0, "tude", nil).bytes(), "Ampli\ntude"},
		{"to the right", emf(-20, 0).rec(emrSetTextAlign, []int{taRight}).text(60, 10, "Noise", each(5, 10)).text(120, 10, "level", each(5, 10)).bytes(), "Noise level"},
		{"on the line and above it", emf(-20, 0).rec(emrSetTextAlign, []int{taBaseline}).text(10, 30, "Noi", each(3, 10)).rec(emrSetTextAlign, []int{0}).text(40, 12, "se", each(2, 10)).bytes(), "Noise"},
		{"glyph numbers", emf(-20, 0).glyphs(10, 10, "Noise").bytes(), ""},
		{"code page", placedWMF().font(0, -20, 0, 238, "Arial").text(10, 10, "\xB3\xF3d\x9F", nil).bytes(), "łódź"},
		{"two bytes to a character", placedWMF().font(0, -20, 0, 128, "x").text(10, 10, "\x93\xFA\x96\x7B", []int{20, 0, 20, 0}).text(50, 10, "\x8C\xEA", []int{20, 0}).bytes(), "日本語"},
		{"symbols", placedWMF().font(0, -20, 0, 2, "Symbol").text(10, 10, "Dm", nil).bytes(), "Δµ"},
		{"symbols in EMF", emf(-20, 0).font(2, -20, 0, 2, "Symbol").text(10, 10, "D\uF06D", nil).bytes(), "Δµ"},
		{"small text", emf(-20, 0).rec(emrSmallTextOut, []int{10, 10, 4, etoNoRect | etoSmallChars, 1, 0, 0}, 'l', 'a', 'b', 0xE9).bytes(), "labé"},
		{"control characters", emf(-20, 0).text(10, 10, "a\x00b\tc", nil).bytes(), "ab c"},
	} {
		if got := read(t, c.name, c.data).Text; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// glyphs is text of glyph numbers, which say nothing without the font.
func (e *emfFile) glyphs(x, y int, s string) *emfFile {
	from := len(e.recs)
	e.text(x, y, s, nil)
	e.recs[from+52] |= etoGlyphIndex
	return e
}

// past is text whose string is longer than its record.
func (e *emfFile) past(x, y int, s string) *emfFile {
	from := len(e.recs)
	e.text(x, y, s, nil)
	e.recs[from+45] = 1
	return e
}

// TestPolyText: the strings of one record are read, and no more of them
// than it holds where they share their bytes.
func TestPolyText(t *testing.T) {
	const n = 500
	one := func(x, count, at int) []int { return []int{x, 10, count, at, 0, 0, 0, 0, 0, 0} }
	head := []int{0, 0, 119, 79, 1, 0, 0}
	data := drawing().font(1, -20, 0, 0, "Arial").
		rec(emrPolyTextOutW, append(append(append(head[:7:7], 2), one(10, 2, 120)...), one(80, 1, 124)...), 'a', 0, 'b', 0, 'c', 0).bytes()
	if got := read(t, "two", data).Text; got != "ab\nc" {
		t.Errorf("%q", got)
	}
	fields := append(head[:7:7], n)
	for i := range n {
		fields = append(fields, one(i*1000, 10000, 40+40*n)...)
	}
	data = drawing().font(1, -20, 0, 0, "Arial").rec(emrPolyTextOutW, fields, []byte(strings.Repeat("x\x00", 10000))...).bytes()
	if i := read(t, "shared", data); len(i.Text) > len(data) || !i.Unreadable {
		t.Errorf("%d bytes of text from a file of %d, %v", len(i.Text), len(data), i.Unreadable)
	}
}

// TestUnread: a file drawn with EMF+ alone, and one that ends too early,
// are counted once each, and one of both kinds of records is read.
func TestUnread(t *testing.T) {
	plus := func(flags int) []byte {
		return drawing().rec(emrComment, []int{16, 0x2B464D45, 0x4001 | flags<<16, 28, 16}).font(1, -20, 0, 0, "Arial").text(10, 10, "both", nil).bytes()
	}
	if i := read(t, "dual", plus(1)); i.Text != "both" || i.PlusOnly {
		t.Errorf("of both: %+v", i)
	}
	if i := read(t, "plus", plus(0)); i.Text != "" || !i.PlusOnly {
		t.Errorf("of EMF+ alone: %+v", i)
	}
	short := plus(1)
	short = short[:len(short)-30]
	if i := read(t, "short", short); !i.Damaged {
		t.Errorf("cut: %+v", i)
	}
	var f Files
	var a, b, all Remarks
	ctx := context.Background()
	for n, id := range []string{"a", "b", "a", "c", "d", "e", "f"} {
		to := &a
		if n > 2 {
			to = &b
		}
		i, err := f.Read(ctx, id, func() ([]byte, error) {
			return map[string][]byte{"a": plus(0), "b": short, "c": plus(1), "d": []byte("GIF89a"),
				"e": drawing().glyphs(10, 10, "x").bytes(), "f": drawing().past(10, 10, "x").bytes()}[id], nil
		})
		if err != nil {
			t.Error(id, err)
		}
		to.Add(id, i)
	}
	for _, r := range []*Remarks{&a, &b, &a, nil} {
		all.Join(r)
	}
	if got := gofastcore.UnreadContentMessage(all.Unread()); got != "2 drawings (WMF or EMF) with text that cannot be read, 1 damaged drawing (WMF or EMF), 1 drawing of EMF+ records" {
		t.Error(got)
	}
	if w, ok := all.Limited(); ok || all.Empty() {
		t.Error(w)
	}
	if _, err := Read(ctx, []byte("GIF89a")); err != ErrFormat {
		t.Errorf("no metafile: %v", err)
	}
	if i, err := f.Read(ctx, "d", nil); i != nil || err != nil {
		t.Errorf("no metafile: %+v, %v", i, err)
	}
}

// TestIcon: the comment that OLE writes into an icon is told, whole and at
// the start of a comment alone.
func TestIcon(t *testing.T) {
	utf16 := func(s string) (b []byte) {
		for _, c := range []byte(s) {
			b = append(b, c, 0)
		}
		return b
	}
	m := scene(32, 32)
	icon := func(e *emfFile) *emfFile {
		return e.stretch(m, 24, false, copies, [4]int{0, 0, 32, 32}, 44, 0, 32, 32).font(1, -20, 0, 0, "Arial").text(10, 40, "Book.xlsx", nil)
	}
	emf := func(size int, comment []byte) []byte {
		c := func(e *emfFile) *emfFile { return e.rec(emrComment, []int{size}, comment...) }
		return c(c(icon(drawing()))).bytes()
	}
	named := func(e *emfFile) *emfFile { return e.rec(emrComment, []int{18}, utf16("IconOnly\x00")...) }
	wmf := func(escape int, comment string) []byte {
		return placedWMF().stretch(m, 24, [4]int{0, 0, 32, 32}, 44, 0, 32, 32).rec(metaEscape, []int{escape, len(comment)}, []byte(comment)...).font(0, -20, 0, 0, "Arial").text(10, 10, "Book.xlsx", nil).bytes()
	}
	for _, c := range []struct {
		name string
		data []byte
		want bool
	}{
		{"EMF", emf(18, utf16("IconOnly\x00")), true},
		{"EMF, another comment", emf(18, utf16("IconOnlyX")), false},
		{"EMF, a comment that states more than it has", emf(1<<30, utf16("IconOnly\x00")), false},
		{"EMF, a comment that ends before", emf(4, utf16("Ic")), false},
		{"EMF, none", emf(0, nil), false},
		{"EMF, text before the icon", named(named(icon(drawing().font(2, -20, 0, 0, "Arial").text(0, 0, "Book.xlsx", nil)))).bytes(), false},
		{"EMF, two icons", named(named(icon(named(named(icon(drawing())))))).bytes(), false},
		{"EMF, text alone", named(drawing().font(1, -20, 0, 0, "Arial").text(10, 10, "Book.xlsx", nil)).bytes(), false},
		{"WMF", wmf(0x0F, "IconOnly\x00"), true},
		{"WMF, another comment", wmf(0x0F, "IconOnlyX"), false},
		{"WMF, another escape", wmf(0x10, "IconOnly\x00"), false},
		{"WMF, shorter", wmf(0x0F, "Icon"), false},
	} {
		if i := read(t, c.name, c.data); i.Icon != c.want || !strings.HasPrefix(i.Text, "Book.xlsx") {
			t.Errorf("%s: icon %v, text %q", c.name, i.Icon, i.Text)
		}
	}
}

// TestEnded: what a reading found that was ended is not remembered, and the
// error of the bytes is.
func TestEnded(t *testing.T) {
	var f Files
	data := drawing().text(10, 10, "label", nil).bytes()
	ctx, cancel := context.WithCancel(context.Background())
	if i, err := f.Read(ctx, "a", func() ([]byte, error) { cancel(); return data[:9], nil }); i != nil || err != context.Canceled {
		t.Errorf("ended on the way: %+v, %v", i, err)
	}
	if i, err := f.Read(ctx, "a", func() ([]byte, error) { t.Error("read"); return nil, nil }); i != nil || err != context.Canceled {
		t.Errorf("ended: %+v, %v", i, err)
	}
	if i, err := f.Read(context.Background(), "a", func() ([]byte, error) { return data, nil }); err != nil || i == nil || i.Text != "label" {
		t.Errorf("read again: %+v, %v", i, err)
	}
	limit, calls := errors.New("a limit"), 0
	for range 2 {
		if i, err := f.Read(context.Background(), "b", func() ([]byte, error) { calls++; return data, limit }); i != nil || err != limit || calls != 1 {
			t.Errorf("a limit: %+v, %v, read %d times", i, err, calls)
		}
	}
}

// TestMaxText: the text of one metafile ends at a MiB, and the rest is
// counted.
func TestMaxText(t *testing.T) {
	const runs, letters = 600, 2000
	e := drawing().font(1, -20, 0, 0, "Arial")
	for i := range runs {
		e.text(0, 40*i, varied(i, letters), nil)
	}
	i := read(t, "long", e.bytes())
	if got := len(i.Text); got > maxText || got < maxText-letters-10 {
		t.Errorf("%d bytes of text", got)
	}
	if got := utf8.RuneCountInString(strings.ReplaceAll(i.Text, "\n", "")) + i.Left; got != runs*letters {
		t.Errorf("%d characters given and left out, of %d", got, runs*letters)
	}
	var r Remarks
	r.Add("a", i)
	w, ok := r.Limited()
	if want := "the limit on the text of a drawing (WMF or EMF), 1 MiB, was reached in 1 drawing; up to " + strconv.Itoa(i.Left) + " characters after it are left out"; !ok || w.Message != want || w.Code != gofastcore.WarnLimitExceeded || w.Severity != gofastcore.SeverityError {
		t.Errorf("%v, want %s", w, want)
	}
}

// TestNotes: the text of a metafile stands after the first block that shows
// it, with the place of that, and nowhere else.
func TestNotes(t *testing.T) {
	i := &Info{Text: "Receiver\ndepth"}
	show := func(page int) *gofastcore.Block {
		return &gofastcore.Block{Kind: gofastcore.KindImage, Loc: gofastcore.Location{Page: page}, Image: &gofastcore.Image{ID: "a.wmf"},
			Attrs: map[string]string{"child": "2"}}
	}
	part := func(id string, blocks ...*gofastcore.Block) *gofastcore.Part {
		p := &gofastcore.Part{}
		for _, b := range blocks {
			p.Blocks = append(p.Blocks, *b)
			if n, ok := i.Place(&picture.Marks{}, b, id, picture.Cut{}, 0); ok {
				p.Blocks = append(p.Blocks, n)
			}
		}
		return p
	}
	one, two := part("a.wmf", show(1), show(2)), part("a.wmf", show(3))
	other := part("b.wmf", show(4))
	var texts Texts
	for _, p := range []*gofastcore.Part{one, two, other} {
		if !texts.Part(context.Background(), p) {
			t.Error("there is no budget, and it is spent")
		}
	}
	if len(one.Blocks) != 3 || len(two.Blocks) != 1 || len(other.Blocks) != 2 {
		t.Fatalf("%d, %d and %d blocks", len(one.Blocks), len(two.Blocks), len(other.Blocks))
	}
	n := one.Blocks[1]
	if n.Kind != gofastcore.KindNote || n.Text != i.Text || n.Loc.Page != 1 ||
		!maps.Equal(n.Attrs, map[string]string{"type": "picture_text", "picture": "a.wmf"}) {
		t.Errorf("%+v", n)
	}
	if one.Blocks[2].Image == nil {
		t.Error("the second picture is gone")
	}
	stored := show(5)
	stored.Attrs[gofastcore.AttrStored] = gofastcore.StoredMaster
	if n, _ := i.Place(nil, stored, "a.wmf", picture.Cut{}, 0); n.Attrs[gofastcore.AttrStored] != gofastcore.StoredMaster {
		t.Errorf("of a stored picture: %v", n.Attrs)
	}
	if _, ok := (&Info{}).Place(nil, show(1), "a", picture.Cut{}, 0); ok {
		t.Error("a note of no text")
	}
	// The ID is that of the picture as it is stored, whatever is made of
	// its block, and also where there is none.
	for id, want := range map[string]string{"a.wmf": "a.wmf", "a-r90": "a-r90-r0"} {
		for _, c := range []picture.Cut{{}, {Left: 0.5}} {
			b := show(1)
			b.Image = &gofastcore.Image{ID: id, Width: 100, Height: 100, Data: []byte("x")}
			n, _ := i.Place(&picture.Marks{}, b, id, c, 0)
			none, _ := i.Place(nil, &gofastcore.Block{Kind: gofastcore.KindImage}, id, c, 0)
			if n.Attrs[gofastcore.AttrPicture] != want || none.Attrs[gofastcore.AttrPicture] != want || b.Image.ID != want {
				t.Errorf("%s: the note has %q, with no picture %q, and the picture %q", id, n.Attrs[gofastcore.AttrPicture], none.Attrs[gofastcore.AttrPicture], b.Image.ID)
			}
		}
	}
}

// TestNotesLeftOut: a renderer that leaves some places out and gives
// another gives the text, whatever it leaves out, and no place has it
// without need.
func TestNotesLeftOut(t *testing.T) {
	i := &Info{Text: "label"}
	type at struct {
		block, part gofastcore.Display
		stored      string
		kind        gofastcore.PartKind
	}
	shown, hidden, noInk := at{}, at{block: gofastcore.DisplayHidden}, at{block: gofastcore.DisplayNoInk}
	both := at{block: gofastcore.DisplayHidden, part: gofastcore.DisplayNoInk}
	stored, master := at{stored: gofastcore.StoredMarkupComment}, at{stored: gofastcore.StoredMaster}
	for _, c := range []struct {
		name   string
		places []at
		want   string // 1 where a place has it
	}{
		{"shown first", []at{shown, stored, hidden, shown}, "1000"},
		{"stored first", []at{stored, shown, shown}, "110"},
		{"hidden first", []at{hidden, hidden, shown, hidden}, "1010"},
		{"stored, then hidden", []at{stored, hidden, stored, shown}, "1101"},
		{"hidden, then stored", []at{hidden, stored, shown}, "111"},
		{"hidden, then without ink", []at{hidden, noInk, both, shown}, "1101"},
		{"both, then one", []at{both, hidden, noInk}, "111"},
		{"stored data of two kinds", []at{stored, master, stored}, "110"},
		{"a hidden part", []at{{part: gofastcore.DisplayHidden}, hidden, shown}, "101"},
		{"a stored part", []at{{kind: gofastcore.PartStored}, shown}, "11"},
	} {
		texts, got := &Texts{}, ""
		doc := &gofastcore.Document{}
		for n, p := range c.places {
			b := &gofastcore.Block{Display: p.block}
			if p.stored != "" {
				b.Attrs = map[string]string{gofastcore.AttrStored: p.stored}
			}
			note, _ := i.Place(nil, b, "a.wmf", picture.Cut{}, 0)
			part := gofastcore.Part{Kind: p.kind, Number: n + 1, Display: p.part, Blocks: []gofastcore.Block{note}}
			texts.Part(context.Background(), &part)
			part.Finish()
			got += strconv.Itoa(len(part.Blocks))
			doc.Parts = append(doc.Parts, part)
		}
		if got != c.want {
			t.Errorf("%s: the places that have it are %s, want %s", c.name, got, c.want)
		}
		for _, o := range []gofastcore.RenderOptions{{}, {ExcludeDisplay: gofastcore.DisplayHidden}, {ExcludeDisplay: gofastcore.DisplayNoInk},
			{ExcludeDisplay: gofastcore.DisplayAny}, {Stored: true}, {StoredKinds: []string{gofastcore.StoredMaster}, ExcludeDisplay: gofastcore.DisplayAny}} {
			given := false
			for _, p := range c.places {
				given = given || (p.block|p.part)&o.ExcludeDisplay == 0 && (o.Stored || p.kind != gofastcore.PartStored && (p.stored == "" || slices.Contains(o.StoredKinds, p.stored)))
			}
			var out strings.Builder
			if err := doc.WriteText(&out, &o); err != nil {
				t.Fatal(err)
			}
			if text := strings.Contains(out.String(), "label"); text != given {
				t.Errorf("%s, rendered with %+v: the text is there: %v, want %v", c.name, o, text, given)
			}
		}
	}
}

// TestNotesTake: the notes that stay are taken from the text the document
// may hold, and where it is spent they are left out, which the part says.
func TestNotesTake(t *testing.T) {
	i := &Info{Text: strings.Repeat("x", 1000)}
	const each = gofastcore.BlockCost + 1000
	ctx, room := gofastcore.WithTextBudgetFor(context.Background(), gofastcore.Limits{MaxTextBytes: 2*each + 100}, 0)
	part := &gofastcore.Part{}
	for _, id := range []string{"a", "a", "b", "c", "d"} {
		b := gofastcore.Block{Kind: gofastcore.KindImage}
		n, _ := i.Place(nil, &b, id, picture.Cut{}, 0)
		part.Blocks = append(part.Blocks, b, n)
	}
	if (&Texts{}).Part(ctx, part) || !room.Spent() || len(part.Blocks) != 7 {
		t.Errorf("%d blocks, spent %v", len(part.Blocks), room.Spent())
	}
	if len(part.Warnings) != 1 || part.Warnings[0].Code != gofastcore.WarnLimitExceeded ||
		part.Warnings[0].Message != gofastcore.TextLimitMessage("the text of 2 drawings (WMF or EMF) is left out") {
		t.Errorf("%v", part.Warnings)
	}
}

// TestHeld: the metafiles of a document hold no more text than the document
// may have, however many are read before their notes are settled, and what is
// let go is said.
func TestHeld(t *testing.T) {
	const files, letters, limit = 50, 10_000, 100_000
	ctx, room := gofastcore.WithTextBudgetFor(context.Background(), gofastcore.Limits{MaxTextBytes: limit}, 0)
	var f Files
	part, held, over := &gofastcore.Part{}, 0, 0
	for n := range files {
		id := strconv.Itoa(n)
		i, err := f.Read(ctx, id, func() ([]byte, error) {
			return drawing().font(1, -20, 0, 0, "Arial").text(0, 0, varied(n, letters), nil).bytes(), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if held += len(i.Text); i.Over {
			over++
		}
		if i.Over != (i.Text == "") || i.Left != 0 {
			t.Errorf("%d: over %v with %d bytes of text, %d left", n, i.Over, len(i.Text), i.Left)
		}
		b := gofastcore.Block{Kind: gofastcore.KindImage}
		note, ok := i.Place(nil, &b, id, picture.Cut{}, 0)
		if !ok {
			t.Fatalf("%d: no note", n)
		}
		part.Blocks = append(part.Blocks, b, note)
	}
	if held > limit || held < limit-2*letters || over == 0 || !room.HeldOver() {
		t.Errorf("%d bytes held of at most %d, %d let go", held, limit, over)
	}
	if (&Texts{}).Part(ctx, part) || !room.Spent() {
		t.Error("the part has all its text")
	}
	given := len(part.Blocks) - files
	if want := gofastcore.TextLimitMessage("the text of " + strconv.Itoa(files-given) + " drawings (WMF or EMF) is left out"); given == 0 || len(part.Warnings) != 1 || part.Warnings[0].Message != want {
		t.Errorf("%d notes, %v", given, part.Warnings)
	}
	for _, b := range part.Blocks {
		if b.Kind == gofastcore.KindNote && b.Text == "" {
			t.Error("an empty note is left")
		}
	}
	// One text let go is the end of them all.
	part = &gofastcore.Part{Blocks: []gofastcore.Block{{Kind: gofastcore.KindNote, Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NotePictureText, gofastcore.AttrPicture: "a"}},
		{Kind: gofastcore.KindNote, Text: "label", Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NotePictureText, gofastcore.AttrPicture: "b"}}}}
	if room.Reset(); (&Texts{}).Part(ctx, part) || len(part.Blocks) != 0 {
		t.Errorf("%d blocks after one that was let go", len(part.Blocks))
	}
}

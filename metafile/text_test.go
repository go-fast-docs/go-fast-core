package metafile

import (
	"context"
	"maps"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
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
		// With stated distances a space is put in from a fifth of the
		// height of the letters on.
		{"letters", emf(-20, 0).text(10, 10, "Am", []int{13, 17}).text(40, 10, "plitude", each(7, 10)).bytes(), "Amplitude"},
		{"kerned apart", emf(-20, 0).text(10, 10, "Am", []int{13, 17}).text(43, 10, "plitude", each(7, 10)).bytes(), "Amplitude"},
		{"words", emf(-20, 0).text(10, 10, "Noise", each(5, 10)).text(65, 10, "level", each(5, 10)).bytes(), "Noise level"},
		{"a space is there", emf(-20, 0).text(10, 10, "Noise ", each(6, 10)).text(70, 10, "level", each(5, 10)).bytes(), "Noise level"},
		{"blank run", emf(-20, 0).text(10, 10, "Noise", each(5, 10)).text(60, 10, " ", []int{5}).text(65, 10, "level", each(5, 10)).bytes(), "Noise level"},
		// Without them only where the gap is wider than the estimate can
		// be off.
		{"no distances, letters", wmf(-20).text(10, 10, "Ampli", nil).text(60, 10, "tude", nil).bytes(), "Amplitude"},
		{"no distances, words", wmf(-20).text(10, 10, "Noise", nil).text(74, 10, "level", nil).bytes(), "Noise level"},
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
		{"turned by the world", emf(-20, 0).rec(emrSetWorldTransform, []int{0, 0xBF800000, 0x3F800000, 0, 0, 0}).text(-70, 10, "up", each(2, 10)).text(-49, 10, "wards", each(5, 10)).bytes(), "upwards"},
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
	if got := read(t, "shared", data).Text; len(got) > len(data)+20000 {
		t.Errorf("%d bytes of text from a file of %d", len(got), len(data))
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
	ctx := context.Background()
	for _, id := range []string{"a", "b", "a", "c", "d"} {
		f.Read(ctx, id, func() []byte {
			return map[string][]byte{"a": plus(0), "b": short, "c": plus(1), "d": []byte("GIF89a")}[id]
		})
	}
	if got := gofastcore.UnreadContentMessage(f.Unread()); got != "1 damaged drawing (WMF or EMF), 1 drawing of EMF+ records" {
		t.Error(got)
	}
	if _, err := Read(ctx, []byte("GIF89a")); err != ErrFormat {
		t.Errorf("no metafile: %v", err)
	}
	if i := f.Read(ctx, "d", nil); i != nil {
		t.Errorf("no metafile: %+v", i)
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
			if n, ok := i.Note(b, id); ok {
				p.Blocks = append(p.Blocks, n)
			}
		}
		return p
	}
	one, two := part("a.wmf", show(1), show(2)), part("a.wmf", show(3))
	other := part("b.wmf", show(4))
	var texts Texts
	for _, p := range []*gofastcore.Part{one, two, other} {
		texts.Part(p)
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
	if n, _ := i.Note(stored, "a.wmf"); n.Attrs[gofastcore.AttrStored] != gofastcore.StoredMaster {
		t.Errorf("of a stored picture: %v", n.Attrs)
	}
	if _, ok := (&Info{}).Note(show(1), "a"); ok {
		t.Error("a note of no text")
	}
}

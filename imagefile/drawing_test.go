package imagefile

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// rectangleWMF is a WMF file that paints one rectangle.
func rectangleWMF() []byte {
	var b bytes.Buffer
	for _, v := range []uint16{
		0xCDD7, 0x9AC6, 0, 0, 0, 100, 50, 96, 0, 0, 0, // META_PLACEABLE
		1, 9, 0x300, 24, 0, 0, 7, 0, 0, // META_HEADER
		5, 0, 0x20C, 50, 100, // META_SETWINDOWEXT
		7, 0, 0x41B, 40, 90, 10, 10, // META_RECTANGLE
		3, 0, 0,
	} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	return b.Bytes()
}

func TestDrawings(t *testing.T) {
	wmf := rectangleWMF()
	document := func() *gofastcore.Document {
		one := gofastcore.Part{Blocks: []gofastcore.Block{block("a.wmf", wmf), block("a.wmf", nil), block("b.png", []byte("\x89PNG\r\n\x1a\n"))}}
		one.Blocks[0].Image.MIME, one.Blocks[1].Image.MIME, one.Blocks[2].Image.MIME = "image/wmf", "image/wmf", "image/png"
		child := &gofastcore.Document{Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block("a.wmf", wmf)}}}}
		return &gofastcore.Document{Parts: []gofastcore.Part{one}, Children: []*gofastcore.Document{child}}
	}

	d := document()
	new(Drawings).Document(d)
	b := d.Parts[0].Blocks
	if !bytes.HasPrefix(b[0].Image.Data, []byte("<svg ")) || b[0].Image.MIME != svgType || b[1].Image.MIME != svgType || b[0].Image.ID != "a.wmf" ||
		b[2].Image.MIME != "image/png" || d.Children[0].Parts[0].Blocks[0].Image.MIME != svgType {
		t.Errorf("in the document: %+v, %+v, %+v", b[0].Image, b[1].Image, b[2].Image)
	}

	// Saved, there is the drawing as SVG and the file as it is stored.
	for _, drawings := range []bool{true, false} {
		dir := t.TempDir()
		d = document()
		if err := newFolder(t, dir).Document(Options{Link: "p/", Drawings: drawings}).Save(d); err != nil {
			t.Fatal(err)
		}
		want := 2
		if drawings {
			want = 3
		}
		if n := len(files(t, dir)); n != want {
			t.Errorf("drawings %v: %d files", drawings, n)
		}
		for _, b := range d.Parts[0].Blocks[:2] {
			if svg := strings.HasSuffix(b.Image.Src, ".svg"); svg != drawings || svg != (b.Image.MIME == svgType) || drawings && !strings.HasPrefix(b.Image.Href, "p/") {
				t.Errorf("drawings %v: %+v", drawings, b.Image)
			}
		}
	}
}

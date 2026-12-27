// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package imagefile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

var png = []byte("\x89PNG\r\n\x1a\nthe rest of it")

func nameOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

func newFolder(t *testing.T, dir string) *Folder {
	t.Helper()
	f, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// files returns the names and contents of dir.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, e := range es {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		m[e.Name()] = string(b)
	}
	return m
}

func block(id string, data []byte) gofastcore.Block {
	return gofastcore.Block{Kind: gofastcore.KindImage, Image: &gofastcore.Image{ID: id, Data: data}}
}

func TestDocument(t *testing.T) {
	html := []byte("<html><script>")
	child := &gofastcore.Document{Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block("a", html), block("cid:x", nil), block("y", nil)}}}}
	d := &gofastcore.Document{Children: []*gofastcore.Document{nil, child}, Parts: []gofastcore.Part{
		{Blocks: []gofastcore.Block{block("../../CON", png), block("b", nil), {Kind: gofastcore.KindParagraph}, block("cid:x", png), block("y", png)}},
		{Blocks: []gofastcore.Block{block("../../CON", nil), block("", png)}}}}
	dir := filepath.Join(t.TempDir(), "mes images")
	f := newFolder(t, dir)
	if err := f.Document(Options{Link: "i/"}).Save(d); err != nil {
		t.Fatal(err)
	}
	want := "i/" + nameOf(png) + ".png"
	a, b, c := d.Parts[0].Blocks, d.Parts[1].Blocks, child.Parts[0].Blocks
	for _, im := range []*gofastcore.Image{a[0].Image, a[3].Image, a[4].Image, b[0].Image, b[1].Image, c[1].Image} {
		if im.Src != want || im.Data != nil {
			t.Errorf("%+v, want the address %s", im, want)
		}
	}
	// No bytes, and a name that means another picture in another document.
	if a[1].Image.Src != "" || c[2].Image.Src != "" {
		t.Errorf("addresses with no picture: %+v %+v", a[1].Image, c[2].Image)
	}
	if c[0].Image.Src != "i/"+nameOf(html)+".bin" {
		t.Errorf("a page that says it is a picture: %q", c[0].Image.Src)
	}
	if got := files(t, dir); len(got) != 2 || got[nameOf(png)+".png"] != string(png) {
		t.Errorf("files: %q", got)
	}
}

// Only wanted pictures are saved, the bytes of the others are let go, and
// one first shown where it is not wanted is saved where it is.
// A cid: address in an embedded document is that of a picture attached to
// the message it is in, however deep the document is (the HTML in the RTF
// body of an Outlook message), with its percent escapes or without. So is
// an ID made of a hash, as that of a picture whose address another has.
func TestDocumentAttached(t *testing.T) {
	doc := func(children []*gofastcore.Document, blocks ...gofastcore.Block) *gofastcore.Document {
		return &gofastcore.Document{Parts: []gofastcore.Part{{Blocks: blocks}}, Children: children}
	}
	gif := []byte("GIF89a")
	html := doc(nil, block("CID:a%20b@x", nil), block("cid:a b@x", nil), block("cid:c@x", nil), block("a b@x", nil), block("cid:%zz", nil), block("sha256-12-r90", nil), block("sha256:34", nil), block("sha256-56", nil))
	// A message within the message: its own picture comes first.
	inner := doc([]*gofastcore.Document{doc(nil, block("cid:a b@x", nil))}, block("cid:a b@x", gif))
	d := doc([]*gofastcore.Document{doc([]*gofastcore.Document{html}), inner}, block("cid:a b@x", png), block("sha256-12-r90", png), block("sha256:34", gif))
	if err := newFolder(t, t.TempDir()).Document(Options{}).Save(d); err != nil {
		t.Fatal(err)
	}
	saved := nameOf(png) + ".png"
	for i, want := range []string{saved, saved, "", "", "", saved, nameOf(gif) + ".gif", ""} {
		if im := html.Parts[0].Blocks[i].Image; im.Src != want {
			t.Errorf("%s: %q, want %q", im.ID, im.Src, want)
		}
	}
	if im := inner.Children[0].Parts[0].Blocks[0].Image; im.Src != nameOf(gif)+".gif" {
		t.Errorf("the message within: %q", im.Src)
	}
}

// The ID of a picture says which have the same bytes and nothing else: it
// is no name of a file, and what looks like an extension is none.
func TestDocumentIDs(t *testing.T) {
	gif := []byte("GIF89a")
	d := &gofastcore.Document{Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{
		block("media/image5.jpeg", png), block("media/image5.jpeg-r90", gif), block("media/image5.jpeg-r90", nil), block("obj-12-m180", png), block("media/image5.jpeg", nil)}}}}
	if err := newFolder(t, t.TempDir()).Document(Options{}).Save(d); err != nil {
		t.Fatal(err)
	}
	p, g := nameOf(png)+".png", nameOf(gif)+".gif"
	for i, want := range []string{p, g, g, p, p} {
		if im := d.Parts[0].Blocks[i].Image; im.Src != want {
			t.Errorf("%s: %q, want %q", im.ID, im.Src, want)
		}
	}
}

func TestDocumentWant(t *testing.T) {
	header := block("logo", png)
	header.Kind = gofastcore.KindHeader
	child := &gofastcore.Document{Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block("c", []byte("GIF89a"))}}}}
	d := &gofastcore.Document{Children: []*gofastcore.Document{child},
		Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{header, block("logo", nil)}}}}
	dir := t.TempDir()
	o := Options{NoChildren: true, Want: func(_ *gofastcore.Part, b *gofastcore.Block) bool { return b.Kind == gofastcore.KindImage }}
	if err := newFolder(t, dir).Document(o).Save(d); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); len(got) != 1 || d.Parts[0].Blocks[1].Image.Src != nameOf(png)+".png" {
		t.Errorf("files %q, %+v", got, d.Parts[0].Blocks[1].Image)
	}
	if im := child.Parts[0].Blocks[0].Image; im.Data != nil || im.Src != "" {
		t.Errorf("a child's picture that is not wanted: %+v", im)
	}
}

// What is in the folder stays as it is, whatever has the picture's name.
func TestNothingIsReplaced(t *testing.T) {
	name := nameOf(png)
	dir := t.TempDir()
	mine := map[string]string{name + ".png": "edited by hand", name + "-2.png": string(png[:10]), "notes.txt": "x"}
	for n, s := range mine {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, name+"-3.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := newFolder(t, dir).Save(png)
		if err != nil || got != name+"-4.png" {
			t.Fatalf("saved as %q, %v", got, err)
		}
	}
	mine[name+"-4.png"], mine[name+"-3.png"] = string(png), ""
	if got := files(t, dir); fmt.Sprint(got) != fmt.Sprint(mine) {
		t.Errorf("the folder has %q, want %q", got, mine)
	}
	// A picture that is there is used, not written again.
	p := filepath.Join(dir, name+"-4.png")
	os.Chmod(p, 0o400)
	before, _ := os.Stat(p)
	newFolder(t, dir).Save(png)
	if after, _ := os.Stat(p); !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Error("the picture's file was written again")
	}
	os.Chmod(p, 0o600)
}

// Links in the folder, and a folder that is one, are followed and never
// written through.
func TestSymbolicLinks(t *testing.T) {
	root := t.TempDir()
	real, dir, other := filepath.Join(root, "real"), filepath.Join(root, "images"), filepath.Join(root, "other.txt")
	if err := os.Mkdir(real, 0o777); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(other, []byte("mine"), 0o666)
	if err := os.Symlink(real, dir); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	name := nameOf(png)
	os.Symlink(other, filepath.Join(dir, name+".png"))
	os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(dir, name+"-2.png"))
	if got, err := newFolder(t, dir).Save(png); err != nil || got != name+"-3.png" {
		t.Errorf("saved as %q, %v", got, err)
	}
	if b, _ := os.ReadFile(other); string(b) != "mine" {
		t.Errorf("the file a link leads to was written: %q", b)
	}
	if _, err := os.Lstat(filepath.Join(root, "nowhere")); err == nil {
		t.Error("a file was made where a link leads")
	}
	if files(t, real)[name+"-3.png"] != string(png) {
		t.Error("the picture is not in the directory the folder's link leads to")
	}
	// A folder that is a link to nothing, or a file, is an error.
	lost := filepath.Join(root, "lost")
	os.Symlink(filepath.Join(root, "gone"), lost)
	if f, err := New(lost); err == nil {
		if _, err = f.Save(png); err == nil {
			t.Error("a picture was saved to a link to nothing")
		}
	}
	if _, err := New(other); err == nil {
		t.Error("a file was taken for the folder")
	}
}

// Several runs into one folder, each with several workers, leave each
// picture once, whole, and nothing else; with hard links and without.
func TestRunsAtOnce(t *testing.T) {
	pics := make([][]byte, 20)
	for i := range pics {
		pics[i] = append(bytes.Clone(png), bytes.Repeat([]byte{byte(i)}, 100<<10)...)
	}
	for _, hard := range []bool{true, false} {
		if !hard {
			link = func(string, string) error { return errors.ErrUnsupported }
			defer func() { link = os.Link }()
		}
		dir := filepath.Join(t.TempDir(), "a", "b")
		var wg sync.WaitGroup
		for range 4 {
			f := newFolder(t, dir)
			for range 4 {
				wg.Go(func() {
					for _, p := range pics {
						if got, err := f.Save(p); err != nil || hard && got != nameOf(p)+".png" {
							t.Errorf("hard links %v: %q, %v", hard, got, err)
						}
					}
				})
			}
		}
		wg.Wait()
		got := files(t, dir)
		for _, p := range pics {
			if got[nameOf(p)+".png"] != string(p) {
				t.Errorf("hard links %v: a picture is missing or cut", hard)
			}
		}
		if len(got) != len(pics) {
			t.Errorf("hard links %v: %d files for %d pictures", hard, len(got), len(pics))
		}
	}
}

// A picture that cannot be written leaves nothing behind.
func TestCannotWrite(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a directory's mode does not keep this user out")
	}
	dir := t.TempDir()
	f := newFolder(t, dir)
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	d := &gofastcore.Document{Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block("a", png)}}}}
	if err := f.Document(Options{}).Save(d); err == nil || d.Parts[0].Blocks[0].Image.Src != "" {
		t.Errorf("error %v, address %q", err, d.Parts[0].Blocks[0].Image.Src)
	}
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("left behind: %q", got)
	}
}

// The address of a folder, as Windows and the other systems write paths.
func TestAddress(t *testing.T) {
	for _, c := range []struct{ volume, path, want string }{
		{"", ".", ""},
		{"", "images", "images/"},
		{"", "../mes images/é(1)&#", "../mes%20images/%C3%A9%281%29&%23/"},
		{"", "a:b/c", "./a:b/c/"},
		{"", `a\b`, "a%5Cb/"},
		{"", "/srv/pics", "/srv/pics/"},
		{"", "/", "/"},
		{"C:", "/pics/x y", "file:///C:/pics/x%20y/"},
		{"C:", "/", "file:///C:/"},
		{"//server/my share", "/pics", "file://server/my%20share/pics/"},
		{"", "con/nul.images", "con/nul.images/"},
	} {
		if got := address(c.volume, c.path); got != c.want {
			t.Errorf("%q %q: %q, want %q", c.volume, c.path, got, c.want)
		}
	}
	root := t.TempDir()
	f := newFolder(t, filepath.Join(root, "out", "images"))
	for from, want := range map[string]string{"out": "images/", filepath.Join("out", "a", "b"): "../../images/", filepath.Join("out", "images"): "", "x": "../out/images/"} {
		if got, err := f.Link(filepath.Join(root, from)); err != nil || got != want {
			t.Errorf("from %s: %q, %v, want %q", from, got, err, want)
		}
	}
}

// A name is one every system can make, whatever the bytes are: no name of
// a Windows device, no capitals, 37 characters at most before a "-2".
func TestNames(t *testing.T) {
	exts := map[string]string{
		"\x89PNG\r\n\x1a\n": ".png", "\xff\xd8\xff\xe0": ".jpg", "GIF87a": ".gif", "RIFF\x00\x00\x00\x00WEBP": ".webp",
		"II*\x00": ".tif", "\x00\x00\x00\x0cjP  \r\n\x87\n": ".jp2", "\xd7\xcd\xc6\x9a": ".wmf", "%PDF-1.4": ".pdf",
		"\ufeff<?xml version='1.0'?><!DOCTYPE svg [<!ENTITY a 'b'>]><!-- x --><svg xmlns='y'>": ".svg",
		"<s:svg>": ".svg", "<svg/>": ".svg", "<svg\n a='b'>": ".svg", "<svg-icon>": ".bin", "svg": ".bin", "<html><svg>": ".bin", "<!-- <svg> -->": ".bin", "": ".bin", "MZ": ".bin",
	}
	for data, ext := range exts {
		if got := extension([]byte(data)); got != ext {
			t.Errorf("%.12q: %s, want %s", data, got, ext)
		}
	}
	// A path longer than the 260 characters of old Windows programs.
	dir := t.TempDir()
	for len(dir) < 300 {
		dir = filepath.Join(dir, strings.Repeat("d", 60))
	}
	name, err := newFolder(t, dir).Save(png)
	if err != nil {
		t.Fatal(err)
	}
	if len(name) > 37 || strings.ToLower(name) != name || strings.Trim(name, "0123456789abcdefpng.") != "" {
		t.Errorf("name %q", name)
	}
	if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(b, png) {
		t.Errorf("read back: %v", err)
	}
}

func TestFlags(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "r.x", "rapport.md")
	taken := filepath.Join(root, "taken")
	os.WriteFile(taken, nil, 0o666)
	for _, c := range []struct {
		args string
		out  Target
		mode gofastcore.ImageMode
		link string // the address's beginning, "-" for no Saver
		err  string
	}{
		{"", Target{Format: "json"}, gofastcore.ImagesMeta, "-", ""},
		{"-images data", Target{Format: "json"}, gofastcore.ImagesData, "-", ""},
		{"-images none", Target{Format: "text"}, gofastcore.ImagesNone, "-", ""},
		{"-images files", Target{Format: "markdown", File: file}, gofastcore.ImagesData, "rapport.images/", ""},
		{"-images files", Target{Format: "json", Dir: root}, gofastcore.ImagesData, "../images/", ""},
		{"-images-dir p/q", Target{Format: "json"}, gofastcore.ImagesData, "p/q/", ""},
		{"-images files", Target{Format: "json"}, 0, "", "say where with -images-dir"},
		{"-images files", Target{Format: "text", File: file}, 0, "", "text shows no pictures"},
		{"-images data -images-dir p", Target{Format: "json"}, 0, "", "not data"},
		{"-images some", Target{Format: "json"}, 0, "", "unknown value"},
		{"-images-dir " + taken, Target{Format: "json"}, 0, "", "not a directory"},
	} {
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		f, render := AddFlags(fs, ""), gofastcore.AddRenderFlags(fs)
		if err := fs.Parse(strings.Fields(c.args)); err != nil {
			t.Fatal(err)
		}
		mode, s, err := f.Output(c.out, render)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s %+v: error %v, want %q", c.args, c.out, err, c.err)
			}
			continue
		}
		if err != nil || mode != c.mode || (s == nil) != (c.link == "-") {
			t.Errorf("%s %+v: mode %d, saver %v, %v", c.args, c.out, mode, s != nil, err)
			continue
		}
		if s == nil {
			if err := s.Save(nil, ""); err != nil {
				t.Error(err)
			}
			continue
		}
		p, err := s.Document(filepath.Join(root, "sub", "a.json"))
		if err != nil || p.o.Link != c.link {
			t.Errorf("%s %+v: %q, %v, want %q", c.args, c.out, p.o.Link, err, c.link)
		}
	}
	if len(files(t, root)) != 1 {
		t.Error("a folder was made with no picture to put in it")
	}
}

// The pictures beside a page are linked to from where the document is
// written; no other address is looked for, and none is left as a link to
// nothing.
func TestBeside(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "le site")
	if err := os.MkdirAll(filepath.Join(site, "img", "dir.png"), 0o777); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hors.png", "le site/a.png", "le site/img/b c#1.png"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), png, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ id, want string }{
		{"a.png", "a.png"}, {"./a.png?v=2#x", "a.png"}, {"img/../a.png", "a.png"},
		{"img/b%20c%231.png", "img/b%20c%231.png"}, {"img/b c%231.png", "img/b%20c%231.png"},
		{"", ""}, {"#x", ""}, {"gone.png", ""}, {"img", ""}, {"img/dir.png", ""}, {"a.png%zz", ""},
		{"../hors.png", ""}, {"%2e%2e/hors.png", ""}, {"..%2Fhors.png", ""}, {"img/../../hors.png", ""}, {"..\\hors.png", ""},
		{"../le%20site/a.png", ""}, {"/a.png", ""}, {"//a.png", ""}, {"file:a.png", ""}, {filepath.ToSlash(filepath.Join(site, "a.png")), ""},
		{"http://example.org/a.png", ""}, {"a.png\x00", ""},
	} {
		for _, to := range []struct{ dir, link string }{{site, ""}, {filepath.Join(root, "md"), "../le%20site/"}} {
			d := &gofastcore.Document{Source: gofastcore.Source{Format: "html"}, Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block(c.id, nil), {Kind: gofastcore.KindParagraph}, block(c.id, nil)}}}}
			if err := Beside(d, filepath.Join(site, "page.html"), to.dir); err != nil {
				t.Fatal(err)
			}
			want := c.want
			if want != "" {
				want = to.link + want
			}
			for _, i := range []int{0, 2} {
				if im := d.Parts[0].Blocks[i].Image; im.Src != want || im.ID != c.id {
					t.Errorf("%q to %s: %q, want %q", c.id, to.dir, im.Src, want)
				}
			}
		}
	}
	// One the file holds, one that has an address, and one of a document in it.
	held, saved, child := block("a.png", nil), block("a.png", nil), block("a.png", nil)
	held.Image.MIME, saved.Image.Src = "image/png", "images/x.png"
	d := &gofastcore.Document{Source: gofastcore.Source{Format: "html"}, Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{held, saved}}},
		Children: []*gofastcore.Document{{Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{child}}}}}}
	if err := Beside(d, filepath.Join(site, "page.html"), site); err != nil {
		t.Fatal(err)
	}
	// The ID of another format's picture is no address.
	docx := &gofastcore.Document{Source: gofastcore.Source{Format: "docx"}, Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block("a.png", nil)}}}}
	if err := Beside(docx, filepath.Join(site, "a.docx"), site); err != nil || docx.Parts[0].Blocks[0].Image.Src != "" {
		t.Errorf("docx: %q, %v", docx.Parts[0].Blocks[0].Image.Src, err)
	}
	if held.Image.Src != "" || saved.Image.Src != "images/x.png" || child.Image.Src != "" {
		t.Errorf("%q, %q, %q", held.Image.Src, saved.Image.Src, child.Image.Src)
	}
}

// From the working directory, for a document written to no file.
func TestBesideWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("p", 0o777); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.png", "p/a.png"} {
		if err := os.WriteFile(name, png, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for page, want := range map[string]string{"page.html": "a.png", filepath.Join("p", "page.html"): "p/a.png"} {
		d := &gofastcore.Document{Source: gofastcore.Source{Format: "html"}, Parts: []gofastcore.Part{{Blocks: []gofastcore.Block{block("a.png", nil)}}}}
		if err := Beside(d, page, ""); err != nil || d.Parts[0].Blocks[0].Image.Src != want {
			t.Errorf("%s: %q, %v", page, d.Parts[0].Blocks[0].Image.Src, err)
		}
	}
}

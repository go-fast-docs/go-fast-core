// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"bufio"
	"bytes"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HTMLRenderer renders a document as HTML a part at a time, as WriteHTML
// renders it whole, with the same bytes. NewHTMLRenderer opens it on a
// writer. It is a PartWriter.
//
// What it writes, and leaves out, is what the Renderer writes as Markdown
// with the same options. Each part is a <section> with its kind and number
// as data attributes. A block that continues one of an earlier part stays
// in the element of that one, in the section of the earlier part, after a
// mark that says which part it is from.
//
// A HTMLRenderer keeps the names of the places it has written, and the
// bytes of the pictures it may have to write again, up to 64 MiB of them.
type HTMLRenderer struct {
	w     sink
	buf   *bufio.Writer
	opts  RenderOptions
	state writerState

	pick Renderer // chooses the blocks (skip)
	cur  *Part
	// sheet has the name of the sheet being written until its first
	// block is.
	sheet sheetName
	seq   int // of the part being written, counted over the document
	in    int // the seq of the section open, 0 for none
	// due are the parts not written yet: each gets its section when a block
	// of it, or of a later part, is written that does not continue the one
	// before. The seq of due[i] is dueFrom + i.
	due     []partHead
	dueFrom int

	prev     Kind   // the last block written; KindInvalid after a boundary
	cols     int    // columns of the last table written
	leaf     string // what ends the last block's element, left open for one that continues it
	lists    []htmlList
	quotes   int
	held     []heldHTML
	flushing bool
	ids      map[string]bool
	root     string // before the IDs of the document's places
	prefix   string // before those of the document or child being written
	nchild   int
	pictures map[string][]byte
	kept     int // bytes in pictures
	again    int // bytes of pictures written again
}

// partHead is what is written of a part itself.
type partHead struct {
	kind          PartKind
	number        int
	name, path    string
	display       Display
	width, height float64
	stored        bool
	quiet         bool // nothing says that it is there: a stored part of which nothing is wanted
}

type heldHTML struct {
	b      Block
	part   Part
	seq    int
	stored bool
}

// htmlList is a list open: that of the items at one level.
type htmlList struct {
	level int
	tag   string // ul, ol
	style byte   // the type of an ol: 1, a, A, i, I; 'm' for a ul whose items show their own markers
	next  int    // the number of the next item of an ol
}

// The pictures an HTMLRenderer keeps, and writes again, at most.
const maxHTMLPictures = 64 << 20

// htmlPolicy lets a page load the pictures beside it and those inside it,
// and nothing else: no script, no frame, nothing of another host.
const htmlPolicy = "default-src 'none'; img-src 'self' file: data:; style-src 'unsafe-inline'"

const htmlStyle = `body{max-width:60em;margin:1em auto;padding:0 1em;line-height:1.4}` +
	`table{border-collapse:collapse;margin:1em 0}td,th{border:1px solid #999;padding:.2em .5em;vertical-align:top}` +
	`img{max-width:100%;height:auto}figure{margin:1em 0}pre{overflow-x:auto}` +
	`figure.no-picture::before{content:"[picture]";color:#666}` +
	`ul.marked{list-style:none}.part-marker,.caption{color:#555}` +
	`aside{margin:1em 0;padding-left:1em;border-left:3px solid #ccc}`

// HTML renders the document (not its children) as a page of HTML with
// default options.
func (d *Document) HTML() string {
	var sb strings.Builder
	sb.Grow(d.sizeHint(true) + 1024)
	d.WriteHTML(&sb, nil)
	return sb.String()
}

// WriteHTML renders the document to w as HTML: a whole page, or with
// RenderOptions.Fragment the elements to put into one.
//
// All text is escaped, and nothing of the source is passed on as markup.
// A link is written where its address is http, https, mailto or tel, or has
// no scheme; the text of any other stands without it. The page runs
// no script and loads nothing from another host: a picture that is on the
// web is a link to it. A picture with an address of its own (Image.Src) is
// shown from there, one with its data and no address from the page itself;
// one of a type that browsers do not show (TIFF, JPEG 2000, WMF) is a link.
//
// Bold, italic, underlined, struck out, code, super- and subscript are
// elements unless RenderOptions.NoEmphasis is set. The places that the
// source names (Location.Anchor, Span.Anchor) are IDs, and links within the
// document lead to them. With LocMarkers each block says where it is in the
// source in data attributes: data-page, data-bbox and the other fields of
// Location under their JSON names, with "-" for "_".
func (d *Document) WriteHTML(w io.Writer, opts *RenderOptions) error {
	return NewHTMLRenderer(w, d, opts).whole(d)
}

// whole writes all of d, and ends it.
func (r *HTMLRenderer) whole(d *Document) error {
	for i := range d.Parts {
		r.part(&d.Parts[i])
	}
	r.state = inChildren
	r.children(d.Children)
	return r.Close()
}

// NewHTMLRenderer returns an HTMLRenderer that writes a document to w as
// HTML, as WriteHTML writes it, with the given options (nil: the
// defaults). Of head it takes the fields before the parts, Source and
// Metadata; head may be nil.
func NewHTMLRenderer(w io.Writer, head *Document, opts *RenderOptions) *HTMLRenderer {
	r := newHTMLRenderer(w, opts)
	if head == nil {
		head = &Document{}
	}
	if !r.opts.Fragment {
		title := head.Metadata.Title
		if title == "" {
			title = head.Source.Name
		}
		writeHTMLHead(r, title, &head.Metadata)
		r.origin(head)
	} else {
		r.article(head)
	}
	return r
}

func newHTMLRenderer(w io.Writer, opts *RenderOptions) *HTMLRenderer {
	r := &HTMLRenderer{dueFrom: 1, ids: map[string]bool{}, pictures: map[string][]byte{}}
	switch s := w.(type) {
	case *strings.Builder:
		r.w = s
	case *bytes.Buffer:
		r.w = s
	default:
		r.buf = bufio.NewWriter(w)
		r.w = r.buf
	}
	if opts != nil {
		r.opts = *opts
	}
	r.pick = Renderer{opts: r.opts, md: true}
	return r
}

// article begins the element of a document in a page that is not its own.
func (r *HTMLRenderer) article(d *Document) {
	r.w.WriteString(`<article class="document"`)
	if d.Metadata.Language != "" {
		r.attr("lang", d.Metadata.Language)
	}
	if d.Source.Name != "" {
		r.attr("data-name", d.Source.Name)
	}
	r.w.WriteString(">\n")
	r.origin(d)
}

// writeHTMLHead writes the page up to where its content begins.
func writeHTMLHead(r *HTMLRenderer, title string, m *Metadata) {
	w := r.w
	w.WriteString("<!DOCTYPE html>\n<html")
	if m.Language != "" {
		r.attr("lang", m.Language)
	}
	w.WriteString(">\n<head>\n<meta charset=\"utf-8\">\n<meta http-equiv=\"Content-Security-Policy\" content=\"" + htmlPolicy + "\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width\">\n<title>")
	if title == "" {
		title = "Document" // a page must have one
	}
	r.text(oneLine(title))
	w.WriteString("</title>\n")
	meta := func(name, value string) {
		if value != "" {
			w.WriteString("<meta name=\"" + name + "\"")
			r.attr("content", value)
			w.WriteString(">\n")
		}
	}
	for _, a := range m.Authors {
		meta("author", a)
	}
	meta("description", m.Subject)
	meta("keywords", strings.Join(m.Keywords, ", "))
	w.WriteString("<style>" + htmlStyle + "</style>\n</head>\n<body>\n")
}

// origin writes the line that names a child written as a document of its
// own (Separate).
func (r *HTMLRenderer) origin(d *Document) {
	if o := d.Source.Origin; o != nil && o.Path != "" {
		r.marker(childLabel(d, o.Path, o.Parent))
	}
}

func (r *HTMLRenderer) marker(label string) {
	r.w.WriteString(`<p class="part-marker">`)
	r.text(label)
	r.w.WriteString("</p>\n")
}

// WritePart writes the next part of the document.
func (r *HTMLRenderer) WritePart(p *Part) error {
	if err := r.state.enter(inParts); err != nil {
		return err
	}
	r.part(p)
	return r.flush()
}

// WriteChildren writes children of the document, after its parts, where
// RenderOptions.Children asks for them: each in an <article> with its name,
// numbered on from the children written before.
func (r *HTMLRenderer) WriteChildren(children []*Document) error {
	if err := r.state.enter(inChildren); err != nil {
		return err
	}
	r.state = inChildren
	r.children(children)
	return r.flush()
}

// WriteWarnings writes nothing, as that of a Renderer.
func (r *HTMLRenderer) WriteWarnings(warnings []Warning) error {
	if err := r.state.enter(inWarnings); err != nil {
		return err
	}
	r.state = inWarnings
	return nil
}

// Close ends the page. It does not close the writer.
func (r *HTMLRenderer) Close() error {
	if err := r.state.enter(closed); err != nil {
		return err
	}
	r.state = closed
	r.endParts()
	if r.opts.Fragment {
		r.w.WriteString("</article>\n")
	} else {
		r.w.WriteString("</body>\n</html>\n")
	}
	return r.flush()
}

func (r *HTMLRenderer) flush() error {
	if r.buf == nil {
		return nil
	}
	return r.buf.Flush()
}

func (r *HTMLRenderer) children(cs []*Document) {
	r.endParts()
	for _, c := range cs {
		r.nchild++
		if r.opts.Children && c != nil {
			r.child(c, strconv.Itoa(r.nchild), 1)
		}
	}
}

// child writes an embedded document, at path among the children. Its
// places have IDs of their own, and its pictures are none of the parent's.
func (r *HTMLRenderer) child(d *Document, path string, depth int) {
	prefix, pictures := r.prefix, r.pictures
	r.prefix, r.pictures = r.root+"child-"+path+"/", map[string][]byte{}
	r.w.WriteString(`<article class="child"`)
	r.attr("id", r.root+"child-"+path)
	r.attr("data-child", path)
	if d.Metadata.Language != "" {
		r.attr("lang", d.Metadata.Language)
	}
	r.w.WriteString(">\n")
	r.marker(childLabel(d, path, ""))
	r.sheet = sheetName{}
	for i := range d.Parts {
		r.part(&d.Parts[i])
	}
	r.endParts()
	if depth < maxRenderDepth {
		for i, c := range d.Children {
			if c != nil {
				r.child(c, path+"."+strconv.Itoa(i+1), depth+1)
			}
		}
	}
	r.w.WriteString("</article>\n")
	r.prefix, r.pictures = prefix, pictures
}

func (r *HTMLRenderer) part(p *Part) {
	r.seq++
	h := partHead{kind: p.Kind, number: p.Number, name: p.Name, path: p.Path, display: p.Display, width: p.Width, height: p.Height}
	h.stored = p.Kind == PartStored
	h.quiet = h.stored || p.Display&r.opts.ExcludeDisplay != 0
	r.due = append(r.due, h)
	if p.Display&r.opts.ExcludeDisplay != 0 {
		return
	}
	r.cur, r.pick.inStored = p, h.stored
	r.sheet.start(p)
	for i := range p.Blocks {
		r.block(&p.Blocks[i])
	}
	r.cur, r.pick.inStored = nil, false
}

// section opens the section of the part seq, after those of the parts
// before it that have nothing to write.
func (r *HTMLRenderer) section(seq int) {
	if r.in == seq {
		return
	}
	r.endSection()
	n := 0
	for ; n < len(r.due) && r.dueFrom+n <= seq; n++ {
		h := &r.due[n]
		if r.dueFrom+n == seq {
			r.openSection(h)
			r.in = seq
		} else if !h.quiet {
			r.openSection(h)
			r.w.WriteString("</section>\n")
		}
	}
	r.dueFrom += n
	r.due = append(r.due[:0], r.due[n:]...)
}

func (r *HTMLRenderer) openSection(h *partHead) {
	r.w.WriteString("<section")
	r.id(r.partID(h.kind, h.number, h.path))
	r.partAttrs(h)
	r.w.WriteString(">\n")
	if r.opts.PartMarkers {
		label := h.kind.String() + " " + strconv.Itoa(h.number)
		if h.name != "" {
			label += ": " + oneLine(h.name)
		}
		r.marker(label)
	}
}

func (r *HTMLRenderer) partAttrs(h *partHead) {
	r.attr("data-part", h.kind.String()+" "+strconv.Itoa(h.number))
	if h.name != "" {
		r.attr("data-name", h.name)
	}
	if h.path != "" {
		r.attr("data-path", h.path)
	}
	if r.opts.LocMarkers && h.width > 0 && h.height > 0 {
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
		r.attr("data-size", f(h.width)+","+f(h.height)) // the space of data-bbox
	}
	r.display(h.display)
}

// partID is the ID of a part: its path where it has one, which links in the
// document go by, else its kind and number.
func (r *HTMLRenderer) partID(kind PartKind, number int, path string) string {
	if path != "" {
		return path
	}
	return kind.String() + "-" + strconv.Itoa(number)
}

func (r *HTMLRenderer) endSection() {
	r.endBlocks()
	if r.in != 0 {
		r.w.WriteString("</section>\n")
		r.in = 0
	}
}

// endParts ends the parts written so far: what follows continues none.
func (r *HTMLRenderer) endParts() {
	r.flushHeld()
	if n := r.dueFrom + len(r.due) - 1; n >= r.dueFrom {
		// Those left have nothing to write, or are in the section open.
		r.endSection()
		for i := range r.due {
			if h := &r.due[i]; !h.quiet {
				r.openSection(h)
				r.w.WriteString("</section>\n")
			}
		}
		r.dueFrom, r.due = n+1, r.due[:0]
	}
	r.endSection()
	r.prev = KindInvalid
}

// endLeaf ends the element of the last block.
func (r *HTMLRenderer) endLeaf() {
	r.w.WriteString(r.leaf)
	r.leaf = ""
}

// endBlocks ends all elements open in the section.
func (r *HTMLRenderer) endBlocks() {
	r.endLeaf()
	r.endLists(0)
	r.endQuotes(0)
}

// block writes b, or holds it back if it is a footnote: see
// Renderer.block, whose steps these are.
func (r *HTMLRenderer) block(b *Block) {
	exclude := r.opts.ExcludeDisplay
	shown := b
	if b.Display&exclude != 0 {
		if b.DisplayWhole()&exclude != 0 {
			return
		}
		c := *b
		if b.Table != nil {
			c.Table = b.Table.displayed(exclude)
		} else if c.Text = b.DisplayedText(exclude); c.Text == "" && b.Kind != KindImage && b.Kind != KindThematicBreak {
			return
		}
		shown = &c
	}
	if r.pick.skip(shown) {
		return
	}
	if !r.flushing {
		if h, ok := r.sheet.heading(b); ok {
			r.block(&h)
		}
	}
	if b.Kind == KindFootnote && !r.flushing && (len(r.held) > 0 || r.prev != KindInvalid && r.prev != KindFootnote) {
		h := heldHTML{b: *b, part: *r.cur, seq: r.seq, stored: r.pick.inStored}
		h.part.Blocks, h.part.Warnings = nil, nil
		r.held = append(r.held, h)
		return
	}
	table := b.Kind == KindTable
	joined := b.Continued && b.Kind == r.prev && (joinable(b.Kind) || table && len(shown.Table.Rows[0]) == r.cols)
	if !joined {
		r.flushHeld()
		r.section(r.seq)
	}
	switch {
	case table:
		r.table(b, shown.Table, joined)
	case joined:
		r.w.WriteByte('\n')
		if i := r.seq - r.dueFrom; r.in != r.seq && i >= 0 && i < len(r.due) {
			// What is from here on is of a later part.
			r.due[i].quiet = true
			r.w.WriteString("<span")
			r.id(r.partID(r.cur.Kind, r.cur.Number, r.cur.Path))
			r.partAttrs(&r.due[i])
			r.w.WriteString("></span>")
		}
		if r.opts.LocMarkers && b.Loc != (Location{}) {
			r.w.WriteString("<span")
			r.loc(&b.Loc)
			r.w.WriteString("></span>")
		}
		r.inline(b)
	default:
		r.open(b)
	}
	r.prev = b.Kind
	if table {
		r.cols = len(shown.Table.Rows[0])
	}
}

func (r *HTMLRenderer) flushHeld() {
	if len(r.held) == 0 {
		return
	}
	held, stored, cur, seq := r.held, r.pick.inStored, r.cur, r.seq
	r.held, r.flushing = nil, true
	for i := range held {
		h := &held[i]
		r.cur, r.seq, r.pick.inStored = &h.part, max(h.seq, r.in), h.stored
		r.block(&h.b)
	}
	r.cur, r.seq, r.pick.inStored, r.flushing = cur, seq, stored, false
	clear(held)
	r.held = held[:0]
}

// open writes a block that continues none. The element of one that
// another may continue is left open.
func (r *HTMLRenderer) open(b *Block) {
	w := r.w
	r.endLeaf()
	if b.Kind != KindListItem {
		r.endLists(0)
	}
	if b.Kind != KindQuote {
		r.endQuotes(0)
	}
	// start writes the start of an element with what is said of the block.
	start := func(tag, class string) {
		w.WriteString("<" + tag)
		if class != "" {
			w.WriteString(` class="` + class + `"`)
		}
		r.attrs(b)
		w.WriteByte('>')
	}
	label := func() {
		if b.Marker != "" {
			r.text(oneLine(b.Marker))
			if b.Text != "" {
				w.WriteByte(' ')
			}
		}
	}
	switch b.Kind {
	case KindHeading:
		tag := "h" + strconv.Itoa(min(max(int(b.Level), 1), 6))
		w.WriteString("<" + tag)
		if n, err := strconv.Atoi(b.Attrs[AttrLevel]); err == nil && n > 6 {
			r.attr("aria-level", strconv.Itoa(n))
		}
		r.attrs(b)
		w.WriteByte('>')
		label()
		r.inline(b)
		w.WriteString("</" + tag + ">\n")

	case KindListItem:
		r.listItem(b)
		r.inline(b)

	case KindQuote:
		r.endQuotes(max(int(b.Level), 1))
		for r.quotes < max(int(b.Level), 1) {
			w.WriteString("<blockquote>\n")
			r.quotes++
		}
		start("p", "")
		label()
		r.inline(b)
		r.leaf = "</p>\n"

	case KindCode:
		w.WriteString("<pre")
		r.attrs(b)
		w.WriteString("><code")
		if b.Language != "" {
			r.attr("class", "language-"+strings.Join(strings.Fields(b.Language), "-"))
		}
		w.WriteByte('>')
		if strings.HasPrefix(b.Text, "\n") {
			w.WriteByte('\n') // the first is not part of the text in HTML
		}
		r.text(b.Text)
		w.WriteString("</code></pre>\n")

	case KindImage:
		r.image(b)

	case KindFootnote:
		w.WriteString(`<aside role="doc-footnote"`)
		r.attrs(b)
		w.WriteString("><p>")
		if b.Marker != "" {
			w.WriteString("<sup>")
			r.text(oneLine(b.Marker))
			w.WriteString("</sup> ")
		}
		r.inline(b)
		r.leaf = "</p></aside>\n"

	case KindThematicBreak:
		start("hr", "")
		w.WriteByte('\n')

	case KindFormula:
		w.WriteString(`<p class="formula"`)
		r.attrs(b)
		if n := b.Attrs[AttrNotation]; n != "" {
			r.attr("data-notation", n)
		}
		w.WriteString("><code>")
		r.text(b.Text)
		w.WriteString("</code>")
		if b.Marker != "" {
			w.WriteByte(' ')
			r.text(oneLine(b.Marker))
		}
		w.WriteString("</p>\n")

	case KindNote:
		w.WriteString(`<aside class="note"`)
		for _, a := range [...][2]string{{"data-type", AttrNoteType}, {"data-author", AttrAuthor}, {"data-date", AttrDate}, {"data-field", AttrField}} {
			if v := b.Attrs[a[1]]; v != "" {
				r.attr(a[0], v)
			}
		}
		r.attrs(b)
		w.WriteString("><p>")
		label()
		if b.Attrs[AttrNoteType] == NoteDeletion {
			w.WriteString("<del>")
			r.leaf = "</del>"
		}
		r.inline(b)
		r.leaf += "</p></aside>\n"

	case KindHeader, KindFooter:
		tag := "header"
		if b.Kind == KindFooter {
			tag = "footer"
		}
		start(tag, "")
		label()
		r.inline(b)
		w.WriteString("</" + tag + ">\n")

	default: // paragraph, caption, unknown
		class := ""
		if b.Kind == KindCaption {
			class = "caption"
		}
		start("p", class)
		label()
		r.inline(b)
		r.leaf = "</p>\n"
	}
}

func (r *HTMLRenderer) endQuotes(n int) {
	for ; r.quotes > n; r.quotes-- {
		r.w.WriteString("</blockquote>\n")
	}
}

// endLists ends the lists open but the n outermost, each with its last
// item.
func (r *HTMLRenderer) endLists(n int) {
	for len(r.lists) > n {
		r.w.WriteString("</li>\n</" + r.lists[len(r.lists)-1].tag + ">\n")
		r.lists = r.lists[:len(r.lists)-1]
	}
}

// listItem opens the item of b, in the list of its level, inside the last
// item of a lower one. An ordered item is an item of an <ol> where that
// shows its marker ("3.", "c.", "iv."); any other marker is text in an
// item that has none of its own.
func (r *HTMLRenderer) listItem(b *Block) {
	w, level := r.w, max(int(b.Level), 1)
	n := len(r.lists)
	for n > 0 && r.lists[n-1].level > level {
		n--
	}
	r.endLists(n)
	marker := ""
	want := htmlList{level: level, tag: "ul"}
	number := 0
	if b.Ordered {
		marker = oneLine(b.Marker)
		same := n > 0 && r.lists[n-1].level == level && r.lists[n-1].tag == "ol"
		switch {
		case marker == "":
			want.tag, want.style, number = "ol", '1', 1
			if same {
				want.style, number = r.lists[n-1].style, r.lists[n-1].next
			}
		default:
			if same {
				number = markerNumber(marker, r.lists[n-1].style)
				want.style = r.lists[n-1].style
			}
			for _, style := range []byte("1iaIA") {
				if number > 0 {
					break
				}
				number, want.style = markerNumber(marker, style), style
			}
			if number > 0 {
				want.tag, marker = "ol", ""
			} else {
				want.style = 'm'
			}
		}
	}
	if n > 0 && r.lists[n-1].level == level {
		if l := r.lists[n-1]; l.tag == want.tag && l.style == want.style {
			w.WriteString("</li>\n")
			want.next = l.next
			r.lists = r.lists[:n-1]
		} else {
			r.endLists(n - 1)
			n = 0
		}
	} else {
		n = 0
	}
	if n == 0 { // a new list
		if len(r.lists) > 0 {
			w.WriteByte('\n')
		}
		w.WriteString("<" + want.tag)
		if want.tag == "ol" {
			if want.style != '1' {
				w.WriteString(` type="` + string(want.style) + `"`)
			}
			if number != 1 {
				r.attr("start", strconv.Itoa(number))
			}
			want.next = number
		} else if want.style == 'm' {
			w.WriteString(` class="marked"`)
		}
		w.WriteString(">\n")
	}
	w.WriteString("<li")
	if want.tag == "ol" && number != want.next {
		r.attr("value", strconv.Itoa(number))
	}
	r.attrs(b)
	w.WriteByte('>')
	if marker != "" {
		r.text(marker)
		if b.Text != "" {
			w.WriteByte(' ')
		}
	}
	want.next = number + 1
	r.lists = append(r.lists, want)
}

// markerNumber returns the number that the marker m stands for in an <ol>
// of the type given, 0 where such a list does not show m for any.
func markerNumber(m string, style byte) int {
	s, ok := strings.CutSuffix(m, ".")
	if !ok || s == "" || len(s) > 15 {
		return 0
	}
	switch style {
	case '1':
		n, err := strconv.Atoi(s)
		if err != nil || strconv.Itoa(n) != s || n < 1 || n > 1e9 {
			return 0
		}
		return n
	case 'A', 'I':
		if strings.ToUpper(s) != s {
			return 0
		}
		s = strings.ToLower(s)
	}
	if style|0x20 == 'a' {
		n := 0
		for i := range len(s) {
			if s[i] < 'a' || s[i] > 'z' || len(s) > 3 {
				return 0
			}
			n = n*26 + int(s[i]-'a') + 1
		}
		return n
	}
	n := 0
	for rest := s; rest != ""; {
		i := 0
		for i < len(romans) && !strings.HasPrefix(rest, romans[i].s) {
			i++
		}
		if i == len(romans) {
			return 0
		}
		n += romans[i].n
		rest = rest[len(romans[i].s):]
	}
	if n > 3999 || roman(n) != s {
		return 0
	}
	return n
}

var romans = [...]struct {
	s string
	n int
}{{"m", 1000}, {"cm", 900}, {"d", 500}, {"cd", 400}, {"c", 100}, {"xc", 90}, {"l", 50}, {"xl", 40}, {"x", 10}, {"ix", 9}, {"v", 5}, {"iv", 4}, {"i", 1}}

func roman(n int) string {
	var sb strings.Builder
	for _, r := range romans {
		for ; n >= r.n; n -= r.n {
			sb.WriteString(r.s)
		}
	}
	return sb.String()
}

// attrs writes the attributes of the element of b: its place, its
// direction, its reasons not to be shown.
func (r *HTMLRenderer) attrs(b *Block) {
	r.id(r.anchorID(b.Loc.Anchor))
	if rightToLeft(b.Text) {
		r.w.WriteString(` dir="auto"`)
	}
	if b.Display != 0 {
		r.display(b.DisplayWhole())
	}
	if s := b.Attrs[AttrStored]; s != "" {
		r.attr("data-stored", s)
	}
	if r.opts.LocMarkers {
		r.loc(&b.Loc)
	}
}

func (r *HTMLRenderer) display(d Display) {
	if d != 0 {
		r.attr("data-display", d.String())
	}
}

func (r *HTMLRenderer) loc(l *Location) {
	num := func(key string, v int64) {
		if v != 0 {
			r.w.WriteString(` data-` + key + `="` + strconv.FormatInt(v, 10) + `"`)
		}
	}
	str := func(key, v string) {
		if v != "" {
			r.attr("data-"+key, v)
		}
	}
	if l.BBox != (Rect{}) {
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
		str("bbox", f(l.BBox.X0)+","+f(l.BBox.Y0)+","+f(l.BBox.X1)+","+f(l.BBox.Y1))
	}
	str("range", l.Range)
	num("page", int64(l.Page))
	str("page-label", l.PageLabel)
	str("path", l.Path)
	if l.Length != 0 && l.Offset == 0 {
		r.w.WriteString(` data-offset="0"`)
	}
	num("offset", l.Offset)
	num("length", l.Length)
	num("chars", int64(l.Chars))
	num("chars-length", int64(l.CharsLength))
	str("anchor", l.Anchor)
	str("element", l.Element)
}

// anchorID is the ID of a place that the source names in the part being
// written.
func (r *HTMLRenderer) anchorID(anchor string) string {
	if anchor == "" || r.cur == nil {
		return ""
	}
	if r.cur.Path != "" {
		return r.cur.Path + "#" + anchor
	}
	return anchor
}

// id writes an ID, if it has not been written before: an ID is of one
// place in a page, and links lead to the first.
func (r *HTMLRenderer) id(id string) {
	if r.newID(id) {
		id = r.fullID(id)
		r.ids[id] = true
		r.attr("id", id)
	}
}

// newID reports whether id can be written: it names something, and has not
// been written.
func (r *HTMLRenderer) newID(id string) bool {
	return strings.TrimSpace(id) != "" && !r.ids[r.fullID(id)]
}

// fullID is an ID as it is written: it has no white space, and in a child
// what tells it from the parent's.
func (r *HTMLRenderer) fullID(id string) string {
	return r.prefix + strings.Join(strings.Fields(id), "_")
}

// link returns the address to write for a link to href, "" for none. A
// link to a place in the document leads to the ID of that place, whether
// or not the output has it.
func (r *HTMLRenderer) link(href string) string {
	href = strings.TrimFunc(href, func(c rune) bool { return c <= ' ' })
	if href == "" {
		return ""
	}
	switch scheme := addressScheme(href); scheme {
	case "http", "https", "mailto", "tel":
		return href
	case "":
	default:
		return ""
	}
	path, fragment, has := strings.Cut(href, "#")
	inside := r.cur != nil && r.cur.Path != ""
	if path != "" && !(inside && besidePart(r.cur, path)) {
		return href
	}
	if f, err := url.PathUnescape(fragment); err == nil {
		fragment = f
	}
	if inside {
		if path == "" {
			path = r.cur.Path
		} else if p, err := url.PathUnescape(path); err == nil {
			path = p
		}
	}
	if path != "" && has && fragment != "" {
		path += "#"
	}
	return "#" + fragmentEscaper.Replace(r.fullID(path+fragment))
}

// besidePart reports whether path, of a link in the part p, is that of
// another part, which may not have been given yet: a book's chapters link
// to each other, and in other packages the parts of a kind are the files
// of one folder with one extension. Any other link leads out of the
// document, to a file that was beside it.
func besidePart(p *Part, path string) bool {
	if path[0] == '/' || path[0] == '\\' || strings.Contains(path, "?") {
		return false
	}
	if p.Kind == PartChapter {
		return true
	}
	cut := func(s string) (dir, ext string) {
		dir, name := s[:strings.LastIndexByte(s, '/')+1], s[strings.LastIndexByte(s, '/')+1:]
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			ext = name[i:]
		}
		return dir, ext
	}
	dir, ext := cut(path)
	ownDir, ownExt := cut(p.Path)
	return dir != "" && dir == ownDir && ext == ownExt
}

var fragmentEscaper = strings.NewReplacer("%", "%25", "#", "%23", "`", "%60")

// addressScheme returns the scheme of an address, in lower case, as
// browsers read it: tabs and line ends are not part of it. It is "" for an
// address without one.
func addressScheme(href string) string {
	var sb strings.Builder
	for i := range len(href) {
		switch c := href[i]; {
		case c == '\t' || c == '\n' || c == '\r':
		case c == ':':
			return sb.String()
		case isASCIILetter(c):
			sb.WriteByte(c | 0x20)
		case sb.Len() > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
			sb.WriteByte(c)
		default:
			return ""
		}
	}
	return ""
}

// attr writes an attribute.
func (r *HTMLRenderer) attr(name, value string) {
	r.w.WriteString(" " + name + `="`)
	r.text(value)
	r.w.WriteByte('"')
}

// text writes s escaped, for an element or an attribute in double quotes.
func (r *HTMLRenderer) text(s string) {
	done := 0
	for i := range len(s) {
		var e string
		switch s[i] {
		case '&':
			e = "&amp;"
		case '<':
			e = "&lt;"
		case '>':
			e = "&gt;"
		case '"':
			e = "&quot;"
		case '\r':
			e = "&#13;"
		default:
			continue
		}
		r.w.WriteString(s[done:i])
		r.w.WriteString(e)
		done = i + 1
	}
	r.w.WriteString(s[done:])
}

// lines writes text in which a line end is a line break.
func (r *HTMLRenderer) lines(s string) {
	for {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			r.text(s)
			return
		}
		r.text(strings.TrimSuffix(s[:i], "\r"))
		r.w.WriteString("<br>\n")
		s = s[i+1:]
	}
}

// rightToLeft reports whether s has a letter of a script written from right
// to left: its element then takes its direction from its first letter.
func rightToLeft(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0xD6 {
			continue
		}
		c, n := utf8.DecodeRuneInString(s[i:])
		if c >= 0x590 && c <= 0x8FF || c >= 0xFB1D && c <= 0xFDFF || c >= 0xFE70 && c <= 0xFEFF || c >= 0x10800 && c <= 0x10FFF || c >= 0x1E800 && c <= 0x1EFFF {
			if unicode.IsLetter(c) {
				return true
			}
		}
		i += n - 1
	}
	return false
}

// HTMLStream writes documents one after another as HTML, for a command
// that writes all it reads to one output: a page of its own for a document
// that is alone, else one page with an <article> for each document, under
// its name; with RenderOptions.Fragment the articles alone.
type HTMLStream struct {
	w     io.Writer
	opts  RenderOptions
	alone bool
	n     int
}

// NewHTMLStream returns an HTMLStream that writes to w with the given
// options (nil: the defaults). alone says that one document at most is
// written. Nothing is written before the first document.
func NewHTMLStream(w io.Writer, opts *RenderOptions, alone bool) *HTMLStream {
	s := &HTMLStream{w: w, alone: alone}
	if opts != nil {
		s.opts = *opts
	}
	return s
}

// Open begins the next document, of which head has the fields before the
// parts, and returns the writer of its parts, to be closed before the next
// is begun. name is written above it, "" for nothing; not where it is alone.
func (s *HTMLStream) Open(head *Document, name string) *HTMLRenderer {
	s.n++
	if s.alone && s.n == 1 {
		return NewHTMLRenderer(s.w, head, &s.opts)
	}
	o := s.opts
	o.Fragment = true
	r := newHTMLRenderer(s.w, &o)
	if s.n == 1 && !s.opts.Fragment {
		writeHTMLHead(r, "Documents", &Metadata{})
	}
	if head == nil {
		head = &Document{}
	}
	// The places of the documents have IDs apart.
	r.root = "doc-" + strconv.Itoa(s.n) + "/"
	r.prefix = r.root
	r.article(head)
	if name != "" {
		r.marker(name)
	}
	return r
}

// Write writes the next document, whole; name as in Open.
func (s *HTMLStream) Write(d *Document, name string) error {
	return s.Open(d, name).whole(d)
}

// Close ends the page, if anything was written. It does not close the
// writer.
func (s *HTMLStream) Close() error {
	if s.n == 0 || s.alone || s.opts.Fragment {
		return nil
	}
	_, err := io.WriteString(s.w, "</body>\n</html>\n")
	return err
}

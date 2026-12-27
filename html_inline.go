// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"encoding/base64"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// The inline elements, tables and pictures of an HTMLRenderer.

// htmlStyles are the elements of the styles, outermost first.
var htmlStyles = [...]struct {
	style Style
	tag   string
}{{StyleBold, "strong"}, {StyleItalic, "em"}, {StyleUnderline, "u"}, {StyleStrike, "s"}, {StyleSuper, "sup"}, {StyleSub, "sub"}, {StyleCode, "code"}}

// inlineState is what holds for a piece of a block's text.
type inlineState struct {
	href    string // as it is written
	display Display
	style   Style
}

// inline writes the text of b with the elements of its spans, without the
// passages excluded.
func (r *HTMLRenderer) inline(b *Block) {
	text := b.Text
	var styles Style
	if !r.opts.NoEmphasis {
		for _, s := range htmlStyles {
			styles |= s.style
		}
	}
	spans := make([]Span, 0, len(b.Spans))
	for _, s := range b.Spans {
		if s.Start >= 0 && s.Start <= s.End && s.End <= len(text) && (s.Start < s.End || s.Anchor != "") {
			spans = append(spans, s)
		}
	}
	if len(spans) == 0 {
		r.lines(text)
		return
	}
	slices.SortStableFunc(spans, func(a, c Span) int { return a.Start - c.Start })
	ends := make([]int, len(spans)) // the spans in the order they end
	for i := range ends {
		ends[i] = i
	}
	slices.SortStableFunc(ends, func(a, c int) int { return spans[a].End - spans[c].End })

	// How many of the spans over a place have each style and each reason,
	// and which gives the link: the first, until it ends.
	var nStyle [8]int
	var nDisplay [16]int
	count := func(s *Span, n int) {
		for v := uint8(s.Style); v != 0; v &= v - 1 {
			nStyle[bits.TrailingZeros8(v)] += n
		}
		for v := uint16(s.Display); v != 0; v &= v - 1 {
			nDisplay[bits.TrailingZeros16(v)] += n
		}
	}
	whole := b.DisplayWhole()
	open, started, ended, link := inlineState{}, 0, 0, 0
	gap := "" // white space between two pieces, not yet written
	for at := 0; at < len(text) || started < len(spans); {
		for ended < len(ends) && spans[ends[ended]].End <= at && ends[ended] < started {
			count(&spans[ends[ended]], -1)
			ended++
		}
		for started < len(spans) && spans[started].Start <= at {
			s := &spans[started]
			count(s, 1)
			if id := r.anchorID(s.Anchor); r.newID(id) {
				r.w.WriteString(gap)
				gap = ""
				r.w.WriteString("<span")
				r.id(id)
				r.w.WriteString("></span>")
			}
			started++
		}
		if ended < len(ends) && spans[ends[ended]].End <= at && ends[ended] < started {
			continue // one of no length, which has begun and ends here
		}
		if at >= len(text) {
			break
		}
		to := len(text)
		if started < len(spans) {
			to = min(to, spans[started].Start)
		}
		if ended < len(ends) {
			to = min(to, max(spans[ends[ended]].End, at+1))
		}
		var now inlineState
		for i, n := range nStyle {
			if n > 0 {
				now.style |= Style(1<<i) & styles
			}
		}
		for i, n := range nDisplay {
			if n > 0 {
				now.display |= 1 << i
			}
		}
		if now.display&r.opts.ExcludeDisplay != 0 {
			at = to
			continue
		}
		now.display &^= whole
		for link < started && (spans[link].End <= at || spans[link].Href == "") {
			link++
		}
		if link < started {
			now.href = r.link(spans[link].Href)
		}
		piece := text[at:to]
		at = to
		if now == (inlineState{}) && strings.TrimSpace(piece) == "" {
			gap += piece // of the elements before it if they go on after it
			continue
		}
		if gap != "" && now != open {
			r.change(&open, common(open, now))
		}
		r.lines(gap)
		gap = ""
		r.change(&open, now)
		r.lines(piece)
	}
	r.change(&open, inlineState{})
	r.lines(gap)
}

// common is what holds in both a and b.
func common(a, b inlineState) inlineState {
	a.style &= b.style
	if a.href != b.href {
		a.href = ""
	}
	if a.display != b.display {
		a.display = 0
	}
	return a
}

// change ends the elements open that do not hold in to, and starts those
// that are to be open.
func (r *HTMLRenderer) change(open *inlineState, to inlineState) {
	if *open == to {
		return
	}
	w := r.w
	// Those outside the first that changes stay open.
	keep, same := Style(0), open.href == to.href
	sameDisplay := same && open.display == to.display
	if sameDisplay {
		for _, s := range htmlStyles {
			if (open.style^to.style)&s.style != 0 {
				break
			}
			keep |= open.style & s.style
		}
	}
	for i := len(htmlStyles) - 1; i >= 0; i-- {
		if s := &htmlStyles[i]; open.style&^keep&s.style != 0 {
			w.WriteString("</" + s.tag + ">")
		}
	}
	if !sameDisplay && open.display != 0 {
		w.WriteString("</span>")
	}
	if !same {
		if open.href != "" {
			w.WriteString("</a>")
		}
		if to.href != "" {
			w.WriteString("<a")
			r.attr("href", to.href)
			w.WriteByte('>')
		}
	}
	if !sameDisplay && to.display != 0 {
		w.WriteString("<span")
		r.display(to.display)
		w.WriteByte('>')
	}
	for _, s := range htmlStyles {
		if to.style&^keep&s.style != 0 {
			w.WriteString("<" + s.tag + ">")
		}
	}
	*open = to
}

// HTML reads a column span of more than 1000, or a row span of more than
// 65534, as another.
const maxColSpan, maxRowSpan = 1000, 65534

// table writes t, the table of b without what is excluded, or its rows on
// to the table before it.
func (r *HTMLRenderer) table(b *Block, t *Table, joined bool) {
	w, cols := r.w, len(t.Rows[0])
	merges, covered := t.spans()
	head := min(max(t.HeaderRows, 0), len(t.Rows))
	for _, m := range merges {
		if m.Row < head && m.Row+m.RowSpan > head {
			head = 0 // a cell cannot reach out of the head
			break
		}
	}
	if joined {
		w.WriteString("<tbody")
		if i := r.seq - r.dueFrom; r.in != r.seq && i >= 0 && i < len(r.due) {
			r.due[i].quiet = true
			r.id(r.partID(r.cur.Kind, r.cur.Number, r.cur.Path))
			r.partAttrs(&r.due[i])
		}
		if r.opts.LocMarkers {
			r.loc(&b.Loc)
		}
		w.WriteString(">\n")
	} else {
		r.endBlocks()
		w.WriteString("<table")
		r.attrs(b)
		if n := b.Attrs[AttrName]; n != "" {
			r.attr("data-name", n)
		}
		if n := b.Attrs[AttrRole]; n != "" {
			r.attr("data-role", n)
		}
		w.WriteString(">\n")
		if head > 0 {
			w.WriteString("<thead>\n")
		} else {
			w.WriteString("<tbody>\n")
		}
	}
	links := map[[2]int]string{}
	for i := range t.Cells {
		if c := &t.Cells[i]; c.Href != "" {
			links[[2]int{c.Row, c.Col}] = c.Href
		}
	}
	hidden := t.reasons(b.DisplayWhole())
	for i, row := range t.Rows {
		if i == head && i > 0 && !joined {
			w.WriteString("</thead>\n<tbody>\n")
		}
		w.WriteString("<tr")
		if r.opts.LocMarkers && i < len(t.RowLocs) {
			r.loc(&t.RowLocs[i])
		}
		w.WriteByte('>')
		tag := "td"
		if i < t.HeaderRows {
			tag = "th"
		}
		for c := range cols {
			if covered != nil && covered[i*cols+c] > 0 {
				continue
			}
			text := ""
			if c < len(row) {
				text = row[c]
			}
			w.WriteString("<" + tag)
			m, merged := merges[[2]int{i, c}]
			if merged {
				if m.RowSpan > 1 {
					r.attr("rowspan", strconv.Itoa(m.RowSpan))
				}
				if m.ColSpan > 1 {
					r.attr("colspan", strconv.Itoa(m.ColSpan))
				}
			}
			if hidden != nil {
				r.display(hidden[i*cols+c])
			}
			if rightToLeft(text) {
				w.WriteString(` dir="auto"`)
			}
			w.WriteByte('>')
			href := ""
			if text != "" {
				href = r.link(links[[2]int{i, c}])
			}
			if href != "" {
				w.WriteString("<a")
				r.attr("href", href)
				w.WriteByte('>')
			}
			r.lines(text)
			if href != "" {
				w.WriteString("</a>")
			}
			if merged {
				// What the cells it covers hold follows its own text.
				for y := i; y < i+m.RowSpan; y++ {
					for x := c; x < c+m.ColSpan; x++ {
						if (y != i || x != c) && x < len(t.Rows[y]) && t.Rows[y][x] != "" {
							w.WriteString("<br>\n")
							r.lines(t.Rows[y][x])
						}
					}
				}
			}
			w.WriteString("</" + tag + ">")
		}
		w.WriteString("</tr>\n")
	}
	if !joined && head == len(t.Rows) {
		w.WriteString("</thead>\n")
		r.leaf = "</table>\n"
		return
	}
	w.WriteString("</tbody>\n")
	r.leaf = "</table>\n"
}

// spans returns the merges of t that HTML can show, by their first cells,
// and for each cell, row by row, whether one of them covers it: those
// inside the table that cover no cell of another. The search ends, and the
// merges left are not shown, where it takes more than four looks for each
// cell: merges a file made to cost much.
func (t *Table) spans() (map[[2]int]Merge, []uint8) {
	if len(t.Merges) == 0 {
		return nil, nil
	}
	rows, cols := len(t.Rows), len(t.Rows[0])
	covered := make([]uint8, rows*cols) // 1: covered; 2: covered in this look
	first := make(map[[2]int]Merge, min(len(t.Merges), rows*cols))
	left := 4*rows*cols + len(t.Merges)
	for _, m := range t.Merges {
		if m.Row < 0 || m.Col < 0 || m.RowSpan < 1 || m.ColSpan < 1 || m.Row >= rows || m.Col >= cols ||
			m.RowSpan > min(rows-m.Row, maxRowSpan) || m.ColSpan > min(cols-m.Col, maxColSpan) {
			continue
		}
		free := true
	look:
		for y := m.Row; y < m.Row+m.RowSpan; y++ {
			for x := m.Col; x < m.Col+m.ColSpan; x++ {
				if left--; left < 0 {
					return first, covered
				}
				if _, taken := first[[2]int{y, x}]; taken || covered[y*cols+x] != 0 {
					free = false
					break look
				}
			}
		}
		if !free {
			continue
		}
		for y := m.Row; y < m.Row+m.RowSpan; y++ {
			for x := m.Col; x < m.Col+m.ColSpan; x++ {
				covered[y*cols+x] = 1
			}
		}
		covered[m.Row*cols+m.Col] = 0
		first[[2]int{m.Row, m.Col}] = m
	}
	return first, covered
}

// reasons returns the reasons declared for each cell, row by row, but for
// those of the whole table; nil where there are none. As with the merges,
// regions that take more than four looks for each cell are left out.
func (t *Table) reasons(whole Display) []Display {
	if len(t.Display) == 0 {
		return nil
	}
	rows, cols := len(t.Rows), len(t.Rows[0])
	cells := make([]Display, rows*cols)
	left := 4 * rows * cols
	for _, d := range t.Display {
		if d.Display&^whole == 0 || d.RowSpan < 1 || d.ColSpan < 1 {
			continue
		}
		for y := max(d.Row, 0); y < rows && y-d.Row < d.RowSpan; y++ {
			for x := max(d.Col, 0); x < cols && x-d.Col < d.ColSpan; x++ {
				if left--; left < 0 {
					return cells
				}
				cells[y*cols+x] |= d.Display &^ whole
			}
		}
	}
	return cells
}

// shownTypes are the media types of the pictures that browsers show.
var shownTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml", "image/bmp", "image/avif", "image/x-icon", "image/vnd.microsoft.icon"}

// image writes a picture: shown where a browser can show it and it can be
// had without another host; a link to it where it has an address and one of
// the two does not hold; otherwise the place where it stands.
func (r *HTMLRenderer) image(b *Block) {
	w, im := r.w, b.Image
	if im == nil {
		im = &Image{}
	}
	mime, _, _ := strings.Cut(im.MIME, ";")
	shown := im.MIME == "" || slices.Contains(shownTypes, strings.ToLower(strings.TrimSpace(mime)))
	src := im.Address()
	data := im.Data
	if src == "" && shown && im.MIME != "" && im.ID != "" {
		if len(data) == 0 {
			// An earlier block has it.
			if data = r.pictures[im.ID]; r.again+len(data) > maxHTMLPictures {
				data = nil
			}
			r.again += len(data)
		} else if _, ok := r.pictures[im.ID]; !ok && r.kept+len(data) <= maxHTMLPictures {
			r.pictures[im.ID] = data
			r.kept += len(data)
		}
	}
	remote := src != "" && remoteAddress(src)
	if src != "" && r.address(src) == "" {
		src = ""
	}
	show := shown && (src != "" && !remote || src == "" && len(data) > 0 && im.MIME != "")
	w.WriteString("<figure")
	if !show && (src == "" || b.Text == "") {
		w.WriteString(` class="no-picture"`)
	}
	r.attrs(b)
	if im.ID != "" {
		r.attr("data-id", im.ID)
	}
	if !show && im.MIME != "" {
		r.attr("data-mime", im.MIME)
	}
	if c := im.Crop; c != nil {
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
		r.attr("data-crop", f(c.Left)+","+f(c.Top)+","+f(c.Right)+","+f(c.Bottom))
	}
	w.WriteByte('>')
	href := r.link(im.Href)
	if href == "" && !show {
		href = src
	}
	if href != "" {
		w.WriteString("<a")
		r.attr("href", href)
		w.WriteByte('>')
	}
	if show {
		w.WriteString("<img")
		if src != "" {
			r.attr("src", src)
		} else {
			w.WriteString(` src="data:` + strings.ToLower(strings.TrimSpace(mime)) + `;base64,`)
			e := base64.NewEncoder(base64.StdEncoding, w)
			e.Write(data)
			e.Close()
			w.WriteByte('"')
		}
		r.attr("alt", oneLine(b.Text))
		if im.Width > 0 && im.Height > 0 {
			w.WriteString(` width="` + strconv.Itoa(im.Width) + `" height="` + strconv.Itoa(im.Height) + `"`)
		}
		w.WriteByte('>')
	} else {
		if b.Text != "" {
			r.lines(b.Text)
		} else if href != "" {
			w.WriteString("picture")
		}
	}
	if href != "" {
		w.WriteString("</a>")
	}
	w.WriteString("</figure>\n")
}

// address returns src if a page may lead to it, else "".
func (r *HTMLRenderer) address(src string) string {
	switch addressScheme(strings.TrimLeft(src, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\t\n\v\f\r\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f ")) {
	case "", "http", "https":
		return src
	}
	return ""
}

// remoteAddress reports whether to show a picture from src would ask
// another host for it: it has a scheme, or begins with the name of a host,
// after two slashes of either kind.
func remoteAddress(src string) bool {
	src = strings.Map(func(c rune) rune {
		if c <= ' ' {
			return -1
		}
		return c
	}, src)
	slash := func(i int) bool { return i < len(src) && (src[i] == '/' || src[i] == '\\') }
	return addressScheme(src) != "" || slash(0) && slash(1)
}

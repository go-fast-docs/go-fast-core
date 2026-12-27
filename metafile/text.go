// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"hash/maphash"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The bits of the text alignment ([MS-WMF] 2.1.2.3).
const (
	taUpdateCP   = 0x01
	taHorizontal = 0x06
	taRight      = 0x02
	taCenter     = 0x06
	taVertical   = 0x18
	taBottom     = 0x08
	taBaseline   = 0x18
)

// advance is what a record says of how far its characters reach: the sum
// of the distances from each to the next, in logical units.
type advance struct {
	sum    float64
	stated bool
	// open says that the last distance is 0: nothing follows in the
	// record, and some programs then say none.
	open bool
	// goes says that the run goes on with the one before it, of which it
	// is the rest.
	goes bool
}

// run is a piece of text that one record draws.
type run struct {
	text string
	// x, y is where it begins on the device, on the line its letters stand
	// on, and ux, uy the direction it runs in, of the length 1.
	x, y, ux, uy float64
	width        float64
	height       float64 // of its letters, the em, on the device
	// loose is how far the width can be off, where no distances are
	// stated.
	loose float64
	// follows says that it begins where the one before it ended.
	follows bool
	// path says that its outlines are part of a path: it is painted when
	// the path is, as a shape.
	path bool
	// unread says that its text is not known, and nothing else of it.
	unread bool
	// digit says that it ends with one.
	digit bool
}

// blank reports whether nothing is seen of r.
func (r *run) blank() bool {
	return !r.unread && strings.IndexFunc(r.text, seen) < 0
}

func seen(c rune) bool { return !unicode.IsSpace(c) && !unicode.IsControl(c) }

// write gives the painters a text of count characters at the point that
// its record states, in logical units.
func (p *player) write(s string, count int, x, y float64, a advance) {
	if s == "" {
		return
	}
	m := p.toDevice()
	r := run{text: s}
	// The angle is one on the device, whatever way the y of the logical
	// units runs; a world that is turned turns the text with it.
	r.uy, r.ux = math.Sincos(-p.font.angle)
	if w := p.world; w.b != 0 || w.c != 0 || w.a < 0 && w.d < 0 {
		r.ux, r.uy = w.a*r.ux+w.c*r.uy, w.b*r.ux+w.d*r.uy
	}
	if l := math.Hypot(r.ux, r.uy); l > 0 {
		r.ux, r.uy = r.ux/l, r.uy/l
	}
	along, up := math.Hypot(m.a, m.b), math.Hypot(m.c, m.d)
	if r.height = math.Abs(p.font.height) * up; p.font.height > 0 {
		r.height *= 0.87 // the height of the cell has room above the letters
	}
	switch {
	case a.stated:
		r.width = a.sum * along
		// Not in a text of two bytes to a character: the second has no
		// distance of its own.
		_, size := utf8.DecodeLastRuneInString(s)
		if a.open && (size == 1 || count <= utf8.RuneCountInString(s)) {
			last := breadth(s[len(s)-size:]) * r.height
			r.width += last
			r.loose = 0.3 * last
		}
	case p.font.width != 0:
		r.width = math.Abs(p.font.width) * along * float64(count)
		r.loose = 0.2 * r.width
	default:
		r.width = breadth(s) * r.height
		r.loose = 0.12 * r.width
	}
	follows := p.align&taUpdateCP != 0
	if follows && !a.goes {
		x, y = p.x, p.y
	}
	r.follows = a.goes || follows && p.follows
	r.x, r.y = m.at(x, y)
	var back, rise float64
	switch p.align & taHorizontal {
	case taRight:
		back = r.width
	case taCenter:
		back = r.width / 2
	}
	switch p.align & taVertical {
	case taBaseline:
	case taBottom:
		rise = 0.2 * r.height
	default:
		rise = -0.9 * r.height
	}
	if follows && back == 0 {
		// The next text goes on from here.
		if det := m.a*m.d - m.b*m.c; det != 0 {
			dx, dy := r.x+r.width*r.ux-m.e, r.y+r.width*r.uy-m.f
			p.x, p.y, p.follows = (m.d*dx-m.c*dy)/det, (m.a*dy-m.b*dx)/det, true
		}
	}
	// Across the line of text, down is (-uy, ux).
	r.x += -back*r.ux + rise*r.uy
	r.y += -back*r.uy - rise*r.ux
	p.letter(&r)
}

// unreadable gives the painters a text that cannot be read: one of glyph
// numbers, whose meaning only the font has, or one whose string is not in
// its record.
func (p *player) unreadable() { p.letter(&run{unread: true}) }

func (p *player) letter(r *run) {
	p.texted = p.texted || !p.pictured && !r.blank()
	if r.path = p.path; r.path && !r.blank() {
		p.drawn = path{where: everywhere, parts: p.drawn.parts + 1}
	}
	for _, to := range p.painters {
		to.text(r)
	}
}

// maxRun is the most characters of a record that are read at once, so that
// the reading ends soon when it is to. No label is as long.
const maxRun = 1 << 15

// long writes the count characters in b, of size bytes each, in pieces of
// maxRun that letters reads.
func (p *player) long(b []byte, size, count int, x, y float64, a advance, letters func([]byte) string) {
	for count > maxRun && !p.ended(maxRun*size) {
		p.write(letters(b[:maxRun*size]), maxRun, x, y, a)
		b, count, a.goes = b[maxRun*size:], count-maxRun, true
	}
	if count <= maxRun {
		p.write(letters(b[:count*size]), count, x, y, a)
	}
}

// breadth estimates how wide s is, in ems, for a record that does not say:
// the fonts of drawings are mostly like Arial.
func breadth(s string) float64 {
	sum := 0.0
	for _, c := range s {
		switch {
		case c < 0x20:
		case strings.ContainsRune("ijl|'", c):
			sum += 0.21
		case strings.ContainsRune(" !,./:;Ift[]\\\u00A0", c):
			sum += 0.28
		case strings.ContainsRune("()-r`\"*^", c):
			sum += 0.35
		case strings.ContainsRune("mwMW%@\u2014\u2026", c):
			sum += 0.88
		case c >= 'A' && c <= 'Z' || unicode.IsUpper(c):
			sum += 0.69
		case c >= 0x1100 && unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) || c >= 0x3000 && c < 0x3040 || c >= 0xFF00 && c < 0xFF60:
			sum += 1
		case unicode.Is(unicode.Mn, c):
		default:
			sum += 0.54
		}
	}
	return sum
}

// When one run goes on with the line of the one before it, in ems.
const (
	offLine  = 0.35 // across the line
	offSmall = 0.7  // as much for a letter of another size: an index, a power
	overlap  = 0.6  // it begins before the end of the other by no more
	apart    = 1.5  // and after it by no more
	space    = 0.18 // from here on there is a space between them
	// spaceLoose is space where the end of the run before is estimated, and
	// is counted from as far as the estimate can be off. Two numbers are
	// apart from space on all the same: one that is glued to another is
	// wrong and does not look it.
	spaceLoose = 0.25
)

// maxText bounds the text that is given of one metafile, in bytes. The
// longest of those in 1,416 files of documents has 4,057.
const maxText = 1 << 20

// maxSeen bounds the runs that are remembered to tell one that is drawn
// again at its place. What comes after so many is given as often as it is
// drawn.
const maxSeen = 1 << 15

// labels puts the runs of a metafile together to lines of text, in the
// order they are drawn. It is a painter.
type labels struct {
	out  strings.Builder
	last run
	// line is what has come of the line that last ends; blanks are not
	// written before something follows them.
	started, gap bool
	// left is how many characters there were after maxText bytes, and
	// unread that there is a text that cannot be read.
	left   int
	unread bool
	// seen has where each run was drawn, in cells.
	seen map[place][2]float64
	seed maphash.Seed
}

// place is a text and about where it is.
type place struct {
	text uint64
	x, y int32
}

func (l *labels) shape(shape)    {}
func (l *labels) bitmap(*bitmap) {}

func (l *labels) text(r *run) {
	if r.unread {
		l.unread = true
		return
	}
	if l.left > 0 {
		l.left += letters(r.text)
		return
	}
	if r.blank() && !l.started || l.again(r) {
		return
	}
	if l.started {
		if goes, spaced := r.after(&l.last); goes {
			l.gap = l.gap || spaced
		} else {
			l.started, l.gap = false, false
		}
	}
	if !l.started {
		if r.blank() {
			return
		}
		if l.out.Len() > 0 {
			l.out.WriteByte('\n')
		}
	}
	digit := l.last.digit // of a run of blanks, what is before it
	for i, c := range r.text {
		switch {
		case unicode.IsSpace(c):
			l.gap = l.started
		case unicode.IsControl(c):
		default:
			if l.out.Len()+1+utf8.UTFMax > maxText {
				l.left = letters(r.text[i:])
				return
			}
			if l.gap {
				l.out.WriteByte(' ')
			}
			l.out.WriteRune(c)
			l.started, l.gap, digit = true, false, unicode.IsDigit(c)
		}
	}
	l.last = *r
	l.last.text, l.last.digit = "", digit
}

// letters counts the characters of s that are seen.
func letters(s string) int {
	n := 0
	for _, c := range s {
		if seen(c) {
			n++
		}
	}
	return n
}

// after reports whether r goes on with the line of text that p ends, and
// whether there is room for a space between them.
func (r *run) after(p *run) (goes, spaced bool) {
	if r.ux*p.ux+r.uy*p.uy < 0.999 {
		return false, false
	}
	if r.follows {
		return true, false
	}
	dx, dy := r.x-p.x-p.width*p.ux, r.y-p.y-p.width*p.uy
	gap, across := dx*p.ux+dy*p.uy, dy*p.ux-dx*p.uy
	em := max(r.height, p.height)
	off := offLine
	if min(r.height, p.height) < 0.85*em {
		off = offSmall
	}
	if !(math.Abs(across) <= off*em && gap >= -overlap*em-p.loose && gap <= apart*em+p.loose) {
		return false, false
	}
	first, _ := utf8.DecodeRuneInString(r.text)
	if p.loose > 0 && !(p.digit && unicode.IsDigit(first)) {
		return true, gap-p.loose >= spaceLoose*em
	}
	return true, gap >= space*min(r.height, p.height)
}

// again reports whether r was drawn before at the same place: so letters
// are made bold, or stand before their shadow. Of one letter or two that
// is nearer than of a word, as the same can follow.
func (l *labels) again(r *run) bool {
	if r.blank() || !(r.height > 0) {
		return false
	}
	if l.seen == nil {
		l.seen, l.seed = map[place][2]float64{}, maphash.MakeSeed()
	}
	off := 0.25 * r.height
	if len(r.text) <= 2 {
		off = 0.1 * r.height
	}
	// Cells of twice the distance: what is within it is in one of the four
	// next to the point.
	x, y := r.x/(2*off), r.y/(2*off)
	if !(math.Abs(x) < 1<<30 && math.Abs(y) < 1<<30) {
		return false
	}
	text := maphash.String(l.seed, r.text)
	fx, fy := int32(math.Floor(x-0.5)), int32(math.Floor(y-0.5))
	for _, c := range [4][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		if at, ok := l.seen[place{text, fx + c[0], fy + c[1]}]; ok && math.Abs(x-at[0]) <= 0.5 && math.Abs(y-at[1]) <= 0.5 {
			return true
		}
	}
	if len(l.seen) < maxSeen {
		l.seen[place{text, int32(math.Floor(x)), int32(math.Floor(y))}] = [2]float64{x, y}
	}
	return false
}

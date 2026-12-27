// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The inline Markdown of a block: its links and the styles of its spans,
// written so that a CommonMark parser reads the same ranges back.

// inlineKind is an element of inline Markdown, in the order in which
// elements that start and end together are nested, outermost first.
type inlineKind uint8

const (
	inlineLink inlineKind = iota
	inlineStrong
	inlineEm
	inlineDel
	inlineSup
	inlineSub
	inlineCode // always innermost: what is in it is read as it is
	inlineKinds
)

var inlineStyles = [inlineKinds]Style{inlineStrong: StyleBold, inlineEm: StyleItalic, inlineDel: StyleStrike,
	inlineSup: StyleSuper, inlineSub: StyleSub, inlineCode: StyleCode}

// inlineMarks are the marks of the kinds that have them, and inlineTags
// the HTML elements used for the others, and for a mark that would not be
// read as one where it stands. CommonMark and GFM pass these elements
// through; where they are taken out, the text stays.
var (
	inlineMarks = [inlineKinds]string{inlineStrong: "**", inlineEm: "*", inlineDel: "~~"}
	inlineTags  = [inlineKinds]string{inlineStrong: "strong", inlineEm: "em", inlineDel: "del", inlineSup: "sup", inlineSub: "sub"}
)

type inlineElem struct {
	from, to int
	kind     inlineKind
	href     string
}

// inlineToken is a piece of text, or the beginning or end of an element.
type inlineToken struct {
	text string // as it is written; for an end or beginning, set last
	elem int32  // the number of the element (one written twice has two), -1 for text
	kind inlineKind
	open bool
}

// inlineSpecial are the characters that inline Markdown may read as more
// than themselves.
const inlineSpecial = "*_`~<&\\]"

// specialBytes has the characters of inlineSpecial: strings.ContainsAny
// makes such a table at each call, which costs more than the cells of a
// sheet are long.
var specialBytes = func() (t [256]bool) {
	for i := range len(inlineSpecial) {
		t[inlineSpecial[i]] = true
	}
	return t
}()

func hasSpecial(s string) bool {
	for i := range len(s) {
		if specialBytes[s[i]] {
			return true
		}
	}
	return false
}

// inlineMarkdown returns the text of b as inline Markdown: the links and
// styles of its spans written, the passages declared with a reason in
// exclude left out, and characters of the text that would be read as
// markup escaped. It returns false if that is the text as it is.
//
// Elements are written within one line of the text. One that crosses
// another is written in two pieces, but for a link, which stays one: what
// crosses it is cut. Underlining has no Markdown and is not written; in a
// heading, bold that covers all of it is not, as a heading is bold.
func inlineMarkdown(b *Block, exclude Display) (string, bool) {
	text := b.Text
	elems := inlineElems(b)
	var cuts [][2]int
	if b.Display&exclude != 0 {
		if b.DisplayWhole()&exclude != 0 {
			return "", false
		}
		for _, s := range b.Spans {
			if s.Display&exclude != 0 && s.Start >= 0 && s.Start < s.End && s.End <= len(text) {
				cuts = append(cuts, [2]int{s.Start, s.End})
			}
		}
	}
	if len(elems) == 0 {
		if !hasSpecial(text) {
			return "", false
		}
		if len(cuts) > 0 {
			text = b.DisplayedText(exclude)
		}
		out := escapeInline(text)
		return out, out != b.Text
	}
	w := inlineWriter{code: strings.Count(text, "`") > 1 || slices.ContainsFunc(elems, func(e inlineElem) bool { return e.kind == inlineCode })}
	// Marks written change what stands beside a character of the text, so
	// any two alike are taken for a pair.
	w.ownStars = slices.ContainsFunc(elems, func(e inlineElem) bool { return e.kind == inlineStrong || e.kind == inlineEm })
	w.ownTildes = slices.ContainsFunc(elems, func(e inlineElem) bool { return e.kind == inlineDel })
	w.stars, w.tildes = w.ownStars || strings.Count(text, "*") > 1, w.ownTildes || strings.Count(text, "~") > 1
	w.unders = strings.Count(text, "_") > 1
	w.tags = true

	bounds := make([]int, 0, 2*len(elems)+2*len(cuts)+2)
	bounds = append(bounds, 0, len(text))
	for _, e := range elems {
		bounds = append(bounds, e.from, e.to)
	}
	for _, c := range cuts {
		bounds = append(bounds, c[0], c[1])
	}
	for i := 0; i < len(text); i++ {
		n := strings.IndexByte(text[i:], '\n')
		if n < 0 {
			break
		}
		i += n
		bounds = append(bounds, i, i+1)
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	slices.SortStableFunc(cuts, func(a, b [2]int) int { return a[0] - b[0] })

	next, cut, cutTo := 0, 0, 0
	var active []inlineElem
	for i := 0; i+1 < len(bounds); i++ {
		from, to := bounds[i], bounds[i+1]
		active = slices.DeleteFunc(active, func(e inlineElem) bool { return e.to <= from })
		for next < len(elems) && elems[next].from <= from {
			active = inlineNest(active, elems[next])
			next++
		}
		for cut < len(cuts) && cuts[cut][0] <= from {
			cutTo = max(cutTo, cuts[cut][1])
			cut++
		}
		if from < cutTo {
			continue
		}
		if text[from] == '\n' && !hasLink(active) {
			w.set(nil)
			w.space = append(w.space, '\n')
			continue
		}
		w.before, w.after = 0, 0
		if len(active) == 0 && len(cuts) == 0 {
			// Nothing is written at this end of a line, or of the text.
			if from == 0 || text[from-1] == '\n' {
				w.before = '\n'
			}
			if to == len(text) || text[to] == '\n' {
				w.after = '\n'
			}
		}
		w.set(active)
		w.text(text[from:to])
	}
	w.set(nil)
	return w.finish(), true
}

// inlineElems returns the elements of the spans of b, by where they
// start; of two that start together the longer first.
func inlineElems(b *Block) []inlineElem {
	var elems []inlineElem
	last := [inlineKinds]int{} // the last element of each kind, plus 1
	add := func(e inlineElem) {
		// One element in several spans: touching, or with only white
		// space between them, which a span does not cover at its ends.
		if n := last[e.kind]; n > 0 {
			l := &elems[n-1]
			if l.href == e.href && (e.from <= l.to || strings.TrimSpace(b.Text[l.to:e.from]) == "") {
				l.to = max(l.to, e.to)
				return
			}
			if e.kind == inlineLink && e.from < l.to { // a link in a link: after it
				if e.from = l.to; e.from >= e.to {
					return
				}
			}
		}
		elems = append(elems, e)
		last[e.kind] = len(elems)
	}
	sorted := true
	for i := range b.Spans {
		sorted = sorted && (i == 0 || b.Spans[i-1].Start <= b.Spans[i].Start)
	}
	spans := b.Spans
	if !sorted {
		spans = slices.Clone(spans)
		slices.SortStableFunc(spans, func(a, c Span) int { return a.Start - c.Start })
	}
	for i := range spans {
		s := &spans[i]
		href := s.Href
		if scriptAddress(href) {
			href = ""
		}
		if s.Style == 0 && href == "" || s.Start < 0 || s.Start >= s.End || s.End > len(b.Text) {
			continue
		}
		if href != "" {
			add(inlineElem{s.Start, s.End, inlineLink, href})
		}
		for k := inlineStrong; k < inlineKinds; k++ {
			if s.Style&inlineStyles[k] != 0 {
				add(inlineElem{from: s.Start, to: s.End, kind: k})
			}
		}
	}
	if b.Kind == KindHeading {
		elems = slices.DeleteFunc(elems, func(e inlineElem) bool {
			return e.kind == inlineStrong && e.from == 0 && e.to == len(b.Text)
		})
	}
	slices.SortStableFunc(elems, func(a, c inlineElem) int {
		if a.from != c.from {
			return a.from - c.from
		}
		return c.to - a.to
	})
	return elems
}

// inlineNest puts e among the elements open, outermost first: innermost,
// but a link outside those that end in it, and code innermost.
func inlineNest(open []inlineElem, e inlineElem) []inlineElem {
	if e.kind == inlineLink {
		slices.SortStableFunc(open, func(a, c inlineElem) int {
			in := func(o inlineElem) int {
				if o.kind == inlineCode || o.to < e.to {
					return 1
				}
				return 0
			}
			return in(a) - in(c)
		})
		at := 0
		for at < len(open) && open[at].kind != inlineCode && open[at].to >= e.to {
			at++
		}
		return slices.Insert(open, at, e)
	}
	at := len(open)
	for at > 0 && open[at-1].kind == inlineCode {
		at--
	}
	return slices.Insert(open, at, e)
}

func hasLink(es []inlineElem) bool {
	return slices.ContainsFunc(es, func(e inlineElem) bool { return e.kind == inlineLink })
}

// inlineWriter makes the tokens of inline Markdown.
type inlineWriter struct {
	tokens []inlineToken
	open   []inlineElem // written open, outermost first
	nums   []int32      // their numbers
	due    []inlineElem // to be open at the next character that is not white space
	space  []byte       // white space not yet written
	n      int32        // elements written
	hrefs  []string     // by number

	stars, tildes, unders, code, tags bool // what the text is escaped for
	ownStars, ownTildes               bool // marks of these are written
	before, after                     rune // what stands beside the text to escape, 0 if not known
}

// set makes elems the elements of the text that follows, closing those
// that are not among them.
func (w *inlineWriter) set(elems []inlineElem) {
	same := 0
	for same < len(w.open) && same < len(elems) && w.open[same] == elems[same] {
		same++
	}
	for i := len(w.open) - 1; i >= same; i-- {
		w.tokens = append(w.tokens, inlineToken{elem: w.nums[i], kind: w.open[i].kind})
	}
	w.open, w.nums = w.open[:same], w.nums[:same]
	w.due = append(w.due[:0], elems[same:]...)
}

// text writes a piece of the text in the elements set.
func (w *inlineWriter) text(s string) {
	link := hasLink(w.open) || hasLink(w.due)
	if link {
		s = strings.ReplaceAll(s, "\n", " ")
	}
	trimmed := strings.TrimLeftFunc(s, unicode.IsSpace)
	w.space = append(w.space, s[:len(s)-len(trimmed)]...)
	if trimmed == "" {
		return
	}
	if len(w.space) > 0 {
		// White space inside an element that stays open, or between two.
		w.tokens = append(w.tokens, inlineToken{text: string(w.space), elem: -1})
		w.space = w.space[:0]
	}
	for _, e := range w.due {
		if e.kind == inlineLink && len(w.tokens) > 0 {
			// "!" before a link would make it a picture.
			if t := &w.tokens[len(w.tokens)-1]; t.elem < 0 && strings.HasSuffix(t.text, "!") {
				t.text = t.text[:len(t.text)-1] + `\!`
			}
		}
		w.tokens = append(w.tokens, inlineToken{elem: w.n, kind: e.kind, open: true})
		w.open, w.nums, w.hrefs = append(w.open, e), append(w.nums, w.n), append(w.hrefs, e.href)
		w.n++
	}
	w.due = w.due[:0]
	body := strings.TrimRightFunc(trimmed, unicode.IsSpace)
	w.space = append(w.space, trimmed[len(body):]...)
	if n := len(w.open); n == 0 || w.open[n-1].kind != inlineCode {
		body = w.escape(body, link)
	}
	w.tokens = append(w.tokens, inlineToken{text: body, elem: -1})
}

// finish chooses how each element is written, and returns the Markdown.
//
// A run of "*" opens emphasis only if it is left-flanking and closes it
// only if it is right-flanking (CommonMark, Emphasis and strong emphasis):
// which it is depends on the characters on both sides of the whole run.
// Where a mark would not be read as the beginning or end it is, or could
// be read as another's, its element is written as an HTML element.
func (w *inlineWriter) finish() string {
	ts := w.tokens
	asHTML := make([]bool, w.n)
	starred := func(t *inlineToken) bool {
		return t.elem >= 0 && (t.kind == inlineStrong || t.kind == inlineEm) && !asHTML[t.elem]
	}
	first := func(t *inlineToken) rune { // its first character
		switch {
		case t.elem < 0:
			r, _ := utf8.DecodeRuneInString(t.text)
			return r
		case t.kind == inlineDel && !asHTML[t.elem]:
			return '~'
		case t.kind == inlineCode:
			return '`'
		case t.kind == inlineLink && t.open:
			return '['
		case t.kind == inlineLink:
			return ']'
		}
		return '<'
	}
	last := func(t *inlineToken) rune {
		switch {
		case t.elem < 0:
			r, _ := utf8.DecodeLastRuneInString(t.text)
			return r
		case t.kind == inlineLink && !t.open:
			return ')'
		case t.kind == inlineLink, t.kind == inlineCode, t.kind == inlineDel && !asHTML[t.elem]:
			return first(t)
		}
		return '>'
	}
	for pass := 0; ; pass++ {
		changed := false
		html := func(t *inlineToken) { asHTML[t.elem], changed = true, true }
		depth := 0 // the elements open that are written with "*"
		for i := 0; i < len(ts); {
			t := &ts[i]
			mark := t.elem >= 0 && inlineMarks[t.kind] != "" && !asHTML[t.elem]
			if !mark {
				i++
				continue
			}
			end := i + 1
			if t.kind != inlineDel {
				for end < len(ts) && starred(&ts[end]) {
					end++
				}
			}
			if pass == 8 { // hostile spans: each change made another
				for k := i; k < end; k++ {
					html(&ts[k])
				}
				i = end
				continue
			}
			before, after := ' ', ' '
			if i > 0 {
				before = last(&ts[i-1])
			}
			if end < len(ts) {
				after = first(&ts[end])
			}
			left := !isSpace(after) && (!maybePunct(after) || isSpace(before) || isPunct(before))
			right := !isSpace(before) && (!maybePunct(before) || isSpace(after) || isPunct(after))
			closes := false
			for k := i; k < end; k++ {
				switch t := &ts[k]; {
				case t.kind == inlineDel && (before == '~' || after == '~'):
					html(t) // not to be told from a run of three or more
				case !t.open:
					closes = true
					if !right {
						html(t)
					}
					if t.kind != inlineDel {
						depth--
					}
				case !left || closes || t.kind != inlineDel && depth > k-i && !isSpace(before) && (!isPunct(before) || isSpace(after) || maybePunct(after)):
					// Not the beginning of emphasis; or in one run with the
					// end of another; or, inside another, able to end it.
					html(t)
					if t.kind != inlineDel {
						depth++
					}
				case t.kind != inlineDel:
					depth++
				}
			}
			i = end
		}
		if !changed {
			break
		}
	}
	n := len(w.space)
	for i := range ts {
		n += len(ts[i].text) + 4
	}
	var sb strings.Builder
	sb.Grow(n)
	var fence string
	for i := range ts {
		t := &ts[i]
		switch {
		case t.elem < 0:
			sb.WriteString(t.text)
		case t.kind == inlineLink && t.open:
			sb.WriteByte('[')
		case t.kind == inlineLink:
			sb.WriteString("](" + linkDestination(w.hrefs[t.elem], false) + ")")
		case t.kind == inlineCode && t.open:
			// The text of the code is the token after it.
			fence = codeFence(ts[i+1:])
			sb.WriteString(fence)
		case t.kind == inlineCode:
			if strings.HasSuffix(fence, " ") {
				fence = " " + fence[:len(fence)-1]
			}
			sb.WriteString(fence)
		case inlineMarks[t.kind] != "" && !asHTML[t.elem]:
			sb.WriteString(inlineMarks[t.kind])
		case t.open:
			sb.WriteString("<" + inlineTags[t.kind] + ">")
		default:
			sb.WriteString("</" + inlineTags[t.kind] + ">")
		}
	}
	return sb.String()
}

// codeFence returns the mark that begins a code span over the text
// tokens at the start of ts: more backticks in a row than the text has,
// and a space where the text begins or ends with one.
func codeFence(ts []inlineToken) string {
	most, run := 0, 0
	edge := false
	var prev byte
	for k := range ts {
		if ts[k].elem >= 0 {
			break
		}
		s := ts[k].text
		edge = edge || k == 0 && s[0] == '`'
		for i := range len(s) {
			if s[i] == '`' {
				run++
				most = max(most, run)
			} else {
				run = 0
			}
			prev = s[i]
		}
	}
	fence := strings.Repeat("`", most+1)
	if edge || prev == '`' {
		fence += " "
	}
	return fence
}

func isSpace(r rune) bool { return unicode.IsSpace(r) }

// isPunct reports whether every version of CommonMark takes r for
// punctuation, and maybePunct whether one does: from 0.31 on, symbols
// beyond ASCII are.
func isPunct(r rune) bool {
	if r < utf8.RuneSelf {
		return isASCIIPunct(byte(r))
	}
	return unicode.IsPunct(r)
}

func maybePunct(r rune) bool { return isPunct(r) || r >= utf8.RuneSelf && unicode.IsSymbol(r) }

func isASCIIPunct(c byte) bool {
	return c > ' ' && c < 0x7F && !isASCIILetter(c) && (c < '0' || c > '9')
}

// escapeInline escapes the characters of a text without spans that
// inline Markdown would read as markup.
func escapeInline(s string) string {
	if !hasSpecial(s) {
		return s
	}
	return newInlineEscaper(s).escape(s, false)
}

// newInlineEscaper returns a writer that escapes the text s, which has no
// element in it.
func newInlineEscaper(s string) *inlineWriter {
	return &inlineWriter{stars: inlinePairs(s, '*'), tildes: inlinePairs(s, '~'), unders: inlinePairs(s, '_'),
		code: strings.Count(s, "`") > 1, tags: strings.Contains(s, ">")}
}

// escape escapes the characters of s, a piece of the text, that would be
// read as markup: "*" and "~" but between white space, "_" but inside a
// word or between white space, a backtick, "<" where a tag may begin, "&"
// where a character reference does, "](" and a backslash before
// punctuation; in a link, every bracket and backslash.
func (w *inlineWriter) escape(s string, link bool) string {
	special := inlineSpecial
	if link {
		special += "["
	}
	i := strings.IndexAny(s, special)
	if i < 0 {
		return s
	}
	var sb strings.Builder
	done := 0
	for ; i < len(s); i++ {
		c := s[i]
		esc := false
		switch c {
		case '*', '~', '_':
			end := i + 1
			for end < len(s) && s[end] == c {
				end++
			}
			before, after := w.before, w.after // 0: an element begins or ends there, or the text
			if i > 0 {
				before, _ = utf8.DecodeLastRuneInString(s[:i])
			}
			if end < len(s) {
				after, _ = utf8.DecodeRuneInString(s[end:])
			}
			switch {
			case c == '*' && w.stars, c == '~' && w.tildes, c == '_' && w.unders:
				// What cannot begin emphasis is left as it is, unless marks
				// are written, which it could end.
				own := c == '*' && w.ownStars || c == '~' && w.ownTildes
				left, right := mayFlank(before, after), mayFlank(after, before)
				esc = left || own && right
				if c == '_' && before != 0 && after != 0 && !isSpace(before) && !maybePunct(before) {
					esc = false // in a word
				}
			case c == '~' && w.ownStars:
				// GitHub's parser looks past a "~" for what stands beside a
				// "*": one that may stand beside a mark written is escaped.
				// Others are left, as in "https://example.org/~ada".
				esc = before == 0 || after == 0
			}
			sb.WriteString(s[done:i])
			for range end - i {
				if esc {
					sb.WriteByte('\\')
				}
				sb.WriteByte(c)
			}
			done, i = end, end-1
			continue
		case '`':
			esc = w.code
		case '<':
			if n := autolink(s[i:]); n > 0 && !link {
				// An address in angle brackets ("<a@example.org>") is left as
				// it is: it is shown, as a link, and messages are full of them.
				i += n - 1
				continue
			}
			// A tag; or, at the end of a piece, an address the mark after it
			// would be part of: "<**ada@example.org>".
			esc = w.tags && (i+1 == len(s) || isASCIILetter(s[i+1]) || s[i+1] == '/' || s[i+1] == '!' || s[i+1] == '?')
		case '&':
			esc = charReference(s[i:])
		case '[':
			esc = link
		case ']':
			esc = link || i+1 < len(s) && s[i+1] == '('
		case '\\':
			esc = link || i+1 == len(s) || s[i+1] == '\n' || isASCIIPunct(s[i+1])
		}
		if esc {
			sb.WriteString(s[done:i])
			sb.WriteByte('\\')
			done = i
		}
	}
	if done == 0 && sb.Len() == 0 {
		return s
	}
	sb.WriteString(s[done:])
	return sb.String()
}

// charReference reports whether s begins with what has the form of an
// HTML character reference ("&eacute;", "&#233;").
func charReference(s string) bool {
	i := 1
	if i < len(s) && s[i] == '#' {
		i++
	}
	from := i
	for i < len(s) && i-from < 32 && (isASCIILetter(s[i]) || s[i] >= '0' && s[i] <= '9') {
		i++
	}
	return i > from && i < len(s) && s[i] == ';'
}

// inlinePairs reports whether a run of c in s can end emphasis that one
// before it begins: otherwise each is read as the character it is.
func inlinePairs(s string, c byte) bool {
	opened := false
	for i := strings.IndexByte(s, c); i >= 0 && i < len(s); i++ {
		if s[i] != c {
			n := strings.IndexByte(s[i:], c)
			if n < 0 {
				break
			}
			i += n
		}
		end := i + 1
		for end < len(s) && s[end] == c {
			end++
		}
		before, after := ' ', ' '
		if i > 0 {
			before, _ = utf8.DecodeLastRuneInString(s[:i])
		}
		if end < len(s) {
			after, _ = utf8.DecodeRuneInString(s[end:])
		}
		left := !isSpace(after) && (!isPunct(after) || isSpace(before) || maybePunct(before))
		right := !isSpace(before) && (!isPunct(before) || isSpace(after) || maybePunct(after))
		if end-i > 1 && strings.HasSuffix(strings.TrimRight(s[:i], " \t"), "\n") && (end == len(s) || strings.HasPrefix(strings.TrimLeft(s[end:], " \t"), "\n")) {
			right = true // a line of nothing else: its first is escaped, after which the others can end emphasis
		}
		if c == '_' && left && right && !maybePunct(before) && !maybePunct(after) {
			left, right = false, false // inside a word
		}
		if right && opened {
			return true
		}
		opened = opened || left
		i = end - 1
	}
	return false
}

// beginsWithTag reports whether a line of inline Markdown begins with the
// tag of an element written as HTML, an address in angle brackets, or a
// code span of three backticks or more. The first begins no HTML block,
// as text follows the tag on the line, and the last no fenced code, as
// the line has its end too. A tag or a run of backticks in the text
// itself is escaped.
func beginsWithTag(line string) bool {
	line = strings.TrimLeft(line, " \t")
	if strings.HasPrefix(line, "```") {
		return true
	}
	if line == "" || line[0] != '<' {
		return false
	}
	if autolink(line) > 0 {
		return true
	}
	for _, name := range inlineTags {
		if name != "" && strings.HasPrefix(line[1:], name) && strings.HasPrefix(line[1+len(name):], ">") {
			return true
		}
	}
	return false
}

// escapeMarker escapes a block's marker, which stands in front of its
// text: a mark in it ("*", "**") could pair with one there.
func escapeMarker(s string) string {
	w := inlineWriter{stars: true, tildes: true, unders: true, code: true, tags: true, ownStars: true, ownTildes: true}
	return w.escape(s, false)
}

// mayFlank reports whether a run of marks with the character before it and
// the one after it may be left-flanking in some version of CommonMark; with
// the two exchanged, right-flanking. 0 stands for one that is not known.
func mayFlank(before, after rune) bool {
	return !isSpace(after) && (after == 0 || !isPunct(after) || before == 0 || isSpace(before) || maybePunct(before))
}

// autolink returns the length of the address in angle brackets that s, a
// "<" and what follows, begins with, 0 if it begins with none (CommonMark,
// Autolinks).
func autolink(s string) int {
	if len(s) < 2 || !isASCIILetter(s[1]) && (s[1] < '0' || s[1] > '9') {
		return 0
	}
	end := strings.IndexAny(s[1:], "<> \t\n") + 1
	if end < 2 || s[end] != '>' {
		return 0
	}
	addr := s[1:end]
	if scriptAddress(addr) {
		return 0 // a link to a reader, which it must not be
	}
	scheme, _, ok := strings.Cut(addr, "://")
	if len(addr) > 7 && strings.EqualFold(addr[:7], "mailto:") {
		return end + 1 // the one scheme without "//" that messages are full of; "<xsl:template>" is a tag
	}
	if !ok || len(scheme) < 2 || len(scheme) > 32 || strings.ContainsFunc(scheme, func(c rune) bool { return !strings.ContainsRune(addressChars[:65], c) }) {
		user, host, ok := strings.Cut(addr, "@")
		if !ok || strings.ContainsFunc(user, func(c rune) bool { return !strings.ContainsRune(addressChars, c) }) || host == "" || strings.ContainsFunc(host, func(c rune) bool { return !strings.ContainsRune(addressChars[:64], c) }) ||
			strings.HasPrefix(host, "-") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, "-") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
			return 0
		}
	}
	return end + 1
}

// scriptAddress reports whether an address is one that runs or holds what
// it names instead of leading to it: javascript:, vbscript: and data:.
// No link is written to one. The scheme is read as browsers read it: in
// any case, after spaces and control characters, with tabs and line ends
// anywhere in it.
func scriptAddress(href string) bool {
	var scheme [len("javascript")]byte
	n := 0
	for i := range len(href) {
		switch c := href[i]; {
		case c == '\t' || c == '\n' || c == '\r' || n == 0 && c <= ' ':
		case c == ':':
			s := string(scheme[:n])
			return s == "javascript" || s == "vbscript" || s == "data"
		case n == len(scheme) || !isASCIILetter(c):
			return false
		default:
			scheme[n] = c | 0x20
			n++
		}
	}
	return false
}

// addressChars are the characters of the name in a mail address; the
// first 64 those of its host, the first 65 those of a URL's scheme.
const addressChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-." + "+" + "!#$%&'*/=?^_`{|}~"

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package loss

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// Cap is a fixed bound of a library that can leave content out. Each is
// said once per part it left something out of, as limit.exceeded with
// severity error, with how much it left out; a bound that only bounds
// work loses nothing and is none. A library makes each of its bounds
// once, with NewCap, as a variable that does not change.
type Cap struct {
	what      string // what was left out and how, a clause
	one, many string // the unit counted
}

// NewCap returns a bound. what is a clause that says what was left out
// and how ("slides past 2000 were not read"), and one and many are the
// unit counted, for one and for more ("slide", "slides").
func NewCap(what, one, many string) *Cap { return &Cap{what: what, one: one, many: many} }

// Message is the text of the warning for n items a bound left out.
func (c *Cap) Message(n int64) string {
	unit := c.many
	if n == 1 {
		unit = c.one
	}
	return c.what + " (" + strconv.FormatInt(n, 10) + " " + unit + ")"
}

// Lost counts what the fixed bounds left out of one part, or of the
// document, bound by bound in the order met, so that the warnings come
// in an order that does not vary. The zero value is ready to use, and a
// nil *Lost counts nothing. Several goroutines may use it at once: what parts
// share (a chart, a master) may be read by any of them.
//
// It also carries what cleaning counted in the names and values read
// beside the text (Cleaned): they go where the bounds' counts go, and
// are said with them.
type Lost struct {
	mu      sync.Mutex
	counts  []count // of each bound met, in the order met
	cleaned clean.Counts
}

// count is what one bound left out.
type count struct {
	cap   *Cap
	n     int64
	bytes int64 // of a bound that cuts text: the bytes cut off
}

// Cleaned adds what cleaning a name or a value counted: control
// characters removed, and code points from U+0080 to U+009F read as
// windows-1252 characters or replaced by U+FFFD.
func (l *Lost) Cleaned(n clean.Counts) {
	if l == nil || n == (clean.Counts{}) {
		return
	}
	l.mu.Lock()
	l.cleaned.Add(n)
	l.mu.Unlock()
}

// TakeCleaned returns what Cleaned counted, and forgets it: for a reader
// that says it with what cleaning counted in its text, as one warning.
func (l *Lost) TakeCleaned() clean.Counts {
	if l == nil {
		return clean.Counts{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.cleaned
	l.cleaned = clean.Counts{}
	return n
}

// Prose is clean.String with clean.Prose for a name or a value read
// beside the text, counting what cleaning did (Cleaned).
func (l *Lost) Prose(s string) string {
	t, n := clean.StringCounts([]byte(s), clean.Prose)
	l.Cleaned(n)
	return t
}

// Add records that the bound c left n more items out.
func (l *Lost) Add(c *Cap, n int64) { l.AddCut(c, n, 0) }

// AddCut records that the bound c cut n more texts short, leaving bytes
// bytes out.
func (l *Lost) AddCut(c *Cap, n, bytes int64) {
	if l == nil || n <= 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	i := slices.IndexFunc(l.counts, func(k count) bool { return k.cap == c })
	if i < 0 {
		i = len(l.counts)
		l.counts = append(l.counts, count{cap: c})
	}
	k := &l.counts[i]
	k.n = satAdd(k.n, n)
	k.bytes = satAdd(k.bytes, max(bytes, 0))
}

// Merge adds what o counted to l, and leaves o as it is.
func (l *Lost) Merge(o *Lost) {
	if l == nil || o == nil || l == o {
		return
	}
	o.mu.Lock()
	counts, cleaned := slices.Clone(o.counts), o.cleaned
	o.mu.Unlock()
	for _, k := range counts {
		l.AddCut(k.cap, k.n, k.bytes)
	}
	l.Cleaned(cleaned)
}

// Name is clean.Name, counting a name it cuts under the bound c.
func (l *Lost) Name(c *Cap, s string) string {
	v, cut := clean.NameCut(s)
	if cut {
		l.AddCut(c, 1, Over(s))
	}
	return v
}

// Over returns how many bytes of a name the bound of Name and Label
// leaves out, 0 if it cuts nothing: the bytes of the name as it is
// written with no bound, less those kept. They are counted as written,
// not as read, since cleaning can write more than it read (a code point
// from U+0080 to U+009F, two bytes, is a character of three), and the
// bound is on what is written: a name within the bound as read can be
// cut, and one past it, whose bytes past the bound are control
// characters that cleaning removes, is not.
func Over(s string) int64 {
	return over(s, clean.MaxLabel)
}

// over is Over for a bound of limit bytes (clean.Bounded).
func over(s string, limit int) int64 {
	kept, cut := clean.Bounded(s, limit)
	if !cut {
		return 0
	}
	whole, _ := clean.Bounded(s, 3*len(s))
	return int64(max(len(whole)-len(kept), 1))
}

// NameOver counts a name over the bound c by over bytes (Over), where it
// is put in the output.
func (l *Lost) NameOver(c *Cap, over int64) {
	if over > 0 {
		l.AddCut(c, 1, over)
	}
}

// Label is clean.Label, counting a label it cuts under the bound c.
func (l *Lost) Label(c *Cap, s string) string {
	v, cut := clean.LabelCut(s)
	if cut {
		l.AddCut(c, 1, Over(s))
	}
	return v
}

// Address is clean.Address, counting an address it cuts under the bound
// c.
func (l *Lost) Address(c *Cap, s string) string {
	v, cut := clean.AddressCut(s)
	if cut {
		l.AddCut(c, 1, over(s, clean.MaxAddress))
	}
	return v
}

// Any reports whether anything was counted.
func (l *Lost) Any() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.counts) > 0 || l.cleaned != (clean.Counts{})
}

// Count returns what the bound c left out.
func (l *Lost) Count(c *Cap) int64 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.counts {
		if l.counts[i].cap == c {
			return l.counts[i].n
		}
	}
	return 0
}

// Warnings returns the warnings, one per bound, in the order met, and
// after them what Cleaned counted, in the words of Cleaned (the function),
// as counted in "names and values".
func (l *Lost) Warnings() []gofastcore.Warning {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []gofastcore.Warning
	for _, k := range l.counts {
		msg := k.cap.Message(k.n)
		if k.bytes > 0 {
			msg = strings.TrimSuffix(msg, ")") + ", " + strconv.FormatInt(k.bytes, 10) + " bytes left out)"
		}
		out = append(out, gofastcore.Warning{Code: gofastcore.WarnLimitExceeded, Severity: gofastcore.SeverityError, Message: msg})
	}
	Cleaned(func(severity gofastcore.Severity, code, message string) {
		out = append(out, gofastcore.Warning{Code: code, Severity: severity, Message: message})
	}, l.cleaned, "names and values")
	return out
}

// Take returns what was counted, and forgets it.
func (l *Lost) Take() *Lost {
	out := &Lost{}
	if l == nil {
		return out
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out.counts, out.cleaned = l.counts, l.cleaned
	l.counts, l.cleaned = nil, clean.Counts{}
	return out
}

// Reset forgets what was counted.
func (l *Lost) Reset() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.counts, l.cleaned = nil, clean.Counts{}
}

// Say gives the warnings to p, one per bound and then what Cleaned
// counted, forgets what was counted, and reports whether a bound left
// anything out.
func (l *Lost) Say(p *gofastcore.Part) bool {
	if !l.Any() {
		return false // the usual case, which need not copy anything
	}
	t := l.Take()
	for _, w := range t.Warnings() {
		p.Warn(w.Severity, w.Code, w.Message)
	}
	return len(t.counts) > 0
}

func satAdd(a, b int64) int64 {
	if a > 1<<62 || b > 1<<62 {
		return 1 << 62
	}
	return min(a+b, 1<<62)
}

// Names gathers what a warning that could repeat is about (parts that
// could not be read, references that lead nowhere), so that it is said
// once, with how many there are and the first few. The zero value is
// ready to use. Several goroutines may use it at once.
type Names struct {
	mu    sync.Mutex
	n     int64
	first []string
	seen  map[string]bool
}

// shown is how many names a warning lists.
const shown = 8

// Add counts one more, named name.
func (l *Names) Add(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n = satAdd(l.n, 1)
	l.keep(name)
}

// AddOnce counts name if it has not been counted before.
func (l *Names) AddOnce(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	if l.seen[name] {
		return
	}
	l.seen[name] = true
	l.n = satAdd(l.n, 1)
	l.keep(name)
}

func (l *Names) keep(name string) {
	if len(l.first) >= shown {
		return
	}
	if slices.Contains(l.first, name) {
		return
	}
	l.first = append(l.first, name)
}

// Len returns how many were counted.
func (l *Names) Len() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.n
}

// Message returns "N <noun> (a, b, ..., and K more)", with one or many as
// the noun, and forgets what was counted; "" if nothing was.
func (l *Names) Message(one, many string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.n == 0 {
		return ""
	}
	noun := many
	if l.n == 1 {
		noun = one
	}
	msg := strconv.FormatInt(l.n, 10) + " " + noun + " (" + strings.Join(l.first, ", ")
	if more := l.n - int64(len(l.first)); more > 0 {
		if len(l.first) > 0 {
			msg += ", "
		}
		msg += "and " + strconv.FormatInt(more, 10) + " more"
	}
	l.n, l.first, l.seen = 0, nil, nil
	return msg + ")"
}

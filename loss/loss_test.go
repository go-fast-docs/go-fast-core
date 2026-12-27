// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package loss

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

var (
	slides = NewCap("slides past 2 were not read", "slide", "slides")
	names  = NewCap("names longer than 4096 bytes were cut there", "name", "names")
)

func messages(ws []gofastcore.Warning) []string {
	var out []string
	for _, w := range ws {
		out = append(out, w.Code+": "+w.Message)
	}
	return out
}

// The warnings are one per bound, in the order the bounds were met, each
// with its count and the bytes cut, and after them what cleaning did.
func TestLost(t *testing.T) {
	var none *Lost
	none.Add(slides, 1)
	none.Cleaned(clean.Counts{Removed: 1})
	none.Merge(&Lost{})
	if none.Any() || none.Count(slides) != 0 || none.Warnings() != nil || none.Say(nil) {
		t.Error("a nil Lost counts")
	}
	var l Lost
	l.Add(slides, 0)
	l.AddCut(names, -1, 5)
	if l.Any() {
		t.Error("nothing left out is counted")
	}
	long := strings.Repeat("a", clean.MaxLabel) + "bcd"
	if got := l.Name(names, long); len(got) > clean.MaxLabel {
		t.Errorf("a name of %d bytes", len(got))
	}
	l.Label(names, "short")
	l.Add(slides, 1)
	l.NameOver(names, 7)
	l.Prose("a\x01b")
	var sum Lost
	sum.Add(slides, 3)
	sum.Merge(&l)
	want := []string{
		"limit.exceeded: slides past 2 were not read (4 slides)",
		"limit.exceeded: names longer than 4096 bytes were cut there (2 names, 10 bytes left out)",
	}
	got := messages(sum.Warnings())
	if len(got) != 3 || !slices.Equal(got[:2], want) || !strings.HasPrefix(got[2], gofastcore.WarnTextControlCharactersRemoved) {
		t.Errorf("got %q\nwant %q and the characters removed", got, want)
	}
	if got := messages(l.Warnings()); got[0] != "limit.exceeded: names longer than 4096 bytes were cut there (2 names, 10 bytes left out)" || got[1] != "limit.exceeded: slides past 2 were not read (1 slide)" {
		t.Errorf("merged from, or in another order: %q", got)
	}
	var p gofastcore.Part
	if !sum.Say(&p) || len(p.Warnings) != 3 || sum.Any() || sum.Say(&p) || len(p.Warnings) != 3 {
		t.Errorf("said once: %q", messages(p.Warnings))
	}
	l.Add(slides, math.MaxInt64)
	l.Add(slides, math.MaxInt64)
	if n := l.Count(slides); n <= 0 {
		t.Errorf("the count wrapped round: %d", n)
	}
	l.Reset()
	if l.Any() {
		t.Error("counted after Reset")
	}
}

// Over counts the bytes a name is cut by as they would be written.
func TestOver(t *testing.T) {
	for _, c := range []struct {
		name string
		want int64
	}{
		{strings.Repeat("a", clean.MaxLabel), 0},
		{strings.Repeat("a", clean.MaxLabel+2), 2},
		{strings.Repeat("a", clean.MaxLabel) + "\x01\x02", 0},
	} {
		if got := Over(c.name); got != c.want {
			t.Errorf("%d bytes: over by %d, want %d", len(c.name), got, c.want)
		}
	}
}

func TestNames(t *testing.T) {
	var l Names
	if l.Message("part", "parts") != "" {
		t.Error("a message of nothing")
	}
	l.Add("a.xml")
	if got := l.Message("part", "parts"); got != "1 part (a.xml)" {
		t.Error(got)
	}
	for _, n := range []string{"a", "b", "a"} {
		l.AddOnce(n)
	}
	if got := l.Message("part", "parts"); got != "2 parts (a, b)" {
		t.Error(got)
	}
	for i := range 10 {
		l.Add(string(rune('a' + i)))
	}
	if l.Len() != 10 {
		t.Error(l.Len())
	}
	if got := l.Message("part", "parts"); got != "10 parts (a, b, c, d, e, f, g, h, and 2 more)" {
		t.Error(got)
	}
}

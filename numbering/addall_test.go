// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package numbering

import (
	"fmt"
	"testing"
)

// TestUnknownFormatsAddAll checks the joining of the counters of the
// parts of a document: the order of the names, the bound on them, the
// numbers of the further formats, and counts of zero and below.
func TestUnknownFormatsAddAll(t *testing.T) {
	type add struct {
		format string
		n      int
	}
	counter := func(adds ...add) *UnknownFormats {
		u := &UnknownFormats{}
		for _, a := range adds {
			u.Add(a.format, a.n)
		}
		return u
	}
	var many []add // ten formats: eight named, two further
	for i := 1; i <= 10; i++ {
		many = append(many, add{fmt.Sprintf("f%d", i), i})
	}
	for _, c := range []struct {
		name  string
		parts []*UnknownFormats
		count int
		want  string
	}{
		{"nothing", []*UnknownFormats{{}, nil, {}}, 0, ""},
		{"one format in two parts", []*UnknownFormats{counter(add{"hebrew1", 5}), counter(add{"hebrew1", 7})}, 12,
			`12 label numbers in the numbering format "hebrew1" were written in decimal, as the format is not known`},
		{"the receiver's names first, then the other's", []*UnknownFormats{
			counter(add{"thaiLetters", 2}, add{"hebrew1", 1}),
			counter(add{"hex", 4}, add{"hebrew1", 3}),
		}, 10, `10 label numbers with a numbering format not known were written in decimal: 2 in "thaiLetters", 4 in "hebrew1", 4 in "hex"`},
		{"past the bound: the names past eight are counted together", []*UnknownFormats{
			counter(many[:6]...), // f1 to f6
			counter(add{"f9", 9}, add{"f2", 20}, add{"f10", 10}, add{"f7", 7}, add{"f8", 8}),
		}, 75, `75 label numbers with a numbering format not known were written in decimal: 1 in "f1", 22 in "f2", 3 in "f3", 4 in "f4", 5 in "f5", 6 in "f6", 9 in "f9", 10 in "f10", 15 in any other format`},
		{"the other's further formats stay further", []*UnknownFormats{
			counter(add{"a", 1}),
			counter(many...), // f9 and f10 are 19 numbers in any other format
		}, 56, `56 label numbers with a numbering format not known were written in decimal: 1 in "a", 1 in "f1", 2 in "f2", 3 in "f3", 4 in "f4", 5 in "f5", 6 in "f6", 7 in "f7", 27 in any other format`},
		{"both past the bound", []*UnknownFormats{counter(many...), counter(many...)}, 110,
			`110 label numbers with a numbering format not known were written in decimal: 2 in "f1", 4 in "f2", 6 in "f3", 8 in "f4", 10 in "f5", 12 in "f6", 14 in "f7", 16 in "f8", 38 in any other format`},
		{"a count of zero keeps its place and is not named", []*UnknownFormats{
			counter(add{"a", 2}, add{"a", -2}),
			counter(add{"b", 3}),
			counter(add{"a", 1}),
		}, 4, `4 label numbers with a numbering format not known were written in decimal: 1 in "a", 3 in "b"`},
		{"a part takes back what another counted", []*UnknownFormats{
			counter(add{"a", 2}, add{"b", 1}),
			counter(add{"a", -2}),
		}, 1, `1 label number in the numbering format "b" was written in decimal, as the format is not known`},
		{"below zero counts as nothing", []*UnknownFormats{counter(add{"a", -3}), counter(add{"b", 0})}, 0, ""},
	} {
		var doc UnknownFormats
		for _, p := range c.parts {
			doc.AddAll(p)
		}
		if got := doc.Count(); got != c.count {
			t.Errorf("%s: count %d, want %d", c.name, got, c.count)
		}
		if got := doc.Message(); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}

	// The other is not changed, and a counter added to itself is not.
	a, b := counter(add{"x", 1}), counter(add{"y", 2})
	a.AddAll(b)
	if b.Count() != 2 || len(b.named) != 1 {
		t.Errorf("the other was changed: %+v", b)
	}
	a.AddAll(a)
	if a.Count() != 3 {
		t.Errorf("a counter added to itself counts %d", a.Count())
	}

	// Where no part reaches the bound and all together do not, joining
	// the parts in the order of the document gives what one counter
	// gives for the whole document.
	doc := []add{{"a", 1}, {"b", 2}, {"a", 3}, {"c", 1}, {"b", -2}, {"d", 4}, {"a", 1}}
	whole := counter(doc...)
	for cut1 := 0; cut1 <= len(doc); cut1++ {
		for cut2 := cut1; cut2 <= len(doc); cut2++ {
			var joined UnknownFormats
			for _, p := range []*UnknownFormats{counter(doc[:cut1]...), counter(doc[cut1:cut2]...), counter(doc[cut2:]...)} {
				joined.AddAll(p)
			}
			if joined.Message() != whole.Message() || joined.Count() != whole.Count() {
				t.Errorf("cut at %d and %d: %q, want %q", cut1, cut2, joined.Message(), whole.Message())
			}
		}
	}
}

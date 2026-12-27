// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xmlscan

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// starts reads in and returns each Start token's name and namespace, and
// the error the scan ended with.
func starts(in string, o Options, reader bool) (string, *Scanner) {
	var s *Scanner
	if reader {
		s = New(strings.NewReader(in), &o)
	} else {
		s = NewBytes([]byte(in), &o)
	}
	var sb strings.Builder
	for k := s.Next(); k != EOF; k = s.Next() {
		if k == Start {
			fmt.Fprintf(&sb, "<%s %s> ", s.Name(), s.URI())
		}
	}
	fmt.Fprintf(&sb, "err %v", s.Err() != nil)
	return sb.String(), s
}

// The namespace declarations past MaxAttrs that are bound are those of
// the tag being opened, as it is read last: not those of a tag before it
// (one with a declaration past MaxAttrs at another place, one too deep to
// be opened), nor those the same tag gave when it was read before all of
// it was in the window. Each element is in the namespace it is in with
// every attribute kept, and nothing is counted but the attributes cut.
func TestLateDeclarationsAreOfTheirTag(t *testing.T) {
	for _, in := range []string{
		`<r><a k="1" xmlns:p="urn:a"><p:x/></a><bbbb kkkk="1" j="2" xmlns:q="urn:b" xml:space="x"><q:y/></bbbb><c xml:space="preserve" k="2"/></r>`,
		`<r><a k="1" xmlns:p="urn:a" xmlns:pp="urn:b" kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk="2" xmlns:ppp="urn:c"><p:x/><pp:x/><ppp:x/></a><c xml:space="preserve" k="2"><d xmlns="urn:b" k="3" xmlns:z="urn:a"><z:y/></d></c></r>`,
		`<r><a><b><c k="1" xmlns:p="urn:a"><p:x/></c></b></a><d xmlns:x="urn:b" k="1"><x:y/></d><e xmlnsk="2" k="1" xmlns:q="urn:a"><q:y/></e></r>`,
		// The tag after one too deep declares, but nothing past MaxAttrs:
		// the prefix of the tag too deep is not declared in it.
		`<r><a><b><c k="1" j="2" xmlns:p="urn:a"/></b></a><d xml:space="x"><p:y/></d></r>`,
		`<r><a k="1" j="2" xmlns:p="urn:a"/><d xml:space="x"><p:y/></d></r>`,
	} {
		for _, o := range []Options{{}, {Recover: true}, {MaxDepth: 3, FlattenDeep: true}, {MaxDepth: 3, Recover: true}} {
			o.Spaces = testSpaces
			want, _ := starts(in, o, false)
			for _, maxAttrs := range []int{1, 2} {
				for _, buffer := range []int{0, 16, 17, 32, 64} {
					o := o
					o.MaxAttrs, o.BufferSize = maxAttrs, buffer
					got, s := starts(in, o, buffer > 0)
					if got != want {
						t.Errorf("%s\n%+v:\n got %s\nwant %s", in, o, got, want)
					}
					if s.Err() == nil && !o.Recover && s.Stats.Malformed.Total() != 0 {
						t.Errorf("%s\n%+v: %s", in, o, s.Stats.Malformed.Message())
					}
					if s.Stats.AttrsCut == 0 {
						t.Errorf("%s\n%+v: no attribute cut: the test reads no declaration past MaxAttrs", in, o)
					}
				}
			}
		}
	}
}

// Skip of an empty element reads its End and counts nothing more, and it asks
// Interrupt as Skip of any other element does: every 1,024 constructs,
// each empty element passed over being one (CORE-R12).
func TestSkipEmptyElement(t *testing.T) {
	const n = 5000
	in := "<r>" + strings.Repeat(`<e a="1"/>`, n) + "<p>t</p></r>"
	read := func(o Options, skip bool) (s *Scanner, skipped int, text string) {
		s = NewBytes([]byte(in), &o)
		for k := s.Next(); k != EOF; k = s.Next() {
			switch {
			case skip && k == Start && string(s.Local()) == "e":
				depth := s.Depth()
				if !s.Skip() {
					continue
				}
				skipped++
				if s.Kind() != End || string(s.Local()) != "e" || s.Depth() != depth-1 {
					t.Fatalf("after Skip: %v %q at depth %d, want the End of e at depth %d", s.Kind(), s.Local(), s.Depth(), depth-1)
				}
			case k == Text:
				text += string(s.Text())
			}
		}
		return
	}
	for _, o := range []Options{{}, {Recover: true}, {DeepNames: true, MaxDepth: 1}} {
		// The counts are those of reading each element to its End.
		plain, _, _ := read(o, false)
		s, skipped, text := read(o, true)
		if s.Err() != nil || skipped != n || text != "t" || s.Stats != plain.Stats {
			t.Errorf("%+v: err %v, %d skipped, text %q, stats %+v, want %+v", o, s.Err(), skipped, text, s.Stats, plain.Stats)
		}
		// Asked now and then: once for every 1,024 passed over.
		calls := 0
		o.Interrupt = func() error { calls++; return nil }
		s, skipped, text = read(o, true)
		if s.Err() != nil || skipped != n || text != "t" || calls != n/1024 {
			t.Errorf("%+v: err %v, %d skipped, text %q, Interrupt asked %d times, want %d", o, s.Err(), skipped, text, calls, n/1024)
		}
		// Told to stop: the scan ends at the 1,024th.
		cancelled := errors.New("cancelled")
		calls = 0
		o.Interrupt = func() error { calls++; return cancelled }
		s, skipped, _ = read(o, true)
		if !errors.Is(s.Err(), cancelled) || calls != 1 || skipped != 1023 {
			t.Errorf("%+v: err %v, %d skipped, Interrupt asked %d times", o, s.Err(), skipped, calls)
		}
	}
}

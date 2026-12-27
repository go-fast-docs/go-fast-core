// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xmlscan

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// dupBinds are the prefixes the documents of these tests declare on their
// root, and "w", which the tag itself may declare.
var dupBinds = map[string]string{"p": "urn:a", "q": "urn:a", "u": "urn:b"}

// dupRef counts the duplicate attributes among names the plain way: an
// attribute is one if an attribute before it has its name, or, with
// expand, its local name under a prefix bound to the same namespace
// (but xmlns). binds are the prefixes in scope.
func dupRef(names []string, binds map[string]string, expand bool) int {
	same := func(a, b string) bool {
		if a == b {
			return true
		}
		pa, la, oka := strings.Cut(a, ":")
		pb, lb, okb := strings.Cut(b, ":")
		if !expand || !oka || !okb || pa == "" || pb == "" || la != lb || pa == "xmlns" || pb == "xmlns" {
			return false
		}
		ua, bounda := binds[pa]
		ub, boundb := binds[pb]
		return bounda && boundb && ua == ub
	}
	dups := 0
	for j := range names {
		for i := range j {
			if same(names[i], names[j]) {
				dups++
				break
			}
		}
	}
	return dups
}

// dupScan reads a document whose one element under the root has the
// attributes names, and returns the scanner at its end.
func dupScan(t *testing.T, names []string, o Options) *Scanner {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<r xmlns:p="urn:a" xmlns:q="urn:a" xmlns:u="urn:b"><e`)
	for _, n := range names {
		b.WriteString(" " + n + `="`)
		if n == "xmlns:w" {
			b.WriteString("urn:a")
		}
		b.WriteString(`"`)
	}
	b.WriteString("/></r>")
	o.MaxAttrs = 4096
	s := NewBytes([]byte(b.String()), &o)
	for s.Next() != EOF {
	}
	if s.Err() != nil {
		t.Fatalf("%v: %v", names, s.Err())
	}
	return s
}

// The duplicate attributes counted are those a plain look at every pair
// finds, however many attributes the tag has and however their names
// fall: two attributes, a few (compared pair by pair), more than eight
// (sorted by length and last byte), and names that share those (sorted
// again by a hash); with prefixes of one namespace, a prefix the tag
// declares itself, one not declared, and in an element read as part of
// its ancestor, where only the names as written count.
func TestDuplicateAttrsAsPlainCheck(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	locals := []func() string{
		func() string { return fmt.Sprintf("a%02dx", r.IntN(40)) },                    // one length and last byte
		func() string { return fmt.Sprintf("a%03dx", r.IntN(400)) },                   // the same, rarely repeated
		func() string { return strings.Repeat("n", 1+r.IntN(60)) },                    // by their lengths
		func() string { return "v" + string(rune('a'+r.IntN(26))) },                   // by their last bytes
		func() string { return []string{"id", "name", "style-name", "x"}[r.IntN(4)] }, // few names
	}
	for _, mode := range []struct {
		name   string
		o      Options
		expand bool
		prefix []string
	}{
		{"read", Options{}, true, []string{"", "", "p", "q", "u"}},
		{"recover", Options{Recover: true}, true, []string{"", "", "p", "q", "u", "z"}},
		{"flattened", Options{MaxDepth: 1, FlattenDeep: true}, false, []string{"", "", "p", "q", "u", "z"}},
	} {
		for round := range 3000 {
			n := 2 + r.IntN(8)
			switch round % 4 {
			case 1:
				n = 9 + r.IntN(24)
			case 2:
				n = 33 + r.IntN(100)
			case 3:
				n = 2 + r.IntN(400)
			}
			binds, prefixes := dupBinds, mode.prefix
			var names []string
			if round%5 == 0 {
				// The tag declares a prefix of its own, now and then twice.
				binds = map[string]string{"p": "urn:a", "q": "urn:a", "u": "urn:b", "w": "urn:a"}
				prefixes = append(prefixes[:len(prefixes):len(prefixes)], "w")
				names = append(names, "xmlns:w")
				if round%10 == 0 {
					names = append(names, "xmlns:w")
				}
			}
			local := locals[r.IntN(len(locals))]
			mixed := r.IntN(3) == 0
			for len(names) < n {
				if mixed {
					local = locals[r.IntN(len(locals))]
				}
				name := local()
				if p := prefixes[r.IntN(len(prefixes))]; p != "" {
					name = p + ":" + name
				}
				names = append(names, name)
			}
			r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
			s := dupScan(t, names, mode.o)
			if got, want := s.Stats.Malformed[RuleDuplicateAttr], dupRef(names, binds, mode.expand); got != want {
				t.Fatalf("%s: %d duplicates, want %d, in %v", mode.name, got, want, names)
			}
		}
	}
}

// Around the number of looks at which a tag's attributes are sorted again
// by a hash (twice their number), on both sides of it, the same
// duplicates are counted. Each tag has some names of one length and last
// byte, every pair of which is looked at, and others each of a length of
// its own, which need no look.
func TestDuplicateAttrsAroundTheSecondSort(t *testing.T) {
	var first, second int
	for n := 9; n <= 60; n++ {
		for alike := 2; alike < n && alike <= 14; alike++ {
			for _, repeat := range []bool{false, true} {
				var names []string
				for i := range alike {
					names = append(names, fmt.Sprintf("a%04dx", i))
				}
				for i := 0; len(names) < n; i++ {
					names = append(names, strings.Repeat("n", 7+i))
				}
				if repeat {
					// The last of the names alike once more, and one of
					// the others.
					names[len(names)-1] = names[alike-1]
					names = append(names, names[alike])
				}
				s := dupScan(t, names, Options{})
				if got, want := s.Stats.Malformed[RuleDuplicateAttr], dupRef(names, nil, true); got != want {
					t.Errorf("%d attributes, %d alike, repeat %v: %d duplicates, want %d", n, alike, repeat, got, want)
				}
				if repeat {
					continue
				}
				// Without a repeat, the looks of the first sort are the
				// pairs of the names alike.
				pairs, most := alike*(alike-1)/2, 2*n
				switch {
				case pairs <= most:
					first++
					if s.dupLooks != pairs {
						t.Errorf("%d attributes, %d alike: %d looks, want %d", n, alike, s.dupLooks, pairs)
					}
				default:
					second++
					// The second sort looks at no pair but for two hashes
					// that meet, which a tag of these sizes all but never
					// has.
					if s.dupLooks < most || s.dupLooks > most+n {
						t.Errorf("%d attributes, %d alike: %d looks, want %d and few more", n, alike, s.dupLooks, most)
					}
				}
			}
		}
	}
	if first == 0 || second == 0 {
		t.Errorf("%d tags sorted once, %d sorted twice: both are to be tested", first, second)
	}
}

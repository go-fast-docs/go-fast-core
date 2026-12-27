// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package ziprecover

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"testing"
)

// written is one member of an archive written by hand: stored or
// deflated, with its sizes in its header (desc 0) or after its data in a
// descriptor of desc bytes: 16 or 12, the sizes of four bytes each, with
// the signature in front or without; 24 or 20, the sizes of eight bytes
// each (the 64-bit kind), with it or without.
type written struct {
	name   string
	data   []byte
	stored bool
	desc   int
}

// writeCut writes the members one after another, each behind its header,
// and no directory: what a file cut short before its directory holds. A
// member with a descriptor has the flag for it and no sizes in its header,
// and one with a descriptor of the 64-bit kind needs version 45, as .NET
// writes them.
func writeCut(members []written) []byte { return writeCutHeaders(members, false) }

// writeCutHeaders is writeCut, and with marked, the header of each member
// with a descriptor gives both sizes as 0xFFFFFFFF, with an extra field of
// the 64-bit kind that holds zeros, as LibreOffice writes a member whose
// length it does not know when it writes the header.
func writeCutHeaders(members []written, marked bool) []byte {
	var b []byte
	le := binary.LittleEndian
	for _, m := range members {
		body, method := m.data, uint16(0)
		if !m.stored {
			var c bytes.Buffer
			fw, _ := flate.NewWriter(&c, flate.DefaultCompression)
			fw.Write(m.data)
			fw.Close()
			body, method = c.Bytes(), 8
		}
		sum := crc32.ChecksumIEEE(m.data)
		version, flags := uint16(20), uint16(0)
		if m.desc != 0 {
			flags = flagDescriptor
		}
		if m.desc >= 20 {
			version = 45
		}
		b = le.AppendUint32(b, sigLocal)
		b = le.AppendUint16(b, version)
		b = le.AppendUint16(b, flags)
		b = le.AppendUint16(b, method)
		b = le.AppendUint16(b, 0)    // time
		b = le.AppendUint16(b, 0x21) // date
		var extra []byte
		switch {
		case m.desc != 0 && marked:
			b = le.AppendUint32(b, 0)
			b = le.AppendUint32(b, 1<<32-1)
			b = le.AppendUint32(b, 1<<32-1)
			extra = append(le.AppendUint16(le.AppendUint16(nil, 1), 16), make([]byte, 16)...)
		case m.desc != 0:
			b = append(b, make([]byte, 12)...)
		default:
			b = le.AppendUint32(b, sum)
			b = le.AppendUint32(b, uint32(len(body)))
			b = le.AppendUint32(b, uint32(len(m.data)))
		}
		b = le.AppendUint16(b, uint16(len(m.name)))
		b = le.AppendUint16(b, uint16(len(extra)))
		b = append(b, m.name...)
		b = append(b, extra...)
		b = append(b, body...)
		if m.desc == 16 || m.desc == 24 {
			b = le.AppendUint32(b, sigDescriptor)
		}
		switch m.desc {
		case 16, 12:
			b = le.AppendUint32(b, sum)
			b = le.AppendUint32(b, uint32(len(body)))
			b = le.AppendUint32(b, uint32(len(m.data)))
		case 24, 20:
			b = le.AppendUint32(b, sum)
			b = le.AppendUint64(b, uint64(len(body)))
			b = le.AppendUint64(b, uint64(len(m.data)))
		}
	}
	return b
}

// wholeMembers checks that a cut archive gives every member whole, in
// order, and names none as broken off.
func wholeMembers(t *testing.T, what string, cut []byte, members []written) {
	t.Helper()
	rec, got, names, err := bothWays(t, cut, Limits{})
	if err != nil {
		t.Errorf("%s: %v", what, err)
		return
	}
	if rec == nil || rec.Members != len(members) || rec.Cut != "" || len(names) != len(members) {
		t.Errorf("%s: %+v, members %q, want %d and none broken off", what, rec, names, len(members))
	}
	for _, m := range members {
		if g, ok := got[m.name]; !ok || g.err != nil || g.data != string(m.data) {
			t.Errorf("%s: member %s: found %v, %d bytes of %d, %v", what, m.name, ok, len(g.data), len(m.data), g.err)
		}
	}
}

// A stored member whose sizes follow its data ends at its descriptor in
// each of the four forms, also when it is empty: the members after it are
// found, and it is not named as broken off. The forms of 24 and 20 bytes
// (the 64-bit kind) were not known for a stored member, only for a
// deflated one: the stored member was taken as the one the file ends
// inside, and every member after it was lost. An empty one with the
// 24-byte form lost them too.
func TestStoredDescriptorForms(t *testing.T) {
	text := bytes.Repeat([]byte("member text "), 40)
	picture := bytes.Repeat([]byte{0xFF, 0xD8, 'j'}, 300)
	for _, desc := range []int{16, 12, 24, 20} {
		for _, body := range [][]byte{picture, nil} {
			stored := written{"thumb.bin", body, true, desc}
			after := []written{
				{"b.txt", text, false, 24},
				{"c.txt", text, false, 16},
				{"d.bin", []byte("stored, its sizes in its header"), true, 0},
				{"e.txt", text, false, 0},
			}
			for _, c := range []struct {
				position string
				members  []written
			}{
				{"first", append([]written{stored}, after...)},
				{"in the middle", append([]written{{"a.txt", text, false, desc}, {"a2.txt", text, false, 0}, stored}, after...)},
				{"last", []written{{"a.txt", text, false, desc}, stored}},
				{"before another like it", []written{stored, {"again.bin", body, true, desc}, {"more.bin", picture[:100], true, desc}, {"b.txt", text, false, 0}}},
			} {
				what := fmt.Sprintf("a stored member of %d bytes, a descriptor of %d, %s", len(body), desc, c.position)
				wholeMembers(t, what, writeCut(c.members), c.members)
			}
		}
	}
}

// Inside a stored member, places that look like a descriptor of the
// 64-bit kind and fit in every way but one are not taken for its end.
func TestStoredFakeDescriptors64(t *testing.T) {
	le := binary.LittleEndian
	for _, desc := range []int{24, 20, 16, 12} {
		// descriptor appends one in the member's own form, for the bytes
		// before it, with its CRC-32 and second size as given.
		descriptor := func(b []byte, sum uint32, second int) []byte {
			k := len(b)
			if desc == 24 || desc == 16 {
				b = le.AppendUint32(b, sigDescriptor)
			}
			b = le.AppendUint32(b, sum)
			if desc >= 20 {
				return le.AppendUint64(le.AppendUint64(b, uint64(k)), uint64(second))
			}
			return le.AppendUint32(le.AppendUint32(b, uint32(k)), uint32(second))
		}
		fake := []byte("stored bytes, then ")
		// The signature alone, and a header's.
		fake = le.AppendUint32(fake, sigDescriptor)
		fake = append(fake, "PK\x03\x04 a header's signature, "...)
		// Sizes and CRC-32 fit, no header follows.
		fake = descriptor(fake, crc32.ChecksumIEEE(fake), len(fake))
		fake = append(fake, " no header here, "...)
		// Sizes fit and a header follows, the CRC-32 is another.
		fake = descriptor(fake, 0xdeadbeef, len(fake))
		fake = append(fake, "PK\x03\x04 and more, "...)
		// CRC-32 fits and a header follows, the second size is another.
		fake = descriptor(fake, crc32.ChecksumIEEE(fake), len(fake)+1)
		fake = append(fake, "PK\x03\x04 the end"...)
		members := []written{
			{"a.txt", []byte("first"), false, desc},
			{"fake.bin", fake, true, desc},
			{"after.txt", []byte("after"), false, desc},
			{"last.bin", []byte("last"), true, desc},
		}
		wholeMembers(t, fmt.Sprintf("a descriptor of %d", desc), writeCut(members), members)
	}
}

// A file that ends inside a stored member whose sizes follow it, or
// inside its descriptor, still names that member as broken off, in every
// form of the descriptor, and gives what is there of it.
func TestStoredCutInside(t *testing.T) {
	text := bytes.Repeat([]byte("member text "), 40)
	picture := bytes.Repeat([]byte{0xFF, 0xD8, 'j'}, 300)
	for _, desc := range []int{16, 12, 24, 20} {
		before := []written{{"a.txt", text, false, desc}}
		members := append(before[:1:1], written{"thumb.bin", picture, true, desc})
		whole := writeCut(members)
		start := len(writeCut(before)) + 30 + len("thumb.bin")
		for _, c := range []struct {
			what string
			end  int
		}{
			{"in the middle of its data", start + len(picture)/2},
			{"a byte short of its data's end", start + len(picture) - 1},
			{"at its data's end", start + len(picture)},
			{"in the middle of its descriptor", len(whole) - desc/2},
			{"a byte short of its descriptor's end", len(whole) - 1},
		} {
			what := fmt.Sprintf("a descriptor of %d, cut %s", desc, c.what)
			rec, got, _, err := bothWays(t, whole[:c.end], Limits{})
			if err != nil || rec == nil || rec.Members != 2 || rec.Cut != "thumb.bin" {
				t.Errorf("%s: %+v, %v, want 2 members and thumb.bin broken off", what, rec, err)
				continue
			}
			if g := got["a.txt"]; g.err != nil || g.data != string(text) {
				t.Errorf("%s: a.txt: %d bytes, %v", what, len(g.data), g.err)
			}
			// What is there of the member, and of its descriptor, which
			// nothing tells from its data; then an error.
			if g := got["thumb.bin"]; g.err == nil || g.data != string(whole[start:c.end]) {
				t.Errorf("%s: thumb.bin: %d bytes read of the %d there, error %v", what, len(g.data), c.end-start, g.err)
			}
		}
	}
}

// manyStored is a cut archive of n stored members whose sizes follow
// their data, each of about size bytes that are one place after another
// that looks like its descriptor and is followed by a header's signature,
// none with the right CRC-32.
func manyStored(n, size, desc int) ([]written, []byte) {
	le := binary.LittleEndian
	members := make([]written, 0, n)
	for j := range n {
		var d []byte
		for len(d)+desc+4 <= size {
			k := uint64(len(d))
			if desc == 16 || desc == 24 {
				d = le.AppendUint32(d, sigDescriptor)
			}
			d = le.AppendUint32(d, 0xdeadbeef)
			if desc >= 20 {
				d = le.AppendUint64(le.AppendUint64(d, k), k)
			} else {
				d = le.AppendUint32(le.AppendUint32(d, uint32(k)), uint32(k))
			}
			d = le.AppendUint32(d, sigLocal)
		}
		members = append(members, written{fmt.Sprintf("m%05d", j), d, true, desc})
	}
	return members, writeCut(members)
}

// Many stored members whose sizes follow their data are found reading
// the file a few times over, however many they are and however many
// places in them look like a descriptor: each was searched in a read of
// 64 KiB of its own, 2,000 members of 100 bytes in 386 times the file's
// size, the reading growing with the square of the number of members up
// to a file of 64 KiB and by 64 KiB a member from there on.
func TestStoredMembersShareReads(t *testing.T) {
	for _, desc := range []int{16, 12, 24, 20} {
		for _, size := range []int{0, 100, 2000} {
			for _, n := range []int{1000, 2000} {
				members, data := manyStored(n, size, desc)
				r := &countingReader{r: bytes.NewReader(data)}
				zr, rec, err := Open(r, int64(len(data)), Limits{})
				if err != nil || rec == nil || rec.Members != n || rec.Cut != "" || len(zr.File) != n {
					t.Fatalf("%d members of %d bytes, descriptors of %d: %+v, %v", n, size, desc, rec, err)
				}
				// The headers and names, the search and the CRC-32, and
				// archive/zip's reading of the directory made for them.
				if got := r.n.Load(); got > 4*int64(len(data)) {
					t.Errorf("%d members of %d bytes, descriptors of %d: %d bytes read for a file of %d", n, size, desc, got, len(data))
				}
				if n == 1000 && size == 100 {
					wholeMembers(t, fmt.Sprintf("%d members of %d bytes, descriptors of %d", n, size, desc), data, members)
				}
			}
		}
	}
}

// A header that gives its sizes as 0xFFFFFFFF, with an extra field of the
// 64-bit kind, and also says that the sizes follow the data, as
// LibreOffice writes every member whose length it does not know yet, is
// read as any member whose sizes follow it, stored or deflated, with each
// form of the descriptor: it ended the recovery, so that a cut document
// LibreOffice wrote so was left with its mimetype alone.
func TestMarkedSizesFollowTheData(t *testing.T) {
	text := bytes.Repeat([]byte("member text "), 40)
	picture := bytes.Repeat([]byte{0xFF, 0xD8, 'j'}, 300)
	for _, desc := range []int{24, 20, 16, 12} {
		members := []written{
			{"mimetype", []byte("application/vnd.oasis.opendocument.text"), true, 0},
			{"Configurations2/", nil, true, desc},
			{"content.xml", text, false, desc},
			{"Thumbnails/thumbnail.png", picture, true, desc},
			{"empty.xml", nil, false, desc},
			{"styles.xml", text, false, desc},
			{"last.bin", []byte("stored, its sizes in its header"), true, 0},
		}
		whole := writeCutHeaders(members, true)
		wholeMembers(t, fmt.Sprintf("marked headers, descriptors of %d", desc), whole, members)

		// The file ends inside a member with such a header: it is named
		// as broken off, and the members before it are whole. (A
		// deflated member whose data is whole is whole, whatever is left
		// of its descriptor.)
		for i, name := range []string{"content.xml", "Thumbnails/thumbnail.png"} {
			upTo := 3 + i
			start := len(writeCutHeaders(members[:upTo-1], true))
			end := len(writeCutHeaders(members[:upTo], true))
			for _, at := range []int{start + 30 + len(name) + 20 + (end-start-30-len(name)-20-desc)/2, end - 1} {
				what := fmt.Sprintf("marked headers, descriptors of %d, cut at %d in %s (%d to %d)", desc, at, name, start, end)
				rec, got, _, err := bothWays(t, whole[:at], Limits{})
				if name == "content.xml" && at == end-1 {
					if g := got[name]; err != nil || rec == nil || rec.Members != upTo || rec.Cut != "" || g.err != nil || g.data != string(text) {
						t.Errorf("%s: %+v, %v, want %d whole members", what, rec, err, upTo)
					}
					continue
				}
				if err != nil || rec == nil || rec.Members != upTo || rec.Cut != name {
					t.Errorf("%s: %+v, %v, want %d members and %s broken off", what, rec, err, upTo, name)
					continue
				}
				for _, m := range members[:upTo-1] {
					if g := got[m.name]; g.err != nil || g.data != string(m.data) {
						t.Errorf("%s: member %s: %d bytes of %d, %v", what, m.name, len(g.data), len(m.data), g.err)
					}
				}
				if g := got[name]; g.err == nil {
					t.Errorf("%s: %s read to its end without an error, %d bytes", what, name, len(g.data))
				}
			}
		}
	}
}

// A header that gives its sizes as 0xFFFFFFFF and does not say that they
// follow the data still ends the recovery there, with the members before
// it: its sizes stand in its extra field, and the file would be too large.
func TestMarkedSizesInTheHeader(t *testing.T) {
	text := bytes.Repeat([]byte("member text "), 40)
	members := []written{
		{"a.txt", text, false, 0},
		{"b.txt", text, false, 0},
		{"large.bin", []byte("stored"), true, 24},
		{"c.txt", text, false, 0},
	}
	data := writeCutHeaders(members, true)
	// The third header without the flag for a descriptor.
	at := len(writeCutHeaders(members[:2], true))
	if binary.LittleEndian.Uint16(data[at+6:]) != flagDescriptor {
		t.Fatal("not the header's flags")
	}
	binary.LittleEndian.PutUint16(data[at+6:], 0)
	rec, got, _, err := bothWays(t, data, Limits{})
	if err != nil || rec == nil || rec.Members != 2 || rec.Cut != "" || got["a.txt"].data != string(text) || got["b.txt"].data != string(text) {
		t.Errorf("%+v, %v, want the 2 members before it and none broken off", rec, err)
	}
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package langid

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// row is a row of the specification's table, as mslcid.txt has it.
type row struct {
	id   uint16
	text string // the second column, as written
	tag  string // the tag the row gives, "" for a row that gives none
	held bool   // the row gives its name before ", reserved"
}

// specification reads mslcid.txt again, apart from gen.go.
func specification(t testing.TB) []row {
	t.Helper()
	data, err := os.ReadFile("mslcid.txt")
	if err != nil {
		t.Fatal(err)
	}
	var rows []row
	for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		col1, col2, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("not a row: %q", line)
		}
		v, err := strconv.ParseUint(strings.TrimPrefix(col1, "0x"), 16, 16)
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		r := row{id: uint16(v), text: col2}
		switch {
		case strings.Contains(col2, " ") && !strings.Contains(col2, ", "):
			// A sentence: "Neither defined nor reserved".
		case strings.HasSuffix(col2, ", reserved"):
			r.held = true
			r.tag = strings.TrimSuffix(col2, ", reserved")
		case strings.Contains(col2, " ") && strings.Count(col2, " ") > 1:
			// A sentence with a comma in it.
		case col2 == "reserved":
		default:
			r.tag, _, _ = strings.Cut(col2, ", ")
			r.tag, _, _ = strings.Cut(r.tag, "_")
		}
		rows = append(rows, r)
	}
	return rows
}

// model is what Tag is to return for every 16-bit identifier, made
// from the rows by maps: the row's tag, or the one language of the
// identifier's low ten bits.
func model(rows []row) (tags map[uint16]string, primary map[uint16]string) {
	tags = map[uint16]string{}
	langs := map[uint16]map[string]bool{}
	for _, r := range rows {
		if r.tag == "" {
			continue
		}
		tags[r.id] = r.tag
		lang, _, _ := strings.Cut(r.tag, "-")
		if langs[r.id&0x3FF] == nil {
			langs[r.id&0x3FF] = map[string]bool{}
		}
		langs[r.id&0x3FF][lang] = true
	}
	primary = map[uint16]string{}
	for p, set := range langs {
		if len(set) == 1 {
			for lang := range set {
				primary[p] = lang
			}
		}
	}
	return tags, primary
}

// Every row of the specification's table that gives a tag is in the
// table with that tag, no other identifier is, and every identifier
// of 16 bits reads as the package's doc says.
func TestTableIsTheSpecification(t *testing.T) {
	rows := specification(t)
	tags, primary := model(rows)
	seen := map[uint16]bool{}
	for _, r := range rows {
		if seen[r.id] {
			t.Errorf("%#04x is in the specification's table twice", r.id)
		}
		seen[r.id] = true
	}
	if len(rows) != 482 || len(tags) != 454 || len(ids) != 454 || len(ends) != 454 {
		t.Fatalf("%d rows, %d with a tag, %d identifiers, %d ends; want 482, 454, 454, 454", len(rows), len(tags), len(ids), len(ends))
	}
	if int(ends[len(ends)-1]) != len(tagText) {
		t.Errorf("the tags end at %d of %d", ends[len(ends)-1], len(tagText))
	}
	for i := 1; i < len(ids); i++ {
		if ids[i-1] >= ids[i] {
			t.Errorf("ids not ascending, or one twice, at %d: %#04x, %#04x", i, ids[i-1], ids[i])
		}
		if ends[i-1] >= ends[i] {
			t.Errorf("ends not ascending at %d", i)
		}
	}
	for i := 1; i < len(primaries); i++ {
		if primaries[i-1] >= primaries[i] {
			t.Errorf("primaries not ascending at %d", i)
		}
	}
	if len(primaries) != len(primary) || len(primaryTag) != len(primaries) {
		t.Errorf("%d primary languages with one language, %d indexes, want %d", len(primaries), len(primaryTag), len(primary))
	}
	named, fallback, none := 0, 0, 0
	for id := 0; id <= 0xFFFF; id++ {
		want, ok := tags[uint16(id)]
		switch {
		case ok:
			named++
		case primary[uint16(id)&0x3FF] != "":
			want, ok = primary[uint16(id)&0x3FF], true
			fallback++
		default:
			none++
		}
		if got, gotOK := Tag(uint32(id)); got != want || gotOK != ok {
			t.Errorf("Tag(%#04x) = %q, %v, want %q, %v", id, got, gotOK, want, ok)
		}
	}
	// 138 primary languages have one language, with 64 identifiers
	// each, 401 of them named; the other 53 named ones are under the
	// six primary languages with more than one language.
	if named != 454 || fallback != 138*64-401 || none != 65536-138*64-53 {
		t.Errorf("%d named, %d by primary language, %d without a tag", named, fallback, none)
	}
}

// tagText is the constant tags, which a test's own tags hides.
const tagText = tags

// The rows whose tag is not the second column as written, or as
// written before ", reserved", are the two the package's doc names.
func TestRowsNotAsWritten(t *testing.T) {
	changed := map[uint16][2]string{}
	for _, r := range specification(t) {
		if r.tag != "" && r.tag != strings.TrimSuffix(r.text, ", reserved") {
			changed[r.id] = [2]string{r.text, r.tag}
		}
	}
	want := map[uint16][2]string{
		0x040A: {"es-ES_tradnl", "es-ES"},
		0x0467: {"ff-NG, ff-Latn-NG", "ff-NG"},
	}
	if fmt.Sprint(changed) != fmt.Sprint(want) {
		t.Errorf("rows not as written: %v, want %v", changed, want)
	}
}

// The rows the specification marks reserved and gives a name: each has
// that name as its tag, as the row writes it. 0x0C5F is "tmz-MA" in the
// specification, among the identifiers of tzm (0x045F tzm-Arab-MA,
// 0x085F tzm-Latn-DZ, 0x105F tzm-Tfng-MA); it may be a slip for
// "tzm-MA", and is given as written.
func TestReservedRowsThatNameATag(t *testing.T) {
	want := map[uint16]string{
		0x003D: "yi", 0x0058: "mni", 0x0066: "bin", 0x0069: "ibb",
		0x0071: "kr", 0x0076: "la", 0x0077: "so", 0x0079: "pap",
		0x0093: "quc", 0x0458: "mni-IN", 0x0459: "sd-Deva-IN", 0x0466: "bin-NG",
		0x0469: "ibb-NG", 0x0479: "pap-029", 0x0486: "qut-GT", 0x048D: "plt-MG",
		0x048E: "zh-yue-HK", 0x048F: "tdd-Tale-CN", 0x0490: "khb-Talu-CN", 0x0493: "quc-CO",
		0x0811: "ja-Ploc-JP", 0x082C: "az-Cyrl-AZ", 0x083F: "kk-Latn-KZ", 0x0843: "uz-Cyrl-UZ",
		0x0850: "mn-Mong-CN", 0x0851: "bo-BT", 0x0C5F: "tmz-MA", 0x2409: "en-029",
		0x3809: "en-ID", 0x4401: "ar-Ploc-SA", 0x4801: "ar-145", 0x5009: "en-BH",
		0x5409: "en-EG", 0x5809: "en-JO", 0x580A: "es-419", 0x5C09: "en-KW",
		0x6009: "en-TR", 0x6409: "en-YE", 0x783F: "kk-Cyrl", 0x7C3F: "kk-Latn",
		0xE40C: "fr-015",
	}
	held := map[uint16]string{}
	for _, r := range specification(t) {
		if !r.held {
			continue
		}
		held[r.id] = r.tag
		if r.text != r.tag+", reserved" {
			t.Errorf("%#04x: %q is not %q as written", r.id, r.tag, r.text)
		}
		if got, ok := Tag(uint32(r.id)); !ok || got != r.tag {
			t.Errorf("Tag(%#04x) = %q, %v, want %q", r.id, got, ok, r.tag)
		}
	}
	if len(want) != 41 || fmt.Sprint(held) != fmt.Sprint(want) {
		t.Errorf("reserved rows that name a tag:\n got %v\nwant %v", held, want)
	}
}

// The rows that give no tag: how many of each kind, and the six of
// them that have the language of their primary language, as any
// identifier the table does not name has.
func TestRowsWithoutATag(t *testing.T) {
	var bare, sentence int
	byPrimary := map[uint16]string{}
	for _, r := range specification(t) {
		if r.tag != "" {
			continue
		}
		if r.text == "reserved" {
			bare++
		} else {
			sentence++
		}
		if got, ok := Tag(uint32(r.id)); ok {
			byPrimary[r.id] = got
		}
	}
	if bare != 2 || sentence != 26 {
		t.Errorf("%d reserved, %d sentences; want 2, 26", bare, sentence)
	}
	// All six are "Neither defined nor reserved". The four of one
	// byte are under primary languages the table has in one reserved
	// row each (0x048D plt-MG, 0x048E zh-yue-HK, 0x048F tdd-Tale-CN,
	// 0x0490 khb-Talu-CN).
	want := map[uint16]string{0x008D: "plt", 0x008E: "zh", 0x008F: "tdd", 0x0090: "khb", 0x0827: "lt", 0x2008: "el"}
	if fmt.Sprint(byPrimary) != fmt.Sprint(want) {
		t.Errorf("rows without a tag read by their primary language: %v, want %v", byPrimary, want)
	}
}

// Every tag is well formed by BCP 47, and so is every language given
// for a primary language.
func TestTagsAreWellFormed(t *testing.T) {
	for i, id := range ids {
		tag := tagAt(i)
		if got, ok := Tag(uint32(id)); !ok || got != tag {
			t.Errorf("Tag(%#04x) = %q, %v, want %q", id, got, ok, tag)
		}
		if !wellFormed(tag) {
			t.Errorf("%#04x: %q is not a well-formed language tag", id, tag)
		}
	}
	for i, p := range primaries {
		lang, ok := Tag(uint32(p) | 0xFC00)
		if _, named := find(ids[:], p|0xFC00); named {
			t.Fatalf("%#04x is named", p|0xFC00)
		}
		if !ok || !wellFormed(lang) || strings.Contains(lang, "-") || !strings.HasPrefix(tagAt(int(primaryTag[i])), lang) {
			t.Errorf("primary language %#04x: %q, %v", p, lang, ok)
		}
	}
	for tag, want := range map[string]bool{
		"fr": true, "fr-FR": true, "zh-Hans": true, "sr-Latn-CS": true, "fr-029": true,
		"ca-ES-valencia": true, "qps-ploc": true, "qps-ploca": true, "chr-Cher-US": true,
		"zh-yue-HK": true, "de-DE-1996": true, "en-US-u-co-trad": true, "en-x-a": true,
		"": false, "es-ES_tradnl": false, "f": false, "fr-": false, "-fr": false, "fr--FR": false,
		"fr-F": false, "fr-FR-FR": false, "fr-FR-FRA": false, "fr-Latn-Latn": false, "FR": false,
		"en-x": false, "en-u": false, "abcdefghi": false, "en-toolongsubtag": false, "fr-é": false,
	} {
		if wellFormed(tag) != want {
			t.Errorf("wellFormed(%q) = %v", tag, !want)
		}
	}
}

// wellFormed reports whether tag is a langtag of RFC 5646, section 2.1
// (BCP 47), with its language in small letters as section 2.1.1
// recommends: a language of two or three letters with up to three
// extended languages, or of four to eight letters; a script; a region;
// variants; extensions; private use. It does not look the subtags up.
func wellFormed(tag string) bool {
	subs := strings.Split(tag, "-")
	alpha := func(s string) bool {
		for i := 0; i < len(s); i++ {
			if c := s[i] | 0x20; c < 'a' || c > 'z' {
				return false
			}
		}
		return s != ""
	}
	digit := func(s string) bool {
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		return s != ""
	}
	alnum := func(s string) bool {
		for i := 0; i < len(s); i++ {
			if !alpha(s[i:i+1]) && !digit(s[i:i+1]) {
				return false
			}
		}
		return s != ""
	}
	i := 0
	next := func(ok func(string) bool) bool {
		if i < len(subs) && ok(subs[i]) {
			i++
			return true
		}
		return false
	}
	lang := subs[0]
	if !alpha(lang) || len(lang) < 2 || len(lang) > 8 || lang != strings.ToLower(lang) {
		return false
	}
	i = 1
	if len(lang) <= 3 {
		for n := 0; n < 3 && next(func(s string) bool { return len(s) == 3 && alpha(s) }); n++ {
		}
	}
	next(func(s string) bool { return len(s) == 4 && alpha(s) })
	next(func(s string) bool { return len(s) == 2 && alpha(s) || len(s) == 3 && digit(s) })
	for next(func(s string) bool {
		return len(s) >= 5 && len(s) <= 8 && alnum(s) || len(s) == 4 && digit(s[:1]) && alnum(s)
	}) {
	}
	for i < len(subs) && len(subs[i]) == 1 && alnum(subs[i]) && subs[i] != "x" && subs[i] != "X" {
		i++
		if !next(func(s string) bool { return len(s) >= 2 && len(s) <= 8 && alnum(s) }) {
			return false
		}
		for next(func(s string) bool { return len(s) >= 2 && len(s) <= 8 && alnum(s) }) {
		}
	}
	if i < len(subs) && (subs[i] == "x" || subs[i] == "X") {
		i++
		if !next(func(s string) bool { return len(s) <= 8 && alnum(s) }) {
			return false
		}
		for next(func(s string) bool { return len(s) <= 8 && alnum(s) }) {
		}
	}
	return i == len(subs)
}

// What the package's doc says of each kind of value.
func TestContract(t *testing.T) {
	for _, c := range []struct {
		id   uint32
		want string
	}{
		// Named by the table.
		{0x0409, "en-US"}, {1033, "en-US"}, {0x0809, "en-GB"}, {0x0407, "de-DE"},
		{0x0009, "en"}, {0x0004, "zh-Hans"}, {0x7C04, "zh-Hant"}, {0x7804, "zh"},
		{0x0414, "nb-NO"}, {0x0814, "nn-NO"}, {0x041A, "hr-HR"}, {0x141A, "bs-Latn-BA"},
		{0x040A, "es-ES"}, {0x0C0A, "es-ES"}, {0x0467, "ff-NG"},
		{0x0501, "qps-ploc"}, {0x05FE, "qps-ploca"}, {0x09FF, "qps-plocm"},
		// Named by a row the table marks reserved.
		{0x2409, "en-029"}, {0x580A, "es-419"}, {0x082C, "az-Cyrl-AZ"}, {0x0843, "uz-Cyrl-UZ"},
		{0x0850, "mn-Mong-CN"}, {0x0058, "mni"}, {0x048E, "zh-yue-HK"}, {0x0493, "quc-CO"},
		{0x0851, "bo-BT"}, {0x0C5F, "tmz-MA"}, {0xE40C, "fr-015"},
		// No language.
		{0, ""}, {0x0400, ""}, {1024, ""}, {0x0800, ""}, {0x007F, ""},
		// A locale without an identifier of its own ([MS-LCID] 2.2.1).
		{0x0C00, ""}, {0x1000, ""}, {0x2000, ""}, {0x2400, ""}, {0x2800, ""},
		{0x2C00, ""}, {0x3000, ""}, {0x3400, ""}, {0x3800, ""}, {0x3C00, ""},
		{0x4000, ""}, {0x4400, ""}, {0x4800, ""}, {0x4C00, ""},
		// Reserved without a name, or under no primary language the
		// table names.
		{0xEEEE, ""}, {0xF2EE, ""}, {0x007B, ""}, {0x0489, ""}, {0xFFFF, ""},
		// Not named, under a primary language with one language.
		{0x400C, "fr"}, {0x7C09, "en"}, {0x6C0A, "es"}, {0x0C2C, "az"}, {0x4004, "zh"},
		{0x0901, "qps"}, {0x0858, "mni"}, {0x0827, "lt"},
		// Not named, under a primary language with more than one.
		{0x3C14, ""}, {0x341A, ""}, {0x0C2E, ""}, {0x283B, ""}, {0x1051, ""}, {0x145F, ""},
		// The sort order is passed over.
		{0x00010407, "de-DE"}, {0x0001040E, "hu-HU"}, {0x00010437, "ka-GE"},
		{0x00020804, "zh-CN"}, {0x00030404, "zh-TW"}, {0x00040411, "ja-JP"},
		{0x000F040C, "fr-FR"}, {0x0001E40C, "fr-015"}, {0x0001400C, "fr"},
		{0x0001007F, ""}, {0x00010000, ""}, {0x00010400, ""},
		// Over 20 bits.
		{0x00100409, ""}, {0x0010040C, ""}, {0x80000409, ""}, {0xFFFFFFFF, ""},
		{uint32(0xFFFFFBF4), ""}, // int32(-1036), as go-fast-rtf would pass it
	} {
		got, ok := Tag(c.id)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Tag(%#x) = %q, %v, want %q, %v", c.id, got, ok, c.want, c.want != "")
		}
	}
}

// The identifiers of French: the seventeen of the table, 2060 (fr-BE),
// 5132 (fr-LU) and 6156 (fr-MC) among them, and "fr" for every other.
func TestFrench(t *testing.T) {
	want := map[uint32]string{
		0x000C: "fr", 1036: "fr-FR", 2060: "fr-BE", 3084: "fr-CA", 4108: "fr-CH",
		5132: "fr-LU", 6156: "fr-MC", 0x1C0C: "fr-029", 0x200C: "fr-RE", 0x240C: "fr-CD",
		0x280C: "fr-SN", 0x2C0C: "fr-CM", 0x300C: "fr-CI", 0x340C: "fr-ML", 0x380C: "fr-MA",
		0x3C0C: "fr-HT", 0xE40C: "fr-015",
	}
	named := 0
	for id := uint32(0x0C); id <= 0xFFFF; id += 0x400 {
		tag, ok := Tag(id)
		if w, isNamed := want[id]; isNamed {
			named++
			if tag != w {
				t.Errorf("Tag(%#04x) = %q, want %q", id, tag, w)
			}
		} else if tag != "fr" || !ok {
			t.Errorf("Tag(%#04x) = %q, %v, want fr", id, tag, ok)
		}
	}
	if named != 17 {
		t.Errorf("%d identifiers of French named, want 17", named)
	}
	for i, id := range ids {
		tag := tagAt(i)
		if french := tag == "fr" || strings.HasPrefix(tag, "fr-"); french != (id&0x3FF == 0x0C) {
			t.Errorf("%#04x is %q", id, tag)
		}
	}
}

// msbinLidTag is lidTag of go-fast-msbin (internal/doc/lang.go) and
// rtfLangTag is langTag of go-fast-rtf (internal/reader/lists.go), at
// the commits libraries_test.go names, over their tables.
func msbinLidTag(lid uint16) string {
	if tag, ok := msbinTable[lid]; ok {
		return tag
	}
	if lid&0x3FF == 0x0C {
		return "fr"
	}
	return ""
}

func rtfLangTag(lang int32) string {
	if tag, ok := rtfTable[lang]; ok {
		return tag
	}
	if lang > 0 && lang&0x3FF == 0x0C {
		return "fr"
	}
	return ""
}

// Tag reads every entry of the two libraries' tables as they did, but
// for those listed here with the reason, and every other identifier as
// their functions did, but for the kinds counted here.
func TestAgreesWithTheLibraries(t *testing.T) {
	if len(msbinTable) != 410 || len(rtfTable) != 48 {
		t.Fatalf("%d entries of go-fast-msbin, %d of go-fast-rtf; want 410 and 48", len(msbinTable), len(rtfTable))
	}

	// The entries of a library's table this package reads otherwise.
	msbinDisagrees := map[uint16]string{
		// go-fast-msbin gave the specification's name whole,
		// "es-ES_tradnl", which is not a language tag: "_tradnl" names a
		// sort order. go-fast-rtf gave "es-ES".
		0x040A: "es-ES",
	}
	// The identifiers of this table go-fast-msbin's did not have: the
	// pseudo-locales, which the specification's table gives tags, and
	// the 41 rows it marks reserved and names, which go-fast-msbin left
	// out and this table has by their names (keep what the file
	// states: a file with such an identifier states that locale).
	msbinLacked := map[uint16]string{
		0x0501: "qps-ploc", 0x05FE: "qps-ploca", 0x09FF: "qps-plocm",
		0x003D: "yi", 0x0058: "mni", 0x0066: "bin", 0x0069: "ibb",
		0x0071: "kr", 0x0076: "la", 0x0077: "so", 0x0079: "pap",
		0x0093: "quc", 0x0458: "mni-IN", 0x0459: "sd-Deva-IN", 0x0466: "bin-NG",
		0x0469: "ibb-NG", 0x0479: "pap-029", 0x0486: "qut-GT", 0x048D: "plt-MG",
		0x048E: "zh-yue-HK", 0x048F: "tdd-Tale-CN", 0x0490: "khb-Talu-CN", 0x0493: "quc-CO",
		0x0811: "ja-Ploc-JP", 0x082C: "az-Cyrl-AZ", 0x083F: "kk-Latn-KZ", 0x0843: "uz-Cyrl-UZ",
		0x0850: "mn-Mong-CN", 0x0851: "bo-BT", 0x0C5F: "tmz-MA", 0x2409: "en-029",
		0x3809: "en-ID", 0x4401: "ar-Ploc-SA", 0x4801: "ar-145", 0x5009: "en-BH",
		0x5409: "en-EG", 0x5809: "en-JO", 0x580A: "es-419", 0x5C09: "en-KW",
		0x6009: "en-TR", 0x6409: "en-YE", 0x783F: "kk-Cyrl", 0x7C3F: "kk-Latn",
		0xE40C: "fr-015",
	}
	rtfDisagrees := map[int32]string{} // none

	for id, theirs := range msbinTable {
		got, _ := Tag(uint32(id))
		if want, listed := msbinDisagrees[id]; listed {
			if got != want || got == theirs {
				t.Errorf("go-fast-msbin %#04x %q: Tag gives %q, listed as %q", id, theirs, got, want)
			}
		} else if got != theirs {
			t.Errorf("go-fast-msbin %#04x is %q, Tag gives %q", id, theirs, got)
		}
	}
	for id, theirs := range rtfTable {
		got, _ := Tag(uint32(id))
		if want, listed := rtfDisagrees[id]; listed {
			if got != want || got == theirs {
				t.Errorf("go-fast-rtf %d %q: Tag gives %q, listed as %q", id, theirs, got, want)
			}
		} else if got != theirs {
			t.Errorf("go-fast-rtf %d is %q, Tag gives %q", id, theirs, got)
		}
	}

	lacked := map[uint16]string{}
	rtfLacks := 0
	for i, id := range ids {
		if _, has := msbinTable[id]; !has {
			lacked[id] = tagAt(i)
		}
		if _, has := rtfTable[int32(id)]; !has {
			rtfLacks++
		}
	}
	if len(msbinLacked) != 44 || fmt.Sprint(lacked) != fmt.Sprint(msbinLacked) {
		t.Errorf("go-fast-msbin's table lacks\n     %v\nwant %v", lacked, msbinLacked)
	}
	if rtfLacks != 454-48 {
		t.Errorf("go-fast-rtf's table lacks %d identifiers, want %d", rtfLacks, 454-48)
	}

	// Every identifier of 16 bits, through the libraries' functions.
	// What differs is of one of these kinds:
	//
	//   - listed: an entry of the library's table listed above;
	//   - named: the table here names an identifier the library's did
	//     not, which the library gave no tag, or "fr" for a French one;
	//   - primary: an identifier neither table names, which the library
	//     gave no tag since its language is not French, and which has
	//     the language of its primary language here.
	type kinds struct{ listed, named, namedFrench, primary int }
	var msbin, rtf kinds
	for id := 0; id <= 0xFFFF; id++ {
		got, _ := Tag(uint32(id))
		_, isNamed := find(ids[:], uint16(id))
		count := func(k *kinds, theirs string, inTheirs, listed bool) {
			switch {
			case got == theirs:
			case listed:
				k.listed++
			case isNamed && !inTheirs && theirs == "":
				k.named++
			case isNamed && !inTheirs && theirs == "fr" && strings.HasPrefix(got, "fr-"):
				k.namedFrench++
			case !isNamed && !inTheirs && theirs == "" && got != "" && !strings.Contains(got, "-"):
				k.primary++
			default:
				t.Errorf("%#04x: %q in a library, %q here", id, theirs, got)
			}
		}
		_, inMsbin := msbinTable[uint16(id)]
		_, listed := msbinDisagrees[uint16(id)]
		count(&msbin, msbinLidTag(uint16(id)), inMsbin, listed)
		_, inRTF := rtfTable[int32(id)]
		_, listed = rtfDisagrees[int32(id)]
		count(&rtf, rtfLangTag(int32(id)), inRTF, listed)
	}
	// By primary language: the 8,431 identifiers read so (138 primary
	// languages of 64 identifiers, less the 401 named), less the 47 of
	// French, which both libraries gave "fr" already. Named: for
	// go-fast-msbin the 44 its table lacks, 0xE40C among them, which
	// was "fr" and is "fr-015"; for go-fast-rtf the 406 its table
	// lacks, less 0x000C, which was "fr" by its rule for French and is
	// "fr" in the table, 13 of them French ("fr" before, "fr-BE" and
	// the like now).
	if want := (kinds{listed: 1, named: 43, namedFrench: 1, primary: 8384}); msbin != want {
		t.Errorf("go-fast-msbin: %+v, want %+v", msbin, want)
	}
	if want := (kinds{listed: 0, named: 392, namedFrench: 13, primary: 8384}); rtf != want {
		t.Errorf("go-fast-rtf: %+v, want %+v", rtf, want)
	}

	// Beyond 16 bits go-fast-rtf's function knew only French, by the
	// low ten bits of any positive value; go-fast-msbin's values are 16
	// bits.
	for _, c := range []struct {
		v            int32
		theirs, here string
	}{
		{0x0001040C, "fr", "fr-FR"}, // an LCID with a sort order
		{0x00010409, "", "en-US"},
		{0x0010040C, "fr", ""}, // over 20 bits: not an LCID
		{-1036, "", ""},
	} {
		got, _ := Tag(uint32(c.v))
		if theirs := rtfLangTag(c.v); theirs != c.theirs || got != c.here {
			t.Errorf("%#x: go-fast-rtf %q, here %q; want %q and %q", c.v, theirs, got, c.theirs, c.here)
		}
	}
}

// A lookup allocates nothing.
func TestTagAllocatesNothing(t *testing.T) {
	var n int
	allocs := testing.AllocsPerRun(100, func() {
		for id := uint32(0); id <= 0xFFFF; id += 7 {
			if tag, ok := Tag(id); ok {
				n += len(tag)
			}
		}
	})
	if allocs != 0 || n == 0 {
		t.Errorf("%v allocations a run", allocs)
	}
}

// benchIDs is a mix of what a document states: named identifiers,
// mostly, some read by their primary language and some without a tag.
var benchIDs = [...]uint32{
	0x0409, 0x040C, 0x0809, 0x0407, 0x080C, 0x140C, 0x0C0A, 0x0411,
	0x0804, 0x0419, 0x7C92, 0x2409, 0x0400, 0x0000, 0x7C09, 0x400C,
}

func BenchmarkTag(b *testing.B) {
	b.ReportAllocs()
	n := 0
	for i := 0; i < b.N; i++ {
		tag, _ := Tag(benchIDs[i%len(benchIDs)])
		n += len(tag)
	}
	if n == 0 {
		b.Fatal("no tag")
	}
}

// BenchmarkMap is the same lookups in a map built from the table, what
// the libraries had: for comparison.
func BenchmarkMap(b *testing.B) {
	m := make(map[uint32]string, len(ids))
	for i, id := range ids {
		m[uint32(id)] = tagAt(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	n := 0
	for i := 0; i < b.N; i++ {
		n += len(m[benchIDs[i%len(benchIDs)]])
	}
	if n == 0 {
		b.Fatal("no tag")
	}
}

// The listing the pull request gives of the primary languages with
// more than one language: kept true here.
func TestPrimaryLanguagesWithSeveral(t *testing.T) {
	langs := map[uint16][]string{}
	for i, id := range ids {
		lang, _, _ := strings.Cut(tagAt(i), "-")
		p := id & 0x3FF
		has := false
		for _, l := range langs[p] {
			has = has || l == lang
		}
		if !has {
			langs[p] = append(langs[p], lang)
		}
	}
	var several []string
	for p, l := range langs {
		if len(l) > 1 {
			sort.Strings(l)
			several = append(several, fmt.Sprintf("%#02x %s", p, strings.Join(l, " ")))
		}
	}
	sort.Strings(several)
	want := "0x14 nb nn no; 0x1a bs hr sr; 0x2e dsb hsb; 0x3b se sma smj smn sms; 0x51 bo dz; 0x5f tmz tzm"
	if got := strings.Join(several, "; "); got != want {
		t.Errorf("primary languages with more than one language: %s; want %s", got, want)
	}
	if len(langs)-len(several) != len(primaries) {
		t.Errorf("%d primary languages with one language, want %d", len(langs)-len(several), len(primaries))
	}
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package grid

import (
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// sheet is the cells of rows of text, "" for none, from the first row and
// column.
func sheet(rows ...[]string) *Sheet {
	sh := &Sheet{Given: func(int32) {}}
	for r, row := range rows {
		for c, text := range row {
			if text != "" {
				sh.Cells = append(sh.Cells, Cell{Text: text, Row: int32(r), Col: int32(c)})
			}
		}
	}
	return sh
}

func ranges(tables []Placed) string {
	var out []string
	for _, p := range tables {
		s := p.Block.Loc.Range
		if p.Block.Origin == gofastcore.OriginInferred {
			s += "?"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// The cells are cut along empty rows and columns into tables, marked as
// inferred; a declared table is taken as declared, with its name, and the
// cells it leaves are cut without it.
func TestRegions(t *testing.T) {
	rows := [][]string{
		{"a", "b", "", "x"},
		{"c", "d", "", "y"},
		{},
		{"e", "f"},
		{"g", ""},
	}
	if got := ranges(sheet(rows...).Regions(nil)); got != "A1:B2? D1:D2? A4:B5?" {
		t.Error(got)
	}
	sh := sheet(rows...)
	sh.Merges = []Rect{{R0: 3, C0: 0, R1: 3, C1: 1}}
	got := sh.Regions([]Declared{{At: Rect{R0: 0, C0: 0, R1: 1, C1: 1}, HeaderRows: 1, Name: "Sales"}})
	if ranges(got) != "A1:B2 D1:D2? A4:B5?" || sh.Shown != 3 {
		t.Fatal(ranges(got), sh.Shown)
	}
	b := got[0].Block
	if b.Table.HeaderRows != 1 || b.Attrs[gofastcore.AttrName] != "Sales" || !reflect.DeepEqual(b.Table.Rows, [][]string{{"a", "b"}, {"c", "d"}}) {
		t.Errorf("the declared table: %+v, %v", b.Table, b.Attrs)
	}
	if m := got[2].Block.Table.Merges; len(m) != 1 || m[0].ColSpan != 2 {
		t.Errorf("the merged cells: %+v", m)
	}
}

// Cells along a diagonal, with no empty row or column between them, make a
// table of each run and not one grid of nine million cells.
func TestSparse(t *testing.T) {
	sh := &Sheet{}
	for i := range int32(3000) {
		sh.Cells = append(sh.Cells, Cell{Text: "v", Row: i, Col: i})
	}
	for _, p := range sh.Regions(nil) {
		if p.R1 != p.Row {
			t.Fatalf("a table of rows %d to %d", p.Row, p.R1)
		}
	}
	if sh.Split != 1 {
		t.Errorf("%d regions split", sh.Split)
	}
}

// Order sorts the cells and keeps the first of two at one place.
func TestOrder(t *testing.T) {
	sh := &Sheet{Unsorted: true, HiddenRows: []int32{4, 1, 4}, HiddenCols: []Span{{Lo: 5, Hi: 6}, {Lo: 0, Hi: 1}, {Lo: 2, Hi: 3}},
		Cells: []Cell{{Text: "b", Row: 1}, {Text: "a", Col: 1}, {Text: "again", Row: 1}}}
	sh.Order()
	if len(sh.Cells) != 2 || sh.Cells[0].Text != "a" || sh.Cells[1].Text != "b" || sh.Twice != 1 {
		t.Errorf("%+v, %d twice", sh.Cells, sh.Twice)
	}
	if !reflect.DeepEqual(sh.HiddenRows, []int32{1, 4}) || !reflect.DeepEqual(sh.HiddenCols, []Span{{Lo: 0, Hi: 3}, {Lo: 5, Hi: 6}}) {
		t.Errorf("hidden: %v, %v", sh.HiddenRows, sh.HiddenCols)
	}
}

// What is declared not shown is marked on the table, each run of cells,
// rows and columns as one region.
func TestHidden(t *testing.T) {
	sh := sheet([]string{"a", "b"}, []string{"c", "d"}, []string{"e", "f"})
	sh.HiddenRows, sh.HiddenCols = []int32{1, 2}, []Span{{Lo: 1, Hi: 7}}
	sh.Cells[0].Hidden, sh.Cells[1].Hidden = gofastcore.DisplayHidden, gofastcore.DisplayHidden
	b := sh.Regions(nil)[0].Block
	want := []gofastcore.DisplayCells{
		{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2, Display: gofastcore.DisplayHidden},
		{Row: 1, Col: 0, RowSpan: 2, ColSpan: 2, Display: gofastcore.DisplayHidden},
		{Row: 0, Col: 1, RowSpan: 3, ColSpan: 1, Display: gofastcore.DisplayHidden},
	}
	if !reflect.DeepEqual(b.Table.Display, want) || b.Display != gofastcore.DisplayHidden {
		t.Errorf("%+v", b.Table.Display)
	}
}

// details gives each cell its place as a formula, with a number to give.
type details struct{ blank []gofastcore.CellDetail }

func (d *details) Detail(c *Cell, row, col int) (gofastcore.CellDetail, int32, bool) {
	return gofastcore.CellDetail{Row: row, Col: col, Formula: CellName(c.Row, c.Col)}, 7, c.Text != "plain"
}
func (d *details) Claim(r Rect, table int32) {}
func (d *details) BlankDetails(dst []gofastcore.CellDetail, r Rect, table int32, give bool) ([]gofastcore.CellDetail, int64) {
	if table != 0 && r.R0 != r.R1 || table == 0 {
		return append(dst, d.blank...), 0
	}
	return dst, 0
}

// The entries of the cells are asked for where they are to be given, and
// what is counted of each is given once; the tables of cells that show
// nothing come last.
func TestDetails(t *testing.T) {
	sh := sheet([]string{"a", "plain"})
	n := 0
	sh.Given, sh.Details = func(read int32) { n += int(read) }, &details{blank: []gofastcore.CellDetail{{Row: 5, Col: 2, Formula: "X"}}}
	sh.Cells[1].Read = 100
	got := sh.Regions(nil)
	if ranges(got) != "A1:B1? C6:C6?" || sh.Shown != 1 {
		t.Fatal(ranges(got), sh.Shown)
	}
	if c := got[0].Block.Table.Cells; len(c) != 1 || c[0].Formula != "A1" || n != 107 {
		t.Errorf("%+v, %d given", c, n)
	}
}

// The tables end where the text budget does, and say where.
func TestTextLimit(t *testing.T) {
	sh := sheet([]string{"a"}, []string{"b"}, []string{"c"}, nil, []string{"d"})
	_, sh.Room = gofastcore.WithTextBudgetFor(t.Context(), gofastcore.Limits{MaxTextBytes: gofastcore.BlockCost + 2*(gofastcore.RowCost+gofastcore.CellCost+1)}, 0)
	got := sh.Regions(nil)
	if ranges(got) != "A1:A2?" || got[0].Cut != 2 || sh.Cut == "" {
		t.Errorf("%s, cut %+v, %q", ranges(got), got, sh.Cut)
	}
}

func TestArrange(t *testing.T) {
	b := func(s string) gofastcore.Block { return gofastcore.Block{Text: s} }
	got := ""
	for _, b := range Arrange([]gofastcore.Block{b("0")}, []Placed{{Row: 2, Block: b("4")}, {Row: 1, Col: 1, Block: b("2")}, {Row: 1, Block: b("1")}, {Row: 1, Col: 1, Block: b("3")}}) {
		got += b.Text
	}
	if got != "01234" || RangeName(Rect{R0: 0, C0: 26, R1: 9, C1: 27}) != "AA1:AB10" {
		t.Error(got)
	}
}

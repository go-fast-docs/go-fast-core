// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package limittest

import (
	"fmt"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Rows is a table of many small rows: Count rows, each of Cells cells
// whose text is Text. What such a table holds is its rows and cells, not
// its text: on a 64-bit system, a row of one empty cell is 184 bytes of
// a document that records where each row is in the source
// (Table.RowLocs), and a row with no cell 168. A reader that takes only its cells' cost and text
// from the text budget keeps four times the rows of one empty cell that
// the limit is to hold (the model alone then held 118 to 147 MiB under a
// limit of 4 MiB, whose ceiling is 96), and every row that has no cell.
type Rows struct {
	Name  string
	Count int
	Cells int
	Text  string
}

// RowCount is how many rows each table of SmallRows has: twice what a
// MaxTextBytes of High holds of rows that take CellCost alone, the least
// a row with a cell ever took.
const RowCount = 2 * High / gofastcore.CellCost

// SmallRows are the tables CheckRows reads: rows of one empty cell, rows
// of one cell of one byte, and rows with no cell at all.
var SmallRows = []Rows{
	{Name: "rows of one empty cell", Count: RowCount, Cells: 1},
	{Name: "rows of one cell of one byte", Count: RowCount, Cells: 1, Text: "x"},
	{Name: "rows of no cell", Count: RowCount},
}

// Cost is what one row takes from the text budget: RowCost, and CellCost
// and the bytes of its text for each of its cells.
func (r Rows) Cost() int64 {
	return gofastcore.RowCost + int64(r.Cells)*int64(gofastcore.CellCost+len(r.Text))
}

// Fit is the most rows of the table a reader may keep under a
// MaxTextBytes of limit, as blocks of whatever number: what is left of
// the limit after one BlockCost, in rows of Cost, and no more than Count.
func (r Rows) Fit(limit int64) int {
	return int(min(max(limit-gofastcore.BlockCost, 0)/r.Cost(), int64(r.Count)))
}

// Stands is how many bytes the table stands for: what its rows hold in a
// document that records where each row is in the source, 168 bytes a
// row, 16 a cell (on a 64-bit system), and its text.
func (r Rows) Stands() int64 {
	return int64(r.Count) * (168 + int64(r.Cells)*int64(16+len(r.Text)))
}

// CheckRows checks that a reader of tables takes each row's cost from
// the text budget. For each table of SmallRows it calls read under a
// MaxTextBytes of Low and of High; read writes the table in its format
// (r.Count rows of r.Cells cells of r.Text), reads it under the limit
// with what makes a table cost most (the location of each row, the
// details of cells), and returns how many of the table's rows the
// document keeps, in all its blocks. CheckRows fails t if read returns
// an error, if the document keeps more rows than r.Fit(limit), if it
// keeps no row of a table whose rows have a cell, or, as Check does, if
// the run holds more than Ceiling(limit) or takes longer than 10 seconds
// (ten times that under the race detector). It logs what each run cost.
//
// name says which reader it is, for a library that has several ("docx",
// "pptx"). A format that cannot write the rows with no cell (a sheet has
// no row without a cell) returns 0 rows for them, which passes. A library
// adopts the cases with one call for each of its readers of tables:
//
//	limittest.CheckRows(t, "docx", func(r limittest.Rows, limit int64) (int, error) {
//		return rowsKept(tableOf(r.Count, r.Cells, r.Text), limit)
//	})
func CheckRows(t testing.TB, name string, read func(r Rows, limit int64) (kept int, err error)) {
	t.Helper()
	for _, r := range SmallRows {
		for _, limit := range []int64{Low, High} {
			checkRows(t, name, r, limit, read)
		}
	}
}

func checkRows(t testing.TB, name string, r Rows, limit int64, read func(r Rows, limit int64) (int, error)) {
	t.Helper()
	longest := 10 * time.Second
	if Race {
		longest *= 10
	}
	var (
		kept int
		err  error
	)
	u := Measure(func() { kept, err = read(r, limit) })
	what := fmt.Sprintf("%s, %d %s, limit %d MiB", name, r.Count, r.Name, limit>>20)
	t.Logf("%s: %d rows kept, %v", what, kept, u)
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if kept <= 0 && r.Cells > 0 {
		t.Errorf("%s: no row kept: the table was not read", what)
	}
	if fit := r.Fit(limit); kept > fit {
		t.Errorf("%s: %d rows kept, more than the %d the limit holds: a row takes %d bytes of it (RowCost %d, and for each of its %d cells CellCost %d and its text)",
			what, kept, fit, r.Cost(), gofastcore.RowCost, r.Cells, gofastcore.CellCost)
	}
	if u.Peak > Ceiling(limit) {
		t.Errorf("%s: held %.1f MiB, more than %.1f MiB (%d times the limit, and %d MiB); the table stands for %d MiB",
			what, mib(u.Peak), mib(Ceiling(limit)), Factor, Base>>20, r.Stands()>>20)
	}
	if u.Took > longest {
		t.Errorf("%s: took %v, longer than %v", what, u.Took.Round(time.Millisecond), longest)
	}
}

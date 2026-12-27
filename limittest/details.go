// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package limittest

import (
	"fmt"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// DetailRows are the tables CheckDetails reads: rows of one cell and
// rows of 64 cells, each cell with the text "1" and a detail
// (Table.Cells): a number in a sheet read with Options.Cells, which has
// its type and no string, or a cell that is a link. Each has more than
// twice the rows a MaxTextBytes of High holds when a detail takes
// nothing but its strings.
var DetailRows = []Rows{
	{Name: "rows of one cell with a detail", Count: 1 << 19, Cells: 1, Text: "1"},
	{Name: "rows of 64 cells with a detail each", Count: 1 << 15, Cells: 64, Text: "1"},
}

// TableCost is what a table takes from the text budget by the rule:
// BlockCost, RowCost for each row, CellCost and the bytes of its text for
// each cell, and DetailCost and the bytes of its strings (Href, Formula,
// Value) for each detail. A reader may take more (for what it records of
// rows and columns, for what it holds while it reads), never less.
func TableCost(t *gofastcore.Table) int64 {
	cost := int64(gofastcore.BlockCost)
	for _, row := range t.Rows {
		cost += gofastcore.RowCost
		for _, c := range row {
			cost += int64(gofastcore.CellCost + len(c))
		}
	}
	for _, d := range t.Cells {
		cost += int64(gofastcore.DetailCost + len(d.Href) + len(d.Formula) + len(d.Value))
	}
	return cost
}

// CheckDetails checks that a reader of tables takes the cost of each
// cell's detail from the text budget. For each table of DetailRows it
// calls read under a MaxTextBytes of Low and of High; read writes the
// table in its format (r.Count rows of r.Cells cells of r.Text, each
// such that the reader gives it a detail), reads it under the limit with
// the options that give details (Options.Cells, Options.Spans) and the
// location of each row, and returns the tables the document keeps of it.
// CheckDetails fails t if read returns an error, if the tables together
// cost more than the limit (TableCost), if they have no row or no
// detail, or, as Check does, if the run holds more than Ceiling(limit)
// or takes longer than 10 seconds (ten times that under the race
// detector). It logs what each run cost.
//
// name says which reader it is. A library adopts the cases with one call
// for each of its readers that give details:
//
//	limittest.CheckDetails(t, "xlsx", func(r limittest.Rows, limit int64) ([]*gofastcore.Table, error) {
//		return tablesOf(sheetOf(r.Count, r.Cells, r.Text), limit)
//	})
func CheckDetails(t testing.TB, name string, read func(r Rows, limit int64) (tables []*gofastcore.Table, err error)) {
	t.Helper()
	for _, r := range DetailRows {
		for _, limit := range []int64{Low, High} {
			checkDetails(t, name, r, limit, read)
		}
	}
}

func checkDetails(t testing.TB, name string, r Rows, limit int64, read func(r Rows, limit int64) ([]*gofastcore.Table, error)) {
	t.Helper()
	longest := 10 * time.Second
	if Race {
		longest *= 10
	}
	var (
		tables []*gofastcore.Table
		err    error
	)
	u := Measure(func() { tables, err = read(r, limit) })
	var cost int64
	rows, details := 0, 0
	for _, table := range tables {
		cost += TableCost(table)
		rows += len(table.Rows)
		details += len(table.Cells)
	}
	what := fmt.Sprintf("%s, %d %s, limit %d MiB", name, r.Count, r.Name, limit>>20)
	t.Logf("%s: %d rows and %d details kept, %v", what, rows, details, u)
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if rows == 0 || details == 0 {
		t.Errorf("%s: %d rows and %d details kept: the table was not read with its details", what, rows, details)
	}
	if cost > limit {
		t.Errorf("%s: the %d rows and %d details kept cost %d bytes, more than the limit of %d: a detail takes DetailCost (%d) and its strings, a cell CellCost (%d) and its text, a row RowCost (%d)",
			what, rows, details, cost, limit, gofastcore.DetailCost, gofastcore.CellCost, gofastcore.RowCost)
	}
	if u.Peak > Ceiling(limit) {
		t.Errorf("%s: held %.1f MiB, more than %.1f MiB (%d times the limit, and %d MiB)",
			what, mib(u.Peak), mib(Ceiling(limit)), Factor, Base>>20)
	}
	if u.Took > longest {
		t.Errorf("%s: took %v, longer than %v", what, u.Took.Round(time.Millisecond), longest)
	}
}

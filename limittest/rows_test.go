// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package limittest

import (
	"context"
	"errors"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// modelReader builds the table as a reader does that keeps nothing of
// its own: rows, the location of each row and, with detail, a CellDetail
// for each cell, all grown by append, a row at a time, each row taking
// rowCost and, for each cell, CellCost and its text from a budget of
// limit. It returns the rows kept.
func modelReader(rowCost int, detail bool) func(r Rows, limit int64) (int, error) {
	return func(r Rows, limit int64) (int, error) {
		_, budget := gofastcore.WithTextBudgetFor(context.Background(), gofastcore.Limits{MaxTextBytes: limit}, 0)
		defer budget.Close()
		if !budget.Take(gofastcore.BlockCost) {
			return 0, nil
		}
		table := &gofastcore.Table{}
		for i := 0; i < r.Count; i++ {
			if !budget.Take(rowCost + r.Cells*(gofastcore.CellCost+len(r.Text))) {
				break
			}
			var row []string
			for c := 0; c < r.Cells; c++ {
				row = append(row, strings.Clone(r.Text))
				if detail {
					table.Cells = append(table.Cells, gofastcore.CellDetail{Row: i, Col: c, Type: gofastcore.CellText})
				}
			}
			table.Rows = append(table.Rows, row)
			table.RowLocs = append(table.RowLocs, gofastcore.Location{Offset: int64(i), Length: 1})
		}
		if len(table.RowLocs) != len(table.Rows) {
			return 0, errors.New("a row without its location")
		}
		return len(table.Rows), nil
	}
}

// TestRowsArithmetic checks what a row takes and how many fit.
func TestRowsArithmetic(t *testing.T) {
	if RowCount != 2<<20 {
		t.Errorf("RowCount = %d", RowCount)
	}
	for _, c := range []struct {
		r           Rows
		cost        int64
		low, high   int
		standsBytes int64
	}{
		{SmallRows[0], 64, 65534, 262142, 184 * RowCount},
		{SmallRows[1], 65, 64525, 258109, 185 * RowCount},
		{SmallRows[2], 48, 87378, 349522, 168 * RowCount},
		{Rows{Count: 10, Cells: 5, Text: "0123456789"}, 178, 10, 10, 10 * (168 + 5*26)},
	} {
		if got := c.r.Cost(); got != c.cost {
			t.Errorf("%s: a row takes %d, want %d", c.r.Name, got, c.cost)
		}
		if lo, hi := c.r.Fit(Low), c.r.Fit(High); lo != c.low || hi != c.high {
			t.Errorf("%s: %d and %d rows fit, want %d and %d", c.r.Name, lo, hi, c.low, c.high)
		}
		if got := c.r.Stands(); got != c.standsBytes {
			t.Errorf("%s: stands for %d, want %d", c.r.Name, got, c.standsBytes)
		}
	}
	if got := SmallRows[0].Fit(100); got != 0 {
		t.Errorf("%d rows fit in less than a block's cost", got)
	}
}

// TestCheckRows checks the rule on the document model itself. A reader
// that takes RowCost for each row passes, with the location of every row
// and with a detail for every cell. One that takes its cells' cost alone
// (what every library took before RowCost) keeps more rows than the
// limit holds, and every row that has no cell: CheckRows says so, by
// the count of rows, at the lower limit alone here, so that this test
// stays small.
func TestCheckRows(t *testing.T) {
	r := &recorder{TB: t}
	CheckRows(r, "model", modelReader(gofastcore.RowCost, false))
	CheckRows(r, "model with details", modelReader(gofastcore.RowCost, true))
	if len(r.errors) != 0 {
		t.Errorf("a reader that takes RowCost: %q", r.errors)
	}

	for i, want := range []int{262136, 246716, RowCount} {
		r = &recorder{TB: t}
		kept := 0
		checkRows(r, "cells alone", SmallRows[i], Low, func(rows Rows, limit int64) (n int, err error) {
			if i == 2 {
				// Rows that take nothing are all kept: say so without
				// building two million of them.
				return rows.Count, nil
			}
			n, err = modelReader(0, false)(rows, limit)
			kept = n
			return n, err
		})
		if i != 2 && kept != want {
			t.Errorf("%s: a reader that takes its cells alone kept %d rows, want %d", SmallRows[i].Name, kept, want)
		}
		if len(r.errors) == 0 || !strings.Contains(r.errors[0], "rows kept, more than the") {
			t.Errorf("%s: a reader that takes its cells alone: %q", SmallRows[i].Name, r.errors)
		}
	}

	// A reader that errs, and one that reads no table at all.
	r = &recorder{TB: t}
	checkRows(r, "failing", SmallRows[0], Low, func(Rows, int64) (int, error) { return 1, errors.New("wrong") })
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "wrong") {
		t.Errorf("failing: %q", r.errors)
	}
	r = &recorder{TB: t}
	checkRows(r, "empty", SmallRows[0], Low, func(Rows, int64) (int, error) { return 0, nil })
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "no row kept") {
		t.Errorf("empty: %q", r.errors)
	}
	// A format that cannot write a row with no cell keeps none of them.
	r = &recorder{TB: t}
	checkRows(r, "no such rows", SmallRows[2], Low, func(Rows, int64) (int, error) { return 0, nil })
	if len(r.errors) != 0 {
		t.Errorf("no such rows: %q", r.errors)
	}
}

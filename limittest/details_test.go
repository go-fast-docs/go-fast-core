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

// detailReader builds the table as a reader does that keeps nothing of
// its own: rows, the location of each row and a detail for each cell
// (its type alone, or with a link of href), grown by append, each row
// taking RowCost and, for each cell, CellCost, its text, detailCost and
// the link from a budget of limit.
func detailReader(detailCost int, href string) func(r Rows, limit int64) ([]*gofastcore.Table, error) {
	return func(r Rows, limit int64) ([]*gofastcore.Table, error) {
		_, budget := gofastcore.WithTextBudgetFor(context.Background(), gofastcore.Limits{MaxTextBytes: limit}, 0)
		defer budget.Close()
		if !budget.Take(gofastcore.BlockCost) {
			return nil, nil
		}
		table := &gofastcore.Table{}
		for i := 0; i < r.Count; i++ {
			if !budget.Take(gofastcore.RowCost + r.Cells*(gofastcore.CellCost+len(r.Text)+detailCost+len(href))) {
				break
			}
			var row []string
			for c := 0; c < r.Cells; c++ {
				row = append(row, strings.Clone(r.Text))
				table.Cells = append(table.Cells, gofastcore.CellDetail{Row: i, Col: c, Type: gofastcore.CellNumber, Href: strings.Clone(href)})
			}
			table.Rows = append(table.Rows, row)
			table.RowLocs = append(table.RowLocs, gofastcore.Location{Offset: int64(i), Length: 1})
		}
		return []*gofastcore.Table{table}, nil
	}
}

func TestTableCost(t *testing.T) {
	table := &gofastcore.Table{
		Rows:  [][]string{{"a", "bc"}, {}, {""}},
		Cells: []gofastcore.CellDetail{{Type: gofastcore.CellNumber}, {Row: 2, Href: "#x", Formula: "A1", Value: "1.5"}},
	}
	// A block, three rows, three cells of three bytes, two details of
	// seven bytes.
	if got, want := TableCost(table), int64(128+3*48+3*16+3+2*24+7); got != want {
		t.Errorf("TableCost = %d, want %d", got, want)
	}
	if got := TableCost(&gofastcore.Table{}); got != gofastcore.BlockCost {
		t.Errorf("an empty table costs %d", got)
	}
	// Each table has more than twice the rows the higher limit holds
	// when a detail takes nothing.
	for _, r := range DetailRows {
		if held := int(High / r.Cost()); r.Count < 2*held {
			t.Errorf("%s: %d rows, and the limit holds %d without DetailCost", r.Name, r.Count, held)
		}
	}
}

// TestCheckDetails checks the rule on the document model itself. A
// reader that takes DetailCost for each detail passes, with details of a
// type alone and with a link each. One that takes the strings of a
// detail alone (what every library took before DetailCost) keeps tables
// that cost more than the limit: CheckDetails says so, at the lower
// limit alone here, so that this test stays small.
func TestCheckDetails(t *testing.T) {
	r := &recorder{TB: t}
	CheckDetails(r, "model", detailReader(gofastcore.DetailCost, ""))
	CheckDetails(r, "model with links", detailReader(gofastcore.DetailCost, "#anchor"))
	if len(r.errors) != 0 {
		t.Errorf("a reader that takes DetailCost: %q", r.errors)
	}
	for _, rows := range DetailRows {
		r = &recorder{TB: t}
		checkDetails(r, "strings alone", rows, Low, detailReader(0, ""))
		if len(r.errors) == 0 || !strings.Contains(r.errors[0], "more than the limit") {
			t.Errorf("%s: a reader that takes a detail's strings alone: %q", rows.Name, r.errors)
		}
	}
	// A reader that errs, and one that gives no detail.
	r = &recorder{TB: t}
	checkDetails(r, "failing", DetailRows[0], Low, func(Rows, int64) ([]*gofastcore.Table, error) {
		return []*gofastcore.Table{{Rows: [][]string{{"1"}}, Cells: []gofastcore.CellDetail{{Type: gofastcore.CellNumber}}}}, errors.New("wrong")
	})
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "wrong") {
		t.Errorf("failing: %q", r.errors)
	}
	r = &recorder{TB: t}
	checkDetails(r, "no details", DetailRows[0], Low, func(Rows, int64) ([]*gofastcore.Table, error) {
		return []*gofastcore.Table{{Rows: [][]string{{"1"}}}}, nil
	})
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "not read with its details") {
		t.Errorf("no details: %q", r.errors)
	}
}

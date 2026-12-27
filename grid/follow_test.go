// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package grid

import "testing"

// Follow gives a note the place of the table whose cells hold it: the
// inner one where a table's rectangle holds another's, the one that holds
// its row where two tables lie one under the other, and none where it is
// outside every table, even between tables side by side.
func TestFollow(t *testing.T) {
	tables := []Placed{
		{Row: 0, Col: 0, R1: 9, C1: 9},       // 0: a frame round table 1
		{Row: 2, Col: 2, R1: 4, C1: 4},       // 1: inside the frame
		{Row: 20, Col: 0, R1: 29, C1: 1},     // 2: a table
		{Row: 30, Col: 0, R1: 39, C1: 1},     // 3: another right under it
		{Row: 20, Col: 3, R1: 20, C1: 3},     // 4: one cell beside it
		{Row: 20, Col: 6, R1: 20, C1: 8},     // 5: further along the row
		{Row: 50, Col: 100, R1: 60, C1: 200}, // 6: far off
	}
	type cell struct{ row, col int32 }
	cases := []struct{ at, want cell }{
		{cell{0, 0}, cell{0, 0}},
		{cell{9, 9}, cell{0, 0}},
		{cell{3, 3}, cell{2, 2}},
		{cell{3, 5}, cell{0, 0}},
		{cell{25, 1}, cell{20, 0}},
		{cell{35, 0}, cell{30, 0}},
		{cell{20, 2}, cell{20, 2}}, // between tables side by side
		{cell{20, 3}, cell{20, 3}},
		{cell{20, 7}, cell{20, 6}},
		{cell{21, 7}, cell{21, 7}}, // below a table of one row
		{cell{55, 150}, cell{50, 100}},
		{cell{45, 0}, cell{45, 0}},
	}
	// Given out of order, as the comments of a file may be.
	notes := make([]Placed, len(cases))
	for i := range cases {
		c := cases[len(cases)-1-i].at
		notes[i] = Placed{Row: c.row, Col: c.col, Seq: len(cases) - 1 - i}
	}
	Follow(tables, notes)
	for _, n := range notes {
		c := cases[n.Seq]
		if (cell{n.Row, n.Col}) != c.want {
			t.Errorf("note at %v placed at %d,%d, want %v", c.at, n.Row, n.Col, c.want)
		}
	}
	for i := 1; i < len(notes); i++ {
		a, b := cases[notes[i-1].Seq].at, cases[notes[i].Seq].at
		if a.row > b.row || a.row == b.row && a.col > b.col {
			t.Errorf("notes out of the order of their cells: %v before %v", a, b)
		}
	}
}

// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore_test

import (
	"fmt"

	"github.com/go-fast-docs/go-fast-core"
)

// A document as an extractor returns it, written as Markdown and as text.
func ExampleDocument_Markdown() {
	doc := &gofastcore.Document{Parts: []gofastcore.Part{{
		Kind: gofastcore.PartBody, Number: 1,
		Blocks: []gofastcore.Block{
			{Kind: gofastcore.KindHeading, Level: 1, Text: "Report"},
			{Kind: gofastcore.KindParagraph, Text: "Sales rose by 12 %."},
		},
	}}}
	fmt.Println(doc.Markdown())
	// Output:
	// # Report
	//
	// Sales rose by 12 %.
}

package gofastcore

import (
	"io"
	"testing"
)

// BenchmarkMarkdownImages: a page of pictures, each with an alternative
// text and an ID.
func BenchmarkMarkdownImages(b *testing.B) {
	d := New("x")
	p := Part{Kind: PartBody, Number: 1}
	for range 1000 {
		p.Blocks = append(p.Blocks, Block{Kind: KindImage, Text: "Vue du port", Image: &Image{ID: "https://example.org/port.jpg"}})
	}
	d.Parts = []Part{p}
	b.ReportAllocs()
	for b.Loop() {
		if err := d.WriteMarkdown(io.Discard, nil); err != nil {
			b.Fatal(err)
		}
	}
}

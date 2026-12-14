package blocktext

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// BenchmarkAppend builds a block from a paragraph of text in each mode:
// what a reader pays for the text of a block, cleaning included.
func BenchmarkAppend(b *testing.B) {
	for _, c := range []struct{ name, text string }{
		{"plain", strings.Repeat("The quarterly figures for the northern region, as reported. ", 20)},
		{"accented", strings.Repeat("Les chiffres trimestriels de la région du nord, « tels que déclarés » : 12 785 €. ", 20)},
		{"cjk", strings.Repeat("北部地域の四半期の数字", 60)},
	} {
		src := []byte(c.text)
		for _, m := range []struct {
			name string
			mode Mode
		}{{"collapse", Collapse}, {"keep", Keep}} {
			b.Run(c.name+"/"+m.name, func(b *testing.B) {
				bt := Builder{Flags: clean.Ligatures}
				b.SetBytes(int64(len(src)))
				for b.Loop() {
					bt.Append(src, m.mode)
					bt.Reset()
				}
			})
		}
	}
}

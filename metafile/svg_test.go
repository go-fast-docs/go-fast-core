// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package metafile

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	"io"
	"strings"
	"testing"
	"time"
)

// drawn returns a metafile as SVG, which has to be well formed and to have
// no script and no address but data.
func drawn(t testing.TB, name string, data []byte) (string, bool) {
	t.Helper()
	svg, exact, err := SVG(context.Background(), data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	sound(t, name, svg)
	return string(svg), exact
}

func sound(t testing.TB, name string, svg []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(svg))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("%s: not well formed: %v", name, err)
		}
		e, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if strings.EqualFold(e.Name.Local, "script") {
			t.Fatalf("%s: a script", name)
		}
		for _, a := range e.Attr {
			switch {
			case a.Name.Local == "href" && !strings.HasPrefix(a.Value, "data:image/png;base64,"),
				strings.HasPrefix(a.Name.Local, "on"):
				t.Fatalf("%s: the attribute %s=%.40q", name, a.Name.Local, a.Value)
			case a.Name.Local != "href" && a.Name.Local != "font-family" && (strings.Contains(a.Value, "NaN") || strings.Contains(a.Value, "Inf")):
				t.Fatalf("%s: no number in %s=%.80q", name, a.Name.Local, a.Value)
			}
		}
	}
}

func TestSVG(t *testing.T) {
	red := []int{1, 0, 0xFF, 0}        // of EMR_CREATEBRUSHINDIRECT: the index, the style, the colour, the hatch
	pen := []int{2, 0, 3, 0, 0xFF0000} // of EMR_CREATEPEN: the index, the style, the width, no height, the colour
	emf := func() *emfFile {
		return drawing().rec(emrCreateBrushIndirect, red).rec(emrCreatePen, pen).rec(emrSelectObject, []int{1}).rec(emrSelectObject, []int{2})
	}
	wmf := func() *wmfFile {
		return placedWMF().rec(metaCreateBrush, []int{0, 0xFF, 0, 0}).rec(metaSelectObject, []int{0}).
			rec(metaCreatePen, []int{0, 3, 0, 0, 0xFF}).rec(metaSelectObject, []int{1})
	}
	const both = ` fill="#ff0000" stroke="#0000ff" stroke-width="3"/>`
	for _, c := range []struct {
		name  string
		data  []byte
		want  []string
		exact bool
	}{
		{"rectangle", emf().rec(emrRectangle, []int{10, 20, 30, 40}).bytes(), []string{`<path d="M10 20L30 20 30 40 10 40z"` + both}, true},
		{"rectangle, WMF", wmf().rec(metaRectangle, []int{40, 30, 20, 10}).bytes(), []string{`<path d="M10 20L30 20 30 40 10 40z"` + both}, true},
		{"line", emf().rec(emrMoveToEx, []int{1, 2}).rec(emrLineTo, []int{3, 4}).rec(emrLineTo, []int{5, 6}).bytes(),
			[]string{`<path d="M1 2L3 4M3 4L5 6" fill="none" stroke="#0000ff" stroke-width="3"/>`}, true},
		{"ellipse", emf().rec(emrEllipse, []int{0, 0, 20, 10}).bytes(), []string{`<path d="M20 5C20 7.76142 `, both}, true},
		{"polygon", emf().rec(emrPolygon, []int{0, 0, 9, 9, 3, 1, 1, 9, 1, 5, 9}).bytes(), []string{`d="M1 1L9 1L5 9z"` + both}, true},
		{"curve", emf().rec(emrPolyBezier, []int{0, 0, 9, 9, 4, 1, 1, 2, 5, 6, 7, 9, 9}).bytes(), []string{`d="M1 1C2 5 6 7 9 9" fill="none"`}, true},
		{"path", emf().rec(emrBeginPath, nil).rec(emrMoveToEx, []int{1, 1}).rec(emrLineTo, []int{9, 1}).rec(emrLineTo, []int{9, 9}).
			rec(emrCloseFigure, nil).rec(emrEndPath, nil).rec(emrStrokeAndFillPath, []int{0, 0, 9, 9}).bytes(),
			[]string{`<path d="M1 1L9 1L9 9z"` + both}, true},
		{"winding", emf().rec(emrSetPolyFillMode, []int{2}).rec(emrRectangle, []int{1, 1, 2, 2}).bytes(), []string{`fill="#ff0000" fill-rule="nonzero"`}, true},
		{"clipped", emf().rec(emrSaveDC, nil).rec(emrIntersectClipRect, []int{0, 0, 50, 50}).rec(emrRectangle, []int{1, 1, 2, 2}).
			rec(emrRestoreDC, []int{-1}).rec(emrRectangle, []int{3, 3, 4, 4}).bytes(),
			[]string{`<clipPath id="c1"><path clip-rule="evenodd" d="M0 0L50 0 50 50 0 50z"/></clipPath><g clip-path="url(#c1)"><path d="M1 1`, `</g><path d="M3 3`}, true},
		{"hatch", drawing().rec(emrCreateBrushIndirect, []int{1, 2, 0xFF, 1}).rec(emrSelectObject, []int{1}).rec(emrSetBkMode, []int{1}).
			rec(emrRectangle, []int{1, 1, 9, 9}).bytes(), []string{`<pattern id="p1"`, `stroke="#ff0000"`, `fill="url(#p1)"`}, true},
		{"colour of a palette", placedWMF().rec(metaCreatePalette, []int{0x300, 2, 0, 0, 0x2211, 0x33}).rec(metaSelectPalette, []int{0}).
			rec(metaCreateBrush, []int{0, 1, 0x100, 0}).rec(metaSelectObject, []int{1}).rec(metaRectangle, []int{4, 4, 1, 1}).bytes(),
			[]string{`fill="#112233"`}, true},
		{"text", drawing().font(1, -20, 0, 0, "Arial").rec(emrSetTextAlign, []int{taBaseline}).rec(emrSetBkMode, []int{1}).
			rec(emrSetTextColor, []int{0xFF}).text(10, 50, "a<b>&\"", nil).bytes(),
			[]string{`<text x="10" y="50" font-size="20" font-family="'Arial',sans-serif" fill="#ff0000"`, `>a&lt;b&gt;&amp;&quot;</text>`}, true},
		{"font name", drawing().font(1, -20, 0, 0, `a'\"><b x="`).text(10, 50, "x", nil).bytes(), []string{`'a&quot;&gt;&lt;b x=&quot;'`}, true},
		{"angle", drawing().font(1, -20, 900, 0, "Arial").rec(emrSetTextAlign, []int{taBaseline}).text(10, 50, "up", nil).bytes(), []string{`transform="rotate(-90 10 50)"`}, true},
		{"picture", drawing().stretch(scene(6, 4), 24, false, copies, [4]int{0, 0, 6, 4}, 10, 20, 60, 40).bytes(),
			[]string{`<image x="10" y="20" width="60" height="40" preserveAspectRatio="none" href="data:image/png;base64,`}, true},
		{"what is there, inverted", emf().rec(emrRectangle, []int{1, 1, 2, 2}).rec(emrInvertRgn, []int{0, 0, 9, 9}).bytes(), []string{both}, false},
	} {
		svg, exact := drawn(t, c.name, c.data)
		for _, w := range c.want {
			if !strings.Contains(svg, w) {
				t.Errorf("%s: no %s in\n%s", c.name, w, svg)
			}
		}
		if exact != c.exact {
			t.Errorf("%s: exact is %v", c.name, exact)
		}
	}
}

// TestSVGIcon: programs write an icon as a mask and the picture on black;
// the mask can be the upper half of a bitmap of twice the height.
func TestSVGIcon(t *testing.T) {
	m := scene(6, 8)
	svg, exact := drawn(t, "icon", placedWMF().
		rec(metaDIBStretchBlt, []int{0xC6, 0x88, 4, 6, 0, 0, 80, 120, 0, 0}, packed(m)...).
		rec(metaDIBStretchBlt, []int{0x46, 0x66, 8, 6, 0, 0, 80, 120, 0, 0}, packed(m)...).bytes())
	if !exact || strings.Count(svg, "<image") != 2 || !strings.Contains(svg, "multiply") || !strings.Contains(svg, "difference") {
		t.Errorf("exact is %v\n%s", exact, svg)
	}
}

func packed(m image.Image) []byte {
	head, pixels := dib(m, 24, false)
	return append(head, pixels...)
}

// TestScaledViewport: a window that is set after the viewport was scaled is
// not the size of the metafile.
func TestScaledViewport(t *testing.T) {
	svg, _ := drawn(t, "scaled", (&wmfFile{}).window(0, 0, 100, 50).rec(metaScaleViewportExt, []int{1, 2, 1, 2}).
		window(0, 0, 100, 50).rec(metaRectangle, []int{50, 100, 0, 0}).bytes())
	if !strings.Contains(svg, `viewBox="0 0 100 50"`) || !strings.Contains(svg, `d="M0 0L200 0 200 100 0 100z"`) {
		t.Error(svg)
	}
}

func TestSVGNone(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"no metafile": {[]byte("GIF89a"), ErrFormat},
		"empty":       {drawing().bytes(), ErrNoDrawing},
	} {
		if _, _, err := SVG(context.Background(), c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := SVG(ctx, drawing().bytes()); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// TestSVGBounds: what is written of a file full of what costs most is in step
// with the file, and so is the time.
func TestSVGBounds(t *testing.T) {
	files := hostile(1 << 20)
	for name, data := range vastPictures() {
		files["picture, "+name] = data
	}
	outline := drawing().rec(emrBeginPath, nil)
	clips := drawing()
	for i := range 1 << 14 {
		outline.rec(emrEllipse, []int{i, 0, i + 9, 9})
		clips.rec(emrIntersectClipRect, []int{0, 0, 5000 + i, 9}).rec(emrRectangle, []int{1, 1, 2, 2})
	}
	files["a path without an end"], files["clippings"] = outline.bytes(), clips.bytes()
	for name, data := range files {
		begin := time.Now()
		svg, _, err := SVG(context.Background(), data)
		if d := time.Since(begin); d > 20*time.Second {
			t.Errorf("%s: %v", name, d)
		}
		if err != nil && !errors.Is(err, ErrLarge) && !errors.Is(err, ErrNoDrawing) {
			t.Errorf("%s: %v", name, err)
		}
		if len(svg) > 64<<10+16*len(data) {
			t.Errorf("%s: %d bytes from %d", name, len(svg), len(data))
		}
		sound(t, name, svg)
	}
}

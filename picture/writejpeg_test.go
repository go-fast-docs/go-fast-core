// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"
)

// writeTestPictures are pictures of all the kinds and of sizes that end in
// and at the edges of blocks.
func writeTestPictures() map[string]image.Image {
	out := map[string]image.Image{}
	r := rand.New(rand.NewPCG(5, 6))
	for _, size := range []image.Point{{1, 1}, {7, 9}, {16, 16}, {17, 33}, {64, 48}, {200, 130}} {
		for _, kind := range []string{"noise", "photo", "page", "blank", "black and white"} {
			at := image.Rect(3, 5, 3+size.X, 5+size.Y)
			m := image.NewRGBA(at)
			for y := at.Min.Y; y < at.Max.Y; y++ {
				for x := at.Min.X; x < at.Max.X; x++ {
					c := color.RGBA{200, 180, 140, 255}
					switch kind {
					case "noise":
						c = color.RGBA{uint8(r.Uint32()), uint8(r.Uint32()), uint8(r.Uint32()), 255}
					case "photo":
						s := math.Sin(float64(x)/9) * math.Cos(float64(y)/13)
						c = color.RGBA{uint8(128 + 100*s), uint8(100 + 60*s), uint8(x + y), 255}
					case "page":
						if x/3%4 == 0 && y/5%3 != 0 {
							c = color.RGBA{20, 20, 30, 255}
						}
					case "black and white":
						v := uint8(255 * ((x/5 + y/7) % 2))
						c = color.RGBA{v, v, v, 255}
					}
					m.SetRGBA(x, y, c)
				}
			}
			name := fmt.Sprintf("%s %v", kind, size)
			gray, own := image.NewGray(at), image.NewNRGBA(at)
			draw.Draw(gray, at, m, at.Min, draw.Src)
			draw.Draw(own, at, m, at.Min, draw.Src)
			out["colour "+name], out["gray "+name], out["other "+name] = m, gray, own
			for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio422} {
				c := image.NewYCbCr(at, ratio)
				for y := at.Min.Y; y < at.Max.Y; y++ {
					for x := at.Min.X; x < at.Max.X; x++ {
						p := m.RGBAAt(x, y)
						c.Y[c.YOffset(x, y)], c.Cb[c.COffset(x, y)], c.Cr[c.COffset(x, y)] = color.RGBToYCbCr(p.R, p.G, p.B)
					}
				}
				out[fmt.Sprint(ratio, " ", name)] = c
			}
		}
	}
	return out
}

// TestWriteJPEG: a JPEG has the headers that image/jpeg writes, and is as
// near to the picture as image/jpeg's of the same quality; no pixel is far
// from that one's.
func TestWriteJPEG(t *testing.T) {
	for name, img := range writeTestPictures() {
		var got, want bytes.Buffer
		if err := WriteJPEG(&got, img); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := jpeg.Encode(&want, img, &jpeg.Options{Quality: Quality}); err != nil {
			t.Fatal(err)
		}
		sos := bytes.Index(want.Bytes(), []byte{0xFF, 0xDA}) + 2
		sos += int(want.Bytes()[sos+1])
		if !bytes.Equal(got.Bytes()[:min(sos, got.Len())], want.Bytes()[:sos]) {
			t.Errorf("%s: other headers than image/jpeg's", name)
		}
		if d := got.Len() - want.Len(); d > 8+want.Len()/100 {
			t.Errorf("%s: %d bytes, image/jpeg's has %d", name, got.Len(), want.Len())
		}
		a, err := jpeg.Decode(&got)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, err := jpeg.Decode(&want)
		if err != nil {
			t.Fatal(err)
		}
		var ours, theirs, far float64
		o := img.Bounds().Min
		for y := range a.Bounds().Dy() {
			for x := range a.Bounds().Dx() {
				p, q, s := rgbOf(a.At(x, y)), rgbOf(b.At(x, y)), rgbOf(img.At(o.X+x, o.Y+y))
				for c := range p {
					ours += (p[c] - s[c]) * (p[c] - s[c])
					theirs += (q[c] - s[c]) * (q[c] - s[c])
					far = max(far, math.Abs(p[c]-q[c]))
				}
			}
		}
		n := float64(3 * a.Bounds().Dx() * a.Bounds().Dy())
		if ours/n > theirs/n*1.02+1 {
			t.Errorf("%s: %.2f from the picture in the mean of squares, image/jpeg's %.2f", name, ours/n, theirs/n)
		}
		if far > 40 {
			t.Errorf("%s: a pixel is %.0f from image/jpeg's", name, far)
		}
	}
}

func rgbOf(c color.Color) [3]float64 {
	r, g, b, _ := c.RGBA()
	return [3]float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
}

// TestWriteJPEGOneTone: a block of one tone is written as it would be if it
// were transformed.
func TestWriteJPEGOneTone(t *testing.T) {
	for v := range 256 {
		for kind := range 2 {
			var out [2][]byte
			for i, same := range []bool{true, false} {
				var b [64]float32
				for k := range b {
					b[k] = float32(v - 128)
				}
				var w bytes.Buffer
				e := &jpegWriter{w: &w}
				e.block(&b, kind, 0, same)
				e.put(0x7F, 7)
				e.drain()
				e.flush()
				out[i] = w.Bytes()
			}
			if !bytes.Equal(out[0], out[1]) {
				t.Errorf("%d, table %d: % x, transformed % x", v, kind, out[0], out[1])
			}
		}
	}
}

// TestWriteJPEGBytes: the bytes are the same on every processor and with
// every version of Go.
func TestWriteJPEGBytes(t *testing.T) {
	pictures := writeTestPictures()
	h := sha256.New()
	for _, size := range []image.Point{{1, 1}, {17, 33}, {200, 130}} {
		for _, kind := range []string{"colour noise", "gray noise", "colour page", "YCbCrSubsampleRatio422 noise", "other black and white"} {
			img := pictures[fmt.Sprintf("%s %v", kind, size)]
			if err := WriteJPEG(h, img); err != nil {
				t.Fatal(err)
			}
		}
	}
	const want = "178a79dadbbf5cba995eb2abc1af479a235fbefc7f1e92184d8b793339fc6e37"
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
		t.Errorf("the bytes have the sum %s, want %s", got, want)
	}
}

type failingWriter struct{ after, n int }

var errWriter = errors.New("full")

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.n++; w.n > w.after {
		return 0, errWriter
	}
	return len(p), nil
}

// TestWriteJPEGEnds: an error of the writer ends it, at the latest 16 rows
// on, also where the picture is blank and has hardly any bytes; and a
// picture that a JPEG cannot be of is refused.
func TestWriteJPEGEnds(t *testing.T) {
	for _, img := range []image.Image{image.NewRGBA(image.Rect(0, 0, 40, 4000)), image.NewGray(image.Rect(0, 0, 40, 4000))} {
		w := &failingWriter{after: 3}
		if err := WriteJPEG(w, img); err != errWriter || w.n != 4 {
			t.Errorf("%T: %v after %d writes", img, err, w.n)
		}
	}
	for _, size := range []image.Point{{1 << 16, 1}, {1, 1 << 16}, {0, 5}, {5, 0}} {
		if err := WriteJPEG(&bytes.Buffer{}, image.NewGray(image.Rectangle{Max: size})); err == nil {
			t.Errorf("%v: written", size)
		}
	}
}

func BenchmarkWriteJPEG(b *testing.B) {
	photo, page := image.NewRGBA(image.Rect(0, 0, 1600, 1200)), image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	r := rand.New(rand.NewPCG(1, 1))
	for y := range 1200 {
		for x := range 1600 {
			s := math.Sin(float64(x)/9)*math.Cos(float64(y)/13)*90 + float64(r.IntN(12))
			photo.SetRGBA(x, y, color.RGBA{uint8(120 + s), uint8(100 + s/2), uint8(x / 8), 255})
			v := uint8(225 + r.IntN(4))
			if x/3%5 == 0 && y/40%2 == 0 {
				v = 30
			}
			page.SetRGBA(x, y, color.RGBA{v, v - 5, v - 20, 255})
		}
	}
	for name, img := range map[string]image.Image{"photo": photo, "page": page} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				WriteJPEG(&bytes.Buffer{}, img)
			}
		})
		b.Run(name+"/image-jpeg", func(b *testing.B) {
			for b.Loop() {
				jpeg.Encode(&bytes.Buffer{}, img, &jpeg.Options{Quality: Quality})
			}
		})
	}
}

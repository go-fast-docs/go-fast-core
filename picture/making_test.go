// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// aDocument returns the parts of a document drawn with r, which show a few
// pictures in many ways: cropped and turned, again in a later part, damaged
// and of a format that is not decoded.
func aDocument(r *rand.Rand, files []aFile) ([]*gofastcore.Part, *Marks) {
	marks, parts := &Marks{}, make([]*gofastcore.Part, 1+r.IntN(12))
	for i := range parts {
		parts[i] = &gofastcore.Part{Kind: gofastcore.PartPage, Number: i + 1}
		for range r.IntN(9) {
			f := files[r.IntN(len(files))]
			img := &gofastcore.Image{ID: f.name, MIME: "image/x", Data: f.data, Width: f.width, Height: f.height}
			if r.IntN(12) == 0 {
				img.Data = nil // it could not be read here
			}
			var c Cut
			if r.IntN(2) == 0 {
				c = Cut{Left: float64(r.IntN(6)) / 10, Bottom: float64(r.IntN(6)) / 10, Right: float64(r.IntN(6)) / 10}
			}
			t := Turn(0)
			if r.IntN(2) == 0 {
				t = Turn(r.IntN(8))
			}
			if r.IntN(8) == 0 {
				marks.Keep(img, "a test keeps it")
			} else {
				marks.Place(img, f.format, c, t)
			}
			parts[i].Blocks = append(parts[i].Blocks, gofastcore.Block{Kind: gofastcore.KindImage, Image: img})
		}
	}
	return parts, marks
}

type aFile struct {
	name, format  string
	data          []byte
	width, height int
}

func documentFiles(t testing.TB) []aFile {
	t.Helper()
	large, cmyk := jpegOf(t, photo(600, 400)), []byte(nil)
	cmyk, err := os.ReadFile(filepath.Join("testdata", "cmyk.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	return []aFile{
		{"large.jpg", "jpeg", large, 600, 400}, {"noise.png", "png", pngOf(t, noise(90, 70)), 90, 70},
		{"small.png", "png", pngOf(t, photo(7, 5)), 7, 5}, {"small.png-r180", "png", pngOf(t, photo(5, 7)), 5, 7},
		{"inks.jpg", CMYK, cmyk, 23, 17}, {"half inks.jpg", CMYK, cmyk[:len(cmyk)/2], 23, 17},
		{"half.jpg", "jpeg", large[:len(large)/3], 600, 400}, {"a.gif", "gif", []byte("GIF89a"), 9, 9},
	}
}

// TestWorkers: a document is the same for any number of workers, under any
// limit, and its parts are handed on in order, each with its pictures.
func TestWorkers(t *testing.T) {
	files := documentFiles(t)
	was := runtime.NumGoroutine()
	for seed := range uint64(300) {
		if testing.Short() && seed == 60 {
			break
		}
		var want []byte
		for _, workers := range []int{1, 2, 5, 12} {
			r := rand.New(rand.NewPCG(seed, 7))
			limit := int64([]int{1 << 28, 1 << 20, 200_000, 60_000, 9_000}[r.IntN(5)])
			ctx, budget := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: limit}, 0)
			parts, marks := aDocument(r, files)
			d := NewDelivery(ctx, workers)
			var got bytes.Buffer
			for i, p := range parts {
				if !d.Part(p, marks, func() bool {
					// What is said and given is whole when it is handed on.
					b, err := json.Marshal(p)
					if err != nil {
						t.Error(err)
					}
					fmt.Fprintf(&got, "%d %s\n", i, b)
					return true
				}) {
					t.Fatal("given up")
				}
			}
			if !d.End() {
				t.Fatal("given up at the end")
			}
			d.Close()
			if d.held != 0 || d.busy != 0 || d.running != 0 || len(d.making) != 0 || len(marks.m) != 0 {
				t.Fatalf("%d workers: %d bytes held, %d busy, %d running, %d to be given, %d marks", workers, d.held, d.busy, d.running, len(d.making), len(marks.m))
			}
			if budget.PictureDataLeft() > 0 {
				// Once that for data has ended, no other is asked for.
				fmt.Fprintf(&got, "%d left", budget.PictureLeft())
			}
			if want == nil {
				want = got.Bytes()
			} else if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("document %d under %d: other with %d workers than with 1", seed, limit, workers)
			}
		}
	}
	for range 100 {
		if runtime.NumGoroutine() <= was {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("%d goroutines, %d before", runtime.NumGoroutine(), was)
}

// TestWorkersShared: the pictures being made and the parts being read are
// never more than the workers, and the reading of parts, which waits for
// them, comes to its end.
func TestWorkersShared(t *testing.T) {
	files := documentFiles(t)
	for _, workers := range []int{1, 2, 3} {
		var parts []*gofastcore.Part
		marks := &Marks{}
		for i := range 40 {
			f := files[i%2]
			b := block(fmt.Sprintf("%d%s", i, f.name), f.format, f.data, f.width, f.height, marks, Up)
			parts = append(parts, &gofastcore.Part{Kind: gofastcore.PartPage, Number: i + 1, Blocks: []gofastcore.Block{b}})
		}
		d := NewDelivery(context.Background(), workers)
		ready := make([]chan struct{}, len(parts))
		for i := range ready {
			ready[i] = make(chan struct{})
		}
		var wg sync.WaitGroup
		most := 0
		for w := range 3 * workers {
			wg.Go(func() {
				for i := w; i < len(parts); i += 3 * workers {
					d.Enter()
					d.mu.Lock()
					if most = max(most, d.busy); d.busy > workers || d.running > d.busy {
						t.Errorf("%d busy with %d workers, %d pictures", d.busy, workers, d.running)
					}
					d.mu.Unlock()
					time.Sleep(time.Millisecond)
					close(ready[i])
					d.Leave()
					d.mu.Lock()
					most = max(most, d.busy)
					d.mu.Unlock()
				}
			})
		}
		handed := 0
		for i, p := range parts {
			<-ready[i]
			d.Part(p, marks, func() bool { handed++; return true })
		}
		d.End()
		wg.Wait()
		d.Close()
		if handed != len(parts) || most != workers && workers > 1 {
			t.Errorf("%d parts of %d, %d workers of %d", handed, len(parts), most, workers)
		}
	}
	var none *Delivery
	none.Enter()
	none.Leave()
	none.Close()
}

// TestPartsWaiting: a picture that takes its time holds up the parts after
// it, which wait for it, and no more of them than there is room for.
func TestPartsWaiting(t *testing.T) {
	d := NewDelivery(context.Background(), 2)
	defer d.Close()
	slow := &job{done: make(chan struct{}), err: errors.New("a test")}
	img := &gofastcore.Image{ID: "a-r90", Data: []byte{1}}
	first := &waiting{part: &gofastcore.Part{}, shown: []shown{{img: img, mark: mark{id: "a"}, job: slow}}, whole: true}
	d.parts = append(d.parts, first)
	handed := 0
	hand := func() bool { handed++; return true }
	for range 4*2 - 1 {
		d.Part(&gofastcore.Part{}, &Marks{}, hand) // does not wait
	}
	if handed != 0 || len(d.parts) != 4*2 {
		t.Fatalf("%d handed on, %d waiting", handed, len(d.parts))
	}
	timer := time.AfterFunc(20*time.Millisecond, func() { close(slow.done) })
	defer timer.Stop()
	if d.Part(&gofastcore.Part{}, &Marks{}, hand); handed != 4*2 || len(d.parts) != 0 {
		t.Errorf("%d handed on, %d waiting", handed, len(d.parts))
	}
}

// TestKeptThenShown: a picture given as it is stored, for which nothing is
// made, and that a later block shows so that it would be, counts for
// nothing, also while one before both is being made.
func TestKeptThenShown(t *testing.T) {
	files := documentFiles(t)
	slow, inks := pngOf(t, noise(500, 500)), files[4]
	var left [2]int64
	for k, workers := range []int{1, 4} {
		ctx, budget := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: 1 << 28}, 0)
		marks := &Marks{}
		kept := &gofastcore.Image{ID: inks.name, Data: inks.data, Width: inks.width, Height: inks.height}
		marks.Keep(kept, "a test keeps it")
		part := gofastcore.Part{Blocks: []gofastcore.Block{
			block("slow.png", "png", slow, 500, 500, marks, Up), {Kind: gofastcore.KindImage, Image: kept},
			block(inks.name, inks.format, inks.data, inks.width, inks.height, marks, 0),
		}}
		d := NewDelivery(ctx, workers)
		d.Part(&part, marks, nil)
		d.End()
		d.Close()
		if left[k] = budget.PictureLeft(); !bytes.Equal(kept.Data, inks.data) || part.Blocks[2].Image.Data != nil || len(d.making) != 0 {
			t.Errorf("%d workers: %d and %d bytes, %d claimed", workers, len(kept.Data), len(part.Blocks[2].Image.Data), len(d.making))
		}
	}
	if left[0] != left[1] {
		t.Errorf("%d left with one worker, %d with four", left[0], left[1])
	}
}

// TestDataRoomEnds: once a picture does not fit the room for data, a later
// one is said to be past the limit whatever is wrong with it, which only
// several workers find out.
func TestDataRoomEnds(t *testing.T) {
	noisy, half := jpegOf(t, noise(300, 300)), jpegOf(t, photo(20, 10))
	half = half[:len(half)-40]
	f, err := Open(noisy)
	if err != nil {
		t.Fatal(err)
	}
	made, err := f.Shown(context.Background(), f.Bounds(), Up)
	if err != nil {
		t.Fatal(err)
	}
	var want string
	for _, workers := range []int{1, 4} {
		ctx, budget := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: 4 * int64(len(made))}, 0)
		marks := &Marks{}
		part := gofastcore.Part{}
		for i := range 5 { // the last does not fit
			part.Blocks = append(part.Blocks, block(fmt.Sprintf("%d.jpg", i), "jpeg", noisy, 300, 300, marks, Up))
		}
		part.Blocks = append(part.Blocks, block("half.jpg", "jpeg", half, 20, 10, marks, Up))
		d := NewDelivery(ctx, workers)
		d.Part(&part, marks, nil)
		d.End()
		d.Close()
		if budget.PictureDataLeft() > 0 || budget.PictureLeft() <= 0 {
			t.Fatalf("%d left for data, %d for making", budget.PictureDataLeft(), budget.PictureLeft())
		}
		if got := fmt.Sprint(part.Warnings); want == "" {
			want = got
		} else if got != want {
			t.Errorf("%d workers: %s\nwith 1: %s", workers, got, want)
		}
	}
}

// TestEndedByHand: no part is handed on after the context ended where one
// was, also when all are read and wait, and the end of it in the last is
// no giving up.
func TestEndedByHand(t *testing.T) {
	f := documentFiles(t)[0]
	for _, workers := range []int{1, 4} {
		for _, at := range []int{2, 6} {
			ctx, cancel := context.WithCancel(context.Background())
			marks, handed := &Marks{}, 0
			d := NewDelivery(ctx, workers)
			for i := range 6 {
				part := &gofastcore.Part{}
				if i == 0 {
					part.Blocks = []gofastcore.Block{block(f.name, f.format, f.data, f.width, f.height, marks, Up)}
				}
				d.Part(part, marks, func() bool {
					if handed++; handed == at {
						cancel()
					}
					return true
				})
			}
			if more := d.End(); handed != at || more != (at == 6) {
				t.Errorf("%d workers: %d handed on, ended in %d, more %v", workers, handed, at, more)
			}
			d.Close()
			cancel()
		}
	}
}

// TestGivenUp: no part is handed on after one that the caller says is the
// last it wants, or after the context ended, and nothing is being made
// once Close has returned.
func TestGivenUp(t *testing.T) {
	files := documentFiles(t)
	for seed := range uint64(40) {
		for _, workers := range []int{1, 4} {
			for _, how := range []string{"hand", "context", "close"} {
				ctx, cancel := context.WithCancel(context.Background())
				parts, marks := aDocument(rand.New(rand.NewPCG(seed, 1)), files)
				d := NewDelivery(ctx, workers)
				handed, last := 0, len(parts)/2
				for i, p := range parts {
					if i == last && how == "context" {
						cancel()
					}
					if i == last && how == "close" {
						break
					}
					if !d.Part(p, marks, func() bool { handed++; return how != "hand" || handed <= last }) {
						break
					}
				}
				if how == "close" {
					d.Close()
				}
				more := d.End()
				d.Close()
				cancel()
				if d.running != 0 || d.busy != 0 {
					t.Fatalf("%s: %d pictures being made", how, d.running)
				}
				if how == "context" && (more || handed > last) {
					t.Errorf("%d workers: %d parts handed on after the context ended at %d, more %v", workers, handed, last, more)
				}
				if how == "hand" && (more || handed != last+1) || how == "close" && (more || handed > last) {
					t.Errorf("%s with %d workers: %d parts handed on, %d wanted, more %v", how, workers, handed, last+1, more)
				}
			}
		}
	}
}

// TestMemoryBound: pictures that take more together than there is memory
// for are made one after another, and one that takes more than all of it
// alone.
func TestMemoryBound(t *testing.T) {
	d := NewDelivery(context.Background(), 4)
	if d.tight(2*maxMakingBytes) || d.held != 2*maxMakingBytes {
		t.Fatal("one alone is not made")
	}
	d.running = 1
	if !d.tight(1) {
		t.Error("another is made beside it")
	}
	waited := make(chan struct{})
	go func() {
		d.hold(5)
		close(waited)
	}()
	select {
	case <-waited:
		t.Error("it does not wait")
	case <-time.After(20 * time.Millisecond):
	}
	d.mu.Lock()
	d.running, d.held = 0, 0
	d.mu.Unlock()
	d.less.Broadcast()
	<-waited
	if d.held != 5 {
		t.Errorf("%d bytes held", d.held)
	}
}

// TestTakes: what making a picture is reckoned to take at once is no less
// than what is allocated for it and no more than what Cost says, and far
// less for a crop.
func TestTakes(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 1600, 1200))
	for i := range gray.Pix {
		gray.Pix[i] = byte(rand.Uint32())
	}
	inks, err := os.ReadFile(filepath.Join("testdata", "cmyk.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	hold := func(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }
	for name, data := range map[string][]byte{
		"photo": jpegOf(t, photo(1600, 1200)), "noise": jpegOf(t, noise(1600, 1200)), "png": pngOf(t, noise(800, 600)), "gray": jpegOf(t, gray), "inks": inks,
	} {
		f, err := Open(data)
		if err != nil {
			t.Fatal(err)
		}
		whole := f.Bounds()
		for _, turn := range []Turn{0, Up, Swap} {
			held, _ := f.Cost()
			takes := f.takes(whole, turn)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			data, err := f.Shown(context.Background(), whole, turn)
			runtime.ReadMemStats(&after)
			if err != nil {
				t.Fatal(err)
			}
			// The pixels are let go before the file is put together. The
			// state of a compressor, which is kept or made anew as it
			// happens, is under 2 MiB.
			if got := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(data)); got > takes+2<<20 || takes > held {
				t.Errorf("%s, turn %d: %s allocated, %s reckoned, %s at the most", name, turn, hold(got), hold(takes), hold(held))
			}
		}
	}
}

// TestPlanes: the samples of the blocks, which image/jpeg keeps the numbers
// of as well, of four bytes each, until it has read all scans of a
// progressive JPEG.
func TestPlanes(t *testing.T) {
	for sof, want := range map[byte]int64{0xC0: 3 * 104 * 16, 0xC2: 5 * 3 * 104 * 16} {
		if j, ok := ReadJPEG(jpegHeader(sof, 100, 10, 2)); !ok || j.planes() != want {
			t.Errorf("SOF%d: %d, want %d", sof-0xC0, j.planes(), want)
		}
	}
}

// TestProfileBound: a colour profile past the bound is not handed on, and
// one within it is, in memory of its size.
func TestProfileBound(t *testing.T) {
	plain := jpegOf(t, photo(9, 9))
	withProfile := func(size int) []byte {
		out := append([]byte(nil), plain[:2]...)
		for size > 0 {
			n := min(size, 65000)
			size -= n
			p := append([]byte("ICC_PROFILE\x00\x01\x01"), bytes.Repeat([]byte{7}, n)...)
			out = append(append(out, 0xFF, 0xE2, byte((len(p)+2)>>8), byte(len(p)+2)), p...)
		}
		return append(out, plain[2:]...)
	}
	for size, has := range map[int]bool{1000: true, 4_000_000: true, maxProfile + 1: false} {
		data := withProfile(size)
		profile := JPEGProfile(data)
		if (len(profile) > size) != has || cap(profile) != len(profile) {
			t.Errorf("a profile of %d: %d bytes, %d in memory", size, len(profile), cap(profile))
		}
		f, err := Open(data)
		if err != nil {
			t.Fatal(err)
		}
		if held, _ := f.Cost(); held < int64(2*len(profile)+len(data)) || f.takes(f.Bounds(), 0) < int64(2*len(profile)) {
			t.Errorf("a profile of %d: %d bytes held", size, held)
		}
		got, err := f.Shown(context.Background(), f.Bounds(), Up)
		if err != nil || !bytes.Equal(JPEGProfile(got), profile) {
			t.Errorf("a profile of %d is not handed on: %v", size, err)
		}
	}
	stored := pngOf(t, photo(9, 9))
	for size, has := range map[int]bool{1000: true, maxProfile + 1: false} {
		data := append(append(append([]byte(nil), stored[:pngColoursAt]...), pngChunk("iCCP", make([]byte, size))...), stored[pngColoursAt:]...)
		if got := pngColours(data); (len(got) == 1) != has {
			t.Errorf("a chunk of %d: %d handed on", size, len(got))
		}
	}
}

// TestInksOpaque: what is made of inks hides what is behind it.
func TestInksOpaque(t *testing.T) {
	img := image.NewCMYK(image.Rect(0, 0, 3, 2))
	for _, turn := range []Turn{0, Up, Swap} {
		got, err := turn.image(context.Background(), img, img.Rect, image.Rect(1, 0, 3, 2))
		if m, ok := got.(*image.RGBA); err != nil || !ok || !m.Opaque() {
			t.Errorf("%T, %v", got, err)
		}
	}
}

// TestHeaderRead: a JPEG whose header image/jpeg can read, and that has no
// scan, is not decoded: what that takes is not known.
func TestHeaderRead(t *testing.T) {
	data := jpegOf(t, photo(9, 9))
	// With a JFIF segment image/jpeg reads no further than the frame.
	data = append([]byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"), data[2:]...)
	header := data[:bytes.Index(data, []byte{0xFF, 0xDA})]
	if _, err := jpeg.DecodeConfig(bytes.NewReader(header)); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(header); err == nil {
		t.Error("it is opened")
	}
	if _, err := Open(data); err != nil {
		t.Error(err)
	}
}

func pngChunk(kind string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	out = append(append(out, kind...), data...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[4:]))
}

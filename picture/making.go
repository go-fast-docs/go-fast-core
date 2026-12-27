// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package picture

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Delivery gives the pictures of a document their data: the first block
// that shows a picture has it, and those after it do not.
//
// The pictures are made several at a time, also those of parts that
// follow one another. Everything that depends on the order of the
// document is done in that order, by the one goroutine that calls Part:
// which block has the data of a picture, and what each counts for against
// the limits, which is known before it is made. What is left is a function
// of bytes that nobody changes: to decode a picture, turn it, and
// write it. That is done beside it, and the results are put into the parts
// in order, before each is handed on. So a document does not depend on how
// many are made at a time, nor on when each is done.
//
// The pictures share the workers with the reading of the parts (Enter): of
// the parts being read and the pictures being made there are no more at a
// time than workers. Nothing that has a worker waits for something that
// waits for one: a picture being made waits for nothing.
type Delivery struct {
	ctx  until
	room *gofastcore.DecodeBudget

	// Of the goroutine that calls Part.
	given  map[string]*given  // by ID
	making map[string]bool    // the IDs a block has that is not yet settled: the picture is being made, or given as it is stored
	files  map[string]*opened // by the ID of the picture as it is stored
	parts  []*waiting         // not yet handed on
	free   *waiting           // one that was: most parts are handed on at once
	over   bool               // nothing more is handed on

	workers int // one or fewer: each picture at once, by who calls Part
	mu      sync.Mutex
	less    sync.Cond // a worker is free, or memory is
	busy    int       // workers
	wanted  bool      // a picture waits for a worker: it is the next to have one
	running int       // pictures being made
	held    int64     // by them, and by those made and not yet given
}

// until is the context of the pictures being made: it ends with the one
// given, and with Close.
type until struct {
	context.Context
	closed *atomic.Bool
}

func (c until) Err() error {
	if c.closed.Load() {
		return context.Canceled
	}
	return c.Context.Err()
}

// maxMakingBytes bounds the memory that the pictures take that are made at
// the same time, with the data of those that wait to be given; one that
// takes more is made alone. The pictures as they are stored are beside it:
// the caller has them.
const maxMakingBytes = 256 << 20

// waiting is a part whose pictures are not all given.
type waiting struct {
	part   *gofastcore.Part
	hand   func() bool
	shown  []shown // its blocks with images
	next   int     // the first not yet settled
	whole  bool    // all of them are in shown
	stored AsStored
}

// shown is an image of a part: what Marks had of it, and the making of its
// data, nil where there is none.
type shown struct {
	img  *gofastcore.Image
	mark mark
	job  *job
}

// job is the making of a picture: data or err is there once done is closed,
// or at once where that is nil.
type job struct {
	done chan struct{}
	data []byte
	err  error
	held int64 // what it has of Delivery.held, once done
}

// given is a picture that a block shows.
type given struct {
	// why says why it could not be made as it is shown, "" where it was,
	// and limit that a limit is the reason. The blocks that show it then
	// have the ID, the size and the data of the picture as it is stored.
	why           string
	limit         bool
	id            string
	width, height int
	// stated is set where the blocks keep the size that their page gives.
	stated bool
	// mime is the media type of the picture as it is stored, "" where
	// that is the one the block has.
	mime string
	// whole is what a block is told that shows all of the picture as it is
	// stored, where that is of inks: they are not made RGB either.
	whole *given
}

// opened is the header of a stored picture, or why it cannot be decoded.
type opened struct {
	head head
	err  error
	// first is the first picture made of it, until that is done: it says
	// whether the file can be decoded.
	first *job
}

// NewDelivery returns the Delivery for one reading of the parts of a
// document, which makes as many pictures at a time as workers says, or
// runtime.GOMAXPROCS(0) where that is not above zero
// (gofastcore.Options.Workers). Close is called when the reading ends.
//
// What making the pictures counts for is taken from the room for it of
// the budget that ctx carries (DecodeBudget.TakePicture), and their data
// from that for data (TakePictureData). Where there is too little of
// either, a picture is given as it is stored: with the ID, the size and
// the data of that, which counts for nothing, as it was counted when it
// was read. So no picture is lost for being shown otherwise than it is
// stored.
func NewDelivery(ctx context.Context, workers int) *Delivery {
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	d := &Delivery{
		ctx: until{ctx, new(atomic.Bool)}, room: gofastcore.DecodeBudgetFrom(ctx), workers: workers,
		given: map[string]*given{}, making: map[string]bool{}, files: map[string]*opened{},
	}
	d.less.L = &d.mu
	return d
}

// Part goes through the image blocks of a part, after those of the parts
// before it: it turns the data of those that marks has, takes
// away data that a block before has, and says on the part which data is
// not the picture as the document shows it.
//
// A library that places its pictures with Marks.PlaceWeb places all those
// of the document before the first call: a later one can say how the data
// of a picture that is given here is to be.
//
// That is done when hand is called, by the goroutine that calls Part or
// End and in the order of the parts: in this call, or in a later one where
// a picture of the part, or of one before it, is still being made. Until
// then the part stays where it is and nobody else looks at it. hand may be
// nil, and reports whether more parts are wanted.
//
// Part reports whether they are. It returns false, and hands on nothing
// more, once the context has ended: the caller gives up the reading.
func (d *Delivery) Part(part *gofastcore.Part, marks *Marks, hand func() bool) bool {
	w := d.free
	if d.free = nil; w == nil {
		w = new(waiting)
	}
	w.part, w.hand = part, hand
	d.parts = append(d.parts, w)
	for i := range part.Blocks {
		img := part.Blocks[i].Image
		if img == nil || img.ID == "" {
			continue
		}
		s := shown{img: img, mark: marks.take(img)}
		if s.mark.make && img.Data != nil && d.given[img.ID] == nil && !d.making[img.ID] {
			if s.job = d.start(img, s.mark); s.job == nil {
				return false
			}
			d.making[img.ID] = true
		} else if img.Data != nil && d.given[img.ID] == nil {
			// This block has it, as it is stored: a later one that shows
			// it is not made, as with one worker, though it is not given.
			d.making[img.ID] = true
		}
		w.shown = append(w.shown, s)
		d.settle(false, 0)
	}
	w.whole = true
	d.settle(false, 0)
	// No more than these wait behind a picture that takes its time.
	d.settle(true, 4*d.workers)
	return !d.over
}

// End waits for the pictures that are still being made, and hands on the
// parts that wait for them: without it the last parts of a document are
// not handed on, and lack pictures. It reports whether all were handed on and more
// wanted: false where the context ended before that.
func (d *Delivery) End() bool {
	d.settle(true, 0)
	return !d.over
}

// Close gives up what End was not called for, and returns when nothing is
// being made. It does nothing for a nil Delivery.
func (d *Delivery) Close() {
	if d == nil {
		return
	}
	d.over = true
	d.ctx.closed.Store(true)
	d.mu.Lock()
	for d.running > 0 {
		d.less.Wait()
	}
	d.mu.Unlock()
}

// Enter is called before a part is read, and waits for a worker; Leave
// after it. Both do nothing with one worker, or for a nil Delivery. Any
// goroutine may call them.
func (d *Delivery) Enter() {
	if d == nil || d.workers <= 1 {
		return
	}
	d.mu.Lock()
	for d.busy >= d.workers || d.wanted {
		d.less.Wait()
	}
	d.busy++
	d.mu.Unlock()
}

// Leave lets go of the worker that Enter waited for.
func (d *Delivery) Leave() {
	if d == nil || d.workers <= 1 {
		return
	}
	d.mu.Lock()
	d.busy--
	d.mu.Unlock()
	d.less.Broadcast()
}

// enter is Enter for a picture, which goes before the parts.
func (d *Delivery) enter() {
	if d.workers <= 1 {
		return
	}
	d.mu.Lock()
	d.wanted = true
	for d.busy >= d.workers {
		d.less.Wait()
	}
	d.wanted = false
	d.busy++
	d.mu.Unlock()
	d.less.Broadcast()
}

// hold waits until there is memory for n bytes beside the pictures being
// made and those made, and counts them. What is done in the meantime is
// given, which makes room.
func (d *Delivery) hold(n int64) {
	for {
		d.settle(false, 0)
		d.mu.Lock()
		if d.running == 0 || d.held+n <= maxMakingBytes {
			d.held += n
			d.mu.Unlock()
			return
		}
		d.less.Wait()
		d.mu.Unlock()
	}
}

// start has the data of img made as k says, and returns nil where nothing
// more is wanted. It waits while there is no worker for it, or no memory.
func (d *Delivery) start(img *gofastcore.Image, k mark) *job {
	if d.over || d.ctx.Err() != nil {
		d.over = true
		return nil
	}
	// With no room left for data there is nothing to make.
	if d.room.PictureDataLeft() <= 0 {
		return &job{err: ErrLimit}
	}
	o := d.files[k.id]
	if o != nil && o.first != nil {
		// Whether it can be decoded at all is known once the first is made:
		// all of it is decoded for each part of it that is shown.
		if o.first.done != nil {
			<-o.first.done
		}
		o.err, o.first = o.first.err, nil
	}
	d.enter()
	if o == nil {
		o = &opened{err: ErrLimit}
		d.files[k.id] = o
		// Its bytes are counted before they are looked at: those of a
		// Source are not.
		if k.src != nil || d.room.TakePicture(0, Floor+int64(len(img.Data))) {
			var f *File
			if f, o.err = open(img.Data, k.src); o.err == nil {
				o.head = f.head
			}
		}
	}
	j := &job{err: o.err}
	f := &File{o.head, img.Data, k.src}
	if j.err == nil && o.head.bytes != len(img.Data) {
		j.err = errors.New("a picture of another length than where it was shown first")
	}
	if j.err == nil && !d.room.TakePicture(f.Cost()) {
		j.err = ErrLimit
	}
	if j.err != nil {
		d.Leave()
		return j
	}
	if o.first = j; d.workers <= 1 {
		j.data, j.err = f.Shown(d.ctx, k.box, k.turn)
		return j
	}
	held := f.takes(k.box, k.turn)
	if d.tight(held) {
		d.Leave()
		d.hold(held)
		d.enter()
	}
	d.mu.Lock()
	d.running++
	d.mu.Unlock()
	j.done = make(chan struct{})
	go func() {
		j.data, j.err = f.Shown(d.ctx, k.box, k.turn)
		j.held = int64(len(j.data))
		close(j.done)
		d.mu.Lock()
		d.held += j.held - held
		d.running--
		d.busy--
		d.mu.Unlock()
		d.less.Broadcast()
	}()
	return j
}

// tight counts n bytes where there is memory for them, and reports whether
// there is none.
func (d *Delivery) tight(n int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.running > 0 && d.held+n > maxMakingBytes {
		return true
	}
	d.held += n
	return false
}

// settle gives the pictures that are made to their blocks, in the order of
// the document, up to the first that is not, and hands on the parts that
// have all of theirs. With wait it waits for those that are not, until no
// more than most parts are left.
func (d *Delivery) settle(wait bool, most int) {
	for !d.over && len(d.parts) > 0 {
		w := d.parts[0]
		for ; w.next < len(w.shown); w.next++ {
			s := &w.shown[w.next]
			if s.job != nil && s.job.done != nil {
				if wait && len(d.parts) > most {
					<-s.job.done
				} else {
					select {
					case <-s.job.done:
					default:
						return
					}
				}
			}
			if d.give(w, s); d.over {
				return
			}
		}
		if !w.whole {
			return
		}
		if d.ctx.Err() != nil {
			d.over = true
			return
		}
		w.stored.Warn(w.part)
		d.parts = slices.Delete(d.parts, 0, 1)
		hand := w.hand
		clear(w.shown)
		*w = waiting{shown: w.shown[:0]}
		d.free = w
		if hand != nil && !hand() {
			d.over = true
		}
	}
}

// give gives the block of s its data, after all the blocks before it.
func (d *Delivery) give(w *waiting, s *shown) {
	img, k := s.img, &s.mark
	if img.Data != nil {
		delete(d.making, img.ID)
	}
	if s.job != nil {
		if d.ctx.Err() != nil {
			d.over = true
			return
		}
		d.mu.Lock()
		d.held -= s.job.held
		d.mu.Unlock()
	}
	g := d.given[img.ID]
	switch {
	case g == nil && img.Data == nil:
		return // it could not be read: a later block may have it
	case g == nil:
		id := img.ID
		if g = &(given{}); s.job != nil {
			g = d.made(img, k, s.job)
		}
		if g.why != "" {
			d.store(img, g)
		}
		d.given[id] = g
	case g.why != "":
		d.store(img, g)
	default:
		img.Data = nil
	}
	if k.upright && img.Data != nil {
		// A copy, one for each picture: the first block has its data.
		img.Data = Upright(img.Data)
	}
	switch {
	case g.why != "":
		w.stored.Add(g.why)
		if g.limit {
			w.stored.limited++
		}
	case k.why != "":
		w.stored.add(*k)
	}
	s.job = nil
}

// store makes img the picture as it is stored, which g is of, and leaves
// it its data if no block before has that.
func (d *Delivery) store(img *gofastcore.Image, g *given) {
	if img.ID = g.id; !g.stated {
		img.Width, img.Height = g.width, g.height
	} else if img.Src == img.ID {
		img.Src = "" // the ID is the address again (PlaceWeb)
	}
	if g.mime != "" {
		img.MIME = g.mime
	}
	switch {
	case d.given[img.ID] != nil:
		img.Data = nil
	case img.Data != nil && g.whole != nil:
		d.given[img.ID] = g.whole
	case img.Data != nil:
		d.given[img.ID] = &given{}
	}
}

// made makes the data of img what was made of it, or says why it is not.
// The room for data ends with the first picture that does not fit it, and
// what was found of those after it, which depends on how many were made at
// a time, is passed over.
func (d *Delivery) made(img *gofastcore.Image, k *mark, j *job) *given {
	err := j.err
	switch {
	case d.room.PictureDataLeft() <= 0:
		err = ErrLimit
	case err == nil && d.room.TakePictureData(int64(len(j.data))):
		img.Data = j.data
		return &given{}
	case err == nil:
		err = ErrLimit
	}
	not := given{limit: errors.Is(err, ErrLimit), id: k.id, mime: k.as, width: k.width, height: k.height, stated: k.stated}
	not.why = ", and it is not decoded: " + err.Error()
	g := not
	if g.why = k.does + not.why; k.inks {
		not.why = ofInks + not.why
		if g.whole = &not; k.why != "" {
			return &not // what is given is the whole picture
		}
	}
	return &g
}

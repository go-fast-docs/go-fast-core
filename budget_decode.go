// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"context"
	"math"
	"sync/atomic"
)

// DecodeBudget counts the bytes a document and the documents embedded in
// it may still decompress, against Limits.MaxDecodedBytes.
//
// The limit on decompressed bytes is what stops a decompression bomb. An
// extractor counts against it as it reads, and each document has its own
// count. But a document can embed thousands of documents, each of them a
// bomb that stays just inside the limit: without more, the limit would
// hold for each and the whole would cost thousands of times as much.
// DecodeBudget makes the limit the document's and its embedded documents'
// together, as TextBudget does for text, and in the same way.
//
// An extractor gets the budget of the document it is reading from
// WithDecodeBudget, and before it hands an embedded document to
// Options.ExtractChild sees to it that the budget says what the document
// has left (Take). It passes the context WithDecodeBudget returned. The
// child's extractor, of whatever library, gets from WithDecodeBudget a
// budget no larger than what its parent has left, reads within it, and
// on Close takes what it used from its parent; the parent then goes on
// with what is left. Embedded documents are extracted one after another.
//
// How an extractor counts while it reads is its own affair: it may take
// from the budget as it goes, or keep a count of its own and settle with
// the budget (Settle) before each embedded document and at the end.
//
// A nil *DecodeBudget has no limit. A DecodeBudget is safe for
// concurrent use.
type DecodeBudget struct {
	b TextBudget // the same counting
	// pictures is what is left for the pictures of the outermost document
	// and all those embedded in it.
	pictures *pictureRoom
}

// PictureWork is how many times the limit on decompressed bytes
// (Limits.MaxDecodedBytes) the room for making pictures is
// (DecodeBudget.TakePicture): the pixels of a picture are many times the
// bytes it is stored in, and each is let go once its file is written. A
// library that counts for itself what its pictures take uses it too, so
// that a limit leaves as much room for them in every library.
const PictureWork = 16

// pictureRoom is what is left for pictures under a limit on decompressed
// bytes. It is apart from what that leaves the document, and follows from
// it.
type pictureRoom struct {
	work atomic.Int64 // what making pictures counts for: PictureWork times the limit
	data atomic.Int64 // the bytes of pictures handed on besides those stored: the limit
}

// roomFor returns the room for pictures under a limit.
func roomFor(limit int64) *pictureRoom {
	r := &pictureRoom{}
	limit = max(limit, 0)
	r.data.Store(limit)
	if limit > math.MaxInt64/PictureWork {
		limit = math.MaxInt64 / PictureWork
	}
	r.work.Store(PictureWork * limit)
	return r
}

type decodeBudgetKey struct{}

// WithDecodeBudget returns the budget for one reading of a document, and
// ctx carrying it. The budget is limits.MaxDecodedBytes (def if zero,
// none if negative; the default is the extractor's own), or what the
// document this one is embedded in has left, if ctx carries that and it
// is less.
func WithDecodeBudget(ctx context.Context, limits Limits, def int64) (context.Context, *DecodeBudget) {
	d := &DecodeBudget{}
	d.b.limit = ResolveLimit(limits.MaxDecodedBytes, def)
	if parent, ok := ctx.Value(decodeBudgetKey{}).(*DecodeBudget); ok && parent != nil {
		d.b.parent = &parent.b
		d.b.limit = min(d.b.limit, max(parent.Left(), 0))
		d.pictures = parent.pictures
	} else {
		d.pictures = roomFor(d.b.limit)
	}
	d.b.left.Store(d.b.limit)
	return context.WithValue(ctx, decodeBudgetKey{}, d), d
}

// DecodeBudgetFrom returns the budget ctx carries, or nil.
func DecodeBudgetFrom(ctx context.Context) *DecodeBudget {
	d, _ := ctx.Value(decodeBudgetKey{}).(*DecodeBudget)
	return d
}

// Take takes n decompressed bytes from the budget and reports whether
// they were there to take.
func (d *DecodeBudget) Take(n int64) bool {
	return d == nil || n <= 0 || d.b.left.Add(-n) >= 0
}

// TakePicture takes from the room for pictures what making one counts
// for, and reports whether it was there. held is the most memory that
// making it takes at once, which may not be more than the room that is
// left either. A picture there is no room for takes nothing, and is given
// as it is stored.
//
// What is decoded and made so that pictures are given as their document
// shows them is counted apart from the bytes the document decompresses,
// so that no text is lost to a picture: up to PictureWork times the limit
// of the outermost document, which that document and all those embedded in
// it share. What a picture counts for is in package picture (Floor). An
// extractor that learns only as it goes what a picture takes takes it in
// steps, each within PictureLeft.
func (d *DecodeBudget) TakePicture(held, counts int64) bool {
	if d == nil {
		return true
	}
	if d.pictures == nil {
		return false // not of WithDecodeBudget: it has no bytes either
	}
	for {
		l := d.pictures.work.Load()
		if max(held, counts) > l {
			return false
		}
		if d.pictures.work.CompareAndSwap(l, l-max(counts, 0)) {
			return true
		}
	}
}

// PictureLeft returns what is left of the room of TakePicture.
func (d *DecodeBudget) PictureLeft() int64 {
	switch {
	case d == nil:
		return math.MaxInt64
	case d.pictures == nil:
		return 0
	}
	return d.pictures.work.Load()
}

// TakePictureData takes n from the room for the data of pictures that is
// handed on besides that of each picture as it is stored, and reports
// whether it was there. The first that does not fit ends it: there is
// none after that.
//
// The room is the limit of the outermost document, and is shared as that
// of TakePicture is. The bytes of the pictures as they are stored are not
// counted in it: the document decompresses them, so they are in what it
// takes (Take).
func (d *DecodeBudget) TakePictureData(n int64) bool {
	if d == nil {
		return true
	}
	return d.pictures != nil && d.pictures.data.Add(-max(n, 0)) >= 0
}

// PictureDataLeft returns what is left of the room of TakePictureData, 0
// where it has ended.
func (d *DecodeBudget) PictureDataLeft() int64 {
	switch {
	case d == nil:
		return math.MaxInt64
	case d.pictures == nil:
		return 0
	}
	return max(d.pictures.data.Load(), 0)
}

// Settle takes from the budget what is needed for Left to be at most left,
// and reports whether Left is then not negative. It is for an extractor
// that keeps a count of its own while it reads (left is what that count
// says the document has left) and settles with the budget before it hands
// an embedded document to Options.ExtractChild, and at the end. It never
// gives back: if the budget already has less than left, it is unchanged.
func (d *DecodeBudget) Settle(left int64) bool {
	if d == nil {
		return true
	}
	for {
		l := d.b.left.Load()
		if l <= left {
			return l >= 0
		}
		if d.b.left.CompareAndSwap(l, left) {
			return left >= 0
		}
	}
}

// Left returns the bytes not yet taken; a negative number once more was
// asked for than there was.
func (d *DecodeBudget) Left() int64 {
	if d == nil {
		return 1<<63 - 1
	}
	return d.b.left.Load()
}

// Close ends the reading: what the document took is taken from the
// budget of the document it is embedded in, if there is one. Later calls
// do nothing.
func (d *DecodeBudget) Close() {
	if d != nil {
		d.b.Close()
	}
}

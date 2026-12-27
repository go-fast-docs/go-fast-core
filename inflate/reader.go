// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package inflate

import "io"

// A Reader decompresses a raw deflate stream held in memory (RFC 1951,
// as a zip member is) a piece at a time. It holds the last 32 KiB of the
// output, which matches may copy from, and a piece of 64 KiB, not the
// whole output as Raw does: for a member too large to hold whole.
//
// It decompresses little more than is asked for at first, and four times as
// much each time after that, until its buffer is full: a caller that wants
// the first bytes of a stream does not pay for a whole buffer. Its reads do
// not show that: a Read gives what it would give if the buffer were filled
// at once, as many bytes as p has room for or as are left in the buffer.
//
// It gives the bytes Raw gives and then the error Raw would return, or
// io.EOF where Raw returns none. Reset readies it for another stream,
// keeping its buffer and tables. A Reader is for one goroutine at a time.
type Reader struct {
	d     *decoder
	buf   []byte
	r     int   // the next byte of buf to give
	limit int64 // the output the stream may give
	err   error // the error once the stream is done, io.EOF if none
	step  int   // how much to decompress next, if the buffer has more room
}

const (
	window = 32 << 10 // the farthest back a match reaches
	piece  = 64 << 10
	// firstStep is the least that is decompressed at a time.
	firstStep = 4 << 10
)

// NewRawReader returns a Reader of the raw deflate stream src. limit
// bounds the output, as for Raw.
func NewRawReader(src []byte, limit int64) *Reader {
	z := &Reader{d: newDecoder(), buf: make([]byte, window+piece)}
	z.Reset(src, limit)
	return z
}

// Reset makes z read the raw deflate stream src from its start.
func (z *Reader) Reset(src []byte, limit int64) {
	d := z.d
	d.start(src, 0)
	d.stream = true
	d.out, d.w, d.base, d.more = nil, 0, 0, false
	z.step = firstStep
	z.r, z.limit, z.err = 0, max(limit, 0), nil
}

// Read gives the next bytes of the output.
func (z *Reader) Read(p []byte) (int, error) {
	d := z.d
	for {
		if z.r < d.w && (!d.more || d.w-z.r >= len(p)) {
			n := copy(p, z.buf[z.r:d.w])
			z.r += n
			return n, nil
		}
		if z.err != nil {
			return 0, z.err
		}
		if len(p) == 0 {
			return 0, nil
		}
		if d.w > window && !d.more {
			// Everything has been given: keep the last 32 KiB for the
			// matches to come. base, where the output began, moves back
			// with it, past the start of the buffer.
			shift := d.w - window
			copy(z.buf, z.buf[shift:d.w])
			d.w -= shift
			d.base -= shift
			z.r = d.w
		}
		// The output may not pass the limit: base+limit, where base is
		// at most 0 and the output given so far is w-base.
		if end := int64(d.base) + z.limit; end <= int64(len(z.buf)) {
			d.out, d.atLimit = z.buf[:end], true
		} else {
			d.out, d.atLimit = z.buf, false
		}
		// A step of the room there is, if that is not nearly all.
		step := max(z.step, z.r+len(p)-d.w)
		if d.more = step < len(d.out)-d.w-fastRoom; d.more {
			d.out = d.out[:d.w+step+fastRoom]
			z.step = 4 * step
		}
		d.limit = len(d.out)
		switch err := d.blocks(); err {
		case errFull:
		case nil:
			z.err, d.more = io.EOF, false
		default:
			z.err, d.more = err, false
		}
	}
}

// InputOffset returns how many bytes of src the stream has taken. Once
// Read has returned io.EOF it is where the stream ended: the byte after
// its last block, as bytes after it are not read. Before that, or after
// an error, it is how far decoding has read.
func (z *Reader) InputOffset() int64 {
	return int64(z.d.pos - int(z.d.n>>3))
}

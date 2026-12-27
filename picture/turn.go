// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package picture makes the data of a picture the picture as its document
// shows it: turned and mirrored, with what the document crops stated
// and not done.
//
// A file stores the pixels of a picture row after row, and says beside
// them how the picture is placed: a turn and mirrors (DrawingML's a:xfrm,
// OpenDocument's draw:transform and style:mirror, the binary formats'
// rotation and fFlipH), or a matrix (PDF). A photograph taken with the
// camera on its side is often stored lying and turned where it is shown.
// With Options.Images at ImagesData, Image.Data is the picture as it is
// shown, and every library of the series makes it so with this package:
//
//   - Of finds the position of a picture, one of eight (Turn), and Cut is
//     what is cut off its sides before it is turned;
//   - Marks gives the image block its ID and its size as it is shown, and
//     states the crop in Image.Crop, with ImagesMeta and ImagesData alike;
//     the picture is not cut, so that its data holds all the file holds;
//   - Delivery gives the first block of each ID its data, turned, and says
//     on the part what could not be (WarnImageAsStored).
//
// A picture shown as it is stored, cropped or not, keeps the bytes of its
// file, which are not looked at: nearly all pictures are such. Only a JPEG of four inks
// (CMYK) is made RGB all the same.
//
// A web page also shows a JPEG turned by its EXIF data, which nothing but
// Orientation looks at; Marks.PlaceWeb is for its pictures.
package picture

import "math"

// Turn is one of the eight positions that keep the rows and the columns
// of a picture along the edges of the page: the right angles, each also
// mirrored. They move pixels and change none. The zero Turn is the
// picture as it is stored.
type Turn uint8

const (
	// Left: the columns of the picture shown run from right to left, as
	// Up has its rows from the bottom to the top, of the picture stored
	// or, with Swap, of that with its rows made its columns. A position is
	// any of them together.
	Left Turn = 1 << iota
	Up
	Swap
)

// suffixes is what each position adds to the ID of a picture.
var suffixes = [8]string{
	0:                "",
	Swap | Left:      "-r90",
	Left | Up:        "-r180",
	Swap | Up:        "-r270",
	Left:             "-m",
	Swap | Left | Up: "-m90",
	Up:               "-m180",
	Swap:             "-m270",
}

// Suffix returns what the position adds to the ID of a picture: "-r90",
// "-r180" or "-r270" for one shown turned clockwise, "-m" for one
// mirrored left to right, "-m90", "-m180" or "-m270" for one mirrored and
// then turned clockwise, and "" for one shown as it is stored.
func (t Turn) Suffix() string { return suffixes[t&7] }

// Of returns the position nearest to how a picture is drawn. (a, b) is
// the direction on the page of the picture's rows, (c, d) that of its
// columns, x running right and y down: the map that takes the point
// (x, y) of the picture to (a*x+c*y, b*x+d*y). Turns are clockwise for
// (cos, sin, -sin, cos).
//
// Each direction is measured by itself, for a picture is often drawn
// wider or higher than it is stored, and the rows go along the page or
// down it, whichever the two together are nearer to. That never mirrors
// a picture that the page does not: with p and q the parts of the rows
// along and of the columns down the page, p+q >= sqrt(1-p*p)+sqrt(1-q*q)
// only where p*p+q*q >= 1, and there p*q, the sign of the position, is
// no less than the other product of the determinant.
func Of(a, b, c, d float64) Turn {
	rx, ry := unit(a, b)
	cx, cy := unit(c, d)
	var t Turn
	// Halfway, the picture is as it is stored, on every processor: the
	// products that gave the numbers are not rounded the same on all.
	if math.Abs(ry)+math.Abs(cx) > math.Abs(rx)+math.Abs(cy)+1e-9 {
		t, rx, cy = Swap, cx, ry
	}
	if rx < 0 {
		t |= Left
	}
	if cy < 0 {
		t |= Up
	}
	return t
}

// unit returns the direction of (x, y), or zeros where it has none: a
// picture drawn with no size that way.
func unit(x, y float64) (float64, float64) {
	if l := math.Hypot(x, y); l > 0 && !math.IsInf(l, 0) {
		return x / l, y / l
	}
	return 0, 0
}

// Size returns the size of a picture of w by h pixels as it is shown.
func (t Turn) Size(w, h int) (int, int) {
	if t&Swap != 0 {
		return h, w
	}
	return w, h
}

// Steps returns where the pixels of a picture stored as w by h are in the
// rows of the picture shown, one after the other: pixel x of row y is at
// first + x*right + y*down.
func (t Turn) Steps(w, h int) (first, right, down int) {
	row, rows := t.Size(w, h)
	right, down = 1, row
	if t&Left != 0 {
		first, right = row-1, -1
	}
	if t&Up != 0 {
		first, down = first+(rows-1)*row, -row
	}
	if t&Swap != 0 {
		return first, down, right
	}
	return first, right, down
}

// From returns the pixel of the picture stored, w by h, that is shown at
// x, y.
func (t Turn) From(x, y, w, h int) (int, int) {
	row, rows := t.Size(w, h)
	if t&Left != 0 {
		x = row - 1 - x
	}
	if t&Up != 0 {
		y = rows - 1 - y
	}
	if t&Swap != 0 {
		return y, x
	}
	return x, y
}

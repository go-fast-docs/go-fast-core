package gofastcore

import (
	"context"
	"crypto"
	"errors"
	"io"
	"math"
	"strconv"
)

// Extractor turns one or more input formats into the shared document
// model. Every go-fast-* library provides one, so that a dispatcher can
// treat all formats alike.
//
// Implementations must be safe for concurrent use: a pipeline calls
// Extract from many goroutines, one document each.
type Extractor interface {
	// Formats lists the format names this extractor handles, as they
	// appear in Source.Format: "pdf", or "docx", "pptx", "xlsx".
	Formats() []string

	// Extract reads size bytes from r and returns the document. io.ReaderAt
	// is used because the container formats (PDF, zip, OLE) need random
	// access; an *os.File, a bytes.Reader and a memory map all satisfy it.
	//
	// opts may be nil. A partially readable input yields a Document with
	// warnings. An error means nothing usable was extracted, and wraps one
	// of the Err* values where one applies. Extract must return promptly
	// with ctx.Err() once ctx is cancelled.
	Extract(ctx context.Context, r io.ReaderAt, size int64, opts *Options) (*Document, error)
}

// Errors common to all extractors. Extractors wrap them, so test with
// errors.Is.
var (
	// ErrPasswordRequired: the input is encrypted and no password was given.
	ErrPasswordRequired = errors.New("gofastcore: password required")
	// ErrWrongPassword: the input is encrypted and the password given does
	// not open it.
	ErrWrongPassword = errors.New("gofastcore: wrong password")
	// ErrKeyRequired: the input is encrypted for a certificate and no key
	// in Options.Keys matches a recipient it names.
	ErrKeyRequired = errors.New("gofastcore: private key required")
	// ErrUnsupported: the input is valid but uses a feature or variant the
	// extractor does not implement.
	ErrUnsupported = errors.New("gofastcore: unsupported input")
	// ErrMalformed: the input is not a readable file of the expected format.
	ErrMalformed = errors.New("gofastcore: malformed input")
	// ErrLimitExceeded: a limit stopped the extraction before there was
	// anything to return. That is always the case when the input exceeds
	// Limits.MaxInputBytes, and it is the case for any other limit that is
	// reached before the input could even be identified, such as a
	// decompression bomb in the part that says what the file is. A limit
	// reached once there is a document truncates it and adds
	// WarnLimitExceeded instead of failing.
	ErrLimitExceeded = errors.New("gofastcore: limit exceeded")
	// ErrNoPartsSelected: Options.Parts selects no part of the input,
	// because it lies beyond the last part or First is greater than Last.
	ErrNoPartsSelected = errors.New("gofastcore: part range selects no parts")
)

// Options are the settings common to all extractors. The zero value asks
// for text, structure and a block for every image, for the whole input,
// using all CPUs.
//
// Settings that only one format understands (for PDF: the most one
// stream may decode to, the cache budgets, whether tables are found by
// their rules, whether text outside the page is left out, whether the
// pictures of scanned pages that hold their text are held back) do not
// belong here. They are fields on that library's extractor value, e.g.
// (&gofastpdf.Extractor{...}).Extract(...).
type Options struct {
	// Workers bounds the goroutines used inside a single document
	// (e.g. PDF pages). 0 means runtime.GOMAXPROCS(0). Pipelines that
	// already parallelize across documents should set 1. The pictures that
	// are made as the document shows them (ImagesData) are made on the
	// same workers as its parts are read.
	Workers int

	// Images selects how much image information to extract. The zero
	// value is ImagesMeta: every image is a block.
	Images ImageMode

	// Spans asks for inline formatting and links in Block.Spans. Spans
	// that carry a Display reason are produced whether or not this is set.
	Spans bool

	// Password is tried on encrypted input. It is also passed down to
	// embedded documents, which is what opens an encrypted attachment of
	// an unencrypted email.
	Password string

	// Keys are private keys tried on input encrypted for a certificate
	// (an Office file encrypted for a certificate, a PDF with the
	// public-key security handler): the key whose public half matches a
	// recipient the file names is used. A crypto.Decrypter may keep its
	// key in hardware or in another process. Passed down to embedded
	// documents, as Password is.
	Keys []crypto.Decrypter

	// Cells asks for the formulas of table cells, and the type and the
	// stored value of a cell where its displayed text does not show the
	// value in full, in Table.Cells. On a sheet of numbers that is an
	// entry for every cell, so it is not given unless asked for.
	Cells bool

	// Rounded asks for the numbers of a spreadsheet's cells, and of a
	// chart's values, as the document shows them: rounded by their number
	// formats, 841 for a cell of 840.582 with the format "0". Without it a
	// number is in its format, with its percent sign, currency, thousands
	// and scaling, and has every digit it is stored with, up to the
	// fifteen a spreadsheet keeps: 840.582 (numfmt.Format.Full). With it
	// the digits not shown are in the output only if Cells is set too.
	// Passed down to embedded documents, as Spans is.
	Rounded bool

	// UnusedMasters asks for the content of a presentation's masters,
	// layouts and master pages that no slide or page uses (a template's),
	// in the stored part as stored kind master (StoredMaster). They are
	// read only when asked: no slide shows them, and reading them costs
	// time (in go-fast-ooxml, 28 percent more instructions over the
	// development .pptx files). go-fast-ooxml,
	// go-fast-msbin and go-fast-odf read them by this one option, so that
	// a .pptx, a .ppt and an .odp of the same presentation give the same.
	// What a master or layout puts on a slide that uses it is the slide's,
	// with or without it. Passed down to embedded documents, as Spans is.
	UnusedMasters bool

	// Parts restricts extraction to a range of part numbers. The zero
	// value extracts every part. A range that selects nothing is
	// ErrNoPartsSelected.
	Parts PartRange

	// Limits guards against hostile or oversized input.
	Limits Limits

	// Child extracts embedded documents (email attachments, archive
	// members, files embedded in a PDF). It is how a dispatcher that
	// knows every format is injected into an extractor that knows one,
	// without the extractors importing each other. When nil, embedded
	// documents are listed in Children but not extracted.
	//
	// Extractors do not call Child directly; they call ExtractChild.
	Child ChildFunc

	// ChildReads reports whether Child reads a file, told from its name,
	// its media type and its first bytes or its directory, without reading
	// it through. A program that sets a Child of its own sets this too, or
	// leaves it nil and then has the text drawn in the picture of an
	// embedded document beside what it reads of the document.
	//
	// Extractors do not call it directly; they call ReadsChild.
	ChildReads ChildReadsFunc

	// Name is recorded as Source.Name.
	Name string

	// Depth is the nesting depth of the document being extracted: 0 for
	// a top-level document. ExtractChild maintains it; callers leave it
	// zero.
	Depth int
}

// ChildFunc extracts one embedded document. name is the attachment or
// member name and mime its declared media type; either may be empty. The
// function is expected to work out the format and route to the right
// extractor, passing opts through.
type ChildFunc func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, opts *Options) (*Document, error)

// ImageMode selects how much image information an extractor produces.
type ImageMode uint8

const (
	// ImagesMeta, the default, emits a block for every image, with what
	// the source says of it: its place, its dimensions, its alternative
	// text, and an ID by which the same image is known wherever it
	// occurs. An image is content: where it stands gives context, and
	// its alternative text is text its author wrote.
	ImagesMeta ImageMode = iota
	// ImagesData additionally fills Image.Data with the encoded bytes,
	// for a caller that looks at the pictures: the picture as the
	// document shows it, turned and mirrored as it is there (package
	// picture), where the library that reads the format says so. A
	// picture shown as it is stored has the bytes of the file, but for a
	// JPEG of printing inks (CMYK), which is made RGB.
	ImagesData
	// ImagesNone emits no image blocks. An image's alternative text, text
	// its author wrote, is kept: a note block where the image stood, with
	// Attrs[AttrNoteType] = NoteAttribute and Attrs["attribute"] the
	// format's own name for it (PDF "Alt", HTML "alt", Word "descr", a
	// MIME part's "Content-Description"). The note has the image block's
	// Loc and the Display reasons that block would have: what the file
	// declares of the image is declared of its text. An image with no
	// alternative text, or an empty one, gives no note.
	// WarnPartImageOnly is still reported, for a part of pictures alone
	// whether they have alternative text or not: that text is the
	// image's, not text of the part. For callers that want text
	// only and know what they leave out.
	ImagesNone
)

// PartRange selects parts by number, both ends inclusive. A zero First
// means from the first part; a zero Last means through the last.
type PartRange struct {
	First int // the first part number selected; 0 means from the first
	Last  int // the last part number selected; 0 means through the last
}

// Contains reports whether part number n is inside the range.
func (r PartRange) Contains(n int) bool {
	return n >= r.First && (r.Last == 0 || n <= r.Last)
}

// Limits bounds the work an extractor will do for one input. For every
// field, zero means the extractor's default and a negative value means
// no limit.
type Limits struct {
	// MaxInputBytes bounds the input size. Exceeding it is
	// ErrLimitExceeded before any work is done.
	MaxInputBytes int64
	// MaxDecodedBytes bounds the total bytes produced by decompression
	// (zip members, PDF streams), the defense against decompression bombs.
	MaxDecodedBytes int64
	// MaxTextBytes bounds the text a document holds: the text of its
	// blocks and the cells of its tables, each counted as often as it
	// occurs, in the document and the documents embedded in it together,
	// and BlockCost for every block, RowCost for every row of a table,
	// CellCost for every cell and DetailCost for every cell's detail
	// besides.
	// It is the defense against a small file that says a long text many
	// times over (one string that every cell of a sheet refers to, a
	// form drawn on every page), which the decompression limit does not
	// see: what is repeated is stored once. Text outside blocks counts
	// too where the file decides both its length and how often it
	// occurs (outline titles, a name made for every part, list markers,
	// link targets), unless the extractor holds it to the length of a
	// name. When the limit is reached, the part being read is cut off
	// there with WarnLimitExceeded. The default grows with the size of
	// the input: 256 MiB and 8 times its bytes (TextLimit). See
	// TextBudget.
	MaxTextBytes int64
	// MaxParts bounds the number of parts extracted. When the input has
	// more, the first MaxParts parts of the requested range are returned
	// with WarnLimitExceeded, also where the count is known up front.
	MaxParts int
	// MaxDepth bounds how deeply embedded documents are followed. The
	// default is DefaultMaxDepth.
	MaxDepth int
}

// DefaultMaxDepth is how deeply embedded documents are followed when
// Limits.MaxDepth is zero: an attachment inside an archive inside an
// email is depth 2.
const DefaultMaxDepth = 4

// DefaultMaxTextBytes is the part of the default of Limits.MaxTextBytes
// that does not depend on the size of the input, and so the default for
// an input whose size is not known. It is some ten times the text of a
// workbook of two million cells or of a book of a million and a half
// words.
//
// Deprecated: on its own it is not the default, which grows with the size
// of the input. Use Limits.TextLimit.
const DefaultMaxTextBytes = 256 << 20

// textPerInputByte is how much the default of Limits.MaxTextBytes grows
// for every byte of the input. Of 44 large files (up to 423 MB), those
// that need more than 256 MiB need at most 6.2 times their size beyond
// it, and one, a workbook, 9.5 times with the details of its cells
// (Options.Cells).
const textPerInputByte = 8

// TextLimit returns the limit on text (MaxTextBytes) for an input of size
// bytes: MaxTextBytes where it is positive, the largest int64 (no limit)
// where it is negative, and where it is zero the default, which is 256
// MiB and 8 times size. A size that is not known is 0; a negative one is
// taken as 0. A default that an int64 cannot hold is the largest int64.
//
// The limit is there for a small file that stands for far more than it
// is. A large file that holds a great deal of text is not one: a workbook
// of 78 MiB needs 743 MiB, an XML file of 154 MiB 783, and a limit that
// is the same for every size cut them. What a file may cost grows with
// it: a document may take 16 times the limit in memory (package
// limittest), so a hostile file of 100 MB, whose limit is 1,068 MB, may
// take about 17 GB. A service that reads files from strangers sets
// MaxTextBytes itself.
func (l Limits) TextLimit(size int64) int64 {
	def := int64(math.MaxInt64)
	if size = max(size, 0); size <= (math.MaxInt64-DefaultMaxTextBytes)/textPerInputByte {
		def = DefaultMaxTextBytes + textPerInputByte*size
	}
	return ResolveLimit(l.MaxTextBytes, def)
}

// BlockCost, RowCost, CellCost and DetailCost are what a block, a row of
// a table, a cell of a table and a cell's detail take from the text
// budget (Limits.MaxTextBytes) beyond their text: a table takes
// BlockCost, RowCost for each of its rows, CellCost for each of its
// cells, DetailCost for each cell that has a detail (Table.Cells), and
// the bytes of its text and of the strings of its details. A file
// decides how many blocks, rows and cells there are as freely as it
// decides how long a string is: a PDF page that draws one image a hundred
// thousand times needs six bytes of content for each, a sheet can have a
// grid of empty cells, and a table can have rows of one empty cell, or of
// none. BlockCost is about what a block takes written down with no text
// (in the PDF corpus, a document's JSON is 157 bytes a block beyond its
// text); CellCost is what a cell takes in memory, more than it takes in
// JSON.
//
// RowCost is for what a row takes in memory besides its cells: on a
// 64-bit system (less on a 32-bit one), 24 bytes for the row itself
// and, in a table that records where each row is in the source
// (Table.RowLocs), 144 for that, 168 together, and more while the
// table grows, when what holds its rows is copied to something larger
// and the old is not yet collected. With RowCost, a reader that
// keeps nothing of its own held at most 12 bytes for each byte it took
// from the budget, in a table of rows with no cell, the worst there is
// (measured, limittest.CheckRows): three quarters of the 16 a library's
// limit test allows, and what a reader holds of a row while it reads
// comes on top. With CellCost alone, a row of one empty cell took 16
// bytes and held 184 at rest, 470 to 588 while the table grew, and a row
// with no cell took nothing.
//
// DetailCost is for what a cell's detail takes in memory besides its
// strings: 72 bytes (CellDetail) on a 64-bit system, and more while the
// table grows. A
// detail may have no string at all: a cell that stores a number has its
// type and nothing else. With the strings alone, a reader that keeps
// nothing of its own held up to 17.6 bytes for each byte it took, in
// rows of 8 and of 64 cells that each have such a detail: 94% of what a
// library's limit test allows under a limit of 16 MiB, and past the 16
// times. DetailCost is a third of the 72, near the share RowCost is of
// the 168 a row holds with its location (48, two sevenths); with it the
// same tables held at most 9.2 bytes for each byte
// taken and 48% of what the test allows (measured,
// limittest.CheckDetails). What a table records of the display of its
// cells (Table.Display) and its merged cells (Table.Merges) takes
// nothing: with one of each for every cell, and no detail, a reader held
// at most 10.1 bytes for each byte taken.
//
// Under a limit of 256 MiB, the default for a small file, a document has
// at most two million blocks.
const (
	BlockCost  = 128
	RowCost    = 48
	CellCost   = 16
	DetailCost = 24
)

// ResolveLimit applies the Limits convention to one value: it returns def
// when v is zero, the largest int64 when v is negative, and v otherwise.
func ResolveLimit(v, def int64) int64 {
	switch {
	case v == 0:
		return def
	case v < 0:
		return math.MaxInt64
	}
	return v
}

// ChildReadsFunc reports whether a ChildFunc reads a file: false for a
// format it does not know, and for an encrypted or a broken file where that
// can be seen without reading it through. r is nil where the caller does
// not have the bytes yet; the answer is then that for the name and the
// media type. It may be called by several goroutines at once.
type ChildReadsFunc func(name, mime string, r io.ReaderAt, size int64) bool

// ReadsChild reports whether ExtractChild can be expected to read an
// embedded document: what an extractor asks that meets the picture of one,
// before the document itself is read. The text drawn in the picture
// (NotePictureText) is an image of what the document holds, and is left
// out where this is true. It is false where the depth limit stands in the
// way, or Child or ChildReads is nil: the text is then given, as text given
// twice is better than text lost. It may be called on a nil *Options.
func (o *Options) ReadsChild(name, mime string, r io.ReaderAt, size int64) bool {
	if o == nil || o.Child == nil || o.ChildReads == nil ||
		int64(o.Depth) >= ResolveLimit(int64(o.Limits.MaxDepth), DefaultMaxDepth) {
		return false
	}
	return o.ChildReads(name, mime, r, size)
}

// ExtractChild extracts one embedded document on behalf of an extractor
// and always returns a Document to append to Children, so that every
// embedded file is at least listed with its name and size.
//
// The returned document has no parts and a single warning when the child
// was not extracted. The warning code says why:
//
//	WarnLimitExceeded      the depth limit (Limits.MaxDepth) was reached: severity error, as for
//	                       every cut a limit makes
//	WarnChildNotExtracted  no ChildFunc was supplied, or r is nil (the extractor has nothing
//	                       to hand over, as when a limit stopped it): severity warning
//	WarnChildUnsupported   the ChildFunc returned ErrUnsupported
//	WarnChildEncrypted     the ChildFunc returned ErrPasswordRequired, ErrWrongPassword or ErrKeyRequired
//	WarnChildFailed        the ChildFunc returned any other error
//
// ExtractChild may be called on a nil *Options.
func (o *Options) ExtractChild(ctx context.Context, name, mime string, r io.ReaderAt, size int64) *Document {
	stub := func(severity Severity, code, message string) *Document {
		d := New("")
		d.Source.Name, d.Source.MIME, d.Source.Size = name, mime, size
		d.Warn(severity, code, message)
		return d
	}
	if o == nil || o.Child == nil {
		// Content left out is never info (README, Warnings).
		return stub(SeverityWarning, WarnChildNotExtracted, "no child extractor supplied")
	}
	if limit := ResolveLimit(int64(o.Limits.MaxDepth), DefaultMaxDepth); int64(o.Depth) >= limit {
		return stub(SeverityError, WarnLimitExceeded,
			"the limit on how deep embedded documents go (Limits.MaxDepth, "+strconv.FormatInt(limit, 10)+") was reached; this document was not read")
	}
	if r == nil {
		// Listed only: the extractor has no content to hand over, as
		// when a limit stopped it first. The child extractor is never
		// called without something to read.
		return stub(SeverityWarning, WarnChildNotExtracted, "not read")
	}
	childOpts := *o
	childOpts.Depth++
	childOpts.Name = name
	childOpts.Parts = PartRange{}
	doc, err := o.Child(ctx, name, mime, r, size, &childOpts)
	switch {
	case err == nil:
	case errors.Is(err, ErrUnsupported):
		return stub(SeverityWarning, WarnChildUnsupported, err.Error())
	case errors.Is(err, ErrPasswordRequired), errors.Is(err, ErrWrongPassword), errors.Is(err, ErrKeyRequired):
		return stub(SeverityError, WarnChildEncrypted, err.Error())
	default:
		return stub(SeverityError, WarnChildFailed, err.Error())
	}
	if doc == nil {
		return stub(SeverityError, WarnChildFailed, "child extractor returned no document")
	}
	if doc.Source.Name == "" {
		doc.Source.Name = name
	}
	if doc.Source.MIME == "" {
		doc.Source.MIME = mime
	}
	if doc.Source.Size == 0 {
		doc.Source.Size = size
	}
	return doc
}

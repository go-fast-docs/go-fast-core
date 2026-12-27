# Extractor interface

The interface every library implements, its options and errors, and reading and writing a document a part at a time.

```go
type Extractor interface {
    Formats() []string
    Extract(ctx context.Context, r io.ReaderAt, size int64, opts *Options) (*Document, error)
}
```

`Options` (zero value: text, structure and a block for every image, whole input, all CPUs):

| Field | Purpose |
|---|---|
| `Workers` | Goroutines inside one document; 0 means all CPUs |
| `Images` | `ImagesMeta`, the default: a block for every image, with its place, size and alternative text. `ImagesData`: the bytes too, of the picture as the document shows it ([Images](images.md)). `ImagesNone`: no image blocks; an image's alternative text, text its author wrote, is kept as a note where the image stood (`type` `attribute`, `attribute` the format's own name for it, with the `Display` reasons the image block would have) |
| `Spans` | Ask for inline formatting and links |
| `Password` | Tried on encrypted input, and passed down to embedded documents. An extractor that decrypts the input sets `Metadata.Encrypted` (see below) |
| `Keys` | Private keys (`crypto.Decrypter`) tried on input encrypted for a certificate: the one whose public half matches a recipient the file names. Passed down like `Password` |
| `Cells` | Ask for the formulas, types and stored values of table cells in `Table.Cells` |
| `Rounded` | The numbers of a spreadsheet's cells, and of a chart's values, as the document shows them, rounded by their number formats: `841` for a cell of 840.582 with the format `0`. Without it, the default, a number is in its format (percent sign, currency, thousands, scaling) with every digit it is stored with, up to the fifteen a spreadsheet keeps: `840.582`. With it, the digits not shown are in the output only with `Cells`. Passed down to embedded documents |
| `UnusedMasters` | Ask for the masters, layouts and master pages of a presentation that no slide or page uses, in the stored part as stored kind `master`; go-fast-ooxml, go-fast-msbin and go-fast-odf all read them only when asked, so a .pptx, .ppt and .odp of one presentation give the same. Passed down to embedded documents |
| `Parts` | `PartRange{First, Last}`, inclusive part numbers; zero value means all; a range that selects nothing is `ErrNoPartsSelected` |
| `Limits` | `MaxInputBytes`, `MaxDecodedBytes`, `MaxTextBytes`, `MaxParts`, `MaxDepth`. Zero means the default, which for `MaxTextBytes` grows with the size of the input ([Limits](limits.md)); negative means no limit |
| `Child` | Function that extracts embedded documents; see below |
| `ChildReads` | Function that says whether `Child` reads a file, without reading it through. A program that sets a `Child` of its own sets this too, or has the text drawn in the picture of an embedded document beside what it reads of the document; see below |
| `Name` | Recorded as `Source.Name` |

## Encrypted input

An extractor that decrypts its input sets `Metadata.Encrypted`. The field states what the input was, not who supplied the password: it is set also when the file opens with a password its format defines for files meant to open without one (a PDF with an empty user password, an Excel workbook encrypted with `VelvetSweatshop`). The document also carries `input.decrypted` (info), whose message names the scheme and the password or certificate used; the field is what a caller tests. Input that is not decrypted is an error (`ErrPasswordRequired`, `ErrWrongPassword`, `ErrKeyRequired`), or `child.encrypted` for an embedded document.

## Errors

Extractors wrap these, so test with `errors.Is`: `ErrPasswordRequired`, `ErrWrongPassword`, `ErrKeyRequired`, `ErrUnsupported`, `ErrMalformed`, `ErrLimitExceeded`, `ErrNoPartsSelected`.

`ErrLimitExceeded` means a limit stopped the extraction before there was anything to return. That is always so for `MaxInputBytes`, and it is so for any other limit reached before the input could even be identified (a decompression bomb in the part that says what the file is). A limit reached once there is a document truncates it and adds a `limit.exceeded` warning with severity `error`; an error is never returned together with a document. `MaxParts` returns the first `MaxParts` parts of the requested range, also where the part count is known up front.

## Embedded documents

An email attachment may be a PDF; a PDF may embed a spreadsheet. Extractors do not import each other. The caller injects a dispatcher as `Options.Child`, and an extractor hands every embedded file to `opts.ExtractChild(...)`, appending the result to `Children`:

```go
doc.Children = append(doc.Children, opts.ExtractChild(ctx, name, mime, reader, size))
```

An extractor that gives the child's bytes up (a buffer it made for them and never writes into again, as a decoded attachment) hands them over as `OwnedBytes(data)` rather than `bytes.NewReader(data)`. An extractor that reads its whole input into memory (go-fast-pdf) takes them with `BytesOf(r, size)` and reads them in place instead of copying them, and its document may share their memory; a buffer given back to a pool, or a slice of one, is never handed over as owned.

`ExtractChild` always returns a document, so every embedded file is at least listed with its name and size. When the child was not extracted, the result has no parts and one warning whose code says why: `limit.exceeded` (error: the depth limit, `Limits.MaxDepth`, was reached, as Bounded input has it for every cut), `child.not_extracted` (warning: no `Child` supplied, or nothing to hand over), `child.unsupported`, `child.encrypted` or `child.failed`. The last three are chosen from the error the child extractor returned, so a dispatcher should return `ErrUnsupported` for formats it has no extractor for.

**The picture of an embedded document.** An embedded document is shown by a picture, often a drawing of its content, whose text would then be given twice. `Options.ReadsChild(name, mime, r, size)` says whether the document can be expected to be read, and all libraries decide by it whether the drawn text is given: an extractor asks when it makes the part with the picture, before any embedded document is read, so that the answer is the same whether a document is read whole or in parts. It answers with `Options.ChildReads`, which the program that sets `Child` sets beside it: a dispatcher says there whether it has an extractor for what the name, the media type and the first bytes are, and that an encrypted or broken file is not read. Without `ChildReads`, and past `Limits.MaxDepth`, the text is given. It is lost where a document that looks whole turns out to have no text or cannot be read; `child.failed` or `child.encrypted` says the second.

The renderers leave children out unless `RenderOptions.Children` is set. Then each child follows the document's own parts, depth first, after a line that names it (`<!-- child 2: report.pdf -->` in Markdown, `[child 2: report.pdf]` in text; a nested child is `child 2.1`), and the same options apply to it. JSON always has the children.

**Where a child stands in its parent.** An extractor that knows where an embedded document stands sets the child's `Source.Origin` (`ChildPlace`): the parent's `Part` and the place in it (`Loc`: the box of an object on a page or slide, the byte span of an attachment in a message, the member of a package in `Loc.Path`), and gives the parent's block that stands for it (an object's picture, a picture a message shows) `Attrs["child"]` (`AttrChild`) = the child's number among that document's children, from 1. **`Document.Separate`** gives the document and each child at any depth as documents of their own, without their `Children`, parent first, depth first, each child's `Origin` completed with its `Path` among the children (`3`, `3.1`, as the renderers label them) and its parent's name: what a pipeline indexes separately and still traces to its place. Every command's `-children=separate` writes them so, in JSON as in Markdown and text (`RenderFlags.Separate`); in Markdown and text such a child begins with the line that names it and its parent (`<!-- child 2.1: report.pdf in mail.eml -->`), as it would stand after its parent's parts.

A library never imports another extractor. A command (`cmd/gofast<lib>`) may, to build its `Child` dispatcher: go-fast-email's command hands HTML and RTF bodies to go-fast-html and go-fast-rtf. The library's package still imports only core and the standard library; the module's `go.mod` lists the other extractors because its command needs them.

## Reading a document a part at a time

A library whose documents can be large offers, beside `Extract`, a `File`: a file opened once whose parts are read when they are asked for, so that a caller that handles a part and lets it go holds about one part at a time, however large the file. go-fast-ooxml and go-fast-msbin offer it with the same methods; go-fast-pdf (PDF, XPS and OpenXPS) with fewer, as below. go-fast-odf, go-fast-rtf, go-fast-html, go-fast-email and go-fast-xml offer none: they read a document whole.

| Method (go-fast-ooxml, go-fast-msbin) | What it gives |
|---|---|
| `Open(path, opts)`, `OpenBytes(data, opts)`, `OpenReaderAt(r, size, opts)` | the `*File`: functions with default settings, and methods of the library's `Extractor`. Opening identifies the file and reads its properties and what its parts share; the errors are those of `Extract` |
| `Close()` | closes the file if `Open` opened it; the `File` is not used after it |
| `Format()`, `Source()`, `Metadata()` | as in the document, known once the file is open |
| `NumParts()` | the number of parts, the stored part included |
| `Sheets()` | a workbook's sheets (number, name, hidden), without reading them; empty for other formats |
| `Parts(ctx)` | an `iter.Seq2[Part, error]` over the parts `Options.Parts` selects, in order, each read when the loop reaches it (a few ahead with more than one worker) and the caller's to keep or let go |
| `Part(ctx, n)` | the part numbered `n`, from 1, whether or not `Options.Parts` selects it |
| `Document(ctx)` | the document `Extract` returns |
| `Warnings()` | the document's own warnings, as in `Document.Warnings` |
| `Children(ctx)` | the embedded documents, as in `Document.Children`, through `Options.Child` |

What a caller can rely on:

- **The parts are the document's.** Each is the part `Document` gives, complete: its warnings are on it and `Part.Finish` has been called. The bytes of a picture that several parts show (`ImagesData`) come with the first of them.
- **The stored part comes last, and only with the whole document**: `Parts` gives it after the others when `Options.Parts` is the zero value, and not for a range.
- **What concerns the document as a whole is complete only once the parts are read.** `Warnings` gives those known when the file was opened and those that the parts read so far give rise to. `Children` gives the embedded files, with what the parts read so far left of `Limits.MaxTextBytes`; which files they are depends on the parts read (go-fast-ooxml gives those embedded in the parts read so far), and what it finds adds to `Warnings`. A program that writes a document a part at a time reads every part, then `Children`, then `Warnings`, and writes them in that order (`PartWriter`, below).
- **Errors.** `Parts` yields an error, with an empty part, and stops: when no part is selected (`ErrNoPartsSelected`), when the context ends, or when the file can no longer be read. A part that is damaged or cut short by a limit is no error: it comes with a warning that says so.
- **Concurrency.** A `File` is safe for concurrent use. A limit of `Options.Limits` counts over one pass (one call of `Document`, `Part` or `Children`, one run through `Parts`); passes made at the same time share it.

go-fast-ooxml adds `Outline()` (a presentation's sections, known once the file is open) and `Rows(ctx, n, band)`, a sheet read a band of rows at a time, for a sheet too long to hold.

go-fast-pdf's `File` has `Open`, `OpenBytes`, `OpenReaderAt`, `Close`, `Format`, `Metadata`, `Outline`, `Warnings`, `Parts` and `Document`, with these differences:

- `NumPages()` in place of `NumParts()`: the pages of the file, whatever range is selected; the stored part is not counted.
- No `Source`, `Sheets`, `Part(n)` or `Children`. A page by its number is `Page(n).Part()`, and that part is read by itself: compared with no other page (no running headers or footers but those it declares, no paragraph continued from the page before, headings by the type of that page alone), with image data on the first block that shows it on that page, and the limits applied to the page alone. The attached files come only with `Document`.
- `Parts` gives the parts that `Document` gives, each page compared with those around it before it is handed out, and the stored part last, as above. A part is never an error: a page that cannot be read is a part with `part.failed`. The error comes once, after the parts, when the context ended or a limit was reached (`ErrLimitExceeded`), where go-fast-ooxml and go-fast-msbin put `limit.exceeded` on the part that was cut.
- `Close` may be called twice; the parts handed out stay valid, and the methods then return `ErrClosed`.

## Writing a document a part at a time

`PartWriter` writes a document as a `File`'s parts come, so that what is held is about one part and never the whole document. `NewMarkdownRenderer` and `NewTextRenderer` give a `Renderer`, which writes what `WriteMarkdown` and `WriteText` write; `NewJSONWriter` a `JSONWriter`, which writes what `AppendJSON` writes. Each is opened on an `io.Writer` with the document's fields that come before its parts:

```go
head := &gofastcore.Document{SchemaVersion: gofastcore.SchemaVersion,
	Source: f.Source(), Metadata: f.Metadata(), Outline: f.Outline()}
pw := gofastcore.NewMarkdownRenderer(w, head, renderOpts) // or NewTextRenderer, or NewJSONWriter(w, head, jsonOpts)
for part, err := range f.Parts(ctx) {
	if err != nil {
		return err // nothing written if it is the first
	}
	if err := pw.WritePart(&part); err != nil {
		return err
	}
}
children, err := f.Children(ctx)
...
pw.WriteChildren(children)
pw.WriteWarnings(f.Warnings())
return pw.Close()
```

- **The bytes are those of the whole document.** `WriteMarkdown` and `WriteText` are built on `Renderer`, so a document gives the same bytes whether its parts are written one at a time or together. What one part leaves to the next is carried as it is within a `Document`: footnotes held back, to be written after a block that continues the one before them; the kind of the last block written and the columns of the last table, which decide whether a continued block of the next part is run on to it; the numbers of the children, which go on from one `WriteChildren` to the next. A `JSONWriter` writes the bytes `AppendJSON` writes, followed by a newline, as a `json.Encoder` ends a value; a document written with no part has `"parts": []`, never `null`. The tests write documents both ways and compare the bytes: documents that carry something from one part to the next, under every combination of the render options and in each JSON form the JSON tests use (`TestPartWriterEveryOption`), and the documents of `TestEverySinkRendersTheSame`, `TestJSONMatchesEncodingJSON`, `TestJSONEdgeCases` and the two fuzz targets.
- **The calls follow the document's fields**: `WritePart` for each part, then `WriteChildren` and `WriteWarnings` (each any number of times), then `Close`. A call out of that order, or after `Close`, is an error and writes nothing. Of the head, a `Renderer` takes `Source` only (a child written as a document of its own, `Separate`, begins with the line that names it); a `JSONWriter` takes the fields before the parts. A `Renderer`'s `WriteWarnings` writes nothing: Markdown and text have no warnings.
- **Nothing is written before the first call**, so a program that fails to read the first part leaves its output as it was. What a call gives is passed on to the writer before it returns, but for the footnotes a `Renderer` holds back and the line for pictures at the end of a part; an error once something is written leaves the output cut short. A `JSONWriter` passes its JSON on at the start of any element of a list once 32 KiB are waiting: it holds about one block, row or cell beyond that.
- **Nothing of a part is kept** once `WritePart` returns, but the number of pictures in a row with nothing to say of them and the footnotes a `Renderer` holds back: it copies their blocks, which share their text, spans and table with the part, and those must not be changed before `Close`.

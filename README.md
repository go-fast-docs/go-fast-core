# go-fast-core

The document model and the shared code of the go-fast libraries, which read documents of every common format into one structure. Standard library only.

Every library of the series returns the same `*gofastcore.Document`, so a program that splits, indexes or converts documents is written once and works for every format. A document has its text in reading order as headings, paragraphs, lists, tables, notes and images, each with its place in the source, so that what is found can be cited.

You need this module to work with what the libraries return, or to write a library of your own. To read documents, start with the command and package that read them all, [go-fast](https://github.com/go-fast-docs/go-fast), or with the library of one format:

| Library | Reads |
|---|---|
| [go-fast-pdf](https://github.com/go-fast-docs/go-fast-pdf) | PDF, XPS and OpenXPS |
| [go-fast-ooxml](https://github.com/go-fast-docs/go-fast-ooxml) | Word, Excel, PowerPoint and Visio files since 2007, and Office 2003's XML |
| [go-fast-msbin](https://github.com/go-fast-docs/go-fast-msbin) | the binary Office files before them: .doc, .xls, .ppt |
| [go-fast-odf](https://github.com/go-fast-docs/go-fast-odf) | OpenDocument: text, spreadsheets, presentations, drawings |
| [go-fast-html](https://github.com/go-fast-docs/go-fast-html) | HTML, Markdown, EPUB, CSV, JSON, YAML, notebooks, subtitles, plain text |
| [go-fast-xml](https://github.com/go-fast-docs/go-fast-xml) | XML, with profiles for 26 schemas |
| [go-fast-email](https://github.com/go-fast-docs/go-fast-email) | mail, mailboxes, Outlook messages, calendars, contacts |
| [go-fast-rtf](https://github.com/go-fast-docs/go-fast-rtf) | RTF |

## Install

```sh
go get github.com/go-fast-docs/go-fast-core
```

It needs Go 1.26 or later. The package is named `gofastcore`.

## Example

A library reads a file; what it returns is this module's `Document`:

```go
import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf"
)

doc, err := gofastpdf.Extract(ctx, f, size, &gofastcore.Options{Images: gofastcore.ImagesNone})
if err != nil {
	return err // nothing could be read
}
for _, part := range doc.Parts { // pages, slides, sheets, messages
	for _, b := range part.Blocks {
		fmt.Println(part.Number, b.Kind, b.Text)
	}
}
fmt.Println(doc.Markdown()) // or doc.Text(), doc.WriteHTML, doc.WriteJSON
```

A document as JSON:

```json
{
  "schema_version": "0.5",
  "source": {"format": "pdf", "name": "report.pdf"},
  "metadata": {"title": "Q3 Report"},
  "parts": [{
    "kind": "page", "number": 1, "width": 612, "height": 792,
    "blocks": [
      {"kind": "heading", "level": 1, "text": "Q3 Report",
       "loc": {"bbox": {"x0": 72, "y0": 72, "x1": 300, "y1": 96}}},
      {"kind": "paragraph", "origin": "inferred", "text": "Revenue grew in every region."}
    ]
  }]
}
```

## What to know first

- **A document has parts, and a part has blocks.** A part is the format's natural unit: a page, a slide, a sheet, a chapter, a message, or one body. Files inside a file are in `Children`, each a document of its own. See [The model](docs/model.md).
- **Every block says where it comes from.** `Loc` holds a box on the page, a range of cells, a range of bytes or a name in the source. `Origin` says whether the file declares the structure or the library deduced it.
- **Damage is a warning, not an error.** A file that can be read in part gives that part and says what is missing, in `Warnings`. An error means that nothing could be read. See [Warnings](docs/warnings.md).
- **What a file hides is given, and marked.** Content the file declares not shown, or drawn with no ink, carries `Display`, and can be left out when the document is written. The libraries do not judge what is visible or safe. See [What the file declares](docs/display.md).
- **Nothing is run and nothing is fetched.** Macros and scripts are reported, addresses are text.
- **Everything is bounded.** `Options.Limits` bounds what a file may decompress to and how much text it may become. Set `MaxTextBytes` yourself where strangers send the files. See [Limits](docs/limits.md) and [SECURITY.md](SECURITY.md).
- **The libraries do not split text for you.** A block is as long as the source makes it; cutting it for an embedding model is the job of the program that does so.
- **No OCR.** A scanned page gives its image and what text the file holds.

## Documentation

For programs that read documents:

- [The model](docs/model.md): parts, blocks, places, notes, and how the schema changes
- [What an extractor gives](docs/output.md): the rules for text, and JSON, Markdown and HTML
- [Images](docs/images.md): pictures as the document shows them, and their data
- [Warnings](docs/warnings.md): every code and what it means
- [What the file declares](docs/display.md): hidden content and text with no ink
- [How each format maps](docs/formats.md) to parts and blocks
- [The extractor interface](docs/extractor.md): options, errors, passwords, embedded documents, large documents a part at a time
- [Limits](docs/limits.md): what bounds memory

For those who write a library or a command:

- [Series conventions](docs/conventions.md): naming, dependencies, what a library may and may not do
- [Commands](docs/commands.md): the flags and helpers every command shares
- [Shared readers](docs/readers.md): character sets, zip and compound files, fonts, formulas, pictures and more
- [The XML scanner](docs/xml-scanner.md)

The documentation of each function is on [pkg.go.dev](https://pkg.go.dev/github.com/go-fast-docs/go-fast-core).

## Status

Schema version 0.5: the `schema_version` in every document, which changes only when a field is removed or its meaning changes ([Schema evolution](docs/model.md#schema-evolution)). The module is before v1.0, and a minor version may change the Go API. Every change is in [CHANGELOG.md](CHANGELOG.md), and those not yet released are in [`changelog.d`](changelog.d).

## Licence

Apache License 2.0, see [LICENSE](LICENSE), with the credits to keep in [NOTICE](NOTICE). Releases up to v0.18.0 were published under the MIT License and stay under it. The licence does not cover the go-fast name and logo: [TRADEMARKS.md](https://github.com/go-fast-docs/go-fast/blob/main/TRADEMARKS.md) says what they may be used for. NOTICE also lists the data taken from other works, with its terms.

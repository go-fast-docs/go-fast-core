# Commands

What the commands of the series share.

Every command offers the same flags for `RenderOptions`, with the same names, values and meaning: `-furniture`, `-stored[=kinds]`, `-part-markers`, `-loc-markers`, `-exclude-display[=reasons]`, `-exclude-notes[=kinds]`, `-emphasis` (on by default), `-fragment` (HTML: one `<article>` in place of a page) and `-children` (on by default; `-children=separate` writes each embedded document as a document of its own, `Document.Separate`). A command defines them with `AddRenderFlags` and sets its options with `Apply`, so that the list of kinds and reasons, and the parsing, are core's:

**Places in Markdown and text** (`RenderOptions.LocMarkers`, `-loc-markers`; for HTML, see [HTML](output.md#html)). Pipelines that chunk the rendered text rather than the JSON keep each block's citation: a line before each block that has a place gives its part and its `Loc`'s fields under their JSON names, `<!-- loc page 3 bbox=72,90,540,130 -->` in Markdown (a comment, not shown), `[loc body 1 path=word/footnotes.xml offset=20 length=8]` in text, and an e-book's page label so: `[loc chapter 2 page_label=xii offset=120 length=310]`. `offset` is written whenever `length` is, 0 included. A value that is empty or holds a space, a quote, `=`, `]`, `--`, a control character (a tab or line end too) or bytes that are not UTF-8 is quoted as Go quotes strings (`strconv.Unquote` gives it back); in Markdown, where `--` would end the comment, `--` inside the quotes is written `-\x2d`. A block run on to the one before it (`Continued`) is in that block's text and gets no line; a footnote written after its paragraph's continuation keeps its own part. In Markdown the line ends a list or quote.

```go
render := gofastcore.AddRenderFlags(flags)
flags.Parse(args)
ro := &gofastcore.RenderOptions{}
render.Apply(ro)
```

`-spans` is defined by `AddSpansFlag`, with what holds for the command's own formats alone as a note, and `Spans(format)` is the value for `Options.Spans`: what was given, else on for Markdown and off for JSON and text.

```go
gofastcore.AddSpansFlag(flags, "")
...
opts.Spans = render.Spans(*format)
```

`-images` and `-images-dir` are defined by `imagefile.AddFlags`, with a note as for `-spans`, in every command whose formats have pictures (go-fast-xml's have none). `-images files` saves them to `-images-dir`, or without one beside the output: `report.images` for `-o report.md`. Only the pictures the Markdown shows are saved; JSON has them all. A command that reads web pages calls `imagefile.Beside` before it writes Markdown. `Output` checks the flags against what the command writes and gives the value for `Options.Images` and a `Saver`, nil when nothing is saved:

```go
pictures := imagefile.AddFlags(flags, "")
...
mode, saver, err := pictures.Output(imagefile.Target{Format: *format, File: *output}, render) // an error of usage
opts.Images = mode
...
if err := saver.Save(doc, ""); err != nil { ... } // before doc is written, which it then is not
```

A command that reads files encrypted for a certificate (an Office file, a PDF with the public-key security handler, or one embedded in another document) offers `-key` the same way: `AddKeyFlag` defines it, each use reads the RSA private keys in a file (PEM, any number of keys among certificates, or one key in DER; PKCS #1 or #8; at most `MaxKeyFile` bytes; an encrypted key is refused), and `Keys()` gives them for `Options.Keys`. `ReadKeyFile` is the reader alone. An error names the file and never shows what it holds.

```go
keys := gofastcore.AddKeyFlag(flags)
flags.Parse(args)
opts.Keys = keys.Keys()
```

A command that reads presentations offers `-unused-masters` for `Options.UnusedMasters` the same way: `AddUnusedMastersFlag` defines it and returns its value.

```go
unused := gofastcore.AddUnusedMastersFlag(flags)
flags.Parse(args)
opts.UnusedMasters = *unused
```

A command that reads PDF offers `-skip-scan-images N` the same way: `AddSkipScanImagesFlag` defines it and returns its value, for `SkipScanImages` of the extractor. It is not in `Options`, since only go-fast-pdf has such pages: go-fast-pdf's own command and `gofast` have it, and `gofast` hands it on to PDF files wherever they are, an attachment of a message included.

```go
skip := gofastcore.AddSkipScanImagesFlag(flags)
flags.Parse(args)
extractor := &gofastpdf.Extractor{SkipScanImages: *skip}
```

`-stored`, `-exclude-display` and `-exclude-notes` take an optional value:

| Given | `-stored` | `-exclude-display` | `-exclude-notes` |
|---|---|---|---|
| the flag alone, `=true` or `=all` | every kind (`Stored`) | every reason (`DisplayAny`) | every kind (`ExcludeNotes`) |
| `=false` or `=` (empty) | off | off | off |
| names separated by `,` or `+` (`=markup_comment,field_code`, `=hidden`) | those kinds only (`StoredKinds`), in the stored part or in any other | those reasons only | those kinds only (`ExcludeNoteKinds`, as in `=comment,deletion`) |
| a name that is not a kind or a reason | an error that lists the kinds (`StoredKindNames()`) | an error that lists the reasons (`hidden`, `no_ink`) | an error that lists the kinds (`NoteKindNames()`) |

All these flags are in every command, even where the library itself never writes that content: an embedded document read through `ExtractChild` may. A command may add a note of its own to a help text with `flags.Lookup(name).Usage += " (...)"`.

Two more helpers keep the commands alike:

- **`Document.Remarks()`** (or `Remarks(warnings)`, for the warnings a command that writes a document a part at a time gathered, its children's included) sums up, for standard error, what a document's warnings, its own, its parts' and its children's to 64 levels deep (a child that failed is listed with a warning of its own), say that a person running the command would want to know without reading the JSON: the codes of the warnings of severity error, sorted, each with its count when it occurs more than once (`warnings: child.failed (2)`), or nothing. Where a limit was reached it goes on in plain words: `warnings: limit.exceeded (3); part of the file was cut or left out at a limit: raise -max-text-bytes to read more of it`. The command gives `Remarks` the names of its options that set a limit; the one whose field the warning's message names, `(Limits.MaxTextBytes)` or `(Limits.MaxDepth, 4)`, is said, and none when no option raises the limit. An option sets the field of `Limits` it is named after (`-max-text-bytes`); one that sets another field is given with it (`-max-cells=Extractor.MaxCells`), as `-max-depth` must be in a command where it is how deeply elements may nest (`Extractor.MaxDepth`) and not how deeply embedded documents are followed. A command writes it after the file's name, unless `-quiet`.
- **`AddTimeoutFlag`** defines `-timeout`, the longest one file may take (`DefaultTimeout`, 30 s), and **`StartFile(ctx, limit, used)`** starts the clock of one file: the context to read it with, and a function that gives the file's error, a `*TimeoutError` (`ErrLimitExceeded`) if the limit passed whatever the reading returned.
- **`HeldOutput`** holds what is written for a file until the file is read whole, in memory up to 64 MiB and past that in a temporary file only the user can read, so that a file that fails partway leaves none of it.
- **`PointToGofast(child)`** wraps a command's `Options.Child`: an embedded file it refuses with `ErrUnsupported` (listed with `child.unsupported`) gets a message that ends with `ReadByGofast`, "the command gofast of github.com/go-fast-docs/go-fast reads embedded files of every go-fast format". A library's command reads its own formats and those of the extractors it imports one way ([Dependencies](conventions.md)); the umbrella command `gofast` reads the rest.

```go
opts.Child = gofastcore.PointToGofast(dispatcher)
...
if note := doc.Remarks("-max-decoded-bytes", "-max-text-bytes"); note != "" && !quiet {
	fmt.Fprintf(stderr, "%s: %s\n", path, note)
}
```

# What an extractor gives

The rules every library keeps for what it returns, and how a document is written as JSON, Markdown and HTML.

## Extractor contract

1. All strings are valid UTF-8 and follow the text conventions below.
2. A block is at least a paragraph-sized unit, never a fragment of a line or word.
3. Blocks are in reading order. Where the format does not declare order (PDF), order is the extractor's best inference.
4. A top-level document has at least one part.
5. `Part.Number` is the part's 1-based ordinal in the source. Numbers strictly increase but need not be contiguous: extracting pages 40–60 yields parts numbered 40 to 60.
6. A block that runs across a part boundary is either assigned to the part where it starts or split, with `Continued` set on the later piece. Nothing else is split: a block or a table is never cut by size or count, however large (go-fast is not a chunker; see [Series conventions](conventions.md)).
7. `Table` is set exactly on `table` blocks, `Image` exactly on `image` blocks.
8. `Extract` is safe to call from many goroutines and honors context cancellation.
9. Content the file declares not shown or not inked is extracted like any other and carries the reason in `Display`, never dropped. Nothing else about visibility is judged. Every extractor calls `part.Finish()` on each finished part.
10. `Document.Parts`, `Part.Blocks` and `Table.Rows` are never nil, so JSON has `[]` and never `null`. A table has at least one row and one column.
11. Output is deterministic: the same input and options give the same document whatever `Options.Workers` is, including where a limit truncates it.

`doc.Validate()` checks everything mechanical in rules 1, 4, 5, 6 (no block continues one of its own part), 7 and 10, and in rule 9 that `part.Finish()` was called, plus spans, tables, merges, warnings, enum values and the closed sets of `stored`, `type` and `role`. Run it on every test fixture and fuzz output:

```go
doc, err := gofastpdf.Extract(ctx, f, size, nil)
if err != nil { t.Fatal(err) }
if err := doc.Validate(); err != nil { t.Fatal(err) }
```

### Text conventions

- Text is in logical order, the order in which it is read and typed, also for right-to-left scripts. An extractor that cannot guarantee this for some input says so with a warning.
- Soft line breaks inside a paragraph are joined with a single space. A `\n` in `Text` means a hard break.
- End-of-line hyphenation is resolved only when the extractor is certain. Otherwise the hyphen stays and the lines are joined with no space: `inter-` + `national` gives `inter-national`, so a real compound such as `well-` + `known` comes out right.
- **Ligature characters are written as their letters, everywhere.** The seven presentation-form ligatures U+FB00 to U+FB06 come out as `ff`, `fi`, `fl`, `ffi`, `ffl`, `st`, `st` in every piece of text a library extracts: block text, table cells, markers, part names, outline titles, alt text, and the title, subject, authors and keywords in the metadata. The output is for retrieval, and a search for "office" must find a document that spells it with U+FB01. Nothing wider is done: this is not compatibility normalization, and no other character is rewritten. Strings that identify or address something are left as the source has them: a link target, an image ID, an anchor, the source's file name. Use `Ligature` or `ExpandLigatures` from this package; no library keeps its own table.
- No string contains a control character (NUL, form feed, carriage return, ...) other than `\n` and `\t`. The C0 controls with no meaning as text and U+007F are removed, counted in `text.control_characters_removed`.
- **A code point from U+0080 to U+009F is read as the windows-1252 character of its value, in every library.** Unicode makes these 32 code points control characters (C1), and no text means them as that. In real files they are windows-1252 characters written by mistake, as a numeric character reference or as the code point itself: `&#128;` for the euro sign, `&#146;` for an apostrophe, `&#150;` for a dash. So U+0080 is read as `€`, U+0092 as `’`, U+0085 as `…`, and so on for the 27 that windows-1252 defines, by the table of the WHATWG Encoding standard (`charset.C1`), the one the HTML standard uses for numeric character references. The five windows-1252 leaves undefined (U+0081, U+008D, U+008F, U+0090, U+009D) are replaced by U+FFFD, so that the place shows; none is removed. This reads a mistake as what its writer meant, as the HTML standard does for numeric references, and the warning `text.c1_read_as_windows_1252`, at severity `warning` with both counts, tells a consumer it happened. The evidence is the series' development files, counted as code points in the text go-fast-xml gives for them: of 9,335 XML files, 93 have 1,055 such code points in the text of their blocks (French legal and procurement text), 694 of them the euro sign, 210 the apostrophe and 19 with no windows-1252 character, and 4 more in their metadata; removed, as they were before this rule, "800.000 € au titre de l’article 700" came out as "800.000 au titre de larticle 700", and "L. 761-1", its hyphen written `&#143;`, as "L. 7611" (now `L. 761\uFFFD1`, with U+FFFD where the hyphen was meant: U+008F is one of the five).
- **U+0085 is the ellipsis, not a line end or white space.** It follows the rule above everywhere: 394 in the text of the blocks of 29 of the development files, each where an ellipsis belongs ("pour (`&#133;`) la chose jugée"). XML 1.0 makes U+0085 an ordinary character; XML 1.1 reads a literal U+0085 (not a reference to it) as a line end, and such a document's U+0085 is read as an ellipsis too: no file seen holds one meant as a line end, while the mistaken windows-1252 character is what real files hold. The line and paragraph separators U+2028 and U+2029 remain line ends.
- Block text is not empty and has no leading or trailing whitespace.
- A span covers at least one character. A span with a style or a link covers no white space at its start or its end, in every kind of block, code included. White space here is what Go's `unicode.IsSpace` says, at a span's ends as at a block's: the no-break space (U+00A0) and the narrow one French puts before `;` `?` `!` (U+202F) are white space, the zero-width space (U+200B) is not.
- Display reasons cover what the file declares, white space included, so that taking their ranges out of the text gives the text the file shows: where Word hides " hidden" in "Closing hidden.", the span is " hidden", and the text without it is "Closing.". Where the format collapses white space, they also cover the white space that collapsing joins or drops once the passage is gone: in HTML `a <span hidden>x</span> b` gives "a x b" with "x " hidden, as a browser shows "a b", while Word's "a " + hidden "x" + " b" shows two spaces and has "x" hidden. `blocktext` settles this for the readers built on it. One case cannot be written as ranges: white space shown that joined white space of another kind in a hidden passage (a line feed or tab) stays as the text has it. A hidden line break keeps the white space shown before it: Word's "four ", a hidden `w:br` and "five." give "four \nfive." with the line feed hidden, which shows as "four five.". A span with display reasons alone may start or end with white space, or be white space only. Where a style or link and a reason cover the same range with white space at its ends, they are two spans: the reason on the range, the style or link on the range less that white space.
- Code blocks that the source declares as code are verbatim: the ligature and whitespace rules do not apply to them, because there the character is what the author typed. Code that an extractor infers from layout (PDF) has no such claim, and its ligatures are expanded like any other text.
- Unicode normalization form is not guaranteed (normalization is not in the standard library).

`Validate` enforces the rules it can check mechanically: no control characters in any string, no unexpanded ligatures in any of the text listed above (code blocks excepted), trimmed non-empty block text, and styles and links with no white space at their ends.

### JSON

`parts`, `blocks` and `rows` are always arrays, `[]` when empty and never `null`, so a consumer can iterate them without a nil check on a failed page or an unextracted child.

The model has no custom JSON marshalers: `encoding/json` checks again, byte by byte, whatever a `MarshalJSON` returns, which would make `json.Marshal` and `json.Encoder` slower than they are without one. The guarantee comes from the lists never being nil: `New` creates an empty parts list, `part.Finish()` makes an empty blocks list, and a table has at least one row and one column. `Validate` rejects a nil list.

`Document.AppendJSON(dst, opts)` (and `Part.AppendJSON`, `Block.AppendJSON`, for a command that writes a document a part or a block at a time) writes the bytes `encoding/json` writes, faster: no reflection, and no allocation once `dst` has room; only the keys of a part, a block and a span come in another order (below). `JSONOptions` says how: `EscapeHTML` as `json.Encoder.SetEscapeHTML(true)` (what `json.Marshal` does), `Prefix` and `Indent` as `json.Encoder.SetIndent`. The zero options, or nil, give what a `json.Encoder` writes after `SetEscapeHTML(false)`, as the commands of the series write, without the newline `Encode` adds:

```go
opts := &gofastcore.JSONOptions{Indent: "  "} // as SetEscapeHTML(false) and SetIndent("", "  ")
buf, err := doc.AppendJSON(buf[:0], opts)
if err != nil {
	return err
}
_, err = out.Write(append(buf, '\n'))
```

`Document.WriteJSON(w, opts)` writes the same bytes to an `io.Writer`, as `WriteMarkdown` and `WriteText` write theirs: passed on every 32 KiB, so that the JSON is never held whole beside the document. A program that has the document whole and writes it out uses it, as the commands of the series do; `AppendJSON` is for one that wants the JSON in memory. For the XML file of 3.4 million blocks under [How much text a file may become](limits.md#how-much-text-a-file-may-become), whose JSON is 1.35 GB, the command peaked at 8.1 GiB with the JSON made whole and peaks at 2.9 with `WriteJSON`. An error once something is passed on leaves the output cut short.

The bytes are the same whatever toolchain builds the program: those of `encoding/json` in Go 1.27, which is built on `encoding/json/v2` (the `jsonv2` experiment, on by default there). The first implementation of `encoding/json`, which Go 1.25 and 1.26 build (and Go 1.27 with `GOEXPERIMENT=nojsonv2`), differs on two points, and there `AppendJSON` does not follow it: a byte that is not UTF-8 is written as U+FFFD itself, in UTF-8 (bytes `EF BF BD`), where the first implementation writes the six characters `\ufffd` (both read back as the same string); and nesting deeper than 10,000 objects and arrays (a chain of about 5,000 children) is refused, indented or not, where the first implementation refuses it only when it indents. Everything else is byte for byte what either writes, but for the order of keys below. Tests compare the writer with `encoding/json` on generated documents of every shape, under both implementations (under the first, after bringing its output to the Go 1.27 form), and check the two differences on their own.

`AppendJSON` writes the keys of a part, a block and a span in the order of the schema, which is the order their fields were declared in up to v0.6.5: `kind`, `level`, `text`, `origin`, `display`, `continued`, `ordered`, `marker` and the rest of a block; `start`, `end`, `style`, `href`, `anchor`, `display` of a span; `kind`, `number`, `name`, `path`, `width`, `height`, `display`, `blocks`, `warnings` of a part. The fields of `Part`, `Block` and `Span` are now declared in the order that makes each as small as its fields allow, the fields of one or two bytes together: on a 64-bit system a `Block` is 248 bytes (256 in v0.6.6, before `Location.Chars` and `CharsLength` were 32 bits, and 264 in v0.6.5; a block allocated alone takes 256, not 288), a `Span` 56, not 64, and a `Part` 112, not 120. A `Block` stays at 248 bytes or less: from 256, the arrays of a `[]Block` grown by append take 10 to 20 percent more (an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class; `TestModelLayout`). `encoding/json` writes keys in the order of the fields, so `json.Marshal` of a document now gives the same keys with the same values as `AppendJSON`, with those of each part, block and span in another order. The commands of the series write with `WriteJSON` and `JSONWriter`, so their output is the same bytes as before. The tests compare the writer with `encoding/json`'s output for mirrors of the three types declared in the order of the schema, which `TestJSONMirror` holds to the same fields, tags and types.

`AppendJSONString(dst, s, opts)` writes one string as `AppendJSON` writes the strings of the model, for a command that writes some values itself (a table a row at a time, say) and wants them in the same form as the rest whatever the toolchain.

### Coordinates

`Part.Width`/`Height` and `Loc.BBox` describe the part **as displayed**: origin top-left, y increasing downward. For PDF that is the CropBox after `/Rotate` and `UserUnit` are applied, in points. A box drawn at `BBox` on a rendered image of the page encloses the block.

### Span offsets are bytes

`Span.Start` and `Span.End` are **byte offsets into the UTF-8 text**, not character offsets. They always fall on character boundaries. Languages that index strings by code point must convert. In Python:

```python
text.encode("utf-8")[span["start"]:span["end"]].decode("utf-8")
```

### Inline Markdown

`Markdown()` writes what `Options.Spans` gave, and a command turns the option on for Markdown and HTML unless `-spans=false` is given. A table's cells have no spans: their links are written (`Table.Cells`), and nothing in them is bold.

| In the document | In Markdown |
|---|---|
| `bold`, `italic`, both | `**…**`, `*…*`, `***…***` |
| `strike`, and all the text of a note of type `deletion` | `~~…~~` (GitHub Flavored Markdown) |
| `code` | backticks, one more in a row than the text has |
| `super`, `sub` | `<sup>…</sup>`, `<sub>…</sub>`: without them 10² would read 102 |
| `underline` | nothing: Markdown has none |
| a link | `[text](../<address>)`, whole: formatting that crosses it is written in two pieces |

- **Every mark is read back as it is meant.** CommonMark reads a mark as the beginning or end of emphasis by the characters beside it, and leaves many in the text as they are, above all in languages written without spaces: `これは**「重要」**です` shows its asterisks. Where a mark would not be read, the element is written: `<strong>`, `<em>`, `<del>`. White space at the ends of a passage is written outside its marks, and formatting ends and begins again at each line end. A heading that is bold throughout has no marks, as a heading is bold.
- **A character of the text that would be read as markup within a line is escaped**, whether or not spans were asked for: `*`, `_`, `~` and backticks where two could make a pair (`2 * 3`, `snake_case` and `______` stay as they are), `<` where a tag may begin (`List\<String>`, which would not be shown), `&` before what reads as a character reference, `](` and a backslash before punctuation. One block is looked at at a time: a single `*` in it and one in the block that continues it, which Markdown runs together, can be read as a pair.
- **No link is written to a script.** A link of text, of a cell or around a picture whose address is `javascript:`, `vbscript:` or `data:` is written as its text alone; the scheme is read as browsers read it, in any case and with the white space and control characters they ignore. Every other address is written, `file:` included. The JSON has each address as the source gives it.
- **`RenderOptions.NoEmphasis`** (`-emphasis=false`) leaves out the formatting and these escapes, and keeps the links. What the text then holds is read as Markdown, a link typed in it (`[x](javascript:…)`) included. `-spans=false` leaves out the links of text too.

### HTML

`HTML()`, `WriteHTML` and, a part at a time, `NewHTMLRenderer` write a document as a page of HTML. It has what Markdown has with the same options, and besides that what Markdown cannot say:

| In the document | In HTML |
|---|---|
| part | `<section>`, with `data-part` ("page 3"), `data-name` and `data-path` |
| block that goes on in the next part | one element, in the section it began in; `<span data-part="page 4">` stands where the next part begins |
| heading, paragraph, quote, code, break | `h1` to `h6` (a deeper level in `aria-level`), `p`, `blockquote`, `pre`, `hr` |
| list item | `ul`, `ol` and `li`, nested by level; an `ol` where it shows the item's marker ("3.", "c.", "iv."), otherwise the marker is text |
| table | `table`, with `thead` for the header rows, `colspan` and `rowspan`; what a covered cell holds follows in the cell that covers it |
| footnote, note | `aside`; a note's type, author and date are `data-type`, `data-author`, `data-date` |
| formula | `code` in its own notation (`data-notation`) |
| image | `figure` and `img`; see below |
| `Spans` | `strong`, `em`, `u`, `s`, `code`, `sup`, `sub`, `a` |
| `Loc.Anchor`, `Span.Anchor` | `id`; links in the document lead to them, between the chapters of a book too |
| declared not displayed | `data-display` |
| embedded document | `article`, with IDs of its own |

- **`LocMarkers`** puts the place of each block on its element: `data-page`, `data-bbox`, `data-range`, `data-offset` and the other fields of `loc`, with `-` for `_`, and those of a table's rows on the rows. A viewer can mark a cited passage on the page.
- **Nothing of the source is passed on as markup.** All text is escaped. A link is written to an http, https, mailto or tel address, or one without a scheme; the text of any other stands without a link. The page forbids scripts and anything from another host (`Content-Security-Policy`).
- **A picture is shown from its file** (`Image.Src`, `-images files`), or from the page itself where the document has its data (`-images data`). A picture on the web is a link to it: a page that loaded it would tell its host who reads the document. So is a saved picture of a type that browsers do not show (TIFF, JPEG 2000, WMF). Where nothing can be shown the figure has the class `no-picture` and the alternative text. The bytes of a picture come with the first block that shows it; the renderer keeps up to 64 MiB of them for later blocks, and writes up to 64 MiB again.
- **`Fragment`** (`-fragment`) writes one `<article>` to put into another page. `HTMLStream` writes several documents into one page, which is what commands do that read several files to one output.

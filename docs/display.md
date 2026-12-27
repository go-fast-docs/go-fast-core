# What the file declares

The libraries report what a file declares about its content; they do not judge whether text is visible or harmful, and the absence of a reason says nothing about either. Threat detection is outside these libraries.

Everything a file contains is extracted, including content the file says is not to be shown. Where the file declares that, the block, span, table region or part carries the reason in `Display`:

| Reason | The file declares |
|---|---|
| `hidden` | The content is switched off: hidden formatting or the hidden attribute; a hidden sheet, row, column, slide, shape, layer or annotation; what a master puts on a slide that the slide switches off; `display:none` |
| `no_ink` | The text is drawn with no paint: no fill, full transparency, PDF text render mode 3 or 7 |

**What counts as declared.** A reason is set only where the file states it, in one switch or one value of the content or of something containing it. Following the file's own inheritance (a style, an ancestor element) to find that switch counts. If deciding needs **two values compared** or **a threshold**, it is not a declaration and is not reported: colour against background (white on white included), a size against a minimum, a box against the page or against another box, the coverage of an image, an evaluated condition. Each library's README lists, one line each, the declarations it reports for its format.

**Characters are kept.** Zero-width characters, Unicode tag characters, bidirectional controls and variation selectors stay in the text as the file has them, subject only to the [text conventions](output.md#text-conventions). No reason or warning is set for them.

**Scanned PDFs.** The searchable text layer of a scanned page is drawn with no ink, so it carries `no_ink`. Excluding `no_ink` leaves that text out.

## Where the reason is

- **`Block.Display`** lists every reason declared anywhere in the block, so `b.Display != 0` is the only test needed.
- **Part of a block.** When a reason applies to only a passage, a `Span` with `Display` set marks the range; for a table, a `DisplayCells` region marks the cells. A reason that appears on a span or region applies only there; one that appears on none applies to the whole block, and so does one on a span that covers the whole text or a region that covers the whole table. `b.DisplayWhole()` and `b.DisplayedText(exclude)` do this arithmetic: `DisplayedText` takes the ranges out, which gives the text the file shows, as the span covers the white space the passage takes with it (see the text conventions); `b.SetDisplayWhole(reasons)` declares reasons for the whole block, taking them off its spans and regions.
- **`Part.Display`** marks a whole hidden sheet or slide; its blocks carry the same reasons (`Part.Finish`), for the whole block: where a span or region of a block also carries the part's reason (a hidden column of a hidden sheet, a hidden passage of a hidden slide), `Finish` keeps it, as the file declares it, and adds a span over the whole text or a region over the whole table with that reason, so that `DisplayWhole` and `DisplayedText` give the part's reason for the whole block.
- There is no warning for content that carries a reason. Warnings are for facts about the extraction: damage, limits, unsupported features, encryption, trailing data.

```json
{"kind": "paragraph", "display": "hidden",
 "text": "Shown one. Hidden sentence. Shown two.",
 "spans": [{"start": 11, "end": 28, "display": "hidden"}]}
```

A reason added by a newer extractor decodes as `unknown` and is kept.

## Using it

`Markdown()` and `Text()` include everything by default. To leave declared content out of rendered output:

```go
// Everything with a declared reason:
doc.WriteText(w, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayAny})

// Hidden content only, keeping the no-ink text layer of scanned pages:
doc.WriteText(w, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayHidden})
```

Exclusion cuts exactly the ranges that carry the reason.

## For extractor authors

1. Set a reason only where your format declares it (the rule above), on the block, span, table region or part. List those declarations in your README, and say plainly that colour, size, position and overlap are not judged.
2. Never merge declared content into another block without marking the range.
3. Call `part.Finish()` once per finished part, including a failed or blank one. It copies `Part.Display` to the blocks, for the whole of each block (a span or region with the same reason is kept, and one over the whole block added), and makes an empty blocks list non-nil. `Validate` fails if it was skipped.
4. Don't remove or flag invisible characters, and never describe output as safe, suspicious or malicious.
5. **Paragraphs made into one block** (a note, a comment, a footnote, a header or footer, a table cell, a title of several paragraphs) are joined by `blocktext.Lines`, one line each, and a table among them by `Lines.AddTable`. A line hidden whole goes with the line break that sets it apart, and a table's hidden rows and columns with theirs, so that taking the spans out leaves no empty line.
6. **A table in a header or footer** is one block, written as lines (rule 5): rows on lines, cells separated by tabs. Its cells are text, as in every table: a cell with hidden text is hidden whole (a `Table.Display` region), and its formatting and links are not kept.
7. **A note is hidden only when the hidden switch covers the note's own content.**
   - A footnote or endnote whose reference mark alone is hidden is not hidden. In Word its text is in another part, with formatting of its own, about which the file declares nothing.
   - In OpenDocument, `text:note-body` stands inside the hidden span, so the switch covers it and the note is hidden.
   - A comment on hidden text is not hidden.
   - Pictures and text boxes in a hidden run are hidden: the run holds them.
8. **The text of a block made of paragraphs (rule 5) is those paragraphs and their tables, and nothing else.**
   - What else stands among them follows the block as blocks of their own, as it would follow a paragraph: text a tracked change removed, field codes, comments, notes inside a note, and pictures.
   - A footnote reading "Note kept, page 7." with a word a tracked change removed and a `PAGE` field gives a footnote block `Note kept, page 7.`, followed by the removed word and the field code as notes. It does not give `Note kept, page 7.\ngone\nPAGE`.
   - For a table cell, they follow the table. This reaches what the file writes inside the cell. A drawing a sheet anchors at a cell (a shape, a picture, a chart drawn over the sheet) is not in the cell, and stays at the cell it is anchored to.
9. **A note follows the block it stands in.**
   - A footnote, an endnote or a comment that stands in a block's text, by a reference to it or written there, is a block of its own after that block. It does not cut the block in two, and it does not wait for the end of the document or of the page.
   - Several notes in one block follow it in the order in which they stand in it.
   - A note in a label (a list label, a heading's number) follows the block the label marks. A note in a table cell follows the table (rule 8).
   - A note the file attaches to an object rather than to text follows that object's blocks. A comment on a shape follows the shape's text; a comment on a sheet's cell stands at that cell (after the table, for a table's cell: rule 8). One whose shape gives no block, or one attached only to a point of the page or to the page as a whole, follows the page's own content.
   - A note found by its place on the page rather than by a reference, as in a PDF, stays where it is printed.
10. **A picture comes before the text that goes with it in one object.** Where one frame or shape holds both a picture and text (a picture with a text box in the same frame, text written on a picture, a shape filled with a picture that has text of its own), its `image` block comes first and the text follows, as the frame's content reads in order. With `ImagesNone` there is no image block (its alternative text is a note at its place), and the text stands where it would have followed it.

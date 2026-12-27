# Warnings

A warning is a fact about what happened. It never recommends an action.

```json
{"code": "part.image_only", "severity": "warning", "message": "1 image, no text operators"}
```

Warnings local to a part are in `Part.Warnings`; those about the whole file are in `Document.Warnings`. `doc.AllWarnings()` iterates both, and `part.Has(code)` tests one part.

**A shared code is raised once** per part, or once per document for what belongs to the document as a whole, with a count; a warning that could be raised many times (once per code page, per charset label, per chapter, per kind of reference) is one warning whose message counts them, and where it counts several kinds, it names each in that one message (`UnreadContentMessage`, `ExternalReferenceMessage`, `ActiveContentMessage`, `numbering.UnknownFormats.Message`). `limit.exceeded` is the exception: one for each bound reached, since each cuts something different. As a bound for the rest, `Part.Warn` and `Document.Warn` keep at most `MaxWarnings` (1000) warnings on a part or a document; past it they count the rest in one last `warnings.omitted` warning, whose severity is the highest of those it counts.

| Severity | Meaning |
|---|---|
| `info` | Something notable happened; the output is complete. Content left out of the output (not read, dropped, cut) is never `info` |
| `warning` | The output is present but incomplete or degraded, or it is one of more than one way the input can be read |
| `error` | Content is missing or untrustworthy |

**Active content is `info`.** `input.active_content` says that the input holds something meant to be run. What it holds is read as text: the code of a macro or a script into the stored part, or onto its page where it belongs to one (`Attrs["stored"]` `macro`), the instruction of a field into the field's note (`field_code`). Only running it is withheld, and running is not content of the file, so nothing is left out of the output. Code a library does not read as text (a compiled or encrypted macro, a binary OLE action, anything whose text is not given) is left out, and is counted in `input.unread_content` as well, at `warning`: the two are separate facts, each raised with its own code.

Shared codes (constants `Warn*`):

| Code | What happened |
|---|---|
| `part.failed` | The part could not be parsed; its blocks are missing or incomplete |
| `part.no_text` | The part was parsed and contains no text and no images. Info: nothing is missing from the output, the part has none. A sheet's tables of cells that show nothing, which `Options.Cells` gives, are not text: a sheet of such cells alone has the warning with the option and without |
| `part.image_only` | The part was parsed and contains no text, but does contain image content. An image's alternative text is the image's, not text of the part, and so is the text drawn in it (`picture_text`): a part of pictures alone has the warning whether they have alternative text or not, and so whatever `Options.Images` is set to, with `ImagesNone` too, where the alternative text stands as notes |
| `part.image_text` | Pictures cover at least half of the page, and at least half of its characters have no ink or lie under a picture painted after them: what a scanned page that holds its text looks like. The message gives the share of the page and the number of characters, and says nothing of whether the text is right. Reported whatever `Options.Images` is set to. Info: the text and the pictures are in the output (Images, "Scanned pages that hold their text") |
| `text.tracked_changes` | The part has tracked changes. Its text is given as if all were accepted; each deletion is kept as a `note` block of type `deletion` |
| `structure.heading_level_clamped` | The part has headings deeper than six levels; each has level 6 and its real level in `Attrs["level"]` |
| `text.unmapped_glyphs` | Some text has no Unicode mapping in the source and appears as U+FFFD or is absent |
| `text.control_characters_removed` | Control characters with no meaning as text were removed, as the text conventions require: the C0 controls (NUL, ESC and the like) and U+007F, not tabs, line ends or what the format reads as white space or a break, and not the code points from U+0080 to U+009F, which are not removed (next row). The message says how many. Every library words it with `ControlCharactersRemovedMessage(n, where)`: "3 control characters with no meaning as text were removed from the text". Info |
| `text.c1_read_as_windows_1252` | The text held code points from U+0080 to U+009F: each was read as the windows-1252 character of its value (U+0080 as the euro sign), and each of the five with none was replaced by U+FFFD, as the text conventions say; none was removed. The message gives both numbers. Every library words it with `C1ReadAsWindows1252Message(mapped, replaced, where)`: "12 characters in the range U+0080 to U+009F in the text were read as the windows-1252 characters they stand for (U+0080, for example, as the euro sign); 2 more with no windows-1252 character were replaced by U+FFFD", each half only when its number is not zero. Warning: the text is one of two ways the input can be read |
| `text.numbering_format_unknown` | Numbers of labels (of list items, headings, notes) are in a numbering format the library does not know, and were written in decimal: the third item of a list numbered in Hebrew letters has the label "3." and not the third letter. No number is missing and each has its value; how it is written is not how the document shows it. Only the numbers of labels given are counted. `numbering.Known(format)` says whether a format is known, `numbering.UnknownFormats` counts (`Counter.Unknown` for the labels `Counter.Next` writes), and every library words the message with its `Message()`: "12 label numbers in the numbering format \"hebrew1\" were written in decimal, as the format is not known", or, with several formats, "15 label numbers with a numbering format not known were written in decimal: 12 in \"hebrew1\", 2 in \"thaiLetters\", 1 in any other format": each format named as the file names it, in the order of first use, at most 8 of them, the numbers of any further format together. Warning: the label is present but not as written |
| `text.encoding_detected` | The input declares no character encoding and is not UTF-8; it was read in the encoding its bytes were recognised as, which the message names. An extractor uses one only where it is certain, and otherwise refuses the input. Warning |
| `image.unsupported_encoding` | Image data was requested and an image uses an encoding the extractor cannot deliver; its block has no data |
| `image.as_stored` | Image data was requested and the data of an image is not the picture as the document shows it: it is turned or mirrored there, or is a JPEG of printing inks (CMYK) or a drawing that holds nothing but a bitmap, and the extractor gives it as the file stores it. The message, worded by `picture.AsStored`, says how many images of the part and why the first. Warning: the image is there, in another position or in colours few programs show. Where a limit left it so, `limit.exceeded` says that too |
| `input.repaired` | The input was structurally damaged and was read by a recovery path. XML that breaks a rule of XML the scanner reads past, keeping what is written, is reported with it at severity `warning`, once per document (or once per part, for XML read for that part alone), with `Malformed.Message()` as the message, the same in every library (XML scanner, "What breaks the rules of XML is reported"); so is a document type declaration with an internal subset passed over unread, with `xmlscan.InternalSubsetMessage(n)` (XML scanner, "A document type declaration that declares anything") |
| `input.unread_content` | The input holds content of a kind the extractor does not read (an equation, a sound clip, a plug-in, code it does not read as text: see "Active content is `info`"); the message names each kind with how many there are. Every library words the message with `UnreadContentMessage(items)`: "2 text boxes drawn on a chart, 1 equation", the most numerous first, a kind named in the singular or the plural as its number asks. Warning |
| `input.stream_damaged` | A stream or member of the file other than its main content (styles, properties, a manifest, a VBA project) could not be read to its end; what was read is used, and the message names it. Warning |
| `input.decrypted` | The input was encrypted and was decrypted (`Metadata.Encrypted` is set); the message names the scheme and which password or certificate opened it. Info |
| `input.trailing_data` | Data follows the logical end of the file; its text is in the stored part with `Attrs["stored"]` `after_end`. The message says how many bytes follow the end |
| `input.active_content` | The input contains something meant to be run, or an instruction to run something: macros, scripts, an action that starts a program or opens a file. It is never run. Info: its code or script text is read as text into the stored part (or, for a field, into its note), and only running it is withheld (see above). Code that is not read as text is also counted in `input.unread_content`, at warning. Every library words the message with `ActiveContentMessage(items)`: each kind with its number, whether it was read into the stored part, and "none of it is run" |
| `input.external_reference` | The input refers to a file or address outside itself other than by an ordinary hyperlink: a remote template, a linked picture, an action that sends or loads data. Nothing is fetched or sent. The number the message gives is of the places that refer outside: each picture, object, field or action that does, and each reference of the file as a whole (a template, a data source) once; the same address used in two places counts twice, and a field together with the linked picture or object it shows is one place. Every library words the message with `ExternalReferenceMessage(n, detail)` |
| `input.ambiguous` | The input can be read as two different documents depending on the program, such as an archive that names a member twice in two ways |
| `table.region_split` | A sparse area of a sheet was written as tables of one row each instead of one mostly empty table; the message gives the count. Info |
| `table.formula_no_value` | Cells hold formulas with no stored result, so they are empty; formulas are not evaluated. Info |
| `limit.exceeded` | A limit was reached during extraction, one of `Options.Limits` or a fixed bound of the extractor; the output is cut or left out there, and the message says what. Every library words the text and decode budgets with `TextLimitMessage(what)` and `DecodeLimitMessage(what)` ("the limit on text (Limits.MaxTextBytes) was reached; the sheet is cut off there"), and the XML scanner's cuts with `Stats.CutMessage()` |
| `warnings.omitted` | More than `MaxWarnings` warnings were raised on the part or document; the rest are counted here, and the message begins with their number. Added by `Warn` at the end of the list; warnings an extractor appends to the list directly can follow it |
| `child.not_extracted` | An embedded document is listed but was not extracted |
| `child.unsupported` | No extractor handles the embedded document's format, or it uses an unimplemented feature |
| `child.encrypted` | The embedded document is encrypted and was not opened (no password, the wrong one, or no key for the certificate it is encrypted for) |
| `child.failed` | Extraction of an embedded document failed for any other reason |

An extractor may add codes of its own under a format prefix, such as `pdf.font_missing`, for events only its format has. **An event a shared code describes is always raised with that code, at the severity given here, and never with a code of the extractor's own**: a caller handles "control characters were removed" with one code, whatever the format. Where a library removes control characters, reads a code point from U+0080 to U+009F as its windows-1252 character, decrypts, or recognises an encoding, it says so with the shared code, not silently.

This is how a caller handles scanned pages without go-fast knowing anything about OCR:

```go
for i := range doc.Parts {
    p := &doc.Parts[i]
    if p.Has(gofastcore.WarnPartImageOnly) {
        sendToMyOCR(path, p.Number) // the caller's decision, not ours
    }
}
```

A scanned page that already holds its text has `part.image_text` instead, and the number of characters under each picture in `Attrs["text_under"]`: a caller who trusts that text has nothing to do, one who does not sends the page as well.

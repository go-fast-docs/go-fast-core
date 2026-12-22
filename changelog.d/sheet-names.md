- **The name of a sheet is written in Markdown, plain text and HTML.** It
  was in the JSON (`Part.Name`) and, with `PartMarkers`, in a comment, so
  that the text of a workbook did not say which sheet a table is of
  ("2025", "Women"). It is now a heading of level 2 before the first block
  written of the sheet (in plain text a line of its own): once for a sheet
  given as several parts of one number, not at all for a sheet nothing is
  written of, and not where the sheet's first block continues the part
  before it.
  - New `TestSheetNameRendered`; it failed before the change.

- **A spreadsheet's numbers can be given with every digit they are stored
  with, and that is the rule from here on.** A number was written as its
  cell shows it, rounded: 841 for a cell of 840.582, with nothing in the
  output to say so unless `Options.Cells` was set. `numfmt.Format.Full` is
  the same format without the rounding: 840.582, 29.536178% for a cell that
  shows 29.54%, with the percent sign, currency, thousands and scaling as
  they were, up to the fifteen digits a spreadsheet keeps. The libraries use
  it unless `Options.Rounded`, which is new, asks for the numbers as shown.
  - `numfmt.Unround` does it for OpenDocument, whose files state the text a
    cell shows beside its value.
  - New `TestFull`, `TestUnround`, `FuzzFull`, `FuzzUnround`. What
    `Format.Number` gives is unchanged (`testdata/libreoffice.tsv`).

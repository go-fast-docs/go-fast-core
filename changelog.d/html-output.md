- **A document can be written as HTML**: `Document.HTML`, `WriteHTML`, and `NewHTMLRenderer`, a `PartWriter`. A page has what the
  Markdown has with the same options, and what Markdown cannot say: merged cells, underlining, the numbers of a list, the
  places that links lead to, and with `LocMarkers` the place of each block in the source as data attributes. All text is
  escaped, no script runs, and nothing is loaded from another host (README, HTML).
  - New `RenderOptions.Fragment` and the shared flag `-fragment`: one `<article>` in place of a page.
  - New `HTMLStream`, for a command that writes several documents to one output: one page.
  - `RenderFlags.Spans("html")` is on unless `-spans=false` is given, and `imagefile` saves the pictures of a page as it does for
    Markdown.
  - Checked on 1,067 files of 14 formats: every page is well formed. Reading 800 PDF and DOC files and writing HTML takes
    1.02 s of processor time, Markdown 1.01 s.

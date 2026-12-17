- **The orientation in the EXIF data of a JPEG or PNG, for the libraries whose documents browsers show** (README, Images).
  `picture.Orientation` reads the position it states, as Chromium reads it: of the EXIF segments of a JPEG before its first
  scan, or the `eXIf` chunks of a PNG before its pixels whose checksum is right, the first counts, and in its first directory
  the first orientation of 1 to 8. Nothing looks at it unasked: Word, PowerPoint and what shows a PDF do not follow it, and
  the pictures of their libraries do not change.
  - `picture.Marks.PlaceWeb` is `Place` for a picture of a web page: `Image.Width` and `Height` stay those that the page gives
    it, and where its ID is an address of the web that gets a position after it, `Image.Src` keeps the address. Its name can
    have up to 2,048 bytes, where 256 are the most for `Place`.
  - `picture.Upright` returns a JPEG or PNG with that orientation set to upright. `Delivery` gives a picture so that its page
    shows as it is stored, with one copy for all the blocks that show it.
  - New `TestOrientation`, `TestOrientationBroken`, `TestOrientationPNG`, `TestUpright`, `TestPlaceWeb`, `TestPlaceWebStored`,
    `TestPlaceWebBoth`, `TestPlaceWebNoData`, `TestPlaceWebCopies` and `TestPlaceWebLong`; `FuzzShown` also reads the
    orientation and sets it.
- The comment of `Image.Width` and `Height` says that for an image of a web page they are the size that the page gives it.
- README, Images: where a picture with no address stands in a link, Markdown has that link, of its alternative text or `image`,
  on the line after the comment `<!-- image -->`.

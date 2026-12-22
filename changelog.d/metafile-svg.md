- **Drawings of Windows (WMF, EMF) can be written as SVG**, which browsers show: `metafile.SVG`, with lines, areas, curves, hatches,
  text, clipping and bitmaps. `imagefile` uses it for a web page: `Options.Drawings` saves the SVG beside the file as it is
  stored, and `Drawings` does it for pictures that are in the page itself. `-format html` does the one with `-images files` and the other
  with `-images data`.
  - Checked on 1,416 drawings from Office files: 1,401 are written, 1,308 of them with nothing missing or painted otherwise. The other
    15 paint nothing that can be written. All take 1.4 s together.
  - The size of the SVG and the work are in step with the size of the metafile.
- `metafile`: a WMF file that sets its window again after it scaled its viewport keeps its size.

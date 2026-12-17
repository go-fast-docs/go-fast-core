- **Pictures are no longer cut: a picture that the document crops is given whole, and `Image.Crop` says what is cut off**
  (README, Images). v0.11.0 gave the part shown, with the pixels left in the ID (`-crop1240-1160-624-1238`). Now the data
  holds all that the file holds, also what the page does not show, so that a program sees everything that is in its
  documents and decides itself what to do with a part that is hidden; and a picture that is only cropped is not decoded
  and written again, which took time and some quality. A crop changes neither the ID nor the data: a picture shown whole
  and cropped is one ID with one data. Turns, mirrors and the colours of printing inks are done as before. Schema 0.5 is
  amended so before any library writes it. `image.as_stored` no longer speaks of crops.
  - `Marks.Place`, `PlaceSource` and `Cut.Of` keep the whole picture; a drawing that holds one bitmap gives all of the bitmap.
  - `TestPlaceCut`, `TestCutOf`, `TestDeliveryCut`, `TestIDs`, `TestInksAsShown`, `TestPlaceSource` and metafile's `TestPlace` have the
    new rule.

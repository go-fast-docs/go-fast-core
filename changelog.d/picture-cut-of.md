- **For a library whose pictures do not go through `picture.Marks`** (go-fast-pdf):
  - New `picture.Cut.Of`: the pixels that a crop leaves of a picture, what `Image.Crop` states of it and what goes after the
    ID, with the same cases of nothing cut and nothing left. `Marks.Place` and `PlaceSource` use it, so there is one rounding
    and one form of the ID. New `TestCutOf`.
  - New constant `PictureWork`, 8: how many times `MaxDecodedBytes` the room for making pictures is. It had this value, and no
    name outside the package.

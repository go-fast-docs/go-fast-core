- **For a library whose pictures do not go through `picture.Marks`** (go-fast-pdf):
  - New `picture.Cut.Of`: what `Image.Crop` states of a crop, with the same rounding as `Marks.Place` and `PlaceSource`,
    which use it. New `TestCutOf`.
  - New constant `PictureWork`, 8: how many times `MaxDecodedBytes` the room for making pictures is. It had this value, and no
    name outside the package.

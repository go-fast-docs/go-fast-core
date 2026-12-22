- **JPEGs are written by a writer of this package, `picture.WriteJPEG`, in less than half the time that `image/jpeg` takes:**
  8.3 ms from 20.9 ms for a scanned page of 1600 by 1200 pixels, 9.5 ms from 26.7 ms for a photograph. It writes what
  `image/jpeg` writes at `Quality`: the same headers and tables, one pair of colour samples for four pixels, about as many
  bytes, as near to the picture. **The bytes of a picture that is turned, mirrored or of four inks are therefore others
  than before**, and are from now on the same on every processor and with every version of Go, which those of
  `image/jpeg` are not. A picture given as it is stored is not touched.
  - New `TestWriteJPEG`, which holds the pictures against those of `image/jpeg`, `TestWriteJPEGBytes`,
    `TestWriteJPEGOneTone` and `TestWriteJPEGEnds`.
- **`PictureWork` is 16, from 8: the room for making pictures is 16 times `MaxDecodedBytes`.** A long scanned book used the
  room up part of the way through, and its later pages were given as their files hold them. Measured with go-fast-pdf on 41
  scanned books whose pages are stored in layers, with `-images data`, the default limits and four processors for each:
  6,722 of 7,903 pages are one picture, from 4,845, and 1,417 images are left as JPEG 2000, from 5,136. No book passes the
  30 seconds that a command gives a file, and the slowest takes 19.5 s; with the code before this and 8 it took 18.9 s.
  - The cost: what a hostile file may have done for its pictures doubles, still bounded by the bounds on each picture and
    by the time a file is given. It concerns `ImagesData` only.

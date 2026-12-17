- **The first bytes of a compressed member are read faster.** `inflate.Reader`, which the readers of zip packages use, filled its
  buffer of 96 KiB before it gave the first byte. It decompresses little more than is asked for at first, at least 4 KiB, and
  four times as much each time after that. go-fast-html reads the header of each picture of an EPUB: 15 books take 2.4 ms each,
  where they took 3.4. Whole members take the time they took, and each read gives the same bytes as before, also of a damaged
  member, so that what counts against a limit stays the same. New `TestReaderSteps`.

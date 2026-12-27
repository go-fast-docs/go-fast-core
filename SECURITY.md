# Security

This module holds what the go-fast libraries share: the document model, its
renderers, and the readers of what several formats have in common (zip
packages, compound files, XML, character sets, pictures and drawings). They
are written to read files from people who are not trusted. This page says
what they promise, what they leave to the caller, and how to report a
problem.

## Reporting a vulnerability

Use GitHub's private reporting for this repository (the **Security** tab,
**Report a vulnerability**). Please do not open a public issue for something
that lets a file crash the library, exhaust memory, or read outside the
input. A file that reproduces the problem is the most useful thing to send.

Any of the following is a bug to report, whatever the input:

- a panic, a stack overflow, or a call that does not return;
- memory or time beyond what the limits allow;
- Markdown or HTML of a renderer in which text of a document becomes markup
  that the [documentation](docs/output.md) does not say it writes.

## What the module does not do

- It runs nothing a file holds: no script, macro or formula.
- It makes no network connection. An address in a document is text; no
  picture or part is fetched.
- It opens no file but those a program names to it, and writes none but the
  pictures and the output a program asks it to save.

## What the caller decides

- **Limits.** `gofastcore.Limits` holds the limits every library applies; the [documentation](docs/limits.md)
  says what each counts and what happens at it. The
  limit on text grows with the size of the file, so a service that reads
  files from strangers sets `Limits.MaxTextBytes` itself: a document may take
  16 times that limit in memory ([How much text a
  file may become](docs/limits.md#how-much-text-a-file-may-become)).
- **Time.** Nothing here sets a limit of time but the commands' `-timeout`.
  Give a library's `Extract` a context with a deadline.
- **What the text says.** Extracted text comes from the file. A program that
  feeds a model with documents from strangers has to treat it as untrusted
  input.

## How this is tested

- The fuzz targets of `.github/fuzz-targets.txt` run on GitHub every week in
  which the code changed, for 20 seconds each on every pull request that
  changes code, and longer outside GitHub before a release.
- `limittest` holds the readers, and those of every library, to a bound on
  memory for small inputs that stand for much more than they are.

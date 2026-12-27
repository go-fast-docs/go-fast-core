// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package imagefile

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Beside gives the pictures that a web page, a Markdown file or a notebook
// names by a relative address (Image.ID) the address they have from the
// document written (Image.Src), if they are there: page is the file d was
// read from, to the directory of the file it is written to, "" for one
// written to no file. A picture that is not there gets none, so that
// Markdown has no link to nothing; the ID stays as it is.
//
// Only the page's own folder is looked into, and of a file only whether it
// is there: it is not opened. An address that leads out of the folder, or
// that begins at the root of a site, is not looked for. Embedded documents,
// which have no folder, are left as they are.
//
// A document of another format (Source.Format) is left as it is: the IDs
// of its pictures are no addresses.
func Beside(d *gofastcore.Document, page, to string) error {
	switch d.Source.Format {
	case "html", "xhtml", "md", "ipynb":
	default:
		return nil
	}
	dir, link, linked := filepath.Dir(page), "", false
	found := map[string]string{}
	for i := range d.Parts {
		for j := range d.Parts[i].Blocks {
			im := d.Parts[i].Blocks[j].Image
			if im == nil || im.MIME != "" || im.Address() != "" { // one the file holds has a MIME type
				continue
			}
			src, known := found[im.ID]
			if !known {
				name, ok := besideName(im.ID)
				if ok {
					st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
					ok = err == nil && st.Mode().IsRegular()
				}
				if ok {
					if !linked {
						var err error
						if link, err = (&Folder{dir: dir}).Link(to); err != nil {
							return err
						}
						linked = true
					}
					src = link + escapePath(name)
					if first, _, _ := strings.Cut(src, "/"); link == "" && strings.Contains(first, ":") {
						src = "./" + src // what is before the ":" would be a scheme
					}
				}
				found[im.ID] = src
			}
			im.Src = src
		}
	}
	return nil
}

// besideName returns the path below a page's folder that the relative
// address ref names, with "/" between names; false for any other address.
func besideName(ref string) (string, bool) {
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	first, _, _ := strings.Cut(ref, "/")
	if ref == "" || first == "" || strings.Contains(first, ":") {
		return "", false // the page itself, the root of a site, or a scheme
	}
	name, err := url.PathUnescape(ref)
	if err != nil || strings.ContainsAny(name, "\\\x00") || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", false
	}
	return path.Clean(name), true
}

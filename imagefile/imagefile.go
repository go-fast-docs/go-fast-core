// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package imagefile saves the pictures of documents to files, for the
// commands of the series and for programs that write documents as they do.
//
// A picture's file is named after its bytes, so that one picture has one
// file however many documents hold it, two runs give the same names
// whatever the number of workers, and nothing a document says has a part
// in the name.
//
// Nothing in the folder is ever replaced, emptied or removed but the
// temporary files of the run itself.
package imagefile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Folder is a directory pictures are saved to. It is safe for concurrent
// use, and several programs may save to one directory at the same time.
type Folder struct {
	dir   string
	saved sync.Map // the file of each picture saved or found there, by the name it would have
}

// New returns the Folder of the directory dir, which may be a symbolic
// link to one. One that is not there yet is made when the first picture
// is saved.
func New(dir string) (*Folder, error) {
	st, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	case !st.IsDir():
		return nil, fmt.Errorf("%s is a file, not a directory", dir)
	}
	return &Folder{dir: dir}, nil
}

// Save writes a picture to its file and returns the file's name: 32
// hexadecimal digits of the SHA-256 of the bytes and an extension.
// A file that is there already with these bytes is the picture's. One
// with others (a picture somebody edited in the folder) is left as it is,
// and the picture's name then ends in "-2", "-3" and so on.
func (f *Folder) Save(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	stem, ext := hex.EncodeToString(sum[:16]), extension(data)
	if name, ok := f.saved.Load(stem + ext); ok {
		return name.(string), nil
	}
	name := stem + ext
	n := 2
	for range 1000 {
		p := filepath.Join(f.dir, name)
		is, err := holds(p, data)
		if errors.Is(err, fs.ErrNotExist) {
			if err = place(p, data); errors.Is(err, fs.ErrExist) {
				continue // put there meanwhile: by another run, as a rule
			}
			is = true
		}
		if err != nil {
			return "", err
		}
		if is {
			f.saved.Store(stem+ext, name)
			return name, nil
		}
		name = fmt.Sprintf("%s-%d%s", stem, n, ext)
		n++
	}
	return "", fmt.Errorf("%s: too many other files with the names of one picture", filepath.Join(f.dir, stem+ext))
}

// holds reports whether the file p has the bytes data and no others. The
// error is fs.ErrNotExist if nothing at all has that name.
func holds(p string, data []byte) (bool, error) {
	if _, err := os.Lstat(p); err != nil {
		return false, err
	}
	// Something has the name. What cannot be read as the picture (a
	// directory, a link to nothing, a file of another user) is not it.
	var f *os.File
	err := patiently(func() error {
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(data)) {
			return err
		}
		f, err = os.Open(p)
		return err
	})
	if err != nil || f == nil {
		return false, nil
	}
	defer f.Close()
	buf := make([]byte, min(len(data), 64<<10))
	for len(data) > 0 {
		n, err := io.ReadFull(f, buf[:min(len(buf), len(data))])
		if err != nil || !bytes.Equal(buf[:n], data[:n]) {
			return false, nil
		}
		data = data[n:]
	}
	return true, nil
}

// place makes the file p with the bytes data, whole or not at all: they
// are written to a temporary file beside it, which then takes the name.
// The error is fs.ErrExist if something has the name by then.
func place(p string, data []byte) error {
	dir := filepath.Dir(p)
	var f *os.File
	var err error
	temp, made := "", false
	for range 100 {
		temp = filepath.Join(dir, fmt.Sprintf(".gofast-%08x.tmp", rand.Uint32()))
		f, err = os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, fs.ErrNotExist) && !made {
			made = true
			if err = os.MkdirAll(dir, 0o777); err != nil {
				break
			}
			continue
		}
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, fs.ErrExist) { // what stands in the directory's place, not the picture's
			err = fmt.Errorf("%s: no file can be made there: %v", dir, err)
		}
		return err
	}
	defer patiently(func() error { return os.Remove(temp) }) // gone already if it was renamed
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return takeName(temp, p)
}

// link is os.Link; a test takes it away.
var link = os.Link

// takeName gives the file temp the name p, unless something has it. A
// second hard link is refused where the name is taken, in one step; a
// file system that has no hard links gets a look and then a rename.
func takeName(temp, p string) error {
	err := link(temp, p)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	if _, err := os.Lstat(p); err == nil {
		return fs.ErrExist
	}
	err = patiently(func() error { return os.Rename(temp, p) })
	if err != nil {
		if _, e := os.Lstat(p); e == nil {
			return fs.ErrExist // Windows refuses a name whose file is open
		}
	}
	return err
}

// patiently does what is done with a file, and does it again for a
// quarter of a second on Windows, where a file that another program has
// open for a moment (another run, a virus scanner) may be refused.
func patiently(do func() error) error {
	err := do()
	if runtime.GOOS != "windows" {
		return err
	}
	for wait := time.Millisecond; err != nil && !errors.Is(err, fs.ErrNotExist) && wait <= 128*time.Millisecond; wait *= 2 {
		time.Sleep(wait)
		err = do()
	}
	return err
}

// Link returns what stands before a picture's name in its address, in a
// document written to a file in the directory from: the way from there to
// the folder, with "/" on every system and each name escaped as in a URL.
// from "" is a document written to no file: the folder is then given as
// New was given it. The way is that of the names written, as a browser
// follows it, not of what symbolic links among them lead to.
func (f *Folder) Link(from string) (string, error) {
	rel := f.dir
	if from != "" {
		a, err := filepath.Abs(from)
		if err != nil {
			return "", err
		}
		b, err := filepath.Abs(f.dir)
		if err != nil {
			return "", err
		}
		if rel, err = filepath.Rel(a, b); err != nil {
			rel = b // on another drive
		}
	}
	volume := filepath.VolumeName(rel)
	return address(filepath.ToSlash(volume), filepath.ToSlash(rel[len(volume):])), nil
}

// address is the URL of the directory path, which ends in "/", or "" for
// the directory itself. volume is what stands before it on Windows: "C:",
// or "//server/share".
func address(volume, path string) string {
	if path == "." || path == "" && volume == "" {
		return ""
	}
	path = escapePath(strings.TrimSuffix(path, "/")) + "/"
	switch {
	case strings.HasPrefix(volume, "//"):
		return "file:" + strings.ReplaceAll(volume, " ", "%20") + path
	case volume != "":
		return "file:///" + volume + path
	case strings.Contains(path[:strings.IndexByte(path, '/')], ":"):
		return "./" + path // what is before the ":" would be a scheme
	}
	return path
}

// escapePath writes the names of a path as they are in a URL.
func escapePath(path string) string {
	names := strings.Split(path, "/")
	for i := range names {
		names[i] = url.PathEscape(names[i])
	}
	return strings.Join(names, "/")
}

// extension returns the extension of a picture's file, by its first bytes and
// by nothing its document says: one of a fixed list, ".bin" for bytes
// that are none of them.
func extension(b []byte) string {
	has := func(at int, s string) bool { return len(b) >= at+len(s) && string(b[at:at+len(s)]) == s }
	switch {
	case has(0, "\x89PNG\r\n\x1a\n"):
		return ".png"
	case has(0, "\xff\xd8\xff"):
		return ".jpg"
	case has(0, "GIF87a"), has(0, "GIF89a"):
		return ".gif"
	case has(0, "RIFF") && has(8, "WEBP"):
		return ".webp"
	case has(0, "II*\x00"), has(0, "MM\x00*"):
		return ".tif"
	case has(0, "BM") && len(b) > 26 && b[15]|b[16]|b[17] == 0:
		return ".bmp"
	case has(0, "\x00\x00\x00\x0cjP  \r\n\x87\n"):
		return ".jp2"
	case has(0, "\xff\x4f\xff\x51"):
		return ".j2k"
	case has(4, "ftypavif"):
		return ".avif"
	case has(4, "ftypheic"), has(4, "ftypheix"), has(4, "ftypmif1"):
		return ".heic"
	case has(0, "\xff\x0a"), has(0, "\x00\x00\x00\x0cJXL \r\n\x87\n"):
		return ".jxl"
	case has(0, "\x00\x00\x01\x00"):
		return ".ico"
	case has(0, "\x01\x00\x00\x00") && has(40, " EMF"):
		return ".emf"
	case has(0, "\xd7\xcd\xc6\x9a"), has(0, "\x01\x00\x09\x00\x00"), has(0, "\x02\x00\x09\x00\x00"):
		return ".wmf"
	case has(0, "VCLMTF"):
		return ".svm"
	case has(0, "%PDF-"):
		return ".pdf"
	case has(0, "%!PS"), has(0, "\xc5\xd0\xd3\xc6"):
		return ".eps"
	case svg(b):
		return ".svg"
	case has(10, "\x00\x11\x02\xff"), has(10, "\x11\x01"), has(522, "\x00\x11\x02\xff"), has(522, "\x11\x01"): // without and with a file's header
		return ".pict"
	}
	return ".bin"
}

// svg reports whether b is an SVG picture: an svg element begins in its
// first bytes, after nothing but what may stand before a root element.
func svg(b []byte) bool {
	s := strings.TrimPrefix(string(b[:min(len(b), 4096)]), "\ufeff")
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		end := ">"
		switch {
		case strings.HasPrefix(s, "<!--"):
			end = "-->"
		case strings.HasPrefix(s, "<!"):
			if i := strings.IndexAny(s, "[>"); i >= 0 && s[i] == '[' {
				end = "]"
			}
		case !strings.HasPrefix(s, "<?"):
			name, ok := strings.CutPrefix(s, "<")
			if i := strings.IndexAny(name, " \t\r\n/>"); i >= 0 {
				name = name[:i]
			}
			return ok && (name == "svg" || strings.HasSuffix(name, ":svg"))
		}
		_, rest, ok := strings.Cut(s, end)
		if !ok {
			return false
		}
		if end == "]" {
			_, rest, _ = strings.Cut(rest, ">")
		}
		s = rest
	}
}

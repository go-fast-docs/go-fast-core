// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package formula holds what the libraries that read the compiled
// formulas of Excel workbooks share: go-fast-msbin (.xls, [MS-XLS]
// 2.5.198) and go-fast-ooxml (the binary parts of an .xlsb file,
// [MS-XLSB] 2.5.97).
//
// A formula is compiled: a list of tokens (Rgce) in reverse Polish order,
// operands before the operator that takes them, and after it the data
// some tokens take theirs from (RgbExtra). A library's parser turns it
// back into the text Excel shows, as an .xlsx file holds it, without the
// "=". The tokens are the same in both formats, but for the layout of
// those that hold a place, a name, a string or an array. So a parser
// embeds Tokens, which reads the operands, keeps the texts they give and
// reads the tokens laid out alike (Common), and reads the others itself.
//
// Here too are the functions by number (Tokens.Call), and how a
// formula's text writes a sheet's name, a reference, a number and an
// error.
package formula

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// LinkKind is the kind of a supporting link.
type LinkKind byte

// The kinds of supporting link.
const (
	LinkOther LinkKind = iota // a DDE or OLE link, or one whose part cannot be read: not read
	LinkSelf                  // this workbook
	LinkSame                  // the sheet the formula is on
	LinkBook                  // another workbook
	LinkAddin                 // the functions of add-ins
)

// XTI is a reference to a range of sheets of a linked book.
type XTI struct {
	Link        int32
	First, Last int32
}

// Through returns the entry i of xti, the table of sheet references that
// a 3-D reference or a name through the links starts with, and which of
// the links, of a workbook's list of n, it is through; false if there is
// none.
func Through(xti []XTI, n, i int) (x XTI, link int, ok bool) {
	if i < 0 || i >= len(xti) {
		return XTI{}, 0, false
	}
	x = xti[i]
	if x.Link < 0 || int(x.Link) >= n {
		return XTI{}, 0, false
	}
	return x, int(x.Link), true
}

// Place is where a formula is: the cell whose formula it is, or for a
// defined name or a drop-down list the cell its relative references count
// from. A shared formula is written once with references relative to it,
// and Place is where it is used.
type Place struct{ Row, Col int32 }

// Exp is a reference from a cell to the formula it shares (PtgExp): the
// cell that holds it.
type Exp struct{ Row, Col int32 }

// MaxLen is the longest text of a formula, in bytes. Excel's own bound is
// 8,192 characters.
const MaxLen = 32 << 10

// maxStack bounds the stack of operands.
const maxStack = 1 << 12

// Tokens is a formula being read: the tokens and the extra data left, and
// the texts of the operands read so far. A formula that cannot be read
// sets Bad, and the reading goes on safely, its results of no meaning,
// until the parser looks at it.
type Tokens struct {
	B, Extra []byte
	Bad      bool

	stack []string
	size  int // the bytes of text on the stack
	// Spaces or line breaks the formula was typed with, waiting for the
	// token they go with: before it, before its opening parenthesis, and
	// before its closing one.
	space, open, close string
}

// zeros is what a field reads as past the end of a formula: the formula
// is then not read, and the field only has to be safe to look at.
var zeros [16]byte

func short(n int) []byte {
	if n >= 0 && n <= len(zeros) {
		return zeros[:n]
	}
	return nil
}

// Take reads the next n bytes of the tokens. Past their end the formula
// is bad, and what is returned are zeros, or nil for n past 16.
func (p *Tokens) Take(n int) []byte {
	if n < 0 || len(p.B) < n {
		p.Bad = true
		p.B = nil
		return short(n)
	}
	v := p.B[:n]
	p.B = p.B[n:]
	return v
}

// TakeExtra is Take for the extra data.
func (p *Tokens) TakeExtra(n int) []byte {
	if n < 0 || len(p.Extra) < n {
		p.Bad = true
		p.Extra = nil
		return short(n)
	}
	v := p.Extra[:n]
	p.Extra = p.Extra[n:]
	return v
}

// U8, U16 and U32 read a number, little-endian, from the tokens.
func (p *Tokens) U8() byte    { return p.Take(1)[0] }
func (p *Tokens) U16() uint16 { return binary.LittleEndian.Uint16(p.Take(2)) }
func (p *Tokens) U32() uint32 { return binary.LittleEndian.Uint32(p.Take(4)) }

// Push adds the text of an operand, after the spaces waiting for it.
func (p *Tokens) Push(s string) {
	if p.space != "" {
		s = p.space + s
		p.space = ""
	}
	p.size += len(s)
	if len(p.stack) >= maxStack || p.size > 4*MaxLen {
		p.Bad = true
		return
	}
	p.stack = append(p.stack, s)
}

// Pop takes the last operand.
func (p *Tokens) Pop() string {
	if len(p.stack) == 0 {
		p.Bad = true
		return ""
	}
	s := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	p.size -= len(s)
	return s
}

// spaces takes the spaces waiting for a token with parentheses.
func (p *Tokens) spaces() (space, open, close string) {
	space, open, close = p.space, p.open, p.close
	p.space, p.open, p.close = "", "", ""
	return space, open, close
}

var binaryOps = [...]string{0x03: "+", 0x04: "-", 0x05: "*", 0x06: "/", 0x07: "^", 0x08: "&", 0x09: "<", 0x0A: "<=", 0x0B: "=", 0x0C: ">=", 0x0D: ">", 0x0E: "<>", 0x0F: " ", 0x10: ",", 0x11: ":"}

// Text is the formula's, once its tokens are read; false if it was bad or
// is too long.
func (p *Tokens) Text() (string, bool) {
	if p.Bad || len(p.stack) != 1 {
		return "", false
	}
	s := p.stack[0] + p.space + p.open + p.close
	if len(s) > MaxLen {
		return "", false
	}
	return s, true
}

// Common reads the rest of the token t, whose first byte has been read,
// if it is one that every format lays out alike: an operator,
// parentheses, a missing argument, an error, a truth value, a number, or
// one that says something about the formula besides its value. It reports
// whether it was. number writes a number of the formula (Number).
func (p *Tokens) Common(t byte, number func(float64) string) bool {
	switch {
	case t >= 0x03 && t <= 0x11:
		space := p.space
		p.space = ""
		b := p.Pop()
		a := p.Pop()
		p.Push(a + space + binaryOps[t] + b)
	case t == 0x12, t == 0x13: // unary plus, minus
		space := p.space
		p.space = ""
		a := p.Pop()
		p.Push(space + string("+-"[t-0x12]) + a)
	case t == 0x14: // percent
		space := p.space
		p.space = ""
		p.Push(p.Pop() + space + "%")
	case t == 0x15: // parentheses
		space, open, close := p.spaces()
		p.Push(space + open + "(" + p.Pop() + close + ")")
	case t == 0x16: // a missing argument
		p.Push("")
	case t == 0x19:
		p.attr()
	case t == 0x1C:
		p.Push(ErrorText(p.U8()))
	case t == 0x1D:
		if p.U8() != 0 {
			p.Push("TRUE")
		} else {
			p.Push("FALSE")
		}
	case t == 0x1E:
		p.Push(strconv.Itoa(int(p.U16())))
	case t == 0x1F:
		p.Push(number(math.Float64frombits(binary.LittleEndian.Uint64(p.Take(8)))))
	default:
		return false
	}
	return true
}

// attr reads a token that says something about the formula besides its
// value: most only help Excel evaluate it, one is SUM with one argument,
// and one holds the spaces and line breaks the formula was typed with.
func (p *Tokens) attr() {
	switch kind := p.U8(); kind {
	case 0x00, 0x01, 0x02, 0x08, 0x20, 0x80:
		p.Take(2)
	case 0x04: // CHOOSE's jumps
		n := int(p.U16())
		p.Take(2*n + 2)
	case 0x10:
		p.Take(2)
		p.Push("SUM(" + p.Pop() + ")")
	case 0x40, 0x41:
		typ, n := p.U8(), int(p.U8())
		ch := " "
		if typ == 1 || typ == 3 || typ == 5 {
			ch = "\n"
		}
		switch typ {
		case 2, 3:
			p.open += strings.Repeat(ch, n)
		case 4, 5:
			p.close += strings.Repeat(ch, n)
		default:
			p.space += strings.Repeat(ch, n)
		}
	default:
		p.Bad = true
	}
}

// Call reads the rest of a token that calls a function by its number:
// with a number of arguments of its own (counted), or with the number the
// function always takes. named gives the name a formula shows for a
// function named by its first argument: a macro's, an add-in's, or one
// newer than the list.
func (p *Tokens) Call(counted bool, named func(string) string) {
	if !counted {
		f, ok := functions[p.U16()]
		if !ok || f.min != f.max {
			p.Bad = true
			return
		}
		p.call(f.name, int(f.min))
		return
	}
	n := int(p.U8() & 0x7F)
	id := p.U16()
	if id&0x7FFF == 0xFF {
		if n == 0 || n > len(p.stack) {
			p.Bad = true
			return
		}
		// The name is under the arguments, and no longer an operand.
		i := len(p.stack) - n
		name := p.stack[i]
		p.size -= len(name)
		p.stack = append(p.stack[:i], p.stack[i+1:]...)
		p.call(named(name), n-1)
		return
	}
	name := functions[id].name
	if id&0x8000 != 0 {
		name = commands[id&0x7FFF]
	}
	if name == "" {
		p.Bad = true
		return
	}
	p.call(name, n)
}

// call writes the call of a function with the last n operands.
func (p *Tokens) call(name string, n int) {
	space, open, close := p.spaces()
	if n > len(p.stack) {
		p.Bad = true
		return
	}
	// The call is written at once from the operands where they are, as
	// it can be as long as the formula.
	args := p.stack[len(p.stack)-n:]
	size := len(space) + len(name) + len(open) + len(close) + 2 + max(n-1, 0)
	for _, a := range args {
		size += len(a)
	}
	var b strings.Builder
	b.Grow(size)
	b.WriteString(space)
	b.WriteString(name)
	b.WriteString(open)
	b.WriteByte('(')
	for i, a := range args {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(a)
		p.size -= len(a)
		args[i] = ""
	}
	b.WriteString(close)
	b.WriteByte(')')
	p.stack = p.stack[:len(p.stack)-n]
	p.Push(b.String())
}

// IsFunction reports whether name is that of a function in the list: those
// that Excel 2007 had, by the names an .xlsx file writes.
func IsFunction(name string) bool { return functionNames()[name] }

var functionNames = sync.OnceValue(func() map[string]bool {
	names := make(map[string]bool, len(functions))
	for _, f := range functions {
		names[f.name] = true
	}
	return names
})

// Ref is a row or a column of a reference, from 0, and whether it is
// relative.
type Ref struct {
	N        int32
	Relative bool
}

// NewRef is a Ref of the row or column n.
func NewRef(n int32, relative bool) Ref { return Ref{N: n, Relative: relative} }

// Wrap brings v, a place worked out from a relative reference, onto a
// sheet of n rows or columns: past an edge it goes on at the other.
func Wrap(v, n int32) int32 {
	v %= n
	if v < 0 {
		v += n
	}
	return v
}

// AppendCell writes a reference to a cell: A1, $A$1.
func AppendCell(b []byte, row, col Ref) []byte { return appendRow(appendCol(b, col), row) }

// AppendRange writes a reference to a range of cells: A1:B2; one of whole
// columns, all the rows of a sheet of the given number, as A:B; and one
// of whole rows, all its columns, as 1:2.
func AppendRange(b []byte, r0, r1, c0, c1 Ref, rows, cols int32) []byte {
	switch {
	case r0.N == 0 && r1.N == rows-1:
		b = appendCol(b, c0)
		b = append(b, ':')
		return appendCol(b, c1)
	case c0.N == 0 && c1.N == cols-1:
		b = appendRow(b, r0)
		b = append(b, ':')
		return appendRow(b, r1)
	}
	b = AppendCell(b, r0, c0)
	b = append(b, ':')
	return AppendCell(b, r1, c1)
}

func appendCol(b []byte, c Ref) []byte {
	if !c.Relative {
		b = append(b, '$')
	}
	var letters [3]byte
	n := 0
	for v := c.N + 1; v > 0 && n < 3; v = (v - 1) / 26 {
		letters[n] = byte('A' + (v-1)%26)
		n++
	}
	for n > 0 {
		n--
		b = append(b, letters[n])
	}
	return b
}

func appendRow(b []byte, r Ref) []byte {
	if !r.Relative {
		b = append(b, '$')
	}
	return strconv.AppendInt(b, int64(r.N)+1, 10)
}

// SheetSpan is the sheets an entry of the table of sheet references is
// to: one, or the first and the last of a range of them.
func SheetSpan(sheets []string, x XTI) []string {
	if x.Last != x.First {
		return []string{sheets[x.First], sheets[x.Last]}
	}
	return []string{sheets[x.First]}
}

// SheetRef writes a sheet's name as a formula names it before "!", in
// quotes where it needs them: Data, 'My sheet'.
func SheetRef(name string) string { return Quote("", []string{name}) }

// Quote writes the names of sheets after a prefix, joined by a colon, in
// quotes if any of them needs them: Data, 'My sheet', Jan:Mar,
// 'Jan:My sheet'.
func Quote(prefix string, names []string) string {
	q := false
	for _, n := range names {
		q = q || Quoted(n)
	}
	s := prefix + strings.Join(names, ":")
	if q {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}

// BookPrefix writes another workbook's number, book, before the name of one of
// its sheets, or alone: [1]Data, '[1]My sheet', [1].
func BookPrefix(book int, sheets []string) string {
	s := "[" + strconv.Itoa(book) + "]"
	if len(sheets) == 0 {
		return s
	}
	return Quote(s, sheets)
}

// Quoted reports whether a sheet's name needs quotes in a formula: one
// that is not a word, or that could be read as something else: a cell
// ("A1"), a cell in R1C1 form ("R1C1", "R", "C"), a number or a truth
// value.
func Quoted(name string) bool {
	if name == "" {
		return true
	}
	for i, r := range name {
		switch {
		case r == '_' || r > 0x7F:
		case r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' || r == '.':
			if i == 0 {
				return true
			}
		default:
			return true
		}
	}
	upper := strings.ToUpper(name)
	if upper == "TRUE" || upper == "FALSE" {
		return true
	}
	// Letters then digits: a cell if the letters are a column (at most
	// XFD) and the digits a row.
	digits := strings.TrimLeft(upper, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	letters := upper[:len(upper)-len(digits)]
	if len(letters) >= 1 && len(letters) <= 3 && digits != "" && strings.Trim(digits, "0123456789") == "" {
		if len(letters) < 3 || letters <= "XFD" {
			return true
		}
	}
	// R1C1: R or C, alone or with a number, or both.
	rest := upper
	if strings.HasPrefix(rest, "R") {
		rest = strings.TrimLeft(rest[1:], "0123456789")
	}
	if strings.HasPrefix(rest, "C") {
		rest = strings.TrimLeft(rest[1:], "0123456789")
	}
	return rest == "" && upper != ""
}

// String writes a string of a formula: in quotes, a quote in it doubled.
func String(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// Number writes a number of a formula as Excel does: as few digits as
// read back as it, written out in full unless it is very large or very
// small, and then with E and no leading zeros in the exponent.
func Number(v float64) string {
	if a := math.Abs(v); a == 0 || a >= 1e-9 && a < 1e15 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	s := strconv.FormatFloat(v, 'E', -1, 64)
	i := strings.IndexByte(s, 'E')
	exp := strings.TrimLeft(s[i+2:], "0")
	return s[:i+2] + exp
}

// AppendUTF16 appends little-endian UTF-16 text to dst as UTF-8. Half of
// a surrogate pair is not a character, and is written as U+FFFD.
func AppendUTF16(dst, b []byte) []byte {
	for i := 0; i+1 < len(b); i += 2 {
		u := rune(binary.LittleEndian.Uint16(b[i:]))
		switch {
		case u < 0x80:
			dst = append(dst, byte(u))
			continue
		case utf16.IsSurrogate(u):
			if u < 0xDC00 && i+3 < len(b) {
				if lo := rune(binary.LittleEndian.Uint16(b[i+2:])); lo >= 0xDC00 && lo <= 0xDFFF {
					dst = utf8.AppendRune(dst, utf16.DecodeRune(u, lo))
					i += 2
					continue
				}
			}
			u = utf8.RuneError
		}
		dst = utf8.AppendRune(dst, u)
	}
	return dst
}

// ErrorText is what a cell shows for an error code (BErr).
func ErrorText(code byte) string {
	switch code {
	case 0x00:
		return "#NULL!"
	case 0x07:
		return "#DIV/0!"
	case 0x0F:
		return "#VALUE!"
	case 0x17:
		return "#REF!"
	case 0x1D:
		return "#NAME?"
	case 0x24:
		return "#NUM!"
	case 0x2A:
		return "#N/A"
	case 0x2B:
		return "#GETTING_DATA"
	}
	return ""
}

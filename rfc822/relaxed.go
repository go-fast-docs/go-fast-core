// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package rfc822

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// ParamsRelaxed reads a Content-Type or Content-Disposition value as
// browsers read those of MHTML files (go-fast-html's), where Params reads
// them as mail has them (RFC 2231): the value
// before the first ";", lowercase and trimmed, and its parameters, names
// lowercase. It never fails. A parameter value may be a token or a quoted
// string (backslash escapes undone); a quoted string with no closing
// quote runs to the end. Parameters written without "=" and repeated
// names after the first are skipped, as browsers read the parameters of
// MHTML files (Chromium's "relaxed" parameters). RFC 2231 continuations
// and charsets are not joined or decoded: MHTML files written by
// browsers do not use them, and such a parameter is kept under its name
// as written ("name*0"). Past MaxParams parameters only those in Used
// are kept, read to the end of the value as Params reads them: the others
// are not used, so nothing is lost.
func ParamsRelaxed(raw []byte) (string, map[string]string) {
	s := string(clean.TrimSpaceBytes(raw))
	before, after, ok := strings.Cut(s, ";")
	if !ok {
		return strings.ToLower(clean.TrimSpace(s)), map[string]string{}
	}
	value := strings.ToLower(clean.TrimSpace(before))
	params := map[string]string{}
	rest := after
	for rest != "" {
		rest = strings.TrimLeft(rest, " \t\r\n;")
		eq := strings.IndexAny(rest, "=;")
		if eq < 0 {
			break
		}
		name := strings.ToLower(clean.TrimSpace(rest[:eq]))
		if rest[eq] == ';' {
			rest = rest[eq:]
			continue
		}
		rest = strings.TrimLeft(rest[eq+1:], " \t\r\n")
		var v string
		if strings.HasPrefix(rest, `"`) {
			var sb strings.Builder
			j := 1
			for ; j < len(rest); j++ {
				c := rest[j]
				if c == '\\' && j+1 < len(rest) {
					j++
					sb.WriteByte(rest[j])
					continue
				}
				if c == '"' {
					break
				}
				sb.WriteByte(c)
			}
			v = sb.String()
			rest = rest[min(j+1, len(rest)):]
		} else {
			end := strings.IndexByte(rest, ';')
			if end < 0 {
				end = len(rest)
			}
			v = clean.TrimSpace(rest[:end])
			rest = rest[end:]
		}
		if name == "" {
			continue
		}
		if _, dup := params[name]; !dup && (len(params) < MaxParams || used(name)) {
			params[name] = v
		}
	}
	return value, params
}

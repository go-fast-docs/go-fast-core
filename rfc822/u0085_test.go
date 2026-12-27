// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package rfc822

import "testing"

// TestU0085IsNotSpace checks that a U+0085 at the end of a value of a
// header is kept: it is a character of the value (the windows-1252
// ellipsis), not white space around it, and a name that ends in one is
// not the name without it.
func TestU0085IsNotSpace(t *testing.T) {
	const nel = "\u0085"
	_, params, _ := Params([]byte("text/plain; name=suite"+nel+" ; x=y"), nil)
	if params["name"] != "suite"+nel || params["x"] != "y" {
		t.Errorf("Params: %q", params)
	}
	if value, _, _ := Params([]byte("text/plain"+nel), nil); value == "text/plain" {
		t.Errorf("Params: the type of %q is text/plain", "text/plain"+nel)
	}
	value, relaxed := ParamsRelaxed([]byte(" text/html; charset=utf-8" + nel + "\n"))
	if value != "text/html" || relaxed["charset"] != "utf-8"+nel {
		t.Errorf("ParamsRelaxed: %q %q", value, relaxed)
	}
	if value, _ := ParamsRelaxed([]byte("text/html" + nel)); value != "text/html"+nel {
		t.Errorf("ParamsRelaxed: type %q", value)
	}
	if got := NormalizeCharset(" UTF-8" + nel); got != "utf-8"+nel {
		t.Errorf("NormalizeCharset: %q", got)
	}
	if got := NormalizeCharset(" UTF-8 "); got != "utf-8" {
		t.Errorf("NormalizeCharset: %q", got)
	}
	if NewTransferMap("base64"+nel, nil) != nil {
		t.Error("NewTransferMap: base64 and U+0085 is base64")
	}
	if NewTransferMap(" Base64 ", nil) == nil {
		t.Error("NewTransferMap: base64 with spaces is not base64")
	}
}

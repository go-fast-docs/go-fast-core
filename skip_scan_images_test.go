// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastcore

import (
	"flag"
	"io"
	"testing"
)

// TestSkipScanImagesFlag: -skip-scan-images holds back nothing unless it
// is given, and takes a number.
func TestSkipScanImagesFlag(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int
		bad  bool
	}{
		{nil, 0, false},
		{[]string{"-skip-scan-images", "200"}, 200, false},
		{[]string{"-skip-scan-images=1"}, 1, false},
		{[]string{"-skip-scan-images=true"}, 0, true},
		{[]string{"-skip-scan-images"}, 0, true},
	} {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		skip := AddSkipScanImagesFlag(fs)
		if err := fs.Parse(c.args); (err != nil) != c.bad {
			t.Errorf("%v: %v", c.args, err)
		}
		if !c.bad && *skip != c.want {
			t.Errorf("%v: %d, want %d", c.args, *skip, c.want)
		}
	}
}

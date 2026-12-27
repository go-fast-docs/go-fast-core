// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package loss

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// Built is what a paragraph builder's cleaning has counted so far: the
// control characters it removed and the code points from U+0080 to
// U+009F it read as windows-1252 characters or replaced by U+FFFD.
func Built(bt *blocktext.Builder) clean.Counts {
	return clean.Counts{Removed: bt.Removed, Mapped: bt.Mapped, Replaced: bt.Replaced}
}

// Since is what the builder has counted since before was taken (Built).
func Since(bt *blocktext.Builder, before clean.Counts) clean.Counts {
	return clean.Counts{
		Removed:  bt.Removed - before.Removed,
		Mapped:   bt.Mapped - before.Mapped,
		Replaced: bt.Replaced - before.Replaced,
	}
}

// Cleaned raises what cleaning did to text, in the words every library
// of the series uses: gofastcore.WarnTextControlCharactersRemoved for
// the control characters removed, and
// gofastcore.WarnTextC1ReadAsWindows1252 for the code points from U+0080
// to U+009F read as windows-1252 characters or replaced by U+FFFD. where
// says what text ("the shared strings"); an empty where is "the text".
// It raises nothing for a count of zero.
func Cleaned(raise func(severity gofastcore.Severity, code, message string), n clean.Counts, where string) {
	if msg := gofastcore.ControlCharactersRemovedMessage(n.Removed, where); msg != "" {
		raise(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, msg)
	}
	if msg := gofastcore.C1ReadAsWindows1252Message(n.Mapped, n.Replaced, where); msg != "" {
		raise(gofastcore.SeverityWarning, gofastcore.WarnTextC1ReadAsWindows1252, msg)
	}
}

// Less is n less m. What cleaning counted is counted for text that is
// given: a reader that counts text as it reads it takes back, with Less,
// the counts of what a limit then leaves out.
func Less(n, m clean.Counts) clean.Counts {
	return clean.Counts{Removed: n.Removed - m.Removed, Mapped: n.Mapped - m.Mapped, Replaced: n.Replaced - m.Replaced}
}

// CleanedTo is what cleaning counted in the part of raw that gave the
// first n bytes of its cleaned text: for a text given as several blocks
// of which a limit leaves the last ones out.
func CleanedTo(raw string, flags clean.Flags, n int) clean.Counts {
	_, counts, _ := CleanBounded([]byte(raw), flags, n)
	return counts
}

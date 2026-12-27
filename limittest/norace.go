// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build !race

package limittest

// Race reports whether the race detector is on: runs take longer under it.
const Race = false

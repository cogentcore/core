// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"testing"

	"cogentcore.org/core/content"
)

// TestPages renders every page of the docs, checking that its code blocks,
// which are compiled into the app (contentcode_gen.go), have no errors.
func TestPages(t *testing.T) {
	b, ct := newDocs()
	content.TestPages(t, b, ct)
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"testing"

	"cogentcore.org/core/core"
	"github.com/stretchr/testify/assert"
)

// TestBrowser tests the font browser of the embedded Noto Sans font.
func TestBrowser(t *testing.T) {
	b := core.NewBody()
	fb := makeBody(b)
	assert.NotNil(t, fb.Font)
	core.AssertRender(t, b, "browser")
}

// TestSelectFontNoFont tests that the dialog to select a font opens
// before a font is opened, as when the default font file is not found
// (it is opened relative to the current directory), rather than panicking.
func TestSelectFontNoFont(t *testing.T) {
	b := core.NewBody()
	fb := NewBrowser(b)
	assert.Nil(t, fb.Font)
	core.RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.NotPanics(t, fb.SelectFont)
	})
}

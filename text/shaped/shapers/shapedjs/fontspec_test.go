// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedjs

import (
	"strings"
	"testing"

	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
)

// TestFontSpecCustom tests that the CSS font of a custom font has its
// name, which is in the font and not in the text style of the renderer,
// and that a custom font with no name has a valid CSS font (#1602).
func TestFontSpecCustom(t *testing.T) {
	sty := rich.NewStyle()
	sty.Family = rich.Custom
	shaped := text.NewStyle()
	shaped.CustomFont = "mononokiRegular"
	fnt := text.NewFont(sty, shaped)

	renderer := text.NewStyle() // the text style of the render context
	spec := FontSpec(fnt, renderer, 36)
	assert.True(t, strings.HasSuffix(spec, "/36px mononokiRegular"), spec)

	none := text.NewFont(sty, text.NewStyle())
	spec = FontSpec(none, renderer, 0)
	assert.False(t, strings.HasSuffix(spec, "px "), spec)
	assert.Contains(t, spec, "sans-serif")
}

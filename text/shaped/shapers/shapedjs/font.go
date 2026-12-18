// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package shapedjs

import (
	"syscall/js"

	"cogentcore.org/core/text/text"
)

// SetFontStyle sets the html canvas font style from [text.Font] and
// [text.Style], with optional lineHeight
func SetFontStyle(ctx js.Value, fnt *text.Font, tsty *text.Style, lineHeight float32) {
	ctx.Set("font", FontSpec(fnt, tsty, lineHeight))
}

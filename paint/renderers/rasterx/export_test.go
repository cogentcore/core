// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

// ResetGlyphCaches clears the caches of color, SVG and bitmap glyphs.
func ResetGlyphCaches() {
	colrCache.Lock()
	clear(colrCache.glyphs)
	colrCache.bytes = 0
	colrCache.Unlock()
	svgGlyphCache = nil
	bitmapGlyphCache = nil
}

// SetNoColrGlyphs turns off drawing COLR glyphs, so that the SVG
// glyphs of fonts that have both are drawn.
func SetNoColrGlyphs(off bool) {
	noColrGlyphs = off
}

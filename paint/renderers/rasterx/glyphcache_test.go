// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"cogentcore.org/core/text/text"
	"github.com/cogentcore/typesetting/font"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGlyphCacheSizes tests that the masks of the glyphs of a font at nearly
// the same sizes are not used for each other: glyphs whose masks have the same
// size were drawn a pixel above or below the baseline of the others.
func TestGlyphCacheSizes(t *testing.T) {
	sh := shapedgt.NewShaper()
	sty := rich.NewStyle().SetWeight(rich.Bold)
	tx := rich.NewText(sty, []rune("Neurogenesis as a biological mechanism behind"))
	shared := &glyphCache{}
	shared.init()
	for sz := float32(14); sz <= 20; sz += 0.5 {
		tsty := text.NewStyle()
		tsty.FontSize.Px(sz)
		tsty.FontSize.Dots = sz
		fresh := &glyphCache{}
		fresh.init()
		lns := sh.WrapLines(tx, sty, tsty, math32.Vec2(2000, 100))
		require.NotEmpty(t, lns.Lines)
		for _, r := range lns.Lines[0].Runs {
			run := r.(*shapedgt.Run)
			scale := math32.FromFixed(run.Size) / float32(run.Face.Upem())
			for i := range run.Glyphs {
				g := &run.Glyphs[i]
				outline, ok := run.Face.GlyphDataOutline(g.GlyphID)
				if !ok {
					continue
				}
				draw := func(gc *glyphCache, outline font.GlyphOutline) []uint8 {
					mask, _ := gc.Glyph(run.Face, g, run.Size, outline, scale, math32.Vec2(10, 20))
					if mask == nil {
						return nil
					}
					return mask.Pix
				}
				assert.Equal(t, draw(fresh, outline), draw(shared, outline), "size %g glyph %d", sz, i)
			}
		}
	}
}

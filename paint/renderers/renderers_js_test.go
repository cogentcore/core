// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package renderers

//core:js-test browser

import (
	"image"
	"image/color"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
)

// TestImageText tests that the image renderer draws text on the web, as that
// of an SVG, with its transform and its position within the image, and over
// what was drawn before it.
func TestImageText(t *testing.T) {
	rsty, tsty := rich.NewStyle(), text.NewStyle()
	uc := units.Context{}
	uc.Defaults()
	tsty.ToDots(&uc)
	tsty.Color = colors.Black
	lns := shaped.NewShaper().WrapLines(rich.NewText(rsty, []rune("HHH")), rsty, tsty, math32.Vec2(1000, 100))
	pc := paint.NewPainter(math32.Vec2(200, 200))
	red := color.RGBA{255, 0, 0, 255}
	pc.Fill.Color, pc.Stroke.Color = image.NewUniform(red), nil
	pc.Rectangle(0, 0, 200, 200)
	pc.Draw()
	pc.Transform = math32.Translate2D(100, 100).Scale(2, 2)
	pc.DrawText(lns, math32.Vec2(0, 0))
	img := paint.NewImageRenderer(pc.Size).Render(pc.RenderDone()).Image().(*image.RGBA)

	ink := image.Rectangle{}
	for y := range 200 {
		for x := range 200 {
			if c := img.RGBAAt(x, y); c.R < 128 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			} else if x < 90 {
				assert.Equal(t, red, c)
			}
		}
	}
	assert.False(t, ink.Empty(), "the text is drawn")
	assert.InDelta(t, 100, ink.Min.X, 5, "at its position")
	assert.InDelta(t, 2*lns.Bounds.Size().X, ink.Dx(), 10, "with its transform")
}

// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

func TestCanvas(t *testing.T) {
	b := NewBody()
	NewCanvas(b).SetDraw(func(pc *paint.Painter) {
		pc.Stroke.Color = colors.Uniform(colors.Blue)
		pc.MoveTo(0.15, 0.3)
		pc.LineTo(0.3, 0.15)
		pc.Draw()
		pc.Stroke.Color = nil

		pc.FillBox(math32.Vec2(0.7, 0.3), math32.Vec2(0.2, 0.5), colors.Scheme.Success.Container)
		pc.Fill.Color = colors.Uniform(colors.Orange)
		pc.Circle(0.4, 0.5, 0.15)
		pc.Draw()
	})
	AssertRender(t, b, "canvas/basic")
}

// TestCanvasClear tests that Clear in a canvas only clears the canvas,
// not the other widgets of the scene (#1601).
func TestCanvasClear(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Red)
		s.Min.Set(units.Dp(50))
	})
	cv := NewCanvas(b).SetDraw(func(pc *paint.Painter) {
		pc.Fill.Color = colors.Uniform(colors.Blue)
		pc.Clear()
	})
	img := RenderImage(b)
	cb := cv.Geom.ContentBBox
	fb := fr.Geom.ContentBBox
	assert.Equal(t, colors.Blue, colors.AsRGBA(img.At(cb.Min.X+5, cb.Min.Y+5)), "the canvas")
	assert.Equal(t, colors.Red, colors.AsRGBA(img.At(fb.Min.X+5, fb.Min.Y+5)), "the frame")
}

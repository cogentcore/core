// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

// TestBackgroundImageFit tests that a background image is fit into the
// box of the widget that has it by ObjectFit, wherever the widget is, as
// it is for the widgets in it, instead of drawn at its own size at the
// origin of the scene (#1623, #1576).
func TestBackgroundImageFit(t *testing.T) {
	red := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(red, red.Rect, image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	b := NewBody()
	NewFrame(b).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200), units.Dp(150)) })
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(200), units.Dp(100))
		s.Background = red
	})
	tx := NewText(fr).SetText("Over the image")
	small := NewFrame(b)
	small.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(200), units.Dp(100))
		s.Background = red
		s.ObjectFit = styles.FitNone
	})
	img := RenderImage(b)
	isRed := func(p image.Point) bool {
		c := img.RGBAAt(p.X, p.Y)
		return c.R > 200 && c.G < 50 && c.B < 50
	}
	bb := fr.Geom.TotalBBox
	assert.True(t, isRed(bb.Min.Add(image.Pt(2, 2))), "the top left of the box")
	assert.True(t, isRed(bb.Max.Sub(image.Pt(3, 3))), "the bottom right of the box: filled")
	tb := tx.Geom.TotalBBox
	assert.True(t, isRed(image.Pt(tb.Max.X+5, tb.Min.Y+1)), "beside the text, in the frame")
	sb := small.Geom.TotalBBox
	assert.True(t, isRed(sb.Min.Add(image.Pt(1, 1))), "at its own size, at the start")
	assert.False(t, isRed(sb.Min.Add(image.Pt(20, 20))), "only at its own size")
}

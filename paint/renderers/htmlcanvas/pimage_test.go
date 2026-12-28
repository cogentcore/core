// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package htmlcanvas

//core:js-test browser

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles/sides"
	"github.com/stretchr/testify/assert"
)

// TestImageTransformClip tests that a scaled image is drawn with its
// transform, within the clip bounds of its context, after a path drawn
// with another transform (which once set the transform of the image and
// of the clip rectangle).
func TestImageTransformClip(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	src := image.NewRGBA(image.Rect(0, 0, 10, 10))
	draw.Draw(src, src.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	size := math32.Vec2(40, 40)
	pc := paint.NewPainter(size)
	pc.PushContext(nil, render.NewBounds(0, 0, 20, 20, sides.Floats{}))
	pc.Transform = math32.Translate2D(30, 30) // a path with another transform
	pc.Rectangle(0, 0, 1, 1)
	pc.Draw()
	pc.Transform = math32.Identity2()
	pc.DrawImageScaled(src, nil, 5, 5, 30, 30) // 5..35, clipped to 0..20
	pc.PopContext()

	rs := NewImage(size)
	img := rs.Render(pc.RenderDone()).Image().(*image.RGBA)
	alpha := func(x, y int) uint8 { return img.RGBAAt(x, y).A }
	assert.Equal(t, red, img.RGBAAt(10, 10), "scaled image, within the clip")
	assert.Equal(t, red, img.RGBAAt(18, 18), "scaled image, within the clip")
	assert.Zero(t, alpha(2, 2), "before the image")
	assert.Zero(t, alpha(25, 10), "outside of the clip")
	assert.Zero(t, alpha(10, 25), "outside of the clip")
	assert.Zero(t, alpha(30, 30), "outside of the clip")
}

// TestImageDrawSourcePos tests that an image is drawn from the position in
// its source, for a source whose bounds start elsewhere than at (0, 0), as a
// background image placed in its box does, and one that does not cover all
// of the rectangle, with each draw operation.
func TestImageDrawSourcePos(t *testing.T) {
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	for _, op := range []draw.Op{draw.Over, draw.Src} {
		for _, min := range []image.Point{{}, {10, 15}, {-5, -3}} {
			// the left half of the source is red and the right is blue
			src := image.NewRGBA(image.Rectangle{Max: image.Pt(20, 10)}.Add(min))
			draw.Draw(src, src.Rect, image.NewUniform(blue), image.Point{}, draw.Src)
			draw.Draw(src, image.Rectangle{Min: min, Max: min.Add(image.Pt(10, 10))}, image.NewUniform(red), image.Point{}, draw.Src)

			size := math32.Vec2(40, 40)
			pc := paint.NewPainter(size)
			pc.DrawImage(src, nil, image.Rect(12, 20, 38, 38), min.Add(image.Pt(5, 2)), op)
			img := NewImage(size).Render(pc.RenderDone()).Image().(*image.RGBA)
			assert.Equal(t, red, img.RGBAAt(12, 20), "%v %v: the start", op, min)
			assert.Equal(t, red, img.RGBAAt(16, 27), "%v %v", op, min)
			assert.Equal(t, blue, img.RGBAAt(17, 20), "%v %v", op, min)
			assert.Equal(t, blue, img.RGBAAt(26, 27), "%v %v: the end of the source", op, min)
			assert.Zero(t, img.RGBAAt(27, 27).A, "%v %v: after the source", op, min)
			assert.Zero(t, img.RGBAAt(20, 28).A, "%v %v: below the source", op, min)
			assert.Zero(t, img.RGBAAt(11, 19).A, "%v %v: before the rectangle", op, min)
		}
	}
}

// TestOpacity tests that the opacities of the fill and the stroke of a path
// apply, for colors and gradients, as those of the shadows of boxes.
func TestOpacity(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	grad := gradient.NewLinear().AddStop(red, 0).AddStop(red, 1)
	for _, clr := range []image.Image{image.NewUniform(red), grad} {
		size := math32.Vec2(40, 40)
		pc := paint.NewPainter(size)
		pc.Fill.Color, pc.Fill.Opacity = clr, 0.25
		pc.Stroke.Color, pc.Stroke.Opacity = clr, 0.5
		pc.Stroke.Width.Dot(10)
		pc.ToDots()
		pc.Rectangle(5, 5, 30, 30)
		pc.Draw()
		img := NewImage(size).Render(pc.RenderDone()).Image().(*image.RGBA)
		assert.InDelta(t, 64, img.RGBAAt(20, 20).A, 2, "fill of %T", clr)
		assert.InDelta(t, 128, img.RGBAAt(2, 20).A, 2, "stroke of %T", clr)
	}
}

// TestImageTranslucent tests that the colors of the translucent pixels of an
// image, which are multiplied by their alpha, are not made darker.
func TestImageTranslucent(t *testing.T) {
	half := color.RGBA{100, 50, 128, 128}
	src := image.NewRGBA(image.Rect(0, 0, 20, 20))
	draw.Draw(src, src.Bounds(), image.NewUniform(half), image.Point{}, draw.Src)
	for _, op := range []draw.Op{draw.Over, draw.Src} {
		size := math32.Vec2(20, 20)
		pc := paint.NewPainter(size)
		pc.DrawImage(src, nil, src.Bounds(), image.Point{}, op)
		img := NewImage(size).Render(pc.RenderDone()).Image().(*image.RGBA)
		assert.True(t, imagex.ColorsEqual(half, img.RGBAAt(10, 10), 2), "op %v: %v", op, img.RGBAAt(10, 10))
	}
	assert.Equal(t, half, src.RGBAAt(10, 10), "the image is not changed")
}

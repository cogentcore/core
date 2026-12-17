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

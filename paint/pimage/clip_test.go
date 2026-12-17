// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pimage

import (
	"image"
	"image/color"
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
	"golang.org/x/image/draw"
)

// TestTransformClip tests that a transformed image is drawn only within
// its Clip, when it has one.
func TestTransformClip(t *testing.T) {
	white := color.RGBA{255, 255, 255, 255}
	red := color.RGBA{255, 0, 0, 255}
	src := image.NewRGBA(image.Rect(0, 0, 10, 10))
	draw.Draw(src, src.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	m := math32.Scale2D(2, 2) // over all of the destination
	for _, clip := range []image.Rectangle{{}, image.Rect(0, 0, 10, 10)} {
		dest := image.NewRGBA(image.Rect(0, 0, 20, 20))
		draw.Draw(dest, dest.Bounds(), image.NewUniform(white), image.Point{}, draw.Src)
		// (not NewTransform, which wraps the source for js, as bun cannot)
		pr := &Params{Cmd: Transform, Transform: m, Cumulative: m, Rect: src.Bounds(), Source: src, Op: draw.Over, Clip: clip}
		pr.Render(dest)
		assert.Equal(t, red, dest.RGBAAt(5, 5), "within the clip")
		if clip.Empty() {
			assert.Equal(t, red, dest.RGBAAt(15, 15), "no clip")
		} else {
			assert.Equal(t, white, dest.RGBAAt(15, 15), "outside of the clip")
		}
	}
}

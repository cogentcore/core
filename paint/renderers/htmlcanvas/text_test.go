// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package htmlcanvas

import (
	"image"
	"image/color"
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"github.com/stretchr/testify/assert"
)

// TestMathTransform tests that math is drawn at its position in the
// coordinates of the transform, as the rest of the text is, and that a path
// drawn after it has its own transform.
func TestMathTransform(t *testing.T) {
	pos := math32.Vec2(30, 60)
	for _, test := range []struct {
		name string
		xf   math32.Matrix2
		want image.Rectangle
	}{
		{"identity", math32.Identity2(), image.Rect(30, 50, 50, 60)},
		{"rotate", math32.Rotate2DAround(math32.DegToRad(-90), pos), image.Rect(20, 40, 30, 60)},
		{"scale", math32.Scale2D(0.5, 0.5), image.Rect(15, 25, 25, 30)},
	} {
		// math with a path of its own, as from TeX
		run := &shapedgt.Run{}
		run.Math.Path = *ppath.New().Rectangle(0, -10, 20, 10)
		run.Math.BBox = math32.B2(0, -10, 20, 0)
		run.MaxBounds = run.Math.BBox
		run.Output.Runes.Count = 1
		lns := &shaped.Lines{Source: rich.NewText(rich.NewStyle(), []rune("x")), Color: color.Black}
		lns.Lines = []shaped.Line{{Runs: []shaped.Run{run}}}

		size := math32.Vec2(100, 100)
		pc := paint.NewPainter(size)
		pc.Transform = test.xf
		pc.DrawText(lns, pos)
		pc.Transform = math32.Identity2()
		pc.Fill.Color, pc.Stroke.Color = image.NewUniform(color.RGBA{255, 0, 0, 255}), nil
		pc.Rectangle(80, 80, 10, 10)
		pc.Draw()
		img := NewImage(size).Render(pc.RenderDone()).Image().(*image.RGBA)

		var math, rect image.Rectangle
		for y := range 100 {
			for x := range 100 {
				c := img.RGBAAt(x, y)
				switch pt := image.Rect(x, y, x+1, y+1); {
				case c.A < 128:
				case c.R > 128:
					rect = rect.Union(pt)
				default:
					math = math.Union(pt)
				}
			}
		}
		assert.Equal(t, test.want, math, test.name)
		assert.Equal(t, image.Rect(80, 80, 90, 90), rect, test.name)
	}
}

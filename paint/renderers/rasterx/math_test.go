// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx_test

import (
	"image"
	"testing"

	"cogentcore.org/core/base/goscript"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/ppath"
	_ "cogentcore.org/core/paint/renderers"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
)

// mathLines returns text that is only math, with the given path, as from
// TeX, which needs its packages to be installed. It skips the test on the
// web, where that of htmlcanvas tests the drawing of math.
func mathLines(t *testing.T, pc *paint.Painter, path ppath.Path) *shaped.Lines {
	t.Helper()
	goscript.Skip(t, "the text shaper of the web needs a browser canvas")
	fsty, tsty := rich.NewStyle(), text.NewStyle()
	tsty.ToDots(&pc.UnitContext)
	tx := rich.NewText(fsty, []rune("x"))
	lns := shaped.NewShaper().WrapLines(tx, fsty, tsty, math32.Vec2(200, 40))
	lns.StartAtBaseline()
	run := lns.Lines[0].Runs[0].AsBase()
	run.Math.Path = path
	run.Math.BBox = path.FastBounds()
	run.MaxBounds = run.Math.BBox
	return lns
}

// inkBounds returns the bounds of the pixels of the image that are drawn.
func inkBounds(img image.Image) image.Rectangle {
	var bb image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				bb = bb.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bb
}

// TestMathThenStroke tests that math is not drawn again, with the stroke
// of the path that is drawn after it, which made it look bold.
func TestMathThenStroke(t *testing.T) {
	pc := paint.NewPainter(math32.Vec2(100, 100))
	pc.DrawText(mathLines(t, pc, *ppath.New().Rectangle(0, -10, 20, 10)), math32.Vec2(30, 40))
	pc.Fill.Color = nil
	pc.Stroke.Color = colors.Uniform(colors.Red)
	pc.Stroke.Width.Dot(6)
	pc.Line(0, 80, 100, 80)
	pc.Draw()
	img := paint.RenderToImage(pc)
	top := inkBounds(img.(interface {
		SubImage(r image.Rectangle) image.Image
	}).SubImage(image.Rect(0, 0, 100, 60)))
	assert.Equal(t, image.Rect(30, 30, 50, 40), top)
}

// TestMathTransform tests that math is drawn at its position in the
// coordinates of the transform, as the rest of the text is.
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
		pc := paint.NewPainter(math32.Vec2(100, 100))
		pc.Transform = test.xf
		pc.DrawText(mathLines(t, pc, *ppath.New().Rectangle(0, -10, 20, 10)), pos)
		got := inkBounds(paint.RenderToImage(pc))
		// rounding can add a faint pixel at the edges
		assert.InDelta(t, test.want.Min.X, got.Min.X, 1, "%s: %v", test.name, got)
		assert.InDelta(t, test.want.Min.Y, got.Min.Y, 1, "%s: %v", test.name, got)
		assert.InDelta(t, test.want.Max.X, got.Max.X, 1, "%s: %v", test.name, got)
		assert.InDelta(t, test.want.Max.Y, got.Max.Y, 1, "%s: %v", test.name, got)
	}
}

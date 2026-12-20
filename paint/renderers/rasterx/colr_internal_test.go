// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"image"
	"image/color"
	"testing"

	"cogentcore.org/core/math32"
	"github.com/cogentcore/typesetting/font/opentype/tables"
	"github.com/stretchr/testify/assert"
)

// testColrPainter returns a painter of a 100x100 image with a palette
// of red, blue and half transparent green, and the transform from
// font units in [-50, 50] (y up) to its pixels.
func testColrPainter() (*colrPainter, math32.Matrix2) {
	cp := &colrPainter{w: 100, h: 100}
	cp.palette = []tables.ColorRecord{
		{Red: 255, Alpha: 255},
		{Blue: 255, Alpha: 255},
		{Green: 255, Alpha: 128},
	}
	return cp, math32.Translate2D(50, 50).Mul(math32.Scale2D(1, -1))
}

// at returns the color of dst at font unit point (x, y).
func colrAt(dst *image.RGBA, m math32.Matrix2, x, y float32) color.RGBA {
	p := m.MulPoint(math32.Vec2(x, y))
	return dst.RGBAAt(int(p.X), int(p.Y))
}

// redBlue is a color line from red at 0 to blue at 1.
func redBlue(extend tables.Extend) tables.ColorLine {
	return tables.ColorLine{Extend: extend, ColorStops: []tables.ColorStop{
		{StopOffset: 0, PaletteIndex: 0, Alpha: 1 << 14},
		{StopOffset: 1 << 14, PaletteIndex: 1, Alpha: 1 << 14},
	}}
}

// blueFrac returns the fraction of blue in a red-blue color.
func blueFrac(c color.RGBA) float32 {
	return float32(c.B) / float32(int(c.R)+int(c.B))
}

func TestColrLinearExtend(t *testing.T) {
	for _, ext := range []tables.Extend{tables.ExtendPad, tables.ExtendRepeat, tables.ExtendReflect} {
		cp, m := testColrPainter()
		dst := cp.layer()
		cp.paint(tables.PaintLinearGradient{ColorLine: redBlue(ext), X1: 10, Y2: 10}, dst, m, nil)
		// t = x / 10, the same for any y
		assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 5, 0)), 0.06)
		assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 5, 30)), 0.06)
		want := map[tables.Extend][2]float32{ // at t = 1.2 and -0.3
			tables.ExtendPad:     {1, 0},
			tables.ExtendRepeat:  {0.2, 0.7},
			tables.ExtendReflect: {0.8, 0.3},
		}[ext]
		assert.InDelta(t, want[0], blueFrac(colrAt(dst, m, 12, 0)), 0.06, ext)
		assert.InDelta(t, want[1], blueFrac(colrAt(dst, m, -3, 0)), 0.06, ext)
	}
}

// TestColrLinearRotation tests that lines of constant color of a
// linear gradient are parallel to p0-p2, not perpendicular to p0-p1.
func TestColrLinearRotation(t *testing.T) {
	cp, m := testColrPainter()
	dst := cp.layer()
	// p1 = (10, 10) and p2 = (0, 10): vertical lines, with t = 1 at x = 10
	cp.paint(tables.PaintLinearGradient{ColorLine: redBlue(tables.ExtendPad), X1: 10, Y1: 10, Y2: 10}, dst, m, nil)
	for _, y := range []float32{-20, 0, 20} {
		assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 5, y)), 0.06)
		assert.InDelta(t, 0.2, blueFrac(colrAt(dst, m, 2, y)), 0.06)
	}
}

func TestColrRadial(t *testing.T) {
	cp, m := testColrPainter()
	dst := cp.layer()
	cp.paint(tables.PaintRadialGradient{ColorLine: redBlue(tables.ExtendPad), Radius1: 40}, dst, m, nil)
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 20, 0)), 0.04)
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 0, -20)), 0.04)
	assert.InDelta(t, 0.25, blueFrac(colrAt(dst, m, -10, 0)), 0.04)

	// two circles: from (-20,0) radius 10 to (20,0) radius 20: the circle at t
	// has center (-20+40t, 0) and radius 10+10t, and a point gets the largest t
	// of the circles it is on that have a radius >= 0
	cp, m = testColrPainter()
	dst = cp.layer()
	cp.paint(tables.PaintRadialGradient{ColorLine: redBlue(tables.ExtendPad), X0: -20, Radius0: 10, X1: 20, Radius1: 20}, dst, m, nil)
	assert.InDelta(t, 0.7, blueFrac(colrAt(dst, m, 0, 15)), 0.08)    // t = 0.5 or 0.7
	assert.InDelta(t, 1, blueFrac(colrAt(dst, m, 15, 0)), 0.02)      // t = 0.5 or 1.5 (padded)
	assert.InDelta(t, 1.0/3, blueFrac(colrAt(dst, m, -20, 0)), 0.05) // t = -0.2 or 1/3
	assert.Equal(t, color.RGBA{255, 0, 0, 255}, colrAt(dst, m, -45, 0))
	// outside of the cone of circles with radius >= 0 nothing is drawn:
	// its apex is (-60, 0), where the radius is 0, with a half angle of 14.5°
	assert.Equal(t, uint8(0), colrAt(dst, m, -45, 30).A)
}

// TestColrSweep tests that sweep gradients go counter-clockwise
// (in font units, with y up) from the start to the end angle.
func TestColrSweep(t *testing.T) {
	cp, m := testColrPainter()
	dst := cp.layer()
	// 0 to 360 degrees: stored as (degrees / 180) - 1
	cp.paint(tables.PaintSweepGradient{ColorLine: redBlue(tables.ExtendPad), StartAngle: -1 << 14, EndAngle: 1 << 14}, dst, m, nil)
	assert.InDelta(t, 0.25, blueFrac(colrAt(dst, m, 0, 30)), 0.03) // up: 90°
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, -30, 0.5)), 0.03)
	assert.InDelta(t, 0.75, blueFrac(colrAt(dst, m, 0, -30)), 0.03) // down: 270°
	assert.InDelta(t, 0.125, blueFrac(colrAt(dst, m, 30, 30)), 0.03)

	// 90 to 180 degrees, with reflect: 0° is t = -1 (blue), 45° is t = -0.5
	cp, m = testColrPainter()
	dst = cp.layer()
	cp.paint(tables.PaintSweepGradient{ColorLine: redBlue(tables.ExtendReflect), StartAngle: -1 << 13, EndAngle: 0}, dst, m, nil)
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, -30, 30)), 0.03) // 135°
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 30, 30)), 0.03)  // 45°
	assert.InDelta(t, 1, blueFrac(colrAt(dst, m, 30, 0.5)), 0.03)   // 0°: t = -1, reflected
}

func TestColrTransforms(t *testing.T) {
	// rotating a gradient along x by 90° counter-clockwise makes it go up
	cp, m := testColrPainter()
	dst := cp.layer()
	grad := tables.PaintLinearGradient{ColorLine: redBlue(tables.ExtendPad), X1: 20, Y2: 10}
	cp.paint(tables.PaintRotate{Paint: grad, Angle: 1 << 13}, dst, m, nil)
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 30, 10)), 0.04)
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, -30, 10)), 0.04)

	// scale and translate
	cp, m = testColrPainter()
	dst = cp.layer()
	cp.paint(tables.PaintTranslate{Dx: 10, Paint: tables.PaintScale{ScaleX: 3 << 13, ScaleY: 1 << 14, Paint: grad}}, dst, m, nil)
	assert.InDelta(t, 0.5, blueFrac(colrAt(dst, m, 25, 0)), 0.04) // 10 + 1.5*10

	// skew: as fontTools, x' = x + tan(-xSkew) * y, y' = y + tan(ySkew) * x
	sk, _, _ := paintTransform(tables.PaintSkew{XSkewAngle: 1 << 12, YSkewAngle: 0})
	p := sk.MulPoint(math32.Vec2(0, 10))
	assert.InDelta(t, -10, p.X, 1e-4)
	sk, _, _ = paintTransform(tables.PaintSkewAroundCenter{YSkewAngle: 1 << 12, CenterX: 10})
	p = sk.MulPoint(math32.Vec2(20, 0))
	assert.InDelta(t, 10, p.Y, 1e-4)

	rc, _, _ := paintTransform(tables.PaintRotateAroundCenter{Angle: 1 << 14, CenterX: 10, CenterY: 10})
	p = rc.MulPoint(math32.Vec2(0, 0))
	assert.InDelta(t, 20, p.X, 1e-4)
	assert.InDelta(t, 20, p.Y, 1e-4)
	sc, _, _ := paintTransform(tables.PaintScaleUniformAroundCenter{Scale: 3 << 13, CenterX: 10, CenterY: 10})
	p = sc.MulPoint(math32.Vec2(0, 0))
	assert.InDelta(t, -5, p.X, 1e-4)
	assert.InDelta(t, -5, p.Y, 1e-4)
}

func TestColrComposite(t *testing.T) {
	red := [4]float32{1, 0, 0, 1}
	halfBlue := [4]float32{0, 0, 0.5, 0.5}
	near := func(want, got [4]float32, msg any) {
		for k := range 4 {
			assert.InDelta(t, want[k], got[k], 1e-3, msg)
		}
	}
	near([4]float32{}, compositePixel(red, halfBlue, tables.CompositeClear), "clear")
	near(red, compositePixel(red, halfBlue, tables.CompositeSrc), "src")
	near(halfBlue, compositePixel(red, halfBlue, tables.CompositeDest), "dest")
	near(red, compositePixel(red, halfBlue, tables.CompositeSrcOver), "src over")
	near([4]float32{0.5, 0, 0.5, 1}, compositePixel(red, halfBlue, tables.CompositeDestOver), "dest over")
	near([4]float32{0.5, 0, 0, 0.5}, compositePixel(red, halfBlue, tables.CompositeSrcIn), "src in")
	near(halfBlue, compositePixel(red, halfBlue, tables.CompositeDestIn), "dest in")
	near([4]float32{0.5, 0, 0, 0.5}, compositePixel(red, halfBlue, tables.CompositeSrcOut), "src out")
	near([4]float32{}, compositePixel(red, halfBlue, tables.CompositeDestOut), "dest out")
	near([4]float32{0.5, 0, 0, 0.5}, compositePixel(red, halfBlue, tables.CompositeSrcAtop), "src atop")
	near([4]float32{0.5, 0, 0.5, 1}, compositePixel(red, halfBlue, tables.CompositeDestAtop), "dest atop")
	near([4]float32{0.5, 0, 0, 0.5}, compositePixel(red, halfBlue, tables.CompositeXor), "xor")
	near([4]float32{1, 0, 0.5, 1.5}, compositePixel(red, halfBlue, tables.CompositePlus), "plus")

	// blend modes of opaque colors
	a := [4]float32{0.2, 0.6, 1, 1}
	b := [4]float32{0.5, 0.5, 0.25, 1}
	near([4]float32{0.1, 0.3, 0.25, 1}, compositePixel(a, b, tables.CompositeMultiply), "multiply")
	near([4]float32{0.6, 0.8, 1, 1}, compositePixel(a, b, tables.CompositeScreen), "screen")
	near([4]float32{0.2, 0.5, 0.25, 1}, compositePixel(a, b, tables.CompositeDarken), "darken")
	near([4]float32{0.5, 0.6, 1, 1}, compositePixel(a, b, tables.CompositeLighten), "lighten")
	near([4]float32{0.3, 0.1, 0.75, 1}, compositePixel(a, b, tables.CompositeDifference), "difference")
	near([4]float32{0.5, 0.5, 0.75, 1}, compositePixel(a, b, tables.CompositeExclusion), "exclusion")
	near([4]float32{0.2, 0.6, 0.5, 1}, compositePixel(a, b, tables.CompositeOverlay), "overlay")
	near([4]float32{0.2, 0.6, 1, 1}, compositePixel(a, b, tables.CompositeHardLight), "hard light")
	// half transparent multiply: the blend only where both are
	h := compositePixel([4]float32{0.5, 0, 0, 0.5}, [4]float32{0, 0.5, 0, 0.5}, tables.CompositeMultiply)
	near([4]float32{0.25, 0.25, 0, 0.75}, h, "half multiply")
	// non-separable modes keep the luminosity of the right color
	for _, mode := range []tables.CompositeMode{tables.CompositeHslHue, tables.CompositeHslSaturation, tables.CompositeHslColor} {
		o := compositePixel(a, b, mode)
		assert.InDelta(t, lum([3]float32{0.5, 0.5, 0.25}), lum([3]float32{o[0], o[1], o[2]}), 1e-3, mode)
	}
	o := compositePixel(a, b, tables.CompositeHslLuminosity)
	assert.InDelta(t, lum([3]float32{0.2, 0.6, 1}), lum([3]float32{o[0], o[1], o[2]}), 1e-3)
}

// TestColrCompositeLayers tests a composite of a gradient in a solid circle
// (src in), drawn in a clip mask, and the colors with alpha of the palette.
func TestColrCompositeLayers(t *testing.T) {
	cp, m := testColrPainter()
	dst := cp.layer()
	mask := make([]uint8, 100*100)
	for i := range 50 * 100 { // top half
		mask[i] = 255
	}
	cp.paint(tables.PaintComposite{
		SourcePaint:   tables.PaintSolid{PaletteIndex: 2, Alpha: 1 << 14},
		CompositeMode: tables.CompositeSrcIn,
		BackdropPaint: tables.PaintSolid{PaletteIndex: 0, Alpha: 1 << 13},
	}, dst, m, mask)
	c := colrAt(dst, m, 0, 20)
	// green at alpha 128/255, times the backdrop alpha 0.5
	assert.InDelta(t, 64, int(c.A), 2)
	assert.InDelta(t, 64, int(c.G), 2)
	assert.Equal(t, uint8(0), c.R)
	assert.Equal(t, uint8(0), colrAt(dst, m, 0, -20).A) // clipped out
}

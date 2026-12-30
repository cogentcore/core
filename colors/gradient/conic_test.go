// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gradient

import (
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

// TestConicAt tests the colors around a conic gradient, of a box that is
// not square, with a start angle and transforms.
func TestConicAt(t *testing.T) {
	c := NewConic().AddStop(colors.Red, 0).AddStop(colors.Red, 0.25).AddStop(colors.Green, 0.25).
		AddStop(colors.Green, 0.5).AddStop(colors.Blue, 0.5)
	box := math32.B2(10, 20, 110, 60)
	check := func(tr, br, l any, msg string) {
		t.Helper()
		assert.Equal(t, tr, c.At(65, 30), "top right, "+msg)
		assert.Equal(t, br, c.At(65, 50), "bottom right, "+msg)
		assert.Equal(t, l, c.At(50, 30), "top left, "+msg)
		assert.Equal(t, l, c.At(50, 50), "bottom left, "+msg)
	}
	c.Update(1, box, math32.Identity2())
	check(colors.Red, colors.Green, colors.Blue, "as it is")

	c.SetAngle(-math32.Pi / 2)
	c.Update(1, box, math32.Identity2())
	assert.Equal(t, colors.Red, c.At(50, 30), "starting at the left")
	assert.Equal(t, colors.Green, c.At(65, 30))
	assert.Equal(t, colors.Blue, c.At(65, 50))

	c.SetAngle(0).SetCenter(math32.Vec2(60, 40)).SetUnits(UserSpaceOnUse)
	c.Update(1, box, math32.Identity2())
	check(colors.Red, colors.Green, colors.Blue, "in user space")
	c.Update(1, box, math32.Rotate2DAround(math32.Pi/2, math32.Vec2(60, 40)))
	assert.Equal(t, colors.Red, c.At(65, 50), "rotated a quarter turn clockwise")

	c.Stops = nil
	assert.Equal(t, uint8(0), colors.AsRGBA(c.At(0, 0)).A, "no stops")
}

// TestConicColorAt tests the blending and opacity of the colors.
func TestConicColorAt(t *testing.T) {
	c := NewConic().AddStop(colors.Black, 0.2).AddStop(colors.White, 0.6)
	assert.Equal(t, colors.Black, c.ColorAt(0), "before the first stop")
	assert.Equal(t, colors.White, c.ColorAt(0.9), "after the last stop")
	assert.InDelta(t, 128, int(colors.AsRGBA(c.ColorAt(0.4)).R), 1)
	c.Update(0.5, c.Box, math32.Identity2())
	assert.InDelta(t, 128, int(colors.AsRGBA(c.ColorAt(0.9)).A), 1)

	cp := CopyOf(c).(*Conic)
	cp.Stops[0].Color = colors.Red
	assert.Equal(t, colors.Black, c.Stops[0].Color, "a copy has its own stops")
}

func TestConicFromString(t *testing.T) {
	type stops []Stop
	st := func(pos float32, name string) Stop {
		return Stop{Color: colors.Map[name], Pos: pos, Opacity: 1}
	}
	tests := []struct {
		str    string
		angle  float32 // degrees
		center math32.Vector2
		stops  stops
	}{
		{"conic-gradient(red, blue)", 0, math32.Vec2(.5, .5), stops{st(0, "red"), st(1, "blue")}},
		{"conic-gradient(red,white 0.25turn,green,blue)", 0, math32.Vec2(.5, .5), stops{st(0, "red"), st(.25, "white"), st(.625, "green"), st(1, "blue")}},
		{"conic-gradient(from 90deg, red 0deg 90deg, blue 0 50%, green 0)", 90, math32.Vec2(.5, .5), stops{st(0, "red"), st(.25, "red"), st(.25, "blue"), st(.5, "blue"), st(.5, "green")}},
		{"conic-gradient(from 100grad at 10% 20%, rgb(255, 0, 0), blue)", 90, math32.Vec2(.1, .2), stops{st(0, "red"), st(1, "blue")}},
		{"conic-gradient(at top left, red, blue)", 0, math32.Vec2(0, 0), stops{st(0, "red"), st(1, "blue")}},
		{"conic-gradient(at right, red, blue)", 0, math32.Vec2(1, .5), stops{st(0, "red"), st(1, "blue")}},
		{"conic-gradient(at bottom, red, blue)", 0, math32.Vec2(.5, 1), stops{st(0, "red"), st(1, "blue")}},
		{"repeating-conic-gradient(red 0 25%, blue 0 50%)", 0, math32.Vec2(.5, .5), stops{
			st(0, "red"), st(.25, "red"), st(.25, "blue"), st(.5, "blue"),
			st(.5, "red"), st(.75, "red"), st(.75, "blue"), st(1, "blue")}},
		{"repeating-conic-gradient(red 10%, blue 10%)", 0, math32.Vec2(.5, .5), stops{st(.1, "blue")}},
	}
	for _, test := range tests {
		g, err := FromString(test.str)
		if !assert.NoError(t, err, test.str) {
			continue
		}
		c := g.(*Conic)
		assert.InDelta(t, test.angle, math32.RadToDeg(c.Angle), 1e-3, test.str)
		assert.Equal(t, test.center, c.Center, test.str)
		assert.Equal(t, test.stops, stops(c.Stops), test.str)
	}

	// the stops outside of the turn are cut, with the colors that are there
	c := NewConic()
	assert.NoError(t, c.SetString("black -50%, white 50%, black 150%"))
	assert.Len(t, c.Stops, 3)
	assert.InDelta(t, 128, int(c.Stops[0].Color.R), 1)
	assert.Equal(t, float32(0), c.Stops[0].Pos)
	assert.Equal(t, float32(1), c.Stops[2].Pos)

	for _, str := range []string{
		"conic-gradient()", "conic-gradient(red 10px, blue)", "conic-gradient(from, red, blue)",
		"conic-gradient(at 10px 20px, red, blue)", "conic-gradient(from 5, red, blue)",
		"conic-gradient(red, , blue)", "conic-gradient(from 0deg)", "conic-gradient(red 0 1% 2%)",
	} {
		_, err := FromString(str)
		assert.Error(t, err, str)
	}
}

// TestConicCanvas2D tests that the angles from the center of the canvas
// gradient are those of the gradient, for each kind of transform.
func TestConicCanvas2D(t *testing.T) {
	for _, units := range []Units{UserSpaceOnUse, ObjectBoundingBox} {
		for i, tr := range []math32.Matrix2{
			math32.Identity2(),
			math32.Translate2D(0.1, 0.2).Rotate(0.5).Scale(2, 2),
			math32.Translate2D(0.1, 0.2).Rotate(0.5).Scale(2, 0.5),
		} {
			c := NewConic().SetAngle(0.3).SetCenter(math32.Vec2(0.4, 0.6))
			c.SetUnits(units).SetTransform(tr)
			c.Update(1, math32.B2(10, 20, 110, 120), math32.Identity2())
			ang, ct, xf := c.Canvas2D()
			assert.Equal(t, i < 2, xf.IsIdentity(), "the canvas can rotate and scale it by itself")
			for _, pos := range []float32{0, 0.2, 0.7} {
				p := xf.Inverse().MulPoint(c.TransformedPoint(pos, 0.5)).Sub(ct)
				a := ang + pos*2*math32.Pi
				want := math32.Vec2(math32.Cos(a), math32.Sin(a))
				got := p.DivScalar(p.Length())
				assert.InDelta(t, want.X, got.X, 1e-2, "%v %d %v", units, i, pos)
				assert.InDelta(t, want.Y, got.Y, 1e-2, "%v %d %v", units, i, pos)
			}
		}
	}
}

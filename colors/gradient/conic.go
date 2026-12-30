// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gradient

import (
	"image/color"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
)

// Conic represents a conic gradient, whose colors go around a center point,
// as in a color wheel or a pie chart. The positions of its stops are the
// proportions of a full turn, clockwise from its start angle, as in a CSS
// conic-gradient. Its [Base.Spread] is not used, as it always goes all of the
// way around: the color before the first stop is that of the first stop, and
// after the last stop that of the last. It implements the [image.Image] interface.
type Conic struct { //types:add -setters
	Base

	// the center point of the gradient
	Center math32.Vector2

	// the angle at which the gradient starts, in radians, clockwise from the top
	Angle float32

	// rCenter is the center in the coordinates of the gradient, in which
	// its angles are, into which invTrans maps the points rendered.
	rCenter math32.Vector2

	// invTrans maps the points rendered to the coordinates of the gradient.
	invTrans math32.Matrix2
}

var _ Gradient = &Conic{}

// NewConic returns a new centered [Conic] gradient that starts at the top.
func NewConic() *Conic {
	return &Conic{
		Base:   NewBase(),
		Center: math32.Vector2Scalar(0.5),
	}
}

// AddStop adds a new stop with the given color, position, and
// optional opacity to the gradient.
func (c *Conic) AddStop(color color.RGBA, pos float32, opacity ...float32) *Conic {
	c.Base.AddStop(color, pos, opacity...)
	return c
}

// Update updates the computed fields of the gradient, using
// the given current bounding box, and additional
// object-level transform (i.e., the current painting transform),
// which is applied in addition to the gradient's own Transform.
// This must be called before rendering the gradient, and it should only be called then.
func (c *Conic) Update(opacity float32, box math32.Box2, objTransform math32.Matrix2) {
	if c.placed { // (see [Place])
		box, objTransform = c.Box, c.placedTransform
	}
	c.Box = box
	c.Opacity = opacity
	c.updateBase()

	if c.Units == ObjectBoundingBox {
		// the angles are those of the box as it is, not of a square
		c.rCenter = c.Box.Min.Add(c.Box.Size().Mul(c.Center))
		c.invTrans = c.boxTransform
	} else {
		c.rCenter = c.Center
		c.invTrans = objTransform.Mul(c.Transform).Inverse()
	}
}

// At returns the color of the conic gradient at the given point
func (c *Conic) At(x, y int) color.Color {
	d := c.invTrans.MulPoint(math32.Vec2(float32(x)+0.5, float32(y)+0.5)).Sub(c.rCenter)
	pos := (math32.Atan2(d.X, -d.Y) - c.Angle) / (2 * math32.Pi)
	return c.ColorAt(pos - math32.Floor(pos))
}

// ColorAt returns the color at the given position around the gradient, from
// 0 to 1, as of the last Update call. Where several stops are at the same
// position, it is the color of the last of them.
func (c *Conic) ColorAt(pos float32) color.Color {
	stops := c.Stops
	if c.Blend != colors.RGB && len(c.stopsRGB) > 0 {
		stops = c.stopsRGB
	}
	n := len(stops)
	if n == 0 {
		return color.RGBA{}
	}
	next := 0 // the first stop after pos
	for next < n && stops[next].Pos <= pos {
		next++
	}
	switch next {
	case 0:
		return stops[0].OpacityColor(c.Opacity, c.ApplyFuncs)
	case n:
		return stops[n-1].OpacityColor(c.Opacity, c.ApplyFuncs)
	}
	return c.blendStops(pos, stops[next-1], stops[next], false)
}

// TransformedCenter returns the center as transformed by the last Update call.
func (c *Conic) TransformedCenter() math32.Vector2 {
	return c.invTrans.Inverse().MulPoint(c.rCenter)
}

// TransformedPoint returns the point at the given position around the
// gradient, from 0 to 1, and the given distance from its center (before the
// transforms), as transformed by the last Update call.
func (c *Conic) TransformedPoint(pos, distance float32) math32.Vector2 {
	ang := c.Angle + pos*2*math32.Pi
	d := math32.Vec2(math32.Sin(ang), -math32.Cos(ang)).MulScalar(distance)
	return c.invTrans.Inverse().MulPoint(c.rCenter.Add(d))
}

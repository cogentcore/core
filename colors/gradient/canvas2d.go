// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gradient

import "cogentcore.org/core/math32"

// The geometry of gradients for an HTML canvas 2D context, whose
// gradients are in the coordinates of the drawing (those of the path
// drawn, after the last [Base.Update]), without a transform of their own.

// gradientMatrix returns the matrix that maps the coordinates of the
// gradient (its points) to those of the drawing: its Transform, for
// [UserSpaceOnUse], or that within its bounding Box, for [ObjectBoundingBox].
func (b *Base) gradientMatrix() math32.Matrix2 {
	if b.Units == ObjectBoundingBox {
		sz := b.Box.Size()
		return math32.Identity2().Translate(b.Box.Min.X, b.Box.Min.Y).Scale(sz.X, sz.Y).Mul(b.Transform)
	}
	return b.Transform
}

// Canvas2D returns the start and end points of a canvas linear gradient
// that is the same as this one: any affine transform of a linear
// gradient is a linear gradient.
func (l *Linear) Canvas2D() (start, end math32.Vector2) {
	m := l.gradientMatrix()
	d := l.End.Sub(l.Start)
	dl := d.LengthSquared()
	start = m.MulPoint(l.Start)
	if dl == 0 || m.Det() == 0 {
		return start, m.MulPoint(l.End)
	}
	// the position along the gradient of a point p of the drawing is
	// (inv(p) - Start) . d / |d|^2, whose gradient g is inv^T d / |d|^2;
	// the canvas gradient goes from start to start + g / |g|^2.
	g := m.Inverse().Transpose().MulVector(d).DivScalar(dl)
	gl := g.LengthSquared()
	if gl == 0 {
		return start, m.MulPoint(l.End)
	}
	return start, start.Add(g.DivScalar(gl))
}

// Canvas2D returns the center, focal point and radius of a canvas
// radial gradient that is the same as this one in the coordinates
// given by xf, which is the identity unless the gradient is not a circle
// in the drawing (as an ellipse): then they are those of the unit circle,
// and xf maps them to the drawing, which needs that transform to fill.
func (r *Radial) Canvas2D() (center, focal math32.Vector2, radius float32, xf math32.Matrix2) {
	rad := r.Radius
	if rad.X == 0 || rad.Y == 0 {
		rad = math32.Vec2(1e-6, 1e-6)
	}
	// u maps the unit circle to the drawing
	u := r.gradientMatrix().Translate(r.Center.X, r.Center.Y).Scale(rad.X, rad.Y)
	f := r.Focal.Sub(r.Center).Div(rad)
	if fl := f.Length(); fl > 1-epsilonF { // the focus is within the circle, as per SVG
		f = f.MulScalar((1 - epsilonF) / fl)
	}
	c1, c2 := math32.Vec2(u.XX, u.YX), math32.Vec2(u.XY, u.YY)
	l1, l2 := c1.Length(), c2.Length()
	if math32.Abs(l1-l2) <= 1e-4*max(l1, l2) && math32.Abs(c1.Dot(c2)) <= 1e-4*l1*l2 {
		// a circle in the drawing too
		return u.MulPoint(math32.Vector2{}), u.MulPoint(f), l1, math32.Identity2()
	}
	return math32.Vector2{}, f, 1, u
}

// Canvas2D returns the start angle (in radians, clockwise from the x axis)
// and the center of a canvas conic gradient that is the same as this one in
// the coordinates given by xf, which is the identity unless the transform of
// the gradient changes its angles other than by a rotation: then xf maps
// them to the drawing, which needs that transform to fill.
func (c *Conic) Canvas2D() (angle float32, center math32.Vector2, xf math32.Matrix2) {
	angle, center, xf = c.Angle-math32.Pi/2, c.Center, c.Transform
	if c.Units == ObjectBoundingBox {
		center = c.Box.Min.Add(c.Box.Size().Mul(c.Center))
		xf = c.boxTransform.Inverse()
	}
	const tol = 1e-4
	if s := math32.Abs(xf.XX) + math32.Abs(xf.YX); xf.Det() > 0 &&
		math32.Abs(xf.XX-xf.YY) <= tol*s && math32.Abs(xf.XY+xf.YX) <= tol*s {
		// only rotated, scaled the same in x and y, and moved
		return angle + math32.Atan2(xf.YX, xf.XX), xf.MulPoint(center), math32.Identity2()
	}
	return angle, center, xf
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gradient

import (
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

func TestLinearCanvas2D(t *testing.T) {
	for _, units := range []Units{UserSpaceOnUse, ObjectBoundingBox} {
		l := NewLinear()
		l.Units = units
		l.Start, l.End = math32.Vec2(0.1, 0.2), math32.Vec2(0.7, 0.4)
		l.Transform = math32.Identity2().Translate(30, 20).Rotate(0.5).Scale(2, 0.5).Skew(0.2, 0)
		l.Update(1, math32.B2(10, 20, 110, 70), math32.Identity2())
		m := l.gradientMatrix()
		inv := m.Inverse()
		d := l.End.Sub(l.Start)
		s, e := l.Canvas2D()
		cd := e.Sub(s)
		for _, p := range []math32.Vector2{{0, 0}, {50, 40}, {100, -20}, {13, 77}} {
			want := inv.MulPoint(p).Sub(l.Start).Dot(d) / d.LengthSquared()
			got := p.Sub(s).Dot(cd) / cd.LengthSquared()
			assert.InDelta(t, want, got, 1e-4, "units %v point %v", units, p)
		}
	}
}

func TestRadialCanvas2D(t *testing.T) {
	r := NewRadial()
	r.Units = UserSpaceOnUse
	r.Center, r.Focal, r.Radius = math32.Vec2(50, 40), math32.Vec2(60, 40), math32.Vec2(20, 20)
	r.Transform = math32.Translate2D(30, -10) // as moved by Canvas
	c, f, rad, xf := r.Canvas2D()
	assert.True(t, xf.IsIdentity())
	assert.InDelta(t, 80, c.X, 1e-4)
	assert.InDelta(t, 30, c.Y, 1e-4)
	assert.InDelta(t, 90, f.X, 1e-4)
	assert.InDelta(t, 30, f.Y, 1e-4)
	assert.InDelta(t, 20, rad, 1e-4)

	r.Radius = math32.Vec2(20, 10) // an ellipse: the unit circle and its transform
	c, f, rad, xf = r.Canvas2D()
	assert.False(t, xf.IsIdentity())
	assert.Equal(t, float32(1), rad)
	ct := xf.MulPoint(c)
	assert.InDelta(t, 80, ct.X, 1e-4)
	assert.InDelta(t, 30, ct.Y, 1e-4)
	ft := xf.MulPoint(f)
	assert.InDelta(t, 90, ft.X, 1e-4)
	assert.InDelta(t, 30, ft.Y, 1e-4)
	e := xf.MulPoint(math32.Vec2(0, 1)) // the end of the y radius
	assert.InDelta(t, 40, e.Y, 1e-4)
}

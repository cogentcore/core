// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package intersect

import (
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"github.com/stretchr/testify/assert"
)

func TestDistance(t *testing.T) {
	const tol = 0.01
	line := ppath.New().Line(0, 0, 10, 0)
	rect := ppath.New().Rectangle(0, 0, 10, 10)
	circle := ppath.New().Circle(0, 0, 10)
	cube := ppath.New()
	cube.MoveTo(0, 0)
	cube.CubeTo(0, 10, 10, 10, 10, 0) // peaks at y = 7.5
	open := ppath.New().Polyline(math32.Vec2(0, 0), math32.Vec2(10, 0), math32.Vec2(10, 10))

	tests := []struct {
		name string
		p    ppath.Path
		x, y float32
		d    float32
	}{
		{"line middle", *line, 5, 3, 3},
		{"line beyond end", *line, 13, 4, 5},
		{"line on", *line, 5, 0, 0},
		{"rect center", *rect, 5, 5, 5},
		{"rect closing side", *rect, -2, 5, 2},
		{"rect outside corner", *rect, 13, 14, 5},
		{"circle center", *circle, 0, 0, 10},
		{"circle outside", *circle, 0, 15, 5},
		{"circle inside", *circle, 6, 0, 4},
		{"cube peak", *cube, 5, 9.5, 2},
		{"cube under", *cube, 5, 0, 5},
		{"open not closed", *open, 2, 7, 7},
		{"open near corner", *open, 11, -1, math32.Sqrt(2)},
	}
	for _, tt := range tests {
		d := Distance(tt.p, tt.x, tt.y, tol)
		assert.InDelta(t, tt.d, d, 0.05, tt.name)
		assert.True(t, Near(tt.p, tt.x, tt.y, tt.d+0.1, tol), tt.name+" near")
		assert.False(t, Near(tt.p, tt.x, tt.y, tt.d-0.1, tol), tt.name+" not near")
	}
	assert.True(t, math32.IsInf(Distance(ppath.Path{}, 0, 0, tol), 1))
	assert.False(t, Near(ppath.Path{}, 0, 0, 100, tol))
}

func BenchmarkNear(b *testing.B) {
	p := ppath.New()
	p.MoveTo(0, 0)
	for i := range 1000 { // a long wiggly path of curves
		x := float32(i * 10)
		p.CubeTo(x+3, 20, x+7, -20, x+10, 0)
	}
	for b.Loop() {
		Near(*p, 5000, 50, 2, 0.1)
	}
}

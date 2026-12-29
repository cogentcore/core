// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

func TestBasisWidth(t *testing.T) {
	s := &styles.Style{}
	s.Basis.X = dots(100)
	sz := &GeomSize{MinWidth: 50}
	sz.Space.X = 12
	assert.Equal(t, float32(112), BasisWidth(s, sz), "of the content")
	s.Padding.Set(dots(6))
	s.BorderBox = true
	assert.Equal(t, float32(100), BasisWidth(s, sz), "of the border box")
	sz.MinWidth = 130
	assert.Equal(t, float32(130), BasisWidth(s, sz), "at least the min-content width")
	sz.Max.X = 60
	assert.Equal(t, float32(72), BasisWidth(s, sz), "at most the max")
}

func TestSizeFromStyle(t *testing.T) {
	s := &styles.Style{}
	s.Min.Set(dots(99.5), units.Pw(50))
	s.Max.Set(dots(200), units.Ph(50))
	s.Padding.Set(dots(6))
	g := &GeomState{}
	SizeFromStyle(s, g)
	assert.Equal(t, math32.Vec2(12, 12), g.Size.Space)
	assert.Equal(t, math32.Vec2(6, 6), g.ContentOffset)
	assert.Equal(t, math32.Vec2(100, 0), g.Size.Min, "without the size of the parent")
	assert.Equal(t, math32.Vec2(200, 0), g.Size.Max)
	assert.Equal(t, math32.Vec2(112, 12), g.Size.Actual.Total)
	assert.Equal(t, g.Size.Min, StyleMin(s))

	s.BorderBox = true
	SizeFromStyle(s, g)
	assert.Equal(t, math32.Vec2(100, 12), g.Size.Actual.Total, "with its padding")
}

func TestSizeFromParent(t *testing.T) {
	ps, pg := &styles.Style{}, &GeomSize{}
	pg.Alloc.Content.Set(210, 100)
	pg.InnerSpace.X = 10
	s, g := &styles.Style{}, &GeomState{}
	SizeFromStyle(s, g)
	assert.False(t, RelativeMax(s))
	assert.False(t, SizeFromParent(s, &g.Size, ps, pg, 0, false), "nothing is relative")

	s.Min.Set(units.Pw(25), units.Ph(50))
	s.Max.X = units.Pw(75)
	SizeFromStyle(s, g)
	assert.True(t, RelativeMax(s))
	assert.True(t, SizeFromParent(s, &g.Size, ps, pg, 0, false))
	assert.Equal(t, math32.Vec2(50, 50), g.Size.Actual.Total)
	assert.Equal(t, float32(150), g.Size.Max.X)

	SizeFromStyle(s, g)
	SizeFromParent(s, &g.Size, ps, pg, 60, true)
	assert.InDelta(t, 30, g.Size.Actual.Total.Y, 1e-4, "of the specified height")

	// the max of an item that spans columns is of its grid area
	ps.Display = styles.Grid
	s.Min.X, s.ColSpan = units.Value{}, 2
	SizeFromStyle(s, g)
	g.Size.Alloc.Total.X = 80
	SizeFromParent(s, &g.Size, ps, pg, 0, false)
	assert.InDelta(t, 60, g.Size.Max.X, 1e-4)
}

func TestSizeAspect(t *testing.T) {
	s, sz := &styles.Style{}, &GeomSize{}
	sz.Actual.Content.Set(100, 10)
	assert.False(t, SizeAspect(s, sz, false), "no ratio")
	s.AspectRatio = 2
	assert.True(t, SizeAspect(s, sz, false))
	assert.Equal(t, float32(50), sz.Actual.Content.Y)
	assert.False(t, SizeAspect(s, sz, false), "it is that already")

	s.Grow.X = 1
	sz.Alloc.Content.X = 300
	sz.Max.X = 200
	assert.True(t, SizeAspect(s, sz, true))
	assert.Equal(t, float32(100), sz.Alloc.Content.Y, "at the width that it grows to")

	s.Min.Y = dots(20)
	sz.Actual.Content.Y = 20
	assert.False(t, SizeAspect(s, sz, false), "its height is set")
}

func TestGrowToAlloc(t *testing.T) {
	s := &styles.Style{}
	act, alloc := math32.Vec2(50, 50), math32.Vec2(100, 40)
	size, changed := GrowToAlloc(s, act, alloc, math32.Vector2{})
	assert.False(t, changed)
	assert.Equal(t, act, size)
	s.Grow.Set(0.5, 1)
	size, changed = GrowToAlloc(s, act, alloc, math32.Vector2{})
	assert.True(t, changed)
	assert.Equal(t, math32.Vec2(75, 50), size, "by half of the extra, and not smaller")
	size, _ = GrowToAlloc(s, act, alloc, math32.Vec2(60, 0))
	assert.Equal(t, math32.Vec2(60, 50), size, "up to the max")
}

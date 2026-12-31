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

// position allocates the given size to the container, which it is then as
// large as, and returns the positions of its items in it.
func (ct *Container) position(w, h float32) []math32.Vector2 {
	ct.allocate(w, h)
	ct.Geom.Size.Actual.Content.Set(w, h)
	ct.PositionItems()
	var vs []math32.Vector2
	for _, it := range ct.Items {
		vs = append(vs, it.Geom.RelPos)
	}
	return vs
}

func TestJustifyContent(t *testing.T) {
	tests := []struct {
		justify styles.Aligns
		starts  []float32
	}{
		{styles.Start, []float32{0, 30, 60}},
		{styles.Center, []float32{60, 90, 120}},
		{styles.End, []float32{120, 150, 180}},
		{styles.SpaceBetween, []float32{0, 90, 180}},
		{styles.SpaceAround, []float32{20, 90, 160}},
		{styles.SpaceEvenly, []float32{30, 90, 150}},
	}
	for _, tt := range tests {
		t.Run(tt.justify.String(), func(t *testing.T) {
			for _, dir := range []styles.Directions{styles.Row, styles.Column} {
				ct := newContainer(flex(dir, 10), box(20, 20), box(20, 20), box(20, 20))
				ct.Style.Justify.Content = tt.justify
				for i, pos := range ct.position(200, 200) {
					want := math32.Vector2{}
					want.SetDim(dir.Dim(), tt.starts[i])
					assert.Equal(t, want, pos, "%v %d", dir, i)
				}
			}
		})
	}
}

func TestAutoMargins(t *testing.T) {
	left := func(s *styles.Style) { s.Margin.Left, s.Margin.Top = units.Auto(), units.Auto() }
	right := func(s *styles.Style) { s.Margin.Right, s.Margin.Bottom = units.Auto(), units.Auto() }
	none := func(s *styles.Style) {}
	both := func(s *styles.Style) { left(s); right(s) }
	tests := []struct {
		styles [3]func(s *styles.Style)
		starts []float32
	}{
		{[3]func(s *styles.Style){none, none, none}, []float32{60, 90, 120}}, // (centered)
		{[3]func(s *styles.Style){none, none, left}, []float32{0, 30, 180}},
		{[3]func(s *styles.Style){none, left, none}, []float32{0, 150, 180}},
		{[3]func(s *styles.Style){right, none, none}, []float32{0, 150, 180}},
		{[3]func(s *styles.Style){none, both, none}, []float32{0, 90, 180}},
	}
	for i, tt := range tests {
		for _, dir := range []styles.Directions{styles.Row, styles.Column} {
			ct := newContainer(flex(dir, 10), box(20, 20, tt.styles[0]), box(20, 20, tt.styles[1]), box(20, 20, tt.styles[2]))
			ct.Style.Justify.Content = styles.Center
			for j, pos := range ct.position(200, 200) {
				assert.Equal(t, tt.starts[j], pos.Dim(dir.Dim()), "%d %v %d", i, dir, j)
			}
		}
	}
}

func TestAutoMarginsAcross(t *testing.T) {
	top := func(s *styles.Style) { s.Margin.Top = units.Auto() }
	bottom := func(s *styles.Style) { s.Margin.Bottom = units.Auto() }
	both := func(s *styles.Style) { top(s); bottom(s) }
	ct := newContainer(flex(styles.Row, 0), box(20, 20), box(20, 20, top), box(20, 20, both), box(20, 20, bottom))
	for i, pos := range ct.position(200, 100) {
		assert.Equal(t, []float32{0, 80, 40, 0}[i], pos.Y, i)
	}
}

func TestAlignItems(t *testing.T) {
	self := func(al styles.Aligns) func(s *styles.Style) {
		return func(s *styles.Style) { s.Align.Self = al }
	}
	tests := []struct {
		align styles.Aligns
		tops  []float32
	}{
		{styles.Start, []float32{0, 0, 40}},
		{styles.Center, []float32{0, 20, 40}},
		{styles.End, []float32{0, 40, 40}},
	}
	for _, tt := range tests {
		t.Run(tt.align.String(), func(t *testing.T) {
			ct := newContainer(flex(styles.Row, 0), box(20, 60), box(20, 20), box(20, 20, self(styles.End)))
			ct.Style.Align.Items = tt.align
			for i, pos := range ct.position(100, 60) {
				assert.Equal(t, math32.Vec2(float32(20*i), tt.tops[i]), pos)
			}
		})
	}
}

func TestAlignBaseline(t *testing.T) {
	baseline := func(it Item, b float32) Item {
		it.Baseline, it.HasBaseline = b, true
		return it
	}
	ct := newContainer(flex(styles.Row, 0), baseline(box(20, 60), 40), baseline(box(20, 30), 25), box(20, 10))
	ct.Style.Align.Items = styles.Baseline
	assert.Equal(t, vecs(0, 0, 20, 15, 40, 50), ct.position(100, 60),
		"the baselines are both at 40, and the item without one is at the end")
}

// TestAlignColumn has an item in a column that is wider than all of them.
func TestAlignColumn(t *testing.T) {
	ct := newContainer(flex(styles.Column, 10), box(20, 20), box(60, 20))
	ct.Style.Align.Items = styles.Center
	assert.Equal(t, vecs(40, 0, 20, 30), ct.position(100, 100), "in the width of the column")
	ct.Style.Align.Content = styles.End
	assert.Equal(t, vecs(60, 0, 40, 30), ct.position(100, 100), "in the group of them, at the end")
}

// TestAlignSlot has an item that grows up to its max, which is aligned
// within what it would have been allocated without it.
func TestAlignSlot(t *testing.T) {
	ct := newContainer(flex(styles.Column, 0), box(20, 20, func(s *styles.Style) {
		s.Grow.X = 1
		s.Max.X = dots(50)
	}))
	ct.Items[0].Geom.Size.Actual.Total.X = 50
	ct.Style.Align.Items = styles.Center
	assert.Equal(t, vecs(25, 0), ct.position(100, 20))
}

func TestPositionWrap(t *testing.T) {
	ct := newContainer(flex(styles.Row, 10), box(40, 10), box(40, 30), box(40, 20))
	ct.Style.Wrap = true
	ct.PlaceItems(3)
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	ct.WrapItems(0)
	ct.Geom.Size.Internal = ct.SizeCells(1, SizeDownPass)
	assert.Equal(t, vecs(0, 0, 50, 0, 0, 40), ct.position(100, 60), "below the highest of the first line")
}

func TestPositionGrid(t *testing.T) {
	narrow := box(20, 20)
	ct := newContainer(grid(2, 10), box(50, 20), box(50, 20), narrow, box(50, 20))
	assert.Equal(t, vecs(0, 0, 60, 0, 0, 30, 60, 30), ct.position(110, 50), "at the columns")

	ct = newContainer(grid(2, 10), box(50, 90, span(1, 2)), box(50, 20), box(50, 20), box(110, 20, span(2, 1)))
	assert.Equal(t, vecs(0, 0, 60, 0, 60, 50, 0, 100), ct.position(110, 120), "beside a row span")
}

// TestFixedSingleLine has an item that is higher than a row of a fixed
// height, which it overflows at the start by its alignment.
func TestFixedSingleLine(t *testing.T) {
	ct := newContainer(flex(styles.Row, 0), box(20, 50))
	ct.Style.Overflow.Y = styles.OverflowHidden
	ct.Style.NoClip = true
	ct.Style.Max.Y = dots(10)
	ct.Style.Align.Items = styles.End
	assert.Equal(t, vecs(0, -40), ct.position(100, 10))
}

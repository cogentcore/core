// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
)

func TestFloats(t *testing.T) {
	left := func(s *styles.Style) { s.Float = styles.FloatLeft }
	right := func(s *styles.Style) { s.Float = styles.FloatRight }
	clear := func(cl styles.Clears) func(s *styles.Style) {
		return func(s *styles.Style) { s.Clear = cl }
	}
	text := func(it Item) Item { it.IsText = true; return it }
	minBox := func(w, h float32, stylers ...func(s *styles.Style)) Item {
		it := box(w, h, stylers...)
		it.Geom.Size.MinWidth = w
		return it
	}
	tests := []struct {
		name  string
		items []Item

		// pos are the positions of the items, and widths their allocated
		// widths, in a column of width 100.
		pos    []math32.Vector2
		widths []float32
		height float32
	}{
		{"beside a left float", []Item{box(30, 50, left), box(20, 20, grow(1, 0)), box(20, 40, grow(1, 0)), box(20, 10, grow(1, 0))},
			vecs(0, 0, 30, 0, 30, 20, 0, 60), []float32{30, 70, 70, 100}, 70},
		{"beside a right float", []Item{box(30, 50, right), box(20, 20, grow(1, 0))},
			vecs(70, 0, 0, 0), []float32{30, 70}, 50},
		{"side by side", []Item{box(30, 50, left), box(30, 20, left), box(30, 20, right)},
			vecs(0, 0, 30, 0, 70, 0), []float32{30, 30, 30}, 50},
		{"below when there is no room", []Item{box(60, 50, left), box(60, 20, left)},
			vecs(0, 0, 0, 50), []float32{60, 60}, 70},
		{"up to a dot narrower for each float before", []Item{box(50, 50, left), box(51, 20, left)},
			vecs(0, 0, 50, 0), []float32{50, 51}, 50},
		{"text below when there is no room", []Item{box(100, 50, right), text(minBox(20, 10, grow(1, 0)))},
			vecs(0, 0, 0, 50), []float32{100, 100}, 60},
		{"clear", []Item{box(30, 50, left), box(20, 20, clear(styles.ClearLeft)), box(20, 20, clear(styles.ClearRight))},
			vecs(0, 0, 0, 50, 0, 70), []float32{30, 20, 20}, 90},
		{"clear the other side", []Item{box(30, 50, left), box(20, 20, clear(styles.ClearRight))},
			vecs(0, 0, 30, 0), []float32{30, 20}, 50},
		{"a right float on the line of the text before it", []Item{text(box(40, 20)), box(30, 20, right)},
			vecs(0, 0, 70, 0), []float32{40, 30}, 20},
		{"a right float below the block before it", []Item{box(40, 20), box(30, 20, right)},
			vecs(0, 0, 70, 20), []float32{40, 30}, 40},
		{"a float that grows", []Item{box(30, 20, left, grow(1, 0)), box(30, 20, left, func(s *styles.Style) { s.Grow.X = 1; s.Max.X.Pw(50) })},
			vecs(0, 0, 0, 20), []float32{100, 50}, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := &Container{Style: &styles.Style{}, Geom: &GeomState{}, Items: tt.items}
			flex(styles.Column, 0)(ct.Style)
			ct.Geom.Size.Alloc.Content.X = 100
			for i := range ct.Items {
				isz := &ct.Items[i].Geom.Size
				ct.Items[i].Index = i
				isz.Alloc = isz.Actual
			}
			ct.LayoutFloats()
			assert.False(t, ct.LayoutFloats(), "nothing changes the second time")
			ct.PositionFloats()
			for i, it := range ct.Items {
				assert.Equal(t, tt.pos[i], it.Geom.RelPos, "position %d", i)
				assert.Equal(t, tt.widths[i], it.Geom.Size.Alloc.Total.X, "width %d", i)
			}
			assert.Equal(t, math32.Vec2(100, tt.height), ct.Floats.Size)
		})
	}
}

func TestFloatIntrinsicWidths(t *testing.T) {
	a, b := box(50, 10), box(70, 10)
	a.Geom.Size.MinWidth = 20
	ct := &Container{Items: []Item{a, b}}
	minw, prefw := ct.FloatIntrinsicWidths()
	assert.Equal(t, float32(70), minw, "the widest")
	assert.Equal(t, float32(120), prefw, "side by side")
}

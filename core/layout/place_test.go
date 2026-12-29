// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"image"
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
)

func TestPlaceFlex(t *testing.T) {
	ct := newContainer(flex(styles.Row, 5), box(10, 20), box(30, 10), box(20, 5))
	assert.Equal(t, points(0, 0, 1, 0, 2, 0), ct.cells())
	assert.Equal(t, image.Pt(3, 1), ct.Shape)
	assert.Equal(t, math32.Vec2(10+30+20+2*5, 20), ct.Geom.Size.Internal)

	ct = newContainer(flex(styles.Column, 5), box(10, 20), box(30, 10), box(20, 5))
	assert.Equal(t, points(0, 0, 0, 1, 0, 2), ct.cells())
	assert.Equal(t, math32.Vec2(30, 20+10+5+2*5), ct.Geom.Size.Internal)
}

func TestPlaceGrid(t *testing.T) {
	b := func(cols, rows int) Item { return box(10, 10, span(cols, rows)) }
	tests := []struct {
		name  string
		cols  int
		table bool
		items []Item
		cells []image.Point
		shape image.Point
	}{
		{"in rows", 2, false, []Item{b(0, 0), b(0, 0), b(0, 0)}, points(0, 0, 1, 0, 0, 1), image.Pt(2, 2)},
		{"the square root of the items by default", 0, false, []Item{b(0, 0), b(0, 0), b(0, 0), b(0, 0)},
			points(0, 0, 1, 0, 0, 1, 1, 1), image.Pt(2, 2)},
		{"a span that does not fit starts a new row", 3, false, []Item{b(1, 1), b(1, 1), b(2, 1), b(1, 1)},
			points(0, 0, 1, 0, 0, 1, 2, 1), image.Pt(3, 2)},
		{"after the cells of a row span", 2, false, []Item{b(1, 2), b(1, 1), b(1, 1), b(1, 1)},
			points(0, 0, 1, 0, 1, 1, 0, 2), image.Pt(2, 3)},
		{"below a row span that a span does not fit beside", 3, false, []Item{b(2, 1), b(1, 2), b(3, 1)},
			points(0, 0, 2, 0, 0, 2), image.Pt(3, 3)},
		{"a table cell is only as wide as the columns that are left", 3, true, []Item{b(1, 1), b(1, 1), b(2, 1), b(1, 1)},
			points(0, 0, 1, 0, 2, 0, 0, 1), image.Pt(3, 2)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := &Container{Style: &styles.Style{}, Geom: &GeomState{}, Items: tt.items, TableSpans: tt.table}
			grid(tt.cols, 0)(ct.Style)
			ct.PlaceItems(len(tt.items))
			assert.Equal(t, tt.cells, ct.cells())
			assert.Equal(t, tt.shape, ct.Shape)
			assert.False(t, ct.Overlaps)
		})
	}
}

// TestPlaceTableOverlap has a cell of a table that spans columns over one
// that spans rows from the row above it.
func TestPlaceTableOverlap(t *testing.T) {
	ct := &Container{Style: &styles.Style{}, Geom: &GeomState{}, TableSpans: true,
		Items: []Item{box(10, 10), box(10, 10, span(1, 2)), box(10, 10, span(2, 1))}}
	grid(2, 0)(ct.Style)
	ct.PlaceItems(3)
	assert.Equal(t, points(0, 0, 1, 0, 0, 1), ct.cells())
	assert.True(t, ct.Overlaps)
}

func TestFitColumns(t *testing.T) {
	auto := func(s *styles.Style) { grid(0, 10)(s); s.ColumnMin = dots(90) }
	ct := newContainer(auto, box(10, 10), box(10, 10), box(10, 10), box(10, 10))
	for _, tt := range []struct {
		width float32
		cols  int
	}{{100, 1}, {190, 2}, {289, 2}, {290, 3}, {50, 1}} {
		ct.Geom.Size.Alloc.Content.X = tt.width
		assert.True(t, ct.FitColumns(0) || ct.Shape.X == tt.cols)
		assert.Equal(t, tt.cols, ct.Shape.X, "width %v", tt.width)
		assert.False(t, ct.FitColumns(0))
	}
}

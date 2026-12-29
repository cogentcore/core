// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

func TestSizeGrid(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		size  math32.Vector2
	}{
		{"the widest and highest of each", []Item{box(10, 20), box(30, 10), box(20, 5), box(5, 40)}, math32.Vec2(20+30+10, 20+40+10)},
		{"a column span that fits", []Item{box(50, 10, span(2, 1)), box(20, 10), box(30, 10)}, math32.Vec2(20+30+10, 10+10+10)},
		{"a column span that widens", []Item{box(100, 10, span(2, 1)), box(20, 10), box(30, 10)}, math32.Vec2(100, 10+10+10)},
		{"a row span that heightens", []Item{box(10, 100, span(1, 2)), box(10, 20), box(10, 30)}, math32.Vec2(10+10+10, 100)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.size, newContainer(grid(2, 10), tt.items...).Geom.Size.Internal)
		})
	}
}

// TestSizeColumnSpanGrow has columns widened to fit an item that spans them:
// evenly, or only those that grow.
func TestSizeColumnSpanGrow(t *testing.T) {
	widths := func(items ...Item) []float32 {
		ct := newContainer(grid(2, 10), items...)
		return []float32{ct.Cell(math32.X, 0, 0).Size.X, ct.Cell(math32.X, 1, 0).Size.X}
	}
	assert.Equal(t, []float32{40, 50}, widths(box(100, 10, span(2, 1)), box(20, 10), box(30, 10)))
	assert.Equal(t, []float32{20, 70}, widths(box(100, 10, span(2, 1)), box(20, 10), box(30, 10, grow(1, 0))))
}

func TestFitRowSpan(t *testing.T) {
	fit := func(set func(ct *Container), rows ...float32) []float32 {
		ct := &Container{}
		ct.Gap.Y = 10
		set(ct)
		ct.fitRowSpan(rows, 100)
		return rows
	}
	even := func(ct *Container) {}
	last := func(ct *Container) { ct.FrLastRow = true }
	table := func(ct *Container) { ct.TableSpans = true }
	assert.Equal(t, []float32{35, 55}, fit(even, 20, 40))
	assert.Equal(t, []float32{20, 70}, fit(last, 20, 40))
	assert.Equal(t, []float32{30, 60}, fit(table, 20, 40))
	assert.Equal(t, []float32{0, 90}, fit(table, 0, 0))
	assert.Equal(t, []float32{50, 60}, fit(even, 50, 60), "they are high enough")
}

func TestFitRounding(t *testing.T) {
	ct := newContainer(grid(3, 0), box(10, 10), box(10, 10), box(10, 10))
	ct.Geom.Size.Max.X = 28
	size := math32.Vec2(30, 10)
	ct.FitRounding(&size)
	assert.Equal(t, math32.Vec2(28, 10), size, "within a dot per column")
	size.X = 32
	ct.FitRounding(&size)
	assert.Equal(t, math32.Vec2(32, 10), size, "larger")
}

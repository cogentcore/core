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

func TestGrowItems(t *testing.T) {
	wide := func(max float32) func(s *styles.Style) {
		return func(s *styles.Style) { s.Grow.X = 1; s.Max.X = dots(max) }
	}
	tests := []struct {
		name   string
		style  func(s *styles.Style)
		items  []Item
		allocs []math32.Vector2
	}{
		{"none", flex(styles.Row, 10), []Item{box(50, 20), box(50, 10)}, vecs(50, 20, 50, 20)},
		{"one", flex(styles.Row, 10), []Item{box(50, 20), box(50, 10, grow(1, 0))}, vecs(50, 20, 240, 20)},
		{"by their grow", flex(styles.Row, 10), []Item{box(50, 20, grow(1, 0)), box(50, 20, grow(3, 0))},
			vecs(50+190/4., 20, 50+190*3/4., 20)},
		{"one at its max", flex(styles.Row, 10), []Item{box(50, 20, wide(80)), box(50, 20, wide(0))},
			vecs(80, 20, 210, 20)},
		{"across a column", flex(styles.Column, 10), []Item{box(50, 20, grow(1, 0)), box(80, 20)},
			vecs(300, 20, 80, 20)},
		{"along a column", flex(styles.Column, 10), []Item{box(50, 20), box(80, 20, grow(0, 1))},
			vecs(80, 20, 80, 70)},
		{"the columns of a grid", grid(2, 10), []Item{box(50, 20), box(50, 20, grow(1, 0)), box(50, 20), box(50, 20)},
			vecs(50, 20, 240, 20, 50, 20, 240, 20)},
		{"a span of a grid", grid(2, 10), []Item{box(50, 20), box(50, 20, grow(1, 0)), box(50, 20, span(2, 1))},
			vecs(50, 20, 240, 20, 300, 20)},
		{"a row span of a grid", grid(2, 10), []Item{box(50, 20, span(1, 2)), box(50, 20, grow(0, 1)), box(50, 20)},
			vecs(50, 100, 50, 70, 50, 20)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := newContainer(tt.style, tt.items...)
			ct.allocate(300, 100)
			for i, want := range tt.allocs {
				tt.allocs[i] = want.Round()
			}
			assert.Equal(t, tt.allocs, ct.allocs())
		})
	}
}

// TestNarrowItems has items wider than their container.
func TestNarrowItems(t *testing.T) {
	text := func(min, pref float32) Item {
		it := box(pref, 20)
		it.Geom.Size.MinWidth = min
		return it
	}
	frame := text(150, 300)
	frame.HasChildren, frame.IsFrame = true, true
	ct := newContainer(flex(styles.Column, 0), text(20, 300), text(150, 300), text(20, 50), frame)
	ct.allocate(100, 80)
	assert.Equal(t, vecs(100, 20, 150, 20, 100, 20, 100, 20), ct.allocs(),
		"text down to its minimum, and a frame to the column")

	ct = newContainer(flex(styles.Row, 0), text(20, 300), text(20, 100))
	ct.allocate(200, 20)
	assert.Equal(t, vecs(150, 20, 50, 20), ct.allocs(), "in proportion in a row")
}

func TestShrinkColumnHeights(t *testing.T) {
	scroll := func(min float32) func(s *styles.Style) {
		return func(s *styles.Style) { s.Overflow.Y = styles.OverflowAuto; s.Min.Y = dots(min) }
	}
	column := func(s *styles.Style) { flex(styles.Column, 10)(s); s.Max.Y = dots(200) }
	ct := newContainer(column, box(10, 100), box(10, 300, scroll(0)), box(10, 100, scroll(90)))
	ct.allocate(10, 200)
	ct.ShrinkColumnHeights()
	hs := ct.allocs()
	assert.Equal(t, float32(100), hs[0].Y, "it does not scroll")
	assert.Equal(t, float32(90), hs[2].Y, "at its minimum")
	assert.InDelta(t, 0, hs[1].Y, 1, "the rest")
}

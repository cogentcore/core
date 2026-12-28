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

func TestIntrinsicWidths(t *testing.T) {
	wrap := func(s *styles.Style) { flex(styles.Row, 10)(s); s.Wrap = true }
	auto := func(s *styles.Style) { grid(0, 10)(s); s.ColumnMin = dots(30) }
	tests := []struct {
		name      string
		style     func(s *styles.Style)
		min, pref float32
	}{
		{"row", flex(styles.Row, 10), 20 + 50 + 10, 100 + 80 + 10},
		{"wrapped row", wrap, 50, 100 + 80 + 10},
		{"column", flex(styles.Column, 10), 50, 100},
		{"grid", grid(2, 10), 20 + 50 + 10, 100 + 80 + 10},
		{"grid of one column", grid(1, 10), 50, 100},
		{"grid of automatic columns", auto, 50, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := box(100, 10), box(80, 10)
			a.Geom.Size.MinWidth, b.Geom.Size.MinWidth = 20, 50
			minw, prefw := newContainer(tt.style, a, b).IntrinsicWidths()
			assert.Equal(t, tt.min, minw)
			assert.Equal(t, tt.pref, prefw)
		})
	}
}

// TestSizeOverflow has an item with content that overflows it by 30.
func TestSizeOverflow(t *testing.T) {
	tests := []struct {
		name     string
		set      func(ct *Container)
		overflow float32
	}{
		{"it overflows the container", func(ct *Container) {}, 40 + 40 + 30},
		{"it has room after it", func(ct *Container) { ct.Geom.Size.Actual.Content.X = 100 }, 100 + 10},
		{"it is at the end", func(ct *Container) {
			ct.Geom.Size.Actual.Content.X = 100
			ct.Style.Justify.Content = styles.End
		}, 100 + 30},
		{"absolute widgets", func(ct *Container) { ct.OutOfFlowExtent.X = 500 }, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := newContainer(flex(styles.Row, 0), box(40, 10), box(40, 10))
			ct.Items[1].Geom.Size.extent.Set(70, 10)
			tt.set(ct)
			sz := &ct.Geom.Size
			sz.Space.X = 6
			sz.SetTotalFromContent(&sz.Actual)
			ct.SizeOverflow()
			assert.Equal(t, math32.Vec2(tt.overflow, 10), ct.Overflow)
			assert.Equal(t, tt.overflow+6, sz.extent.X)

			ct.Style.Overflow.X = styles.OverflowHidden
			ct.SizeOverflow()
			assert.Equal(t, sz.Actual.Total.X, sz.extent.X, "it clips its content")
		})
	}
}

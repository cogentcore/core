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

// TestSizeOverflowGrid has an item in a column of a grid with content that
// overflows it by 30, with the columns after it as the room for that.
func TestSizeOverflowGrid(t *testing.T) {
	for i, overflow := range []float32{100, 100 + 20} { // its room is 60, then 10
		ct := newContainer(grid(2, 10), box(40, 10), box(40, 10))
		ct.PlaceItems(2)
		ct.InitCells()
		ct.Geom.Size.Internal = ct.SizeCells(0, SizeUpPass)
		ct.Geom.Size.Actual.Content.Set(100, 10)
		size := &ct.Items[i].Geom.Size
		size.extent = size.Actual.Total.Add(math32.Vec2(30, 0))
		ct.SizeOverflow()
		assert.Equal(t, overflow, ct.Overflow.X, "column %d", i)
	}
}

// TestSizeOverflowGridAlign has an item of 20 in a column of 40, whose room
// is what is after it where it is aligned.
func TestSizeOverflowGridAlign(t *testing.T) {
	for align, overflow := range map[styles.Aligns]float32{styles.Start: 100, styles.Center: 100, styles.End: 105} {
		ct := newContainer(grid(2, 0), box(40, 10), box(40, 10), box(20, 10), box(20, 10))
		ct.Style.Justify.Items = align
		ct.PlaceItems(2)
		ct.InitCells()
		ct.Geom.Size.Internal = ct.SizeCells(0, SizeUpPass)
		ct.Geom.Size.Actual.Content.Set(100, 20)
		size := &ct.Items[3].Geom.Size // from 40, 50, or 60, to 60, 70, or 80
		size.extent = size.Actual.Total.Add(math32.Vec2(25, 0))
		ct.SizeOverflow()
		assert.Equal(t, overflow, ct.Overflow.X, align)
	}
}

// TestFitContent has a container with a Min of 20 and content of 50 by 10.
func TestFitContent(t *testing.T) {
	tests := []struct {
		name  string
		set   func(ct *Container)
		pass  Passes
		width float32
	}{
		{"it fits its content", func(ct *Container) {}, SizeUpPass, 50},
		{"up to its max", func(ct *Container) { ct.Geom.Size.Max.X = 30 }, SizeUpPass, 30},
		{"it scrolls", func(ct *Container) { ct.Style.Overflow.X = styles.OverflowAuto }, SizeUpPass, 20},
		{"the root does not scroll", func(ct *Container) { ct.Style.Overflow.X, ct.Root = styles.OverflowAuto, true }, SizeUpPass, 50},
		{"nor does one sized to its content", func(ct *Container) { ct.Style.Overflow.X, ct.ContentSizing = styles.OverflowAuto, true }, SizeUpPass, 50},
		{"it scrolls and shrinks", func(ct *Container) { ct.Style.Overflow.X, ct.Style.Shrink.X = styles.OverflowAuto, 1 }, SizeDownPass, 40},
		{"as if it were empty", func(ct *Container) { ct.Style.SizeAsEmpty.X = true }, SizeUpPass, 20},
		{"its rows are not wrapped yet", func(ct *Container) { ct.Style.Wrap = true }, SizeUpPass, 20},
		{"from its basis", func(ct *Container) { ct.Style.Basis.X = dots(60); ct.Geom.Size.Alloc.Content.X = 55 }, SizeFinalPass, 55},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := newContainer(flex(styles.Row, 0))
			sz := &ct.Geom.Size
			sz.Min.X = 20
			sz.Alloc.Content.X = 40
			sz.Space.X = 6
			tt.set(ct)
			ct.FitContent(math32.Vec2(50, 10), tt.pass)
			assert.Equal(t, tt.width, sz.Actual.Content.X)
			assert.Equal(t, tt.width+6, sz.Actual.Total.X)
			assert.Equal(t, math32.Vec2(50, 10), sz.Internal, "always that of the content")
		})
	}
}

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
	"github.com/stretchr/testify/require"
)

// box returns an item of the given actual size, which is also its minimum,
// with its style set by the given functions.
func box(w, h float32, stylers ...func(s *styles.Style)) Item {
	it := Item{Style: &styles.Style{}, Geom: &GeomState{}}
	for _, f := range stylers {
		f(it.Style)
	}
	isz := &it.Geom.Size
	isz.Actual.Total.Set(w, h)
	isz.Actual.Content = isz.Actual.Total
	isz.Preferred = isz.Actual.Total
	isz.MinWidth, isz.PrefWidth = w, w
	isz.Max = it.Style.Max.Dots()
	return it
}

// grow returns a styler that sets the grow factors.
func grow(x, y float32) func(s *styles.Style) {
	return func(s *styles.Style) { s.Grow.Set(x, y) }
}

// span returns a styler that sets the numbers of columns and rows that an
// item of a grid spans.
func span(cols, rows int) func(s *styles.Style) {
	return func(s *styles.Style) { s.ColSpan, s.RowSpan = cols, rows }
}

// flex returns a styler of a container that is a flex one in the given
// direction, with the given gap.
func flex(dir styles.Directions, gap float32) func(s *styles.Style) {
	return func(s *styles.Style) {
		s.Display = styles.Flex
		s.Direction = dir
		s.Gap.Set(dots(gap))
	}
}

// grid returns a styler of a container that is a grid with the given number
// of columns and gap.
func grid(cols int, gap float32) func(s *styles.Style) {
	return func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = cols
		s.Gap.Set(dots(gap))
	}
}

// newContainer returns a container with the given style and items, which are
// placed in its cells, with the sizes of the cells.
func newContainer(styler func(s *styles.Style), items ...Item) *Container {
	ct := &Container{Style: &styles.Style{}, Geom: &GeomState{}, Items: items}
	styler(ct.Style)
	ct.PlaceItems(len(items))
	sz := &ct.Geom.Size
	sz.Internal = ct.SizeCells(0, SizeUpPass)
	sz.Actual.Content = sz.Internal
	return ct
}

// allocate allocates the given size to the container, and from it to its items.
func (ct *Container) allocate(w, h float32) {
	sz := &ct.Geom.Size
	sz.Alloc.Content.Set(w, h)
	extra := sz.Alloc.Content.Sub(sz.Internal)
	ct.GrowExtra = extra
	if extra.X > 0 || extra.Y > 0 {
		ct.GrowItems(0, extra)
	} else {
		ct.AllocActual()
	}
}

// cells returns the cells of the items.
func (ct *Container) cells() []image.Point {
	var ps []image.Point
	for _, it := range ct.Items {
		ps = append(ps, it.Geom.Cell)
	}
	return ps
}

// allocs returns the total sizes that are allocated to the items.
func (ct *Container) allocs() []math32.Vector2 {
	var vs []math32.Vector2
	for _, it := range ct.Items {
		vs = append(vs, it.Geom.Size.Alloc.Total)
	}
	return vs
}

func vecs(xy ...float32) []math32.Vector2 {
	var vs []math32.Vector2
	for i := 0; i < len(xy); i += 2 {
		vs = append(vs, math32.Vec2(xy[i], xy[i+1]))
	}
	return vs
}

func points(xy ...int) []image.Point {
	var ps []image.Point
	for i := 0; i < len(xy); i += 2 {
		ps = append(ps, image.Pt(xy[i], xy[i+1]))
	}
	return ps
}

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

func TestWrapItems(t *testing.T) {
	wrap := func(gap float32) func(s *styles.Style) {
		return func(s *styles.Style) { flex(styles.Row, gap)(s); s.Wrap = true }
	}
	ct := newContainer(wrap(10), box(40, 10), box(40, 30), box(40, 20), box(40, 10), box(90, 10))
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	require.True(t, ct.WrapItems(0))
	assert.Equal(t, []int{2, 2, 1}, ct.Wraps)
	assert.Equal(t, points(0, 0, 1, 0, 0, 1, 1, 1, 0, 2), ct.cells())
	assert.False(t, ct.WrapItems(1), "nothing changes the second time")
	assert.Equal(t, math32.Vec2(90, 30+20+10+2*10), ct.SizeCells(1, SizeDownPass))
	h, err := ct.RowHeight(0, 0)
	require.NoError(t, err)
	assert.Equal(t, float32(30), h)
	_, err = ct.RowHeight(3, 0)
	assert.Error(t, err)

	// their sizes are each rounded up to whole dots
	ct = newContainer(wrap(0), box(34, 10), box(34, 10), box(34, 10))
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	ct.WrapItems(0)
	assert.Equal(t, []int{3}, ct.Wraps)
	assert.Equal(t, float32(100), ct.SizeCells(1, SizeDownPass).X, "it does not overflow")

	// each line has its own extra width
	ct = newContainer(wrap(0), box(60, 10, grow(1, 0)), box(80, 10), box(10, 10, grow(1, 0)))
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	ct.WrapItems(0)
	assert.Equal(t, []int{1, 2}, ct.Wraps)
	ct.Geom.Size.Internal = ct.SizeCells(0, SizeDownPass)
	ct.allocate(100, 20)
	assert.Equal(t, []float32{100, 80, 20}, []float32{ct.allocs()[0].X, ct.allocs()[1].X, ct.allocs()[2].X})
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

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"image"
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

//core:js-test

// testItem is an item of a test container.
type testItem struct {
	// min and pref are its min-content and preferred widths.
	min, pref float32

	// col and row are its cell.
	col, row int

	// span is the number of columns that it spans, or 0 for 1.
	span int

	// grow, basis, and max are of its style, if they are not 0.
	grow, basis, max float32
}

// dots returns a value of the given number of dots.
func dots(v float32) units.Value {
	return units.Value{Value: v, Unit: units.UnitDot, Dots: v}
}

// newTestContainer returns a container with the given display and number of
// columns, whose content is allocated the given width, with the given items,
// with a gap of 10 between its columns, which are as wide as the widest item
// in each that does not span columns.
func newTestContainer(display styles.Displays, cols int, width float32, items ...testItem) *Container {
	ct := &Container{Style: &styles.Style{}, Geom: &GeomState{}}
	ct.Style.Display = display
	ct.Gap.X = 10
	ct.Shape = image.Point{X: cols, Y: 1}
	for _, ti := range items {
		s := &styles.Style{ColSpan: ti.span}
		s.Grow.X = ti.grow
		s.Basis.X = dots(ti.basis)
		s.Max.X = dots(ti.max)
		g := &GeomState{Cell: image.Point{X: ti.col, Y: ti.row}}
		g.Size.MinWidth, g.Size.PrefWidth = ti.min, ti.pref
		g.Size.Preferred.X = ti.pref
		g.Size.Actual.Total.X = ti.pref
		g.Size.Max.X = ti.max
		ct.Items = append(ct.Items, Item{Style: s, Geom: g})
		ct.Shape.Y = max(ct.Shape.Y, ti.row+1)
	}
	ct.InitCells()
	for i := range ct.Items {
		it := &ct.Items[i]
		if ct.ColSpan(it) > 1 {
			continue
		}
		cd := ct.Cell(math32.X, it.Geom.Cell.X, 0)
		cd.Size.X = max(cd.Size.X, it.Geom.Size.Actual.Total.X)
		cd.Grow.X = max(cd.Grow.X, it.Style.Grow.X)
	}
	ct.GapSize.X = ct.Gap.X * float32(cols-1)
	sz := &ct.Geom.Size
	sz.InnerSpace.X = ct.GapSize.X
	sz.Internal.X = ct.CellsSize().X
	sz.Alloc.Content.X = width
	return ct
}

func TestGridIntrinsicWidths(t *testing.T) {
	tests := []struct {
		name      string
		cols      int
		items     []testItem
		min, pref float32
	}{
		{"no columns", 0, nil, 0, 0},
		{"the widest in each column", 2, []testItem{
			{min: 20, pref: 100}, {min: 30, pref: 50, col: 1},
			{min: 40, pref: 60, row: 1}, {min: 10, pref: 80, col: 1, row: 1}},
			40 + 30 + 10, 100 + 80 + 10},
		{"a span that fits", 2, []testItem{
			{min: 20, pref: 100}, {min: 30, pref: 50, col: 1}, {min: 60, pref: 160, span: 2, row: 1}},
			20 + 30 + 10, 100 + 50 + 10},
		{"a span that widens the columns", 2, []testItem{
			{min: 20, pref: 100}, {min: 30, pref: 50, col: 1}, {min: 100, pref: 200, span: 2, row: 1}},
			100, 200},
		{"a span is limited to the columns", 2, []testItem{{min: 100, pref: 200, span: 5}}, 100, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			minw, prefw := newTestContainer(styles.Grid, tt.cols, 0, tt.items...).GridIntrinsicWidths()
			assert.Equal(t, tt.min, minw)
			assert.Equal(t, tt.pref, prefw)
		})
	}
}

func TestShrinkWidths(t *testing.T) {
	tests := []struct {
		name    string
		display styles.Displays
		cols    int
		width   float32
		items   []testItem
		widths  []float32
		shrunk  bool
	}{
		{"fits", styles.Flex, 2, 210, []testItem{{min: 20, pref: 100}, {min: 20, pref: 100, col: 1}}, nil, false},
		{"none can shrink", styles.Flex, 2, 100, []testItem{{min: 100, pref: 100}, {min: 100, pref: 100, col: 1}}, nil, false},
		{"in proportion to the widths", styles.Flex, 2, 210, []testItem{
			{min: 20, pref: 300}, {min: 20, pref: 100, col: 1}},
			[]float32{150, 50}, true},
		{"down to the minimum", styles.Flex, 2, 210, []testItem{
			{min: 20, pref: 300}, {min: 80, pref: 100, col: 1}},
			[]float32{120, 80}, true},
		{"one that does not shrink", styles.Flex, 2, 210, []testItem{
			{min: 20, pref: 300}, {min: 100, pref: 100, col: 1}},
			[]float32{100, 100}, true},
		{"all at their minimums, which overflow", styles.Flex, 2, 100, []testItem{
			{min: 90, pref: 300}, {min: 80, pref: 100, col: 1}},
			[]float32{90, 80}, true},
		{"a span shrinks its columns", styles.Grid, 2, 110, []testItem{
			{min: 20, pref: 100}, {min: 20, pref: 100, col: 1}, {min: 50, pref: 210, span: 2, row: 1}},
			[]float32{50, 50}, true},
		{"the minimum of a span", styles.Grid, 2, 50, []testItem{
			{min: 20, pref: 100}, {min: 20, pref: 100, col: 1}, {min: 90, pref: 210, span: 2, row: 1}},
			[]float32{40, 40}, true},
		{"those without a basis first", styles.Grid, 2, 210, []testItem{
			{min: 20, pref: 150, basis: 150}, {min: 20, pref: 200, col: 1}},
			[]float32{150, 50}, true},
		{"and then those with a basis", styles.Grid, 2, 110, []testItem{
			{min: 20, pref: 150, basis: 150}, {min: 20, pref: 200, col: 1}},
			[]float32{80, 20}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			widths, shrunk := newTestContainer(tt.display, tt.cols, tt.width, tt.items...).ShrinkWidths()
			assert.Equal(t, tt.widths, widths)
			assert.Equal(t, tt.shrunk, shrunk)
		})
	}
}

// TestShrinkWidthsWiden has columns that were narrowed in an earlier
// iteration, which are widened back to their preferred widths when they fit.
func TestShrinkWidthsWiden(t *testing.T) {
	ct := newTestContainer(styles.Flex, 2, 210, testItem{min: 20, pref: 100}, testItem{min: 20, pref: 100, col: 1})
	ct.Cell(math32.X, 0, 0).Size.X = 60
	ct.Geom.Size.Internal.X = 160
	widths, shrunk := ct.ShrinkWidths()
	assert.Equal(t, []float32{100, 100}, widths)
	assert.False(t, shrunk)
}

func TestFrWidths(t *testing.T) {
	tests := []struct {
		name   string
		cols   int
		width  float32
		items  []testItem
		widths []float32
	}{
		{"equal, whatever the preferred widths", 2, 200, []testItem{
			{min: 20, pref: 300, grow: 1}, {min: 20, pref: 50, col: 1, grow: 1}},
			[]float32{100, 100}},
		{"by their grow", 2, 200, []testItem{
			{min: 20, pref: 50, grow: 3}, {min: 20, pref: 50, col: 1, grow: 1}},
			[]float32{150, 50}},
		{"at least the minimum, and the others share the rest", 3, 300, []testItem{
			{min: 200, pref: 200, grow: 1}, {min: 20, pref: 50, col: 1, grow: 1}, {min: 20, pref: 50, col: 2, grow: 1}},
			[]float32{200, 50, 50}},
		{"the minimum of a span", 3, 300, []testItem{
			{grow: 1}, {col: 1, grow: 1}, {col: 2, grow: 1}, {min: 250, pref: 250, span: 2, row: 1}},
			[]float32{120, 120, 60}},
		{"empty columns grow too", 3, 300, []testItem{
			{min: 20, pref: 50, grow: 1}, {min: 20, pref: 50, col: 1, grow: 1}},
			[]float32{100, 100, 100}},
		{"all at their minimums, which overflow", 2, 100, []testItem{
			{min: 80, pref: 80, grow: 1}, {min: 90, pref: 90, col: 1, grow: 1}},
			[]float32{80, 90}},
		{"one that does not grow", 2, 200, []testItem{
			{min: 20, pref: 50, grow: 1}, {min: 20, pref: 50, col: 1}}, nil},
		{"one column", 1, 200, []testItem{{min: 20, pref: 50, grow: 1}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := newTestContainer(styles.Grid, tt.cols, tt.width, tt.items...)
			assert.Nil(t, ct.FrWidths(tt.width), "without FrColumns")
			ct.FrColumns = true
			assert.Equal(t, tt.widths, ct.FrWidths(tt.width))
		})
	}
}

func TestGrowWidths(t *testing.T) {
	tests := []struct {
		name          string
		width         float32
		items         []testItem
		widths, grown []float32
	}{
		{"by their grow", 300, []testItem{{grow: 1}, {col: 1, grow: 3}}, []float32{50, 50}, []float32{100, 200}},
		{"only those that grow", 300, []testItem{{}, {col: 1, grow: 1}}, []float32{50, 50}, []float32{50, 250}},
		{"the rest of one at its max goes to the others", 300, []testItem{
			{grow: 1, max: 80}, {col: 1, grow: 1}}, []float32{50, 50}, []float32{80, 220}},
		{"all at their max", 300, []testItem{
			{grow: 1, max: 80}, {col: 1, grow: 1, max: 90}}, []float32{50, 50}, []float32{80, 90}},
		{"no room", 100, []testItem{{grow: 1}, {col: 1, grow: 1}}, []float32{50, 50}, []float32{50, 50}},
		{"whole dots", 101, []testItem{{grow: 1}, {col: 1, grow: 1}}, []float32{30, 30}, []float32{50, 50}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct := newTestContainer(styles.Flex, 2, 0, tt.items...)
			assert.Equal(t, tt.grown, ct.GrowWidths(tt.widths, tt.width))
		})
	}
}

func TestSpanWidth(t *testing.T) {
	ct := newTestContainer(styles.Grid, 3, 0)
	widths := []float32{10, 20, 30}
	assert.Equal(t, float32(20), ct.SpanWidth(widths, 1, 1))
	assert.Equal(t, float32(20+30+10), ct.SpanWidth(widths, 1, 2))
}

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

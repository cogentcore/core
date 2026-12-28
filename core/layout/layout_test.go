// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"image"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

//core:js-test

// This file has what the tests of the other files use.

// dots returns a value of the given number of dots.
func dots(v float32) units.Value {
	return units.Value{Value: v, Unit: units.UnitDot, Dots: v}
}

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

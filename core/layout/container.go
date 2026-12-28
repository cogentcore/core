// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// Item is an element in the flow of the layout of a [Container].
type Item struct {
	// Style is the style of the item.
	Style *styles.Style

	// Geom is the geometry of the item, which the layout sets.
	Geom *GeomState

	// GrowsFromContent is whether the Max width of the item is only the
	// most that it grows to, not a width that it starts from when it
	// shrinks (see [Container.ShrinkWidths]): it starts from its preferred
	// width, as wide as its content, as a text field does, so that the one
	// with the longer text is the wider one in a row of them.
	GrowsFromContent bool
}

// Container is an element that lays out items: a flex row or column,
// or a grid.
type Container struct {
	State

	// Style is the style of the container.
	Style *styles.Style

	// Geom is the geometry of the container.
	Geom *GeomState

	// Items are the elements in the flow of the layout, in order.
	Items []Item

	// FrColumns is whether the columns of a grid whose columns all grow
	// are sized as the fr tracks of CSS (see [Container.FrWidths]).
	FrColumns bool
}

// ColSpan returns the number of the columns of a grid that the item spans,
// which is 1 if the container is not a grid.
func (ct *Container) ColSpan(it *Item) int {
	if ct.Style.Display != styles.Grid {
		return 1
	}
	return min(max(it.Style.ColSpan, 1), ct.Shape.X-it.Geom.Cell.X)
}

// BoxSizingSpace returns the size of the padding and border of an element
// with the given style if its Min and Max sizes include them
// ([styles.Style.BorderBox]), which is subtracted from them for the size of
// the content, or zero otherwise.
func BoxSizingSpace(s *styles.Style) math32.Vector2 {
	if !s.BorderBox {
		return math32.Vector2{}
	}
	return s.Padding.Dots().Size().Add(s.Border.Width.Dots().Size())
}

// BasisWidth returns the total width of an element with the given style and
// size from its [styles.Style.Basis] (which must be positive): the basis,
// which is of its border box for box-sizing: border-box, down to its
// min-content width, and up to its Max.
func BasisWidth(s *styles.Style, sz *GeomSize) float32 {
	fb := max(s.Basis.X.Dots-BoxSizingSpace(s).X, 0)
	w := math32.Ceil(max(fb+sz.Space.X, sz.MinWidth))
	if mx := sz.Max.X; mx > 0 {
		w = min(w, mx+sz.Space.X)
	}
	return w
}

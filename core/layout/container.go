// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// Item is an element in the flow of the layout of a [Container].
type Item struct {
	// Style is the style of the item.
	Style *styles.Style

	// Geom is the geometry of the item, which the layout sets.
	Geom *GeomState

	// Index is the index of the item among all of the children of the
	// container, including those that are not items.
	Index int

	// HasChildren is whether the item has children of its own, and IsFrame
	// whether it lays them out.
	HasChildren, IsFrame bool

	// IsText is whether the item is text, which is inline content that a
	// float after it can be beside.
	IsText bool

	// Baseline is the distance from the top of the item to the baseline of
	// its first line of text, if HasBaseline. It is only set for positioning
	// the items that are aligned on their baselines (see
	// [Container.AlignsBaseline]).
	Baseline    float32
	HasBaseline bool

	// GrowsFromContent is whether the Max width of the item is only the
	// most that it grows to, not a width that it starts from when it
	// shrinks (see [Container.shrinkWidths]): it starts from its preferred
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

	// Items are the elements in the flow of the layout, in order. Those that
	// float ([styles.Style.Float]) are only among them for the methods for
	// floats, such as [Container.LayoutFloats].
	Items []Item

	// OnlyFloats is whether the container is a column with floating children
	// and no others in the flow of the layout.
	OnlyFloats bool

	// ContentSizing is whether the container is being sized to fit its
	// content, whatever the size that it is allocated.
	ContentSizing bool

	// FrColumns is whether the columns of a grid whose columns all grow
	// are sized as the fr tracks of CSS (see [Container.frWidths]).
	FrColumns bool

	// FrLastRow is whether the extra height of an item that spans rows of a
	// grid is in the last of them, not evenly in all of them.
	FrLastRow bool

	// TableSpans is whether the items of a grid span its columns and rows as
	// the cells of an HTML table do: an item is placed in the first free
	// column of its row, and the columns that it spans can overlap items
	// that span rows from above; and the extra height of an item that spans
	// rows goes to them in proportion to their heights, or to the last of
	// them if they are all empty.
	TableSpans bool

	// Label is the name of the container for trace and error messages.
	Label fmt.Stringer

	// Trace is whether to print a trace of the layout, and TraceDetail
	// whether to print the details of it.
	Trace, TraceDetail bool
}

// colSpan returns the number of the columns of a grid that the item spans,
// which is 1 if the container is not a grid.
func (ct *Container) colSpan(it *Item) int {
	if ct.Style.Display != styles.Grid {
		return 1
	}
	return min(max(it.Style.ColSpan, 1), ct.Shape.X-it.Geom.Cell.X)
}

// rowSpan returns the number of the rows of a grid that the item spans,
// which is 1 if the container is not a grid.
func (ct *Container) rowSpan(it *Item) int {
	if ct.Style.Display != styles.Grid {
		return 1
	}
	return min(max(it.Style.RowSpan, 1), ct.Shape.Y-it.Geom.Cell.Y)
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

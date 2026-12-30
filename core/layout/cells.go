// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"
	"image"
	"strings"

	"cogentcore.org/core/base/slicesx"
	"cogentcore.org/core/math32"
)

// Cell holds the layout implementation data for col, row Cells
type Cell struct {

	// Size has the Actual size of elements (not Alloc)
	Size math32.Vector2

	// Grow has the Grow factors
	Grow math32.Vector2
}

func (ls *Cell) String() string {
	return fmt.Sprintf("Size: %v, \tGrow: %g", ls.Size, ls.Grow)
}

func (ls *Cell) reset() {
	ls.Size.SetZero()
	ls.Grow.SetZero()
}

// Cells holds one set of LayoutCell cell elements for rows, cols.
// There can be multiple of these for Wrap case.
type Cells struct {

	// Shape is number of cells along each dimension for our ColRow cells,
	Shape image.Point `edit:"-"`

	// ColRow has the data for the columns in [0] and rows in [1]:
	// col Size.X = max(X over rows) (cross axis), .Y = sum(Y over rows) (main axis for col)
	// row Size.X = sum(X over cols) (main axis for row), .Y = max(Y over cols) (cross axis)
	// see: https://docs.google.com/spreadsheets/d/1eimUOIJLyj60so94qUr4Buzruj2ulpG5o6QwG2nyxRw/edit?usp=sharing
	ColRow [2][]Cell `edit:"-"`
}

// Cell returns the cell for given dimension and index along that
// dimension (X = Cols, idx = col, Y = Rows, idx = row)
func (lc *Cells) Cell(d math32.Dims, idx int) *Cell {
	if len(lc.ColRow[d]) <= idx {
		return nil
	}
	return &(lc.ColRow[d][idx])
}

// init initializes Cells for given shape
func (lc *Cells) init(shape image.Point) {
	lc.Shape = shape
	for d := math32.X; d <= math32.Y; d++ {
		n := math32.PointDim(lc.Shape, d)
		lc.ColRow[d] = slicesx.SetLength(lc.ColRow[d], n)
		for i := range n {
			lc.ColRow[d][i].reset()
		}
	}
}

// cellsSize returns the total Size represented by the current Cells,
// which is the Sum of the Max values along each dimension.
func (lc *Cells) cellsSize() math32.Vector2 {
	var ksz math32.Vector2
	for ma := math32.X; ma <= math32.Y; ma++ { // main axis = X then Y
		n := math32.PointDim(lc.Shape, ma) // cols, rows
		sum := float32(0)
		for mi := range n {
			md := lc.Cell(ma, mi) // X, Y
			if md == nil {
				continue
			}
			mx := md.Size.Dim(ma)
			sum += mx // sum of maxes
		}
		ksz.SetDim(ma, sum)
	}
	return ksz.Ceil()
}

// gapSizeDim returns the gap size for given dimension, based on Shape and given gap size
func (lc *Cells) gapSizeDim(d math32.Dims, gap float32) float32 {
	n := math32.PointDim(lc.Shape, d)
	return float32(n-1) * gap
}

func (lc *Cells) String() string {
	var s strings.Builder
	n := lc.Shape.X
	for i := 0; i < n; i++ {
		col := lc.Cell(math32.X, i)
		fmt.Fprintln(&s, "col:", i, "\tmax X:", col.Size.X, "\tsum Y:", col.Size.Y, "\tmax grX:", col.Grow.X, "\tsum grY:", col.Grow.Y)
	}
	n = lc.Shape.Y
	for i := 0; i < n; i++ {
		row := lc.Cell(math32.Y, i)
		fmt.Fprintln(&s, "row:", i, "\tsum X:", row.Size.X, "\tmax Y:", row.Size.Y, "\tsum grX:", row.Grow.X, "\tmax grY:", row.Grow.Y)
	}
	return s.String()
}

// State has internal state for implementing layout
type State struct {
	// Shape is number of cells along each dimension,
	// computed for each layout type:
	// For Grid: Max Col, Row.
	// For Flex no Wrap: Cols,1 (X) or 1,Rows (Y).
	// For Flex Wrap: Cols,Max(Rows) or Max(Cols),Rows
	// For Stacked: 1,1
	Shape image.Point `edit:"-"`

	// MainAxis cached here from Styles, to enable Wrap-based access.
	MainAxis math32.Dims

	// autoColumns is the number of columns of a grid whose number of
	// columns is automatic, from its width (see [styles.Style.ColumnMin]),
	// as of its last layout, or 0 before it.
	autoColumns int

	// Wraps is the number of actual items in each Wrap for Wrap case:
	// MainAxis X: Len = Rows, Val = Cols; MainAxis Y: Len = Cols, Val = Rows.
	// This should be nil for non-Wrap case.
	Wraps []int

	// Cells has the Actual size and Grow factor data for each of the child elements,
	// organized according to the Shape and Display type.
	// For non-Wrap, has one element in slice, with cells based on Shape.
	// For Wrap, slice is number of CrossAxis wraps allocated:
	// MainAxis X = Rows; MainAxis Y = Cols, and Cells are MainAxis layout x 1 CrossAxis.
	Cells []Cells `edit:"-"`

	// ScrollSize has the scrollbar sizes (widths) for each dim, which adds to Space.
	// If there is a vertical scrollbar, X has width; if horizontal, Y has "width" = height
	ScrollSize math32.Vector2

	// Gap is the Styles.Gap size
	Gap math32.Vector2

	// spans is whether a grid has cells that span columns.
	spans bool

	// rowSpans is whether a grid has cells that span rows.
	rowSpans bool

	// Overlaps is whether a grid has cells that span columns over cells
	// that span rows from above, as those of an HTML table can.
	Overlaps bool

	// Under is whether the frame has an out of flow child with a negative
	// z-index, which is under the other children.
	Under bool

	// Floats is the layout of a column with floating children, if it has any.
	Floats *FloatLayout

	// OutOfFlowExtent is the extent of the absolute widgets of which the
	// frame is the containing block, from its top left, set in its SizeUp,
	// which it scrolls to, as in CSS.
	OutOfFlowExtent math32.Vector2

	// AbsoluteExtra is the part of the Internal size of the frame that is
	// only there to contain its absolute widgets, which take no space from
	// the children in the flow of the frame (see [Container.FlowSize]).
	AbsoluteExtra math32.Vector2

	// GrowExtra is the extra space that children with a Grow factor grow
	// into, which is within the actual size of a frame that does not grow
	// (its content size), while other children (such as GrowWrap
	// text) are allocated all of the extra allocation of the frame.
	GrowExtra math32.Vector2

	// MinContent is the min-content width of the content of the frame,
	// from its children, which it scrolls in width only if it is
	// narrower than.
	MinContent float32

	// Overflow is the size of the content of the frame including the
	// content of its children that overflows them visibly, which
	// the frame scrolls over.
	Overflow math32.Vector2

	// GapSize has the total extra gap sizing between elements, which adds to Space.
	// This depends on cell layout so it can vary for Wrap case.
	// For SizeUp / Down Gap contributes to Space like other cases,
	// but for BoundingBox rendering and Alignment, it does NOT, and must be
	// subtracted.  This happens in the Position phase.
	GapSize math32.Vector2
}

// InitCells initializes the Cells based on Shape, MainAxis, and Wraps
// which must be set before calling.
func (ls *State) InitCells() {
	if ls.Wraps == nil {
		ls.Cells = slicesx.SetLength(ls.Cells, 1)
		ls.Cells[0].init(ls.Shape)
		return
	}
	ma := ls.MainAxis
	ca := ma.Other()
	nw := len(ls.Wraps)
	ls.Cells = slicesx.SetLength(ls.Cells, nw)
	for wi, wn := range ls.Wraps {
		var shp image.Point
		math32.SetPointDim(&shp, ma, wn)
		math32.SetPointDim(&shp, ca, 1)
		ls.Cells[wi].init(shp)
	}
}

// ShapeCheck returns whether the cells have been initialized, which a
// container with children needs for its layout.
func (ls *State) ShapeCheck() bool {
	return ls.Shape != (image.Point{}) && len(ls.Cells) > 0
}

// Cell returns the cell for given dimension and index along that
// dimension, and given other-dimension axis which is ignored for non-Wrap cases.
// Does no range checking and will crash if out of bounds.
func (ls *State) Cell(d math32.Dims, dIndex, odIndex int) *Cell {
	if ls.Wraps == nil {
		return ls.Cells[0].Cell(d, dIndex)
	}
	if ls.MainAxis == d {
		return ls.Cells[odIndex].Cell(d, dIndex)
	}
	return ls.Cells[dIndex].Cell(d, 0)
}

// wrapIndexToCoord returns the X,Y coordinates in Wrap case for given sequential idx
func (ls *State) wrapIndexToCoord(idx int) image.Point {
	y := 0
	x := 0
	sum := 0
	if ls.MainAxis == math32.X {
		for _, nx := range ls.Wraps {
			if idx >= sum && idx < sum+nx {
				x = idx - sum
				break
			}
			sum += nx
			y++
		}
	} else {
		for _, ny := range ls.Wraps {
			if idx >= sum && idx < sum+ny {
				y = idx - sum
				break
			}
			sum += ny
			x++
		}
	}
	return image.Point{x, y}
}

// cellsSize returns the total Size represented by the current Cells,
// which is the Sum of the Max values along each dimension within each Cell,
// Maxed over cross-axis dimension for Wrap case, plus GapSize.
func (ls *State) cellsSize() math32.Vector2 {
	if ls.Wraps == nil {
		return ls.Cells[0].cellsSize().Add(ls.GapSize)
	}
	var ksz math32.Vector2
	d := ls.MainAxis
	od := d.Other()
	gap := ls.Gap.Dim(d)
	for wi := range ls.Wraps {
		wsz := ls.Cells[wi].cellsSize()
		wsz.SetDim(d, wsz.Dim(d)+ls.Cells[wi].gapSizeDim(d, gap))
		if wi == 0 {
			ksz = wsz
		} else {
			ksz.SetDim(d, max(ksz.Dim(d), wsz.Dim(d)))
			ksz.SetDim(od, ksz.Dim(od)+wsz.Dim(od))
		}
	}
	ksz.SetDim(od, ksz.Dim(od)+ls.GapSize.Dim(od))
	return ksz.Ceil()
}

// ColWidth returns the width of given column for given row index
// (ignored for non-Wrap), with full bounds checking.
// Returns error if out of range.
func (ls *State) ColWidth(row, col int) (float32, error) {
	if ls.Wraps == nil {
		n := math32.PointDim(ls.Shape, math32.X)
		if col >= n {
			return 0, fmt.Errorf("Layout.ColWidth: col: %d > number of columns: %d", col, n)
		}
		return ls.Cell(math32.X, col, 0).Size.X, nil
	}
	nw := len(ls.Wraps)
	if ls.MainAxis == math32.X {
		if row >= nw {
			return 0, fmt.Errorf("Layout.ColWidth: row: %d > number of rows: %d", row, nw)
		}
		wn := ls.Wraps[row]
		if col >= wn {
			return 0, fmt.Errorf("Layout.ColWidth: col: %d > number of columns: %d", col, wn)
		}
		return ls.Cell(math32.X, col, row).Size.X, nil
	}
	if col >= nw {
		return 0, fmt.Errorf("Layout.ColWidth: col: %d > number of columns: %d", col, nw)
	}
	wn := ls.Wraps[col]
	if row >= wn {
		return 0, fmt.Errorf("Layout.ColWidth: row: %d > number of rows: %d", row, wn)
	}
	return ls.Cell(math32.X, col, row).Size.X, nil
}

// RowHeight returns the height of given row for given
// column (ignored for non-Wrap), with full bounds checking.
// Returns error if out of range.
func (ls *State) RowHeight(row, col int) (float32, error) {
	if ls.Wraps == nil {
		n := math32.PointDim(ls.Shape, math32.Y)
		if row >= n {
			return 0, fmt.Errorf("Layout.RowHeight: row: %d > number of rows: %d", row, n)
		}
		return ls.Cell(math32.Y, row, 0).Size.Y, nil
	}
	nw := len(ls.Wraps)
	if ls.MainAxis == math32.Y { // the columns wrap
		if col >= nw {
			return 0, fmt.Errorf("Layout.RowHeight: col: %d > number of columns: %d", col, nw)
		}
		wn := ls.Wraps[col]
		if row >= wn {
			return 0, fmt.Errorf("Layout.RowHeight: row: %d > number of rows: %d", row, wn)
		}
		return ls.Cell(math32.Y, row, col).Size.Y, nil
	}
	// the rows wrap
	if row >= nw {
		return 0, fmt.Errorf("Layout.RowHeight: row: %d > number of rows: %d", row, nw)
	}
	wn := ls.Wraps[row]
	if col >= wn {
		return 0, fmt.Errorf("Layout.RowHeight: col: %d > number of columns: %d", col, wn)
	}
	return ls.Cell(math32.Y, row, col).Size.Y, nil
}

func (ls *State) String() string {
	if ls.Wraps == nil {
		return ls.Cells[0].String()
	}
	var s strings.Builder
	ods := ls.MainAxis.Other().String()
	for wi := range ls.Wraps {
		fmt.Fprintf(&s, "%s: %d Shape: %v\n", ods, wi, ls.Cells[wi].Shape)
		s.WriteString(ls.Cells[wi].String())
	}
	return s.String()
}

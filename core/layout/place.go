// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"
	"image"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// This file has the placement of the items of a container in its cells.

// PlaceItems sets the cell of each item, for the display of the container,
// and initializes the cells and the gaps between them. numChildren is the
// number of all of the children of the container, from which the number of
// columns of a grid follows when it is not set.
func (ct *Container) PlaceItems(numChildren int) {
	switch {
	case ct.Style.Display == styles.Flex && ct.Style.Wrap:
		ct.placeWrap()
	case ct.Style.Display == styles.Flex:
		ct.placeFlex()
	case ct.Style.Display == styles.Grid:
		ct.placeGrid(numChildren)
	default: // stacked
		ct.Shape = image.Point{X: 1, Y: 1}
	}
	ct.InitCells()
	ct.setGapSize()
}

// setGapSize sets the total size of the gaps between the cells.
func (ct *Container) setGapSize() {
	ct.Gap = ct.Style.Gap.Dots().Floor()
	// note: this is not accurate for flex
	ct.GapSize.X = max(float32(ct.Shape.X-1)*ct.Gap.X, 0)
	ct.GapSize.Y = max(float32(ct.Shape.Y-1)*ct.Gap.Y, 0)
	ct.Geom.Size.InnerSpace = ct.GapSize
}

// placeFlex places the items along the main axis, on one line.
func (ct *Container) placeFlex() {
	ct.MainAxis = math32.Dims(ct.Style.Direction)
	ca := ct.MainAxis.Other()
	ct.Wraps = nil
	for i := range ct.Items {
		cell := &ct.Items[i].Geom.Cell
		math32.SetPointDim(cell, ct.MainAxis, i)
		math32.SetPointDim(cell, ca, 0)
	}
	n := len(ct.Items)
	if n == 0 && ct.Trace {
		fmt.Println(ct.Label, "no items:", n)
	}
	math32.SetPointDim(&ct.Shape, ct.MainAxis, max(n, 1)) // must be at least 1
	math32.SetPointDim(&ct.Shape, ca, 1)
}

// placeWrap places the items in an initial number of lines, before the size
// that they wrap in is known (see [Container.WrapItems]).
func (ct *Container) placeWrap() {
	ct.MainAxis = math32.Dims(ct.Style.Direction)
	ni := len(ct.Items)
	if ni == 0 {
		ct.Shape = image.Point{X: 1, Y: 1}
		ct.Wraps = nil
		if ct.Trace {
			fmt.Println(ct.Label, "no items:", ni)
		}
		return
	}
	if ct.Style.Shrink.X > 0 && ct.MainAxis == math32.X {
		// all on one line, its widest, which wraps in its allocation
		ct.Wraps = []int{ni}
		ct.placeLines()
		return
	}
	nm := max(int(math32.Sqrt(float32(ni))), 1)
	nc := max(ni/nm, 1)
	for nm*nc < ni {
		nm++
	}
	ct.Wraps = make([]int, nc)
	sum := 0
	for i := range ct.Wraps {
		n := min(ni-sum, nm)
		ct.Wraps[i] = n
		sum += n
	}
	ct.placeLines()
}

// placeLines places the items in lines of the numbers of items of Wraps.
func (ct *Container) placeLines() {
	var maxc image.Point
	for i := range ct.Items {
		c := ct.wrapIndexToCoord(i)
		ct.Items[i].Geom.Cell = c
		maxc.X = max(maxc.X, c.X)
		maxc.Y = max(maxc.Y, c.Y)
	}
	ct.Shape = maxc.Add(image.Point{X: 1, Y: 1})
}

// gridPlacer places the items of a grid in its cells, in order.
type gridPlacer struct {
	// cols is the number of columns.
	cols int

	// col and row are the next cell.
	col, row int

	// occupied has the cells occupied by items that span rows from above,
	// which the items after them are placed after.
	occupied map[image.Point]bool
}

// next moves to the next cell after the given number of columns.
func (gp *gridPlacer) next(cols int) {
	gp.col += cols
	if gp.col >= gp.cols {
		gp.col = 0
		gp.row++
	}
}

// free returns whether the given number of columns from the next cell are
// not occupied.
func (gp *gridPlacer) free(cols int) bool {
	for c := gp.col; c < gp.col+cols; c++ {
		if gp.occupied[image.Point{X: c, Y: gp.row}] {
			return false
		}
	}
	return true
}

// findFree moves to the next cell from which an item that spans the given
// number of columns fits in the columns that are left and are free.
func (gp *gridPlacer) findFree(cols int) {
	for {
		if gp.col > 0 && gp.col+cols > gp.cols { // one that does not fit starts a new row
			gp.col = 0
			gp.row++
		}
		if gp.free(cols) {
			return
		}
		gp.col++
	}
}

// occupy marks the cells below the first row of an item that spans the
// given number of columns and rows from the next cell.
func (gp *gridPlacer) occupy(cols, rows int) {
	for r := gp.row + 1; r < gp.row+rows; r++ {
		for c := gp.col; c < gp.col+cols; c++ {
			gp.occupied[image.Point{X: c, Y: r}] = true
		}
	}
}

// placeGrid places the items in the columns and rows of a grid.
func (ct *Container) placeGrid(numChildren int) {
	cols := ct.Style.Columns
	if cols == 0 && ct.Style.AutoColumns() {
		cols = ct.AutoColumns
		if cols == 0 {
			cols = ct.autoColumnCount(ct.Geom.Size.Alloc.Content.X)
		}
	}
	if cols == 0 {
		cols = int(math32.Sqrt(float32(numChildren)))
	}
	if cols == 0 {
		fmt.Println(ct.Label, "no cols:", cols)
	}
	cols = max(cols, 1)
	ct.Spans, ct.RowSpans, ct.Overlaps = false, false, false
	gp := gridPlacer{cols: cols, occupied: map[image.Point]bool{}}
	rows := 1
	for i := range ct.Items {
		it := &ct.Items[i]
		cs := min(max(it.Style.ColSpan, 1), cols)
		rs := max(it.Style.RowSpan, 1)
		if cs > 1 {
			ct.Spans = true
		}
		if rs > 1 {
			ct.RowSpans = true
		}
		if ct.TableSpans {
			for !gp.free(1) {
				gp.next(1)
			}
			cs = min(cs, cols-gp.col)
			if !gp.free(cs) {
				ct.Overlaps = true
			}
		} else {
			gp.findFree(cs)
		}
		it.Geom.Cell = image.Point{X: gp.col, Y: gp.row}
		gp.occupy(cs, rs)
		rows = max(rows, gp.row+rs)
		gp.next(cs)
	}
	ct.Shape = image.Point{X: cols, Y: rows}
}

// autoColumnCount returns the number of the columns of a grid whose number
// of columns is automatic that fit in the given width (see
// [styles.Style.ColumnMin]): at least 1, or 0 if the width is not known.
func (ct *Container) autoColumnCount(width float32) int {
	if width <= 0 {
		return 0
	}
	gap := math32.Floor(ct.Style.Gap.X.Dots)
	cmin := max(ct.Style.ColumnMin.Dots, 1)
	return max(int((width+gap+0.5)/(cmin+gap)), 1)
}

// FitColumns sets the number of columns of a grid whose number of columns
// is automatic from its allocated width (see [styles.Style.ColumnMin]),
// placing its items again if it changes, as the wrapping of the items of a
// row (see [Container.WrapItems]), returning whether it did.
func (ct *Container) FitColumns(iter int) bool {
	cols := ct.autoColumnCount(ct.Geom.Size.Alloc.Content.X)
	if cols == 0 || (cols == ct.AutoColumns && ct.Shape.X == cols) {
		return false
	}
	ct.AutoColumns = cols
	ct.placeGrid(0)
	ct.InitCells()
	ct.setGapSize()
	ct.SizeCells(iter, SizeDownPass)
	return true
}

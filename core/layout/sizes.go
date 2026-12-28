// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"
	"image"
	"slices"

	"cogentcore.org/core/math32"
)

// This file has the sizes of the cells of a container, from those of the
// items in them.

// cellSpan is an item that spans several columns or rows of a grid.
type cellSpan struct {
	cell image.Point

	// span is the number of columns or rows.
	span int

	// size and grow are those along the dimension that it spans.
	size, grow float32
}

// SizeCells sets the sizes and grow factors of the cells of the container
// from the actual sizes and styles of its items, and returns the size of the
// content of the container.
func (ct *Container) SizeCells(iter int, pass Passes) math32.Vector2 {
	// r   0   1   col X = max(X over rows), Y = sum(Y over rows)
	//   +--+--+
	// 0 |  |  |   row X = sum(X over cols), Y = max(Y over cols)
	//   +--+--+
	// 1 |  |  |
	//   +--+--+
	ct.InitCells()
	var spans, rowSpans []cellSpan
	for i := range ct.Items {
		it := &ct.Items[i]
		cidx := it.Geom.Cell
		sz := it.Geom.Size.Actual.Total
		grw := it.Style.Grow
		span := ct.ColSpan(it)
		rspan := ct.RowSpan(it)
		if pass == SizeFinalPass {
			// the cell is the allocation of the item, unless its content
			// overflows it (as a frame narrowed below its minimum), which
			// then counts for the container to scroll
			if grw.X == 0 && !it.Style.GrowWrap {
				sz.X = max(sz.X, it.Geom.Size.Alloc.Total.X)
			}
			if grw.Y == 0 {
				sz.Y = max(sz.Y, it.Geom.Size.Alloc.Total.Y)
			}
		}
		if pass <= SizeDownPass && iter == 0 && it.Style.GrowWrap {
			grw.Set(1, 0)
		}
		if ct.TraceDetail {
			fmt.Println("SzUp i:", it.Index, "cidx:", cidx, "sz:", sz, "grw:", grw)
		}
		for ma := math32.X; ma <= math32.Y; ma++ { // main axis = X then Y
			ca := ma.Other()                // cross axis = Y then X
			mi := math32.PointDim(cidx, ma) // X, Y
			ci := math32.PointDim(cidx, ca) // Y, X

			md := ct.Cell(ma, mi, ci) // X, Y
			cd := ct.Cell(ca, ci, mi) // Y, X
			if md == nil || cd == nil {
				continue
			}
			msz := sz.Dim(ma) // main axis size dim: X, Y
			mx := md.Size.Dim(ma)
			if ma == math32.X && span > 1 { // sized below, over its columns
				spans = append(spans, cellSpan{cidx, span, msz, grw.X})
			} else if ma == math32.Y && rspan > 1 { // sized below, over its rows
				rowSpans = append(rowSpans, cellSpan{cidx, rspan, msz, grw.Y})
			} else {
				mx = max(mx, msz) // Col, max widths of all elements; Row, max heights of all elements
			}
			md.Size.SetDim(ma, mx)
			cd.Size.SetDim(ma, cd.Size.Dim(ma)+msz) // Row, sum widths of all elements; Col, sum heights of all elements
			gsz := grw.Dim(ma)
			if ma != math32.X || span == 1 { // (the grow of spans is below)
				md.Grow.SetDim(ma, max(md.Grow.Dim(ma), gsz))
			}
			cd.Grow.SetDim(ma, cd.Grow.Dim(ma)+gsz)
		}
	}
	ct.sizeColumnSpans(spans)
	ct.sizeRowSpans(rowSpans)
	if ct.TraceDetail {
		fmt.Println(ct.Label, "SizeFromChildren")
		fmt.Println(ct.State.String())
	}
	csz := ct.CellsSize()
	if fl := ct.Floats; fl != nil { // the column is as tall as its floats
		csz.Y = max(csz.Y, fl.Size.Y-ct.GapSize.Y)
		if ct.OnlyFloats() { // and as wide, when it only has floats
			csz.X = max(csz.X, fl.FloatsWidth)
		}
	}
	if pass > SizeUpPass && ct.Wraps != nil && ct.MainAxis == math32.X && !ct.ContentSizing {
		// The lines of a wrapped row whose items are wider than it only by
		// the rounding of their sizes to whole dots, which WrapItems
		// allows, fit it (as their exact sizes do), so that it does not
		// overflow by those dots (except when it is sized to fit
		// its content, which it is then as wide as).
		fit := ct.Geom.Size.Alloc.Content.X
		if over := csz.X - fit; over > 0 && over <= float32(slices.Max(ct.Wraps)) {
			csz.X = fit
		}
	}
	return csz
}

// spanGrowing returns the number of the columns that the item spans that grow.
func (ct *Container) spanGrowing(sp *cellSpan) int {
	n := 0
	for c := range sp.span {
		if ct.Cell(math32.X, sp.cell.X+c, sp.cell.Y).Grow.X > 0 {
			n++
		}
	}
	return n
}

// sizeColumnSpans sets the grow and widens the cells of the columns that
// the given items span.
func (ct *Container) sizeColumnSpans(spans []cellSpan) {
	// A growing item that spans columns of which none grow makes them
	// all grow (as the columns of a grid of 1fr that cells span), not
	// only the first, but not columns that do not grow when others of
	// them do: the grow of a span goes to the flexible columns, as in
	// CSS (the empty auto columns of the page headers of github.com
	// beside a title in minmax(0, 1fr), which were as wide as it).
	for i := range spans {
		sp := &spans[i]
		if sp.grow > 0 && ct.spanGrowing(sp) == 0 {
			for c := range sp.span {
				ct.Cell(math32.X, sp.cell.X+c, sp.cell.Y).Grow.X = sp.grow
			}
		}
	}
	// The columns that an item spans are widened to fit it: those of
	// them that grow, or all of them evenly when none do.
	for i := range spans {
		sp := &spans[i]
		sum := ct.Gap.X * float32(sp.span-1)
		for c := range sp.span {
			sum += ct.Cell(math32.X, sp.cell.X+c, sp.cell.Y).Size.X
		}
		extra := sp.size - sum
		if extra <= 0 {
			continue
		}
		n := ct.spanGrowing(sp)
		for c := range sp.span {
			cd := ct.Cell(math32.X, sp.cell.X+c, sp.cell.Y)
			if n == 0 {
				cd.Size.X += extra / float32(sp.span)
			} else if cd.Grow.X > 0 {
				cd.Size.X += extra / float32(n)
			}
		}
	}
}

// sizeRowSpans heightens the cells of the rows that the given items span
// to fit them.
func (ct *Container) sizeRowSpans(spans []cellSpan) {
	for _, sp := range spans {
		hts := make([]float32, sp.span)
		for r := range hts {
			hts[r] = ct.Cell(math32.Y, sp.cell.Y+r, sp.cell.X).Size.Y
		}
		ct.fitRowSpan(hts, sp.size)
		for r, h := range hts {
			ct.Cell(math32.Y, sp.cell.Y+r, sp.cell.X).Size.Y = h
		}
	}
}

// fitRowSpan heightens the given heights of the rows that an item of the
// given height spans to fit it: evenly, or the last one for
// [Container.FrLastRow], or as in a table for [Container.TableSpans].
func (ct *Container) fitRowSpan(rows []float32, height float32) {
	sum := float32(0)
	for _, h := range rows {
		sum += h
	}
	extra := height - sum - ct.Gap.Y*float32(len(rows)-1)
	if extra <= 0 {
		return
	}
	switch {
	case ct.FrLastRow || (ct.TableSpans && sum <= 0):
		rows[len(rows)-1] += extra
	case ct.TableSpans:
		for r, h := range rows {
			rows[r] += extra * h / sum
		}
	default:
		for r := range rows {
			rows[r] += extra / float32(len(rows))
		}
	}
}

// FitRounding sets the given size of the content of the container to its
// Max, in each dimension, where it is larger by no more than 1 dot per cell:
// that is from the rounding up of the sizes of the cells, each to whole
// dots, as for columns that are each a width in mm that add up to the
// width of their table (as the tables of the emails of SAP, which
// scrolled by a few dots, in a box as wide as them).
func (ct *Container) FitRounding(csz *math32.Vector2) {
	for d := math32.X; d <= math32.Y; d++ {
		mx := ct.Geom.Size.Max.Dim(d)
		if mx <= 0 {
			continue
		}
		n := float32(math32.PointDim(ct.Shape, d))
		if ex := csz.Dim(d) - mx; ex > 0 && n > 1 && ex <= n {
			csz.SetDim(d, mx)
		}
	}
}

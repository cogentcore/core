// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"
	"log/slog"
	"slices"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// This file has the allocation of the size of a container to its items:
// growing and shrinking them.

// growth is the state of [Container.GrowItems].
type growth struct {
	// iter is the iteration of the layout.
	iter int

	// again is whether this is the second pass over the items, in which
	// those that can grow more get what others could not take in the first.
	again bool

	// extra is the extra size that the items grow into, and alloc the size
	// that is allocated to all of them, without the gaps between them.
	extra, alloc math32.Vector2

	// maxExtra is the extra size that items could not take because of their
	// Max size, and maxGrow the sum of the grow factors of those.
	maxExtra, maxGrow math32.Vector2

	// lines are the lines of a row that wraps, or nil otherwise.
	lines []growthLine

	itemWidths
}

// growthLine is a line of a row that wraps, for [Container.GrowItems].
// The extra width in it is shared by the items in it, not by those of other
// lines, which have their own widths.
type growthLine struct {
	// used is the width that the items use, without the gaps between them,
	// and grow the sum of their grow factors.
	used, grow float32

	// maxExtra is the extra width that items could not take because of their
	// Max width, and maxGrow the sum of the grow factors of those.
	maxExtra, maxGrow float32
}

// itemWidths has what the allocated widths of the items follow from,
// other than the sizes of their cells.
type itemWidths struct {
	// columns are the widths of the columns, if they are not nil.
	columns []float32

	// within is the width that each item is allocated at most, if it is
	// positive, and block is whether the items are blocks in it (see
	// [Container.withinWidth]).
	within float32
	block  bool
}

// GrowItems allocates the size of the container to its items, given the
// extra size that is left by the actual sizes of its content, which the
// items grow into by their grow factors.
func (ct *Container) GrowItems(iter int, extra math32.Vector2) {
	if len(ct.Cells) == 0 {
		slog.Error("unexpected error: layout has not been initialized", "layout", ct.Label.String())
		return
	}
	sz := &ct.Geom.Size
	gr := &growth{iter: iter, extra: extra, alloc: sz.Alloc.Content.Sub(sz.InnerSpace)} // inner is fixed
	// todo: use max growth values instead of individual ones to ensure consistency!
	gr.within, gr.block = ct.withinWidth()
	// columns that shrink are narrowed to fit, or widened back to their
	// widths from SizeUp after they were narrower
	widths, shrunk := ct.shrinkWidths()
	if fw := ct.frWidths(gr.alloc.X); fw != nil { // (as fr tracks)
		widths, shrunk = fw, true
	}
	// When the columns fit at the widths of shrinkWidths (widened back to
	// their preferred widths), those are their base widths, and the columns
	// that grow share the width that is left, not the extra width from
	// their earlier (narrower) sizes, which would make them overflow.
	if widths != nil && !shrunk {
		widths = ct.growWidths(widths, gr.alloc.X)
	}
	gr.columns = widths
	gr.lines = ct.growthLines()
	for range 2 {
		for i := range ct.Items {
			it := &ct.Items[i]
			for ma := math32.X; ma <= math32.Y; ma++ { // main axis = X then Y
				ct.growItem(gr, it, ma)
			}
			isz := &it.Geom.Size
			isz.SetContentFromTotal(&isz.Alloc)
		}
		if gr.maxGrow.X == 0 && gr.maxGrow.Y == 0 && !slices.ContainsFunc(gr.lines, func(ln growthLine) bool { return ln.maxGrow > 0 }) {
			break
		}
		gr.again = true
	}
}

// growthLines returns the lines of a row that wraps, or nil if the container
// is not one.
func (ct *Container) growthLines() []growthLine {
	if ct.Wraps == nil || ct.MainAxis != math32.X {
		return nil
	}
	lines := make([]growthLine, len(ct.Wraps))
	for i := range ct.Items {
		it := &ct.Items[i]
		if r := it.Geom.Cell.Y; r >= 0 && r < len(lines) {
			lines[r].used += it.Geom.Size.Actual.Total.X
			lines[r].grow += it.Style.Grow.X
		}
	}
	return lines
}

// growItem sets the allocated size of the given item in the given dimension
// for [Container.GrowItems].
func (ct *Container) growItem(gr *growth, it *Item, ma math32.Dims) {
	cidx := it.Geom.Cell
	isz := &it.Geom.Size
	ca := ma.Other()                // cross axis = Y then X
	mi := math32.PointDim(cidx, ma) // X, Y
	ci := math32.PointDim(cidx, ca) // Y, X
	md := ct.Cell(ma, mi, ci)       // X, Y
	cd := ct.Cell(ca, ci, mi)       // Y, X
	if md == nil || cd == nil {
		return
	}
	grow := it.Style.Grow.Dim(ma)
	extra := gr.extra.Dim(ma) // row.X = extra width for cols; col.Y = extra height for rows in this col
	if grow > 0 {
		extra = min(extra, ct.GrowExtra.Dim(ma))
	}
	extra = max(extra, 0)
	if gr.iter == 0 && it.Style.GrowWrap {
		grow = 1
		if ma == math32.Y {
			grow = 0
		}
	}
	size := md.Size.Dim(ma)
	gsum := cd.Grow.Dim(ma)
	var line *growthLine
	if ma == math32.X && ci < len(gr.lines) {
		// a line of a wrapped row grows into the width that is
		// left in it (not by the widest items in its column
		// across the lines, as the first of two items of width
		// 100% on lines of their own, which did not grow)
		line = &gr.lines[ci]
		size = isz.Actual.Total.X
		extra = max(gr.alloc.X-line.used, 0)
		gsum = line.grow
	}
	if (ct.spans || ct.Style.Display == styles.Grid) && ma == math32.X {
		// the columns of a grid grow consistently in every row,
		// by the grow of the column, also with spanning items
		// (and in a last row that is not full, whose items took
		// all of the width of the row)
		grow = md.Grow.X
		gsum = 0
		for c := range ct.Shape.X {
			gsum += ct.Cell(math32.X, c, ci).Grow.X
		}
	}
	if ma == math32.Y && ct.Style.PackRows {
		gsum = 0 // (the extra height is around the rows)
	}
	alloc := size
	isz.slot.SetDim(ma, 0)
	if gsum > 0 && extra > 0 {
		if grow > gsum {
			fmt.Println(ct.Label, "GrowItems error: grow > grow sum:", grow, gsum)
			grow = gsum
		}
		alloc = gr.share(isz, ma, line, size, extra, grow, gsum)
		if alloc > math32.Ceil(gr.alloc.Dim(ma))+1 && ct.Trace { // bug!
			fmt.Println(ct.Label, "GrowItems error: sub alloc > total to alloc:", alloc, gr.alloc.Dim(ma))
			fmt.Println("ma:", ma, "mi:", mi, "ci:", ci, "size:", size, "gsum:", gsum, "grow:", grow, "extra:", extra, "par act:", ct.Geom.Size.Actual.Content.Dim(ma))
			fmt.Println(ct.String())
			fmt.Println(ct.cellsSize())
		}
	}
	alloc = ct.itemAlloc(&gr.itemWidths, it, ma, alloc, extra)
	if ct.TraceDetail {
		fmt.Println(ct.Label, "item:", it.Index, ma, "alloc:", alloc, "was act:", isz.Actual.Total.Dim(ma), "size:", size, "gsum:", gsum, "grow:", grow, "extra:", extra)
	}
	isz.Alloc.Total.SetDim(ma, alloc)
}

// share returns the size of an item of the given size after it grows into
// its share of the given extra size, by its grow factor and the sum of them,
// up to its Max.
func (gr *growth) share(isz *GeomSize, ma math32.Dims, line *growthLine, size, extra, grow, gsum float32) float32 {
	share := size + extra*(grow/gsum)
	full := math32.Round(share)
	alloc := full
	styles.SetClampMax(&alloc, isz.MaxTotal().Dim(ma))
	if alloc < full { // didn't consume its full amount
		isz.slot.SetDim(ma, full)
		if gr.again {
			return alloc
		}
		// (of its share as it is, not rounded)
		if line != nil {
			line.maxExtra += share - alloc
			line.maxGrow += grow
		} else {
			gr.maxExtra.SetDim(ma, gr.maxExtra.Dim(ma)+(share-alloc))
			gr.maxGrow.SetDim(ma, gr.maxGrow.Dim(ma)+grow)
		}
		return alloc
	}
	if !gr.again {
		return alloc
	}
	// get more!
	more, nsum := gr.maxExtra.Dim(ma), gsum-gr.maxGrow.Dim(ma)
	if line != nil {
		more, nsum = line.maxExtra, gsum-line.maxGrow
	}
	if nsum > 0 {
		// (rounded with its share, rather than each
		// rounded up, which overflowed by a pixel)
		alloc = math32.Round(share + more*(grow/nsum))
	}
	return alloc
}

// AllocActual allocates to the items of the container the sizes of their
// cells, when there is no extra size to grow into. Due to the max sizing
// for rows and columns, these can be different from their actual sizes.
func (ct *Container) AllocActual() {
	// In a column that is narrower than its content, the items get at
	// most its width (but not less than their minimum), so that text can
	// wrap in it.
	var iw itemWidths
	iw.within, iw.block = ct.withinWidth()
	iw.columns, _ = ct.shrinkWidths()
	sz := &ct.Geom.Size
	if fw := ct.frWidths(sz.Alloc.Content.X - sz.InnerSpace.X); fw != nil {
		// as fr tracks also when the preferred widths of the items do not
		// fit (as the columns of 3fr and 1fr of the sections of bbc.com,
		// whose wide photos made them equal, and the page longer)
		iw.columns = fw
	}
	for i := range ct.Items {
		it := &ct.Items[i]
		isz := &it.Geom.Size
		cidx := it.Geom.Cell
		for ma := math32.X; ma <= math32.Y; ma++ { // main axis = X then Y
			md := ct.Cell(ma, math32.PointDim(cidx, ma), math32.PointDim(cidx, ma.Other()))
			if md == nil {
				continue
			}
			isz.Alloc.Total.SetDim(ma, ct.itemAlloc(&iw, it, ma, md.Size.Dim(ma), 0))
		}
		isz.SetContentFromTotal(&isz.Alloc)
	}
}

// itemAlloc returns the allocated size of the given item in the given
// dimension, given that of its cell and the extra size that the cells grow
// into, for the cells that it spans, the widths of the columns, and the
// width that it is within.
func (ct *Container) itemAlloc(iw *itemWidths, it *Item, ma math32.Dims, alloc, extra float32) float32 {
	if ma == math32.Y {
		if span := ct.rowSpan(it); span > 1 {
			return ct.spanAlloc(it, ma, span, extra)
		}
		return alloc
	}
	span := ct.colSpan(it)
	if iw.columns != nil {
		// from the widths of shrinkWidths, which those that grow
		// grow from into the width that is left (see GrowItems)
		alloc = ct.spanWidth(iw.columns, it.Geom.Cell.X, span)
	} else if span > 1 {
		alloc = ct.spanAlloc(it, ma, span, extra)
	}
	if iw.within > 0 {
		// as wide as it can be: its preferred width, within the
		// column, even after it was narrower in an earlier iteration
		alloc = it.narrowTo(max(alloc, it.Geom.Size.Preferred.X), iw.within, iw.block)
	}
	return alloc
}

// spanAlloc returns the allocated size, along the given dimension, of an item
// of a grid that spans the given number of columns or rows: the total of the
// sizes of those and the gaps between them, with the given extra size that
// they grow into, in proportion to their grow factors.
func (ct *Container) spanAlloc(it *Item, d math32.Dims, span int, extra float32) float32 {
	start := math32.PointDim(it.Geom.Cell, d)
	other := math32.PointDim(it.Geom.Cell, d.Other())
	gsum := float32(0)
	for i := range math32.PointDim(ct.Shape, d) {
		gsum += ct.Cell(d, i, other).Grow.Dim(d)
	}
	if d == math32.Y && ct.Style.PackRows {
		gsum = 0
	}
	sum := ct.Gap.Dim(d) * float32(span-1)
	for i := range span {
		cd := ct.Cell(d, start+i, other)
		sum += cd.Size.Dim(d)
		if gsum > 0 && extra > 0 {
			sum += math32.Round(extra * cd.Grow.Dim(d) / gsum)
		}
	}
	return sum
}

// withinWidth returns the width of the content of the container if it is a
// column (block is true) or a wrapped row, within which each of its items
// is allocated at most that width (see [Item.narrowTo]), so that its
// content (such as text) can wrap in it, or -1 otherwise.
func (ct *Container) withinWidth() (width float32, block bool) {
	s := ct.Style
	if s.Display != styles.Flex {
		return -1, false
	}
	if s.Direction == styles.Column && !s.Wrap {
		return ct.Geom.Size.Alloc.Content.X - ct.Geom.Size.InnerSpace.X, true
	}
	if s.Direction == styles.Row && s.Wrap {
		return ct.Geom.Size.Alloc.Content.X, false
	}
	return -1, false
}

// narrowTo returns the given allocated width of the item, narrowed
// to the given width if that is less. In a column (block is true), a frame
// with children is narrowed to the width, as a block is in CSS, so that its
// content then overflows it, while other items are not narrowed below
// their min-content width, which keeps the words of text whole (the shaper
// would otherwise break them). The items of a wrapped row (block is false)
// are not narrowed below their min-content width, as flex items in CSS.
func (it *Item) narrowTo(alloc, width float32, block bool) float32 {
	if alloc <= width {
		return alloc
	}
	minw := it.Geom.Size.MinWidth
	if it.Style.Min.X.IsContent() { // not narrowed: it overflows
		return max(alloc, minw)
	}
	if block && it.HasChildren && it.IsFrame {
		return width
	}
	return max(width, min(alloc, minw))
}

// ShrinkColumnHeights shrinks the heights allocated to the items of a
// flex column that has a maximum height (as a max-height in CSS) whose
// items are higher than it: those that scroll or clip their content
// (whose minimum height is not that of their content, as in CSS) shrink in
// proportion to their heights, down to their Min, so that the others fit
// (as the content of the cookie dialog of reddit.com, which scrolls above
// its buttons, which were below the dialog).
func (ct *Container) ShrinkColumnHeights() {
	s := ct.Style
	if s.Display != styles.Flex || s.Direction != styles.Column || s.Wrap || s.Max.Y.Dots <= 0 {
		return
	}
	sz := &ct.Geom.Size
	avail := sz.Alloc.Content.Y - sz.InnerSpace.Y
	used := float32(0)
	var shrinks []*Item
	for i := range ct.Items {
		it := &ct.Items[i]
		h := it.Geom.Size.Alloc.Total.Y
		used += h
		if it.Style.Overflow.Y != styles.OverflowVisible && h > it.Style.Min.Y.Dots {
			shrinks = append(shrinks, it)
		}
	}
	deficit := used - avail
	for range 4 { // (those at their Min do not shrink more)
		if deficit <= 0.5 || len(shrinks) == 0 {
			return
		}
		total := float32(0)
		for _, it := range shrinks {
			total += it.Geom.Size.Alloc.Total.Y
		}
		if total <= 0 {
			return
		}
		var left []*Item
		for _, it := range shrinks {
			isz := &it.Geom.Size
			h := isz.Alloc.Total.Y
			nh := max(h-deficit*h/total, it.Style.Min.Y.Dots)
			isz.Alloc.Total.Y = nh
			isz.SetContentFromTotal(&isz.Alloc)
			if isz.Actual.Total.Y > nh { // (it scrolls or clips the rest)
				isz.Actual.Total.Y = nh
				isz.SetContentFromTotal(&isz.Actual)
			}
			// (its content size, which its final size fits, up to this; it
			// is that of its styles again at the next layout, in SizeUp)
			isz.Max.Y = isz.Alloc.Content.Y
			deficit -= h - nh
			if nh > it.Style.Min.Y.Dots {
				left = append(left, it)
			}
		}
		shrinks = left
	}
}

// SetGrowExtra sets the GrowExtra of the container, for growing its items
// within its own space, before [Container.GrowItems].
func (ct *Container) SetGrowExtra() {
	ct.GrowExtra = ct.childSpace().Sub(ct.FlowSize())
}

// FlowSize returns the Internal size of the content of the container
// without the part of it that is only there to contain its absolute
// widgets ([State.AbsoluteExtra]): the items grow into the rest of its
// allocation, as absolute elements take no space in CSS. (An item with a
// minimum width of 0 was narrower than the page by the width of an
// absolute element that was wider than it, such as a list of links to
// skip to the parts of the page.)
func (ct *Container) FlowSize() math32.Vector2 {
	return ct.Geom.Size.Internal.Sub(ct.AbsoluteExtra)
}

// childSpace returns the content size that the container allocates to its
// children: its allocation in the dimensions in which it grows, and
// otherwise its actual size, which is all that it takes up even when it
// is allocated more (for example, as the width of the column that it is
// in), so that its children only grow within it.
func (ct *Container) childSpace() math32.Vector2 {
	sz := &ct.Geom.Size
	csz := sz.Alloc.Content
	if ct.Root || ct.ContentSizing {
		return csz
	}
	for d := math32.X; d <= math32.Y; d++ {
		grows := ct.Style.Grow.Dim(d) > 0 || (d == math32.X && ct.Style.GrowWrap)
		if !grows && ct.Style.Overflow.Dim(d) < styles.OverflowAuto {
			csz.SetDim(d, min(csz.Dim(d), sz.Actual.Content.Dim(d)))
		}
	}
	return csz
}

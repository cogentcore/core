// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"
	"slices"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// This file has the positions of the items of a container in its content,
// by the alignment settings of its style and theirs.

// PositionItems sets the positions of the items relative to the content of
// the container, from its final size and those that it allocated to them.
func (ct *Container) PositionItems() {
	switch {
	case ct.Style.Display == styles.Grid && ct.rowSpans:
		ct.positionGrid()
	case ct.Style.Display == styles.Flex && ct.Style.Direction == styles.Column:
		ct.positionColumns()
	default:
		ct.positionRows()
	}
}

// alignSize returns the size that the item is aligned within:
// its allocation, or the slot that its Max size limited it within.
func (it *Item) alignSize() math32.Vector2 {
	sz := &it.Geom.Size
	return sz.Alloc.Total.Max(sz.slot)
}

// Align positions the item at the given position, aligned within its
// allocation by its style and that of its container, whose main axis is
// given. On the cross axis, it is aligned within the given size (that of
// its line), if that is larger.
func (it *Item) Align(cs *styles.Style, ma math32.Dims, pos math32.Vector2, cross float32) {
	ca := ma.Other()
	size := it.Geom.Size.Actual.Total
	within := it.alignSize()
	within.SetDim(ca, max(within.Dim(ca), cross))
	justify := styles.ItemAlign(cs.Justify.Items, it.Style.Justify.Self)
	align := styles.ItemAlign(cs.Align.Items, it.Style.Align.Self)
	pos.SetDim(ma, pos.Dim(ma)+styles.AlignPos(justify, size.Dim(ma), within.Dim(ma)))
	pos.SetDim(ca, pos.Dim(ca)+styles.AlignPos(align, size.Dim(ca), within.Dim(ca)))
	it.Geom.RelPos = pos
}

// align calls [Item.Align] for the given item, tracing its position.
func (ct *Container) align(it *Item, ma math32.Dims, pos math32.Vector2, cross float32) {
	it.Align(ct.Style, ma, pos, cross)
	if ct.Trace {
		fmt.Println(ct.Label, "item:", it.Index, "Position within Main:", ma, it.Geom.RelPos)
	}
}

// AlignsBaseline returns whether the item is aligned on its baseline in the
// container.
func (ct *Container) AlignsBaseline(it *Item) bool {
	return styles.ItemAlign(ct.Style.Align.Items, it.Style.Align.Self) == styles.Baseline
}

// positionGrid positions the items of a grid that has items that
// span rows, at the positions of their columns and rows, which are as wide
// and high as the widest and highest of their items that do not span.
func (ct *Container) positionGrid() {
	sz := &ct.Geom.Size
	widths := ct.columnAllocs()
	heights := make([]float32, ct.Shape.Y)
	for i := range ct.Items {
		it := &ct.Items[i]
		if r := it.Geom.Cell.Y; ct.rowSpan(it) == 1 && r < len(heights) {
			heights[r] = max(heights[r], it.Geom.Size.Alloc.Total.Y)
		}
	}
	// the columns that items span are widened evenly to fit them (as for
	// the sizes of the cells), as when all of the items span columns (as
	// the stories of npr.org, of 8 and 4 of 12 columns)
	for i := range ct.Items {
		it := &ct.Items[i]
		sp := columnSpan{col: it.Geom.Cell.X, span: ct.colSpan(it)}
		if sp.span > 1 && sp.col+sp.span <= len(widths) {
			sp.widen(widths, ct.Gap.X, it.Geom.Size.Alloc.Total.X)
		}
	}
	// and the rows that items span are heightened to fit them, as when a
	// row has no items but those that span it
	for i := range ct.Items {
		it := &ct.Items[i]
		r, span := it.Geom.Cell.Y, ct.rowSpan(it)
		if span > 1 && r+span <= len(heights) {
			ct.fitRowSpan(heights[r:r+span], it.Geom.Size.Alloc.Total.Y)
		}
	}
	start := math32.Vec2(
		styles.AlignPos(ct.Style.Justify.Content, sz.Internal.X, sz.Actual.Content.X),
		styles.AlignPos(ct.Style.Align.Content, sz.Internal.Y, sz.Actual.Content.Y))
	xs, ys := starts(widths, ct.Gap.X), starts(heights, ct.Gap.Y)
	for i := range ct.Items {
		it := &ct.Items[i]
		c := it.Geom.Cell
		pos := start.Add(math32.Vec2(xs[min(c.X, len(xs)-1)], ys[min(c.Y, len(ys)-1)]))
		ct.align(it, math32.X, pos, 0)
	}
}

// columnAllocs returns the widths of the columns of a grid: the largest that
// is allocated to the items in each that do not span columns.
func (ct *Container) columnAllocs() []float32 {
	widths := make([]float32, ct.Shape.X)
	for i := range ct.Items {
		it := &ct.Items[i]
		if c := it.Geom.Cell.X; c < len(widths) && ct.colSpan(it) == 1 {
			widths[c] = max(widths[c], it.Geom.Size.Alloc.Total.X)
		}
	}
	return widths
}

// starts returns the start of each of the given sizes, one after the other
// with the given gap between them.
func starts(sizes []float32, gap float32) []float32 {
	st := make([]float32, len(sizes))
	for i := 1; i < len(sizes); i++ {
		st[i] = st[i-1] + sizes[i-1] + gap
	}
	return st
}

// fixedSingleLine returns whether the container is a row of one line (of the
// given number of lines) whose height is fixed, so that its items that are
// higher are aligned in it as they overflow it: its overflow is hidden in
// the layout but not clipped (as a box of a fixed height in CSS).
func (ct *Container) fixedSingleLine(lines int) bool {
	s := ct.Style
	return lines <= 1 && s.Overflow.Y == styles.OverflowHidden && s.NoClip && s.Max.Y.Dots > 0
}

// positionRows positions the items in rows: those of a flex row, on one
// line or wrapped, or those of a grid.
func (ct *Container) positionRows() {
	sz := &ct.Geom.Size
	gap := ct.Gap
	if ct.TraceDetail {
		fmt.Println(ct.Label, "positionRows, actual:", sz.Actual.Content, "internal:", sz.Internal)
	}
	spaces := ct.lineSpaces(math32.X, sz.Actual.Content.X)
	crosses := ct.lineCrosses(math32.X)
	baselines := ct.lineBaselines()
	// the items of a grid are at the positions of their columns, which an
	// item narrower than its column (as one with a max width) does not move
	var widths []float32
	if ct.Style.Display == styles.Grid && ct.Shape.X > 0 {
		widths = ct.columnAllocs()
	}
	start := math32.Vec2(
		styles.AlignPos(ct.Style.Justify.Content, sz.Internal.X, sz.Actual.Content.X),
		styles.AlignPos(ct.Style.Align.Content, max(sz.Internal.Y, linesSize(crosses, gap.Y)), sz.Actual.Content.Y))
	autos := ct.autoMargins(math32.X, sz.Actual.Content.X)
	if autos != nil { // which take the space of their lines
		start.X, spaces = 0, nil
	}
	pos := start
	var last math32.Vector2 // the size allocated to the last item
	line := 0
	for i := range ct.Items {
		it := &ct.Items[i]
		col := it.Geom.Cell.X
		if col == 0 && i > 0 {
			// the next line is after the height of this one, not of its
			// last item (as the actions beside a title of two lines in
			// the page headers of github.com, which the line under it
			// overlapped)
			pos.X = start.X
			pos.Y += max(last.Y, crosses[min(line, len(crosses)-1)]) + gap.Y
			line++
		}
		if line < len(spaces) {
			pos.X += spaces[line].before(col)
		}
		if autos != nil {
			pos.X += autos[i]
		}
		cross := crosses[min(line, len(crosses)-1)]
		ct.align(it, math32.X, pos, cross)
		h := it.Geom.Size.Actual.Total.Y
		if ct.fixedSingleLine(len(crosses)) {
			// an item higher than a row of a fixed height (its overflow is
			// hidden in the layout, but not clipped) is aligned in the row,
			// out of it, as in CSS (as the edition bar of nytimes.com, of a
			// height of 0, with its content at its end, above it)
			if extra := sz.Actual.Content.Y - h; extra < 0 {
				f := styles.AlignFactor(styles.ItemAlign(ct.Style.Align.Items, it.Style.Align.Self))
				it.Geom.RelPos.Y = pos.Y + math32.Floor(f*extra)
			}
		}
		if baselines != nil && ct.AlignsBaseline(it) {
			// the baselines of the items of the line with text are at the
			// same place, within the line; the others are at its end
			off := cross - h
			if it.HasBaseline {
				off = min(cross-baselines[min(line, len(baselines)-1)]-it.Baseline, off)
			}
			it.Geom.RelPos.Y = pos.Y + math32.Floor(max(off, 0))
		}
		if m := &it.Style.Margin; ct.Style.Display == styles.Flex && (m.Top.IsAuto() || m.Bottom.IsAuto()) {
			// its auto margins take the space of its line, which is all
			// of that of a row that does not wrap
			space := cross - h
			if len(crosses) == 1 {
				space = sz.Actual.Content.Y - start.Y - h
			}
			f := float32(1)
			if !m.Top.IsAuto() {
				f = 0
			} else if m.Bottom.IsAuto() {
				f = 0.5
			}
			it.Geom.RelPos.Y = pos.Y + math32.Floor(f*max(space, 0))
		}
		last = it.Geom.Size.Alloc.Total
		width := last.X
		if autos != nil {
			width = it.Geom.Size.Actual.Total.X
		}
		if col < len(widths) && ct.colSpan(it) == 1 {
			width = max(width, widths[col])
		}
		pos.X += width + gap.X
	}
}

// positionColumns positions the items in columns: those of a flex column,
// on one line or wrapped.
func (ct *Container) positionColumns() {
	sz := &ct.Geom.Size
	gap := ct.Gap
	if ct.TraceDetail {
		fmt.Println(ct.Label, "positionColumns, actual:", sz.Actual.Content, "internal:", sz.Internal)
	}
	spaces := ct.lineSpaces(math32.Y, sz.Actual.Content.Y)
	crosses := ct.lineCrosses(math32.Y)
	start := math32.Vec2(
		styles.AlignPos(ct.Style.Align.Content, max(sz.Internal.X, linesSize(crosses, gap.X)), sz.Actual.Content.X),
		styles.AlignPos(ct.Style.Justify.Content, sz.Internal.Y, sz.Actual.Content.Y))
	autos := ct.autoMargins(math32.Y, sz.Actual.Content.Y)
	if autos != nil { // which take the space of their lines
		start.Y, spaces = 0, nil
	}
	pos := start
	var last math32.Vector2 // the size allocated to the last item
	line := 0
	for i := range ct.Items {
		it := &ct.Items[i]
		row := it.Geom.Cell.Y
		if row == 0 && i > 0 {
			pos.Y = start.Y
			pos.X += last.X + gap.X
			line++
		}
		if line < len(spaces) {
			pos.Y += spaces[line].before(row)
		}
		if autos != nil {
			pos.Y += autos[i]
		}
		ct.align(it, math32.Y, pos, crosses[min(line, len(crosses)-1)])
		last = it.Geom.Size.Alloc.Total
		height := last.Y
		if autos != nil {
			height = it.Geom.Size.Actual.Total.Y
		}
		pos.Y += height + gap.Y
	}
}

// lineCrosses returns, for each line of the items along the given main
// axis, its size on the cross axis: the largest allocation of its items,
// within which they are aligned on the cross axis (as an item that is
// centered in a column next to one that grows to its width). A column
// of one line (see [Container.singleLineColumn]) is at least as wide as its
// content (as a table that is centered in a column by itself, as with
// align="center" in HTML). It has one line if there are no items.
// The sizes are only valid until the next call.
func (ct *Container) lineCrosses(ma math32.Dims) []float32 {
	ca := ma.Other()
	crosses := append(ct.crosses[:0], 0)
	for i := range ct.Items {
		it := &ct.Items[i]
		if math32.PointDim(it.Geom.Cell, ma) == 0 && i > 0 {
			crosses = append(crosses, 0)
		}
		ln := len(crosses) - 1
		// the size it is aligned in (see [Item.alignSize]), as its
		// slot, which can be wider than its allocation (as a table of
		// 600px centered in a cell), so that it is not offset twice: as
		// a line (by Align.Content) and in its line (by Align.Items)
		crosses[ln] = max(crosses[ln], it.alignSize().Dim(ca))
	}
	if ma == math32.Y && len(crosses) == 1 && ct.singleLineColumn() {
		crosses[0] = max(crosses[0], ct.Geom.Size.Actual.Content.Dim(ca))
	}
	ct.crosses = crosses
	return crosses
}

// linesSize returns the total size of lines of the given sizes on the
// cross axis (see [Container.lineCrosses]), with the given gap between them,
// which the lines are aligned as a group by (with Align.Content): their
// items may have grown wider than the internal size of the container (as a
// line of text before a table, both centered in a column, which the text
// made as wide as the column, and the table was off to its end).
func linesSize(crosses []float32, gap float32) float32 {
	var sz float32
	for i, c := range crosses {
		if i > 0 {
			sz += gap
		}
		sz += c
	}
	return sz
}

// singleLineColumn returns whether the container is a column of one line, a
// flex one that does not wrap, whose line is the width of its content, in
// which its items are aligned (see [Container.lineCrosses]), as in CSS. Its
// Align.Content must be Start: otherwise it places its items as a group,
// of the width of the widest, in which they are aligned.
func (ct *Container) singleLineColumn() bool {
	s := ct.Style
	return s.Direction == styles.Column && !s.Wrap && s.Display == styles.Flex &&
		(s.Align.Content == styles.Start || s.Align.Content == styles.Auto)
}

// lineBaselines returns, for each line of the items of the container in
// a row, the largest distance from the baselines of its items that are
// aligned on their baselines (see [styles.Baseline]) and have text to
// their bottoms: they are aligned on a baseline that far from the end of
// the line (and the items without text are at the end of the line, as
// with [styles.End]). It returns nil if no items are aligned on their
// baselines.
func (ct *Container) lineBaselines() []float32 {
	var bases []float32
	any := false
	for i := range ct.Items {
		it := &ct.Items[i]
		if it.Geom.Cell.X == 0 || i == 0 {
			bases = append(bases, 0)
		}
		if !ct.AlignsBaseline(it) {
			continue
		}
		any = true
		if it.HasBaseline {
			ln := len(bases) - 1
			bases[ln] = max(bases[ln], it.Geom.Size.Actual.Total.Y-it.Baseline)
		}
	}
	if !any {
		return nil
	}
	return bases
}

// lineSpace is the extra space in a line of items whose content is
// distributed in it.
type lineSpace struct {
	// start is the space before the first item, and between that between
	// the items.
	start, between float32
}

// before returns the space before the item at the given index in the line.
func (ls lineSpace) before(index int) float32 {
	if index == 0 {
		return ls.start
	}
	return ls.between
}

// lineSpaces returns, for each line of the items along the given main
// axis, the space before the first item and between the items
// for the distributed [styles.Style.Justify] Content values (SpaceBetween,
// SpaceAround, SpaceEvenly) of the container, given its content size along
// the axis. It returns nil for the other values, which position all of
// the items as a block.
func (ct *Container) lineSpaces(ma math32.Dims, size float32) []lineSpace {
	jc := ct.Style.Justify.Content
	if !distributed(jc) {
		return nil
	}
	gap := ct.Gap.Dim(ma)
	var sizes []float32
	var counts []int
	for i := range ct.Items {
		it := &ct.Items[i]
		if math32.PointDim(it.Geom.Cell, ma) == 0 || len(sizes) == 0 {
			sizes = append(sizes, 0)
			counts = append(counts, 0)
		}
		ln := len(sizes) - 1
		if counts[ln] > 0 {
			sizes[ln] += gap
		}
		sizes[ln] += it.Geom.Size.Alloc.Total.Dim(ma)
		counts[ln]++
	}
	spaces := make([]lineSpace, len(sizes))
	for ln, sz := range sizes {
		extra := size - sz
		n := float32(counts[ln])
		if extra <= 0 || n == 0 {
			continue
		}
		ls := &spaces[ln]
		switch jc {
		case styles.SpaceBetween:
			if n > 1 {
				ls.between = extra / (n - 1)
			}
		case styles.SpaceAround:
			ls.between = extra / n
			ls.start = ls.between / 2
		case styles.SpaceEvenly:
			ls.between = extra / (n + 1)
			ls.start = ls.between
		}
	}
	return spaces
}

// autoMargins returns, for each item of a flex container, the space before
// it along the given main axis from the margins of the items that are
// [units.Auto], which share the extra space of their line equally, given the
// content size of the container along the axis: as in CSS, for an item that
// is pushed to the end of a toolbar, with those after it, by its left margin.
// It returns nil if there are none.
func (ct *Container) autoMargins(ma math32.Dims, size float32) []float32 {
	if ct.Style.Display != styles.Flex {
		return nil
	}
	// whether the margins before and after the item are auto
	auto := func(it *Item) (before, after bool) {
		if m := &it.Style.Margin; ma == math32.X {
			return m.Left.IsAuto(), m.Right.IsAuto()
		} else {
			return m.Top.IsAuto(), m.Bottom.IsAuto()
		}
	}
	if !slices.ContainsFunc(ct.Items, func(it Item) bool {
		before, after := auto(&it)
		return before || after
	}) {
		return nil
	}
	spaces := make([]float32, len(ct.Items))
	for start := 0; start < len(ct.Items); {
		end := start
		n, used := 0, float32(0)
		for ; end < len(ct.Items) && (end == start || math32.PointDim(ct.Items[end].Geom.Cell, ma) != 0); end++ {
			it := &ct.Items[end]
			used += it.Geom.Size.Actual.Total.Dim(ma)
			if end > start {
				used += ct.Gap.Dim(ma)
			}
			before, after := auto(it)
			if before {
				n++
			}
			if after {
				n++
			}
		}
		if extra := size - used; n > 0 && extra > 0 {
			for i := start; i < end; i++ {
				before, after := auto(&ct.Items[i])
				if before {
					spaces[i] += extra / float32(n)
				}
				if after && i+1 < end {
					spaces[i+1] += extra / float32(n)
				}
			}
		}
		start = end
	}
	return spaces
}

// distributed returns whether the given Justify Content value distributes
// the items of a line in the extra space of it.
func distributed(jc styles.Aligns) bool {
	return jc == styles.SpaceBetween || jc == styles.SpaceAround || jc == styles.SpaceEvenly
}

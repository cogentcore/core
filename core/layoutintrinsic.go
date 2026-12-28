// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
)

// This file has the intrinsic widths of the layout, as in CSS: the
// min-content width ([GeomSize.MinWidth]) and the max-content (preferred)
// width ([GeomSize.PrefWidth]) of each widget, computed in SizeUp. Widths
// are intrinsic and heights follow: a widget starts at its preferred width,
// within the width allocated to it, is narrowed toward its minimum only
// when there is too little width, and its height is that of its content
// at the width that it is finally given.

// sizeUpIntrinsicFrame sets the intrinsic widths of the frame from those
// of its children, as they combine for its layout: a row sums them, a
// column takes the largest, a wrapped row takes the largest minimum and
// the sum of the preferred widths, and a grid does each per column.
func (fr *Frame) sizeUpIntrinsicFrame() {
	minw, prefw := fr.childrenIntrinsicWidths()
	fr.layout.MinContent = minw
	sz := &fr.Geom.Size
	if fr.Styles.Overflow.X >= styles.OverflowAuto {
		minw = 0 // its content scrolls
	}
	if fr.sizeAsEmpty(math32.X) { // as if it had no content
		minw, prefw = 0, 0
	}
	if fr.Styles.Min.X.IsContent() {
		// as wide as its content on one line, which it is not narrowed from
		minw = prefw
		sz.Actual.Content.X = max(sz.Actual.Content.X, math32.Ceil(prefw))
		sz.SetTotalFromContent(&sz.Actual)
	}
	if fr.onlyFloats() && !fr.sizeAsEmpty(math32.X) {
		// the floats are its content, of which its width is (as the buttons
		// of the bar of google.com, floats in boxes in a row, which were
		// as wide as nothing)
		w := math32.Ceil(prefw)
		if sz.Max.X > 0 {
			w = min(w, sz.Max.X)
		}
		if w > sz.Actual.Content.X {
			sz.Actual.Content.X = w
			sz.SetTotalFromContent(&sz.Actual)
		}
	}
	if fr.Styles.Max.X.IsContent() && sz.Max.X > 0 && minw > sz.Max.X {
		// as wide as its content needs to be (as a table in CSS)
		sz.Max.X = math32.Ceil(minw)
		sz.Actual.Content.X = max(sz.Actual.Content.X, sz.Max.X)
		sz.SetTotalFromContent(&sz.Actual)
	}
	sz.SetIntrinsicWidths(minw, prefw)
}

// childrenIntrinsicWidths returns the min-content and max-content widths
// of the content of the frame, from its children in the flow of its layout.
func (fr *Frame) childrenIntrinsicWidths() (minw, prefw float32) {
	s := &fr.Styles
	gap := fr.layout.Gap.X
	switch {
	case s.Display == styles.Stacked:
		if kwb := fr.StackTopWidget(); kwb != nil {
			return kwb.Geom.Size.MinWidth, kwb.Geom.Size.PrefWidth
		}
		return 0, 0
	case s.AutoColumns(): // one column at its narrowest
		fr.setLayoutItems()
		_, prefw = fr.layout.GridIntrinsicWidths()
		minw = s.ColumnMin.Dots
		fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			minw = max(minw, cwb.Geom.Size.MinWidth)
			return tree.Continue
		})
		return minw, prefw
	case s.Display == styles.Grid:
		fr.setLayoutItems()
		return fr.layout.GridIntrinsicWidths()
	case s.Display != styles.Flex:
		w := fr.Geom.Size.Actual.Content.X
		return w, w
	}
	row := s.Direction == styles.Row
	n := 0
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		ksz := &cwb.Geom.Size
		switch {
		case row && !s.Wrap:
			minw += ksz.MinWidth
			prefw += ksz.PrefWidth
		case row: // wrapped: one item per line at its narrowest
			minw = max(minw, ksz.MinWidth)
			prefw += ksz.PrefWidth
		default:
			minw = max(minw, ksz.MinWidth)
			prefw = max(prefw, ksz.PrefWidth)
		}
		n++
		return tree.Continue
	})
	if row && n > 1 {
		prefw += float32(n-1) * gap
		if !s.Wrap {
			minw += float32(n-1) * gap
		}
	}
	if fl := fr.layout.Floats; fl != nil {
		minw = max(minw, fl.Size.X)
		prefw = max(prefw, fl.Size.X)
	}
	if fr.onlyFloats() {
		// A column that only has floats is as wide as the widest one at
		// least, and has them side by side when there is room for all of
		// them (as in CSS, in which the max-content width of a block has
		// its floats on one line), as for a float of floats.
		var fmin, fpref float32
		fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			if cwb.isFloat() {
				fmin = max(fmin, cwb.Geom.Size.MinWidth)
				fpref += cwb.Geom.Size.PrefWidth
			}
			return tree.Continue
		})
		minw = max(minw, fmin)
		prefw = max(prefw, fpref)
	}
	return minw, prefw
}

// narrowTo returns the given allocated width of the given child, narrowed
// to the given width if that is less. In a column (block is true), a frame
// with children is narrowed to the width, as a block is in CSS, so that its
// content then overflows it, while other widgets are not narrowed below
// their min-content width, which keeps the words of text whole (the shaper
// would otherwise break them). The items of a wrapped row (block is false)
// are not narrowed below their min-content width, as flex items in CSS.
func narrowTo(cwb *WidgetBase, alloc, width float32, block bool) float32 {
	if alloc <= width {
		return alloc
	}
	if cwb.Styles.Min.X.IsContent() { // not narrowed: it overflows
		return max(alloc, cwb.Geom.Size.MinWidth)
	}
	if block && cwb.HasChildren() {
		if _, ok := cwb.This.(Layouter); ok {
			return width
		}
	}
	return max(width, min(alloc, cwb.Geom.Size.MinWidth))
}

// overflowWidth returns the width of the content of the frame that it
// would overflow in, for deciding whether it needs to scroll in width:
// in the first SizeDown iteration, the children still have their
// preferred widths from SizeUp, which they are narrowed from to fit, so
// the frame only overflows its min-content width, plus any content that
// overflows its children visibly beyond their Max (see [Frame.sizeOverflow]);
// afterward, it is the actual width of its content, as given.
func (fr *Frame) overflowWidth(iter int, maxSize float32) float32 {
	if iter > 0 || !fr.HasChildren() {
		return maxSize
	}
	excess := max(fr.layout.Overflow.X-fr.Geom.Size.Internal.X, 0)
	return min(maxSize, fr.layout.MinContent+excess)
}

// sizeOverflow sets the overflow size of the content of the frame
// ([layout.State.Overflow]), and its own extent ([GeomSize.Extent]), from the
// visible overflow of its children: the content that overflows a child
// (which is beyond its Actual size, as for a frame with a Max narrower
// than its content) is still shown, and the frame that scrolls around it
// scrolls over it, as for the scrollable overflow of CSS. The overflow is
// the content size plus the largest overflow of a child, in each
// dimension. A frame that clips its content (not visible overflow) has no
// overflow of its own beyond its size, and the content of a frame only
// overflows it beyond a Max, as its actual size otherwise fits it (the
// content size of wrapped layouts can be ahead of their actual size).
// The overflow of a child only counts beyond the room that it has in the
// content of the frame (see [Frame.overflowRoom]).
func (fr *Frame) sizeOverflow() {
	sz := &fr.Geom.Size
	var excess math32.Vector2
	room := fr.overflowRoom()
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		ksz := &cwb.Geom.Size
		over := ksz.Extent.Sub(ksz.Actual.Total)
		if r := room(cwb); over.X > 0 || over.Y > 0 {
			over = over.Sub(r)
		}
		excess.SetMax(over)
		return tree.Continue
	})
	// the room of the children is in its actual content, which can be
	// larger than the size of its content, as for a frame that scrolls
	// taller than its content, which then scrolled short of an overflowing child
	fr.layout.Overflow = sz.Internal.Max(sz.Actual.Content).Add(excess)
	// its absolute widgets overflow it (see [Frame.addOutOfFlowExtent])
	fr.layout.Overflow.SetMax(fr.layout.OutOfFlowExtent)
	sz.Extent = sz.Actual.Total
	for d := math32.X; d <= math32.Y; d++ {
		// Its own content only overflows it beyond a Max (otherwise its
		// actual size fits its content), while that of its children
		// overflows it in any case.
		ov := sz.Actual.Content.Dim(d) + excess.Dim(d)
		if sz.Max.Dim(d) > 0 {
			ov = max(ov, fr.layout.Overflow.Dim(d))
		}
		ov = max(ov, fr.layout.OutOfFlowExtent.Dim(d)) // they overflow it in any case
		if fr.Styles.Overflow.Dim(d) != styles.OverflowVisible {
			continue
		}
		sz.Extent.SetDim(d, max(sz.Extent.Dim(d), ov+sz.Space.Dim(d)))
	}
}

// overflowRoom returns a function that returns the room that each child
// of the frame, called in order, has after it in the content of the frame,
// in each dimension, which content that overflows the child visibly can
// take without overflowing the frame. In a flex layout on one line, the
// position of a child along its axis follows from the sizes of the
// children before it, and that across it from its alignment. For a grid,
// wrapped lines, and distributed justification, the positions are not known
// when it is sized, so there is no room.
func (fr *Frame) overflowRoom() func(cwb *WidgetBase) math32.Vector2 {
	sz := &fr.Geom.Size
	jc := fr.Styles.Justify.Content
	if fr.Styles.Display != styles.Flex || fr.Styles.Wrap ||
		jc == styles.SpaceBetween || jc == styles.SpaceAround || jc == styles.SpaceEvenly {
		return func(cwb *WidgetBase) math32.Vector2 { return math32.Vector2{} }
	}
	content := sz.Actual.Content
	ma := fr.Styles.Direction.Dim()
	ca := ma.Other()
	gap := fr.layout.Gap.Dim(ma)
	pos := styles.AlignPos(jc, sz.Internal.Dim(ma), content.Dim(ma))
	return func(cwb *WidgetBase) math32.Vector2 {
		size := cwb.Geom.Size.Actual.Total
		var room math32.Vector2
		room.SetDim(ma, max(content.Dim(ma)-pos-size.Dim(ma), 0))
		align := styles.ItemAlign(fr.Styles.Align.Items, cwb.Styles.Align.Self)
		cpos := styles.AlignPos(align, size.Dim(ca), content.Dim(ca))
		room.SetDim(ca, max(content.Dim(ca)-cpos-size.Dim(ca), 0))
		pos += size.Dim(ma) + gap
		return room
	}
}

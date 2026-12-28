// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// IntrinsicWidths returns the min-content and max-content widths of the
// content of a flex or grid container, from those of its items, as they
// combine for its layout: a row sums them, a column takes the largest, a
// wrapped row takes the largest minimum and the sum of the preferred widths,
// and a grid does each per column.
func (ct *Container) IntrinsicWidths() (minw, prefw float32) {
	s := ct.Style
	switch {
	case s.AutoColumns(): // one column at its narrowest
		_, prefw = ct.gridIntrinsicWidths()
		minw = s.ColumnMin.Dots
		for i := range ct.Items {
			minw = max(minw, ct.Items[i].Geom.Size.MinWidth)
		}
		return minw, prefw
	case s.Display == styles.Grid:
		return ct.gridIntrinsicWidths()
	case s.Display != styles.Flex:
		w := ct.Geom.Size.Actual.Content.X
		return w, w
	}
	row := s.Direction == styles.Row
	for i := range ct.Items {
		isz := &ct.Items[i].Geom.Size
		if row && !s.Wrap {
			minw += isz.MinWidth
		} else { // (wrapped: one item per line at its narrowest)
			minw = max(minw, isz.MinWidth)
		}
		if row {
			prefw += isz.PrefWidth
		} else {
			prefw = max(prefw, isz.PrefWidth)
		}
	}
	if n := len(ct.Items); row && n > 1 {
		gaps := float32(n-1) * ct.Gap.X
		prefw += gaps
		if !s.Wrap {
			minw += gaps
		}
	}
	if fl := ct.Floats; fl != nil {
		minw = max(minw, fl.Size.X)
		prefw = max(prefw, fl.Size.X)
	}
	return minw, prefw
}

// SizeOverflow sets the Overflow size of the content of the container,
// and the extent of its own size, from the
// visible overflow of its items: the content that overflows an item
// (which is beyond its Actual size, as for a frame with a Max narrower
// than its content) is still shown, and the container that scrolls around it
// scrolls over it, as for the scrollable overflow of CSS. The overflow is
// the content size plus the largest overflow of an item, in each
// dimension. A container that clips its content (not visible overflow) has no
// overflow of its own beyond its size, and the content of a container only
// overflows it beyond a Max, as its actual size otherwise fits it (the
// content size of wrapped layouts can be ahead of their actual size).
// The overflow of an item only counts beyond the room that it has in the
// content of the container (see [Container.itemsExcess]).
func (ct *Container) SizeOverflow() {
	sz := &ct.Geom.Size
	excess := ct.itemsExcess()
	// the room of the items is in its actual content, which can be
	// larger than the size of its content, as for a frame that scrolls
	// taller than its content, which then scrolled short of an overflowing item
	ct.Overflow = sz.Internal.Max(sz.Actual.Content).Add(excess)
	// its absolute widgets overflow it
	ct.Overflow.SetMax(ct.OutOfFlowExtent)
	sz.extent = sz.Actual.Total
	for d := math32.X; d <= math32.Y; d++ {
		if ct.Style.Overflow.Dim(d) != styles.OverflowVisible {
			continue
		}
		// Its own content only overflows it beyond a Max (otherwise its
		// actual size fits its content), while that of its items
		// overflows it in any case.
		ov := sz.Actual.Content.Dim(d) + excess.Dim(d)
		if sz.Max.Dim(d) > 0 {
			ov = max(ov, ct.Overflow.Dim(d))
		}
		ov = max(ov, ct.OutOfFlowExtent.Dim(d)) // they overflow it in any case
		sz.extent.SetDim(d, max(sz.extent.Dim(d), ov+sz.Space.Dim(d)))
	}
}

// itemsExcess returns the largest size, in each dimension, by which content
// that overflows an item visibly is beyond the room that the item has after
// it in the content of the container, which that content can take without
// overflowing the container. In a flex layout on one line, the
// position of an item along its axis follows from the sizes of the
// items before it, and that across it from its alignment. For a grid,
// wrapped lines, and distributed justification, the positions are not known
// when it is sized, so there is no room.
func (ct *Container) itemsExcess() math32.Vector2 {
	sz := &ct.Geom.Size
	s := ct.Style
	hasRoom := s.Display == styles.Flex && !s.Wrap && !distributed(s.Justify.Content)
	content := sz.Actual.Content
	ma := s.Direction.Dim()
	ca := ma.Other()
	gap := ct.Gap.Dim(ma)
	pos := styles.AlignPos(s.Justify.Content, sz.Internal.Dim(ma), content.Dim(ma))
	var excess math32.Vector2
	for i := range ct.Items {
		it := &ct.Items[i]
		size := it.Geom.Size.Actual.Total
		over := it.Geom.Size.extent.Sub(size)
		if hasRoom && (over.X > 0 || over.Y > 0) {
			var room math32.Vector2
			room.SetDim(ma, max(content.Dim(ma)-pos-size.Dim(ma), 0))
			cpos := styles.AlignPos(styles.ItemAlign(s.Align.Items, it.Style.Align.Self), size.Dim(ca), content.Dim(ca))
			room.SetDim(ca, max(content.Dim(ca)-cpos-size.Dim(ca), 0))
			over = over.Sub(room)
		}
		excess.SetMax(over)
		pos += size.Dim(ma) + gap
	}
	return excess
}

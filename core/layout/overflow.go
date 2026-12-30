// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// FitContent sets Internal and Actual.Content size to fit given
// new content size, depending on the Styles Overflow: Auto and Scroll types do NOT
// expand Actual and remain at their current styled actual values,
// absorbing the extra content size within their own scrolling zone
// (full size recorded in Internal).
func (ct *Container) FitContent(nsz math32.Vector2, pass Passes) {
	s := ct.Style
	sz := &ct.Geom.Size
	asz := &sz.Actual.Content
	isz := &sz.Internal
	sz.SetInitContentMin(sz.Min) // start from style
	if s.Basis.X.Dots > 0 && pass != SizeUpPass && sz.Alloc.Content.X > 0 {
		// its basis, as it has in SizeUp (see [BasisWidth]), within
		// the width that it is given, down to its content
		asz.X = max(asz.X, min(BasisWidth(ct.Style, sz)-sz.Space.X, sz.Alloc.Content.X))
	}
	*isz = nsz // internal is always accurate!
	oflow := &s.Overflow
	// wrapped content is sized by its allocation, except that wrapped
	// rows that shrink are as wide as they are on one line, until then
	nosz := pass == SizeUpPass && s.IsFlexWrap() &&
		!(s.Shrink.X > 0 && s.Direction == styles.Row)
	mx := sz.Max
	// a grid whose number of columns is automatic is as wide as it is
	// allocated (as many columns as fit in it)
	autoX := pass == SizeUpPass && s.AutoColumns()
	for d := math32.X; d <= math32.Y; d++ {
		if nosz || s.SizeAsEmpty.Dim(d) || (autoX && d == math32.X) {
			continue // (contained: as if it had no content)
		}
		// a frame that scrolls is as large as its style, unless it shrinks
		// in width (as in CSS, where it starts at the width of its content,
		// and is narrowed to fit, down to nothing: see [Container.SetIntrinsicWidths]),
		// which is then as wide as its content up to its allocation
		shrinks := d == math32.X && s.Shrink.X > 0
		scrolls := !ct.ContentSizing && oflow.Dim(d) >= styles.OverflowAuto && !ct.Root
		switch {
		case scrolls && shrinks && pass != SizeUpPass:
			w := nsz.X
			if al := sz.Alloc.Content.X; al > 0 {
				w = min(w, al)
			}
			asz.X = styles.ClampMin(asz.X, w)
		case scrolls && !shrinks:
			if mx.Dim(d) > 0 {
				asz.SetDim(d, styles.ClampMax(styles.ClampMin(asz.Dim(d), nsz.Dim(d)), mx.Dim(d)))
			}
		default:
			asz.SetDim(d, styles.ClampMin(asz.Dim(d), nsz.Dim(d)))
		}
	}
	styles.SetClampMaxVector(asz, mx)
	sz.SetTotalFromContent(&sz.Actual)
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

// columnItemPos returns the position in width of the item of a grid in the
// content of the container, for the given starts of its columns.
func (ct *Container) columnItemPos(it *Item, cols []float32) float32 {
	c, s := it.Geom.Cell.X, ct.Style
	pos := styles.AlignPos(s.Justify.Content, ct.Geom.Size.Internal.X, ct.Geom.Size.Actual.Content.X) + cols[c]
	last := min(c+ct.colSpan(it), len(cols)) - 1
	width := cols[last] + ct.Cell(math32.X, last, 0).Size.X - cols[c]
	return pos + styles.AlignPos(styles.ItemAlign(s.Justify.Items, it.Style.Justify.Self), it.Geom.Size.Actual.Total.X, width)
}

// itemsExcess returns the largest size, in each dimension, by which content
// that overflows an item visibly is beyond the room that the item has after
// it in the content of the container, which that content can take without
// overflowing the container. In a flex layout on one line, the
// position of an item along its axis follows from the sizes of the
// items before it, and that across it from its alignment. In a grid, an
// item has the room after its column (as the stories of theguardian.com,
// beside the empty columns at the end of their section). For the rows of a
// grid, wrapped lines, and distributed justification, the positions are not
// known when it is sized, so there is no room.
func (ct *Container) itemsExcess() math32.Vector2 {
	sz := &ct.Geom.Size
	s := ct.Style
	hasRoom := s.Display == styles.Flex && !s.Wrap && !distributed(s.Justify.Content)
	content := sz.Actual.Content
	ma := s.Direction.Dim()
	ca := ma.Other()
	gap := ct.Gap.Dim(ma)
	pos := styles.AlignPos(s.Justify.Content, sz.Internal.Dim(ma), content.Dim(ma))
	var cols []float32 // starts of the columns of a grid
	if s.Display == styles.Grid && !distributed(s.Justify.Content) && ct.ShapeCheck() {
		cols = make([]float32, ct.Shape.X)
		for i := range cols {
			cols[i] = ct.Cell(math32.X, i, 0).Size.X
		}
		cols = starts(cols, ct.Gap.X)
	}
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
		if c := it.Geom.Cell.X; over.X > 0 && c < len(cols) {
			over.X -= max(content.X-ct.columnItemPos(it, cols)-size.X, 0)
		}
		excess.SetMax(over)
		pos += size.Dim(ma) + gap
	}
	return excess
}

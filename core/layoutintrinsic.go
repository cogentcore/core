// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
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
	if fr.layout.OnlyFloats && !fr.sizeAsEmpty(math32.X) {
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
// of the content of the frame, from its children in the layout.
func (fr *Frame) childrenIntrinsicWidths() (minw, prefw float32) {
	if fr.Styles.Display == styles.Stacked {
		if kwb := fr.StackTopWidget(); kwb != nil {
			return kwb.Geom.Size.MinWidth, kwb.Geom.Size.PrefWidth
		}
		return 0, 0
	}
	fr.setLayoutItems()
	minw, prefw = fr.layout.IntrinsicWidths()
	if fr.layout.OnlyFloats {
		fr.setFloatItems()
		fmin, fpref := fr.layout.FloatIntrinsicWidths()
		minw, prefw = max(minw, fmin), max(prefw, fpref)
	}
	return minw, prefw
}

// overflowWidth returns the width of the content of the frame that it
// would overflow in, for deciding whether it needs to scroll in width:
// in the first SizeDown iteration, the children still have their
// preferred widths from SizeUp, which they are narrowed from to fit, so
// the frame only overflows its min-content width, plus any content that
// overflows its children visibly beyond their Max (see [layout.Container.SizeOverflow]);
// afterward, it is the actual width of its content, as given.
func (fr *Frame) overflowWidth(iter int, maxSize float32) float32 {
	if iter > 0 || !fr.HasChildren() {
		return maxSize
	}
	excess := max(fr.layout.Overflow.X-fr.Geom.Size.Internal.X, 0)
	return min(maxSize, fr.layout.MinContent+excess)
}

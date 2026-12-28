// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// This file has the intrinsic widths of containers, as in CSS: the
// min-content width ([GeomSize.MinWidth]) and the max-content (preferred)
// width ([GeomSize.PrefWidth]) of each element, computed in SizeUp. Widths
// are intrinsic and heights follow: an element starts at its preferred width,
// within the width allocated to it, is narrowed toward its minimum only
// when there is too little width, and its height is that of its content
// at the width that it is finally given.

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

// SetIntrinsicWidths sets the intrinsic widths of the container from the
// given min-content and max-content widths of its content (see
// [Container.IntrinsicWidths]).
func (ct *Container) SetIntrinsicWidths(minw, prefw float32) {
	s := ct.Style
	ct.MinContent = minw
	sz := &ct.Geom.Size
	if s.Overflow.X >= styles.OverflowAuto {
		minw = 0 // its content scrolls
	}
	if s.SizeAsEmpty.X { // as if it had no content
		minw, prefw = 0, 0
	}
	if s.Min.X.IsContent() {
		// as wide as its content on one line, which it is not narrowed from
		minw = prefw
		sz.Actual.Content.X = max(sz.Actual.Content.X, math32.Ceil(prefw))
		sz.SetTotalFromContent(&sz.Actual)
	}
	if ct.OnlyFloats && !s.SizeAsEmpty.X {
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
	if s.Max.X.IsContent() && sz.Max.X > 0 && minw > sz.Max.X {
		// as wide as its content needs to be (as a table in CSS)
		sz.Max.X = math32.Ceil(minw)
		sz.Actual.Content.X = max(sz.Actual.Content.X, sz.Max.X)
		sz.SetTotalFromContent(&sz.Actual)
	}
	sz.SetIntrinsicWidths(minw, prefw)
}

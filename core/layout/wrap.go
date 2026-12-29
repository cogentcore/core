// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"fmt"
	"slices"

	"cogentcore.org/core/math32"
)

// WrapItems wraps the items of the container in lines that fit in its
// allocated size, and returns whether that changed the lines.
func (ct *Container) WrapItems(iter int) bool {
	d := ct.MainAxis
	gap := ct.Gap.Dim(d)
	fit := ct.Geom.Size.Alloc.Content.Dim(d)
	if ct.Trace {
		fmt.Println(ct.Label, "WrapItems fitting into:", d, fit)
	}
	var wraps []int
	var sum float32 // of the line, with the gap after each item
	n := 0
	for i := range ct.Items {
		size := ct.wrapSize(&ct.Items[i], fit)
		// The sizes of the items are each rounded up to whole dots, so
		// items whose exact sizes fit together (as widths in CSS that add
		// up to that of their container) can be up to a dot each over it.
		if n > 0 && sum+size > fit+float32(n+1) {
			if ct.TraceDetail {
				fmt.Println(ct.Label, "wrapped:", i, sum, size, fit)
			}
			wraps = append(wraps, n)
			n, sum = 0, 0
		}
		sum += size + gap
		n++
	}
	if n > 0 {
		wraps = append(wraps, n)
	}
	if slices.Equal(wraps, ct.Wraps) {
		return false
	}
	if ct.Trace {
		fmt.Println(ct.Label, "wrapped:", wraps)
	}
	ct.Wraps = wraps
	ct.placeLines()
	ct.InitCells()
	ct.setGapSize()
	ct.SizeCells(iter, SizeDownPass)
	return true
}

// wrapSize returns the size of the given item along the main axis that its
// line needs room for in [Container.WrapItems], given the size to fit in.
func (ct *Container) wrapSize(it *Item, fit float32) float32 {
	isz := &it.Geom.Size
	size := isz.Actual.Total.Dim(ct.MainAxis)
	if ct.MainAxis != math32.X {
		return size
	}
	if it.HasChildren {
		// A frame in a wrapped row is as wide as it can be in it
		// (see [Container.AllocActual]): its preferred width, within
		// the row, which its line needs room for, as for the
		// hypothetical main size of a flex item in CSS.
		size = max(size, min(isz.Preferred.X, fit))
	}
	if fb := it.Style.Basis.X.Dots; fb > 0 {
		// its basis, down to its min-content width (see [styles.Style.Basis]),
		// which is of its border box for box-sizing: border-box
		fb = max(fb-BoxSizingSpace(it.Style).X, 0)
		size = min(max(fb+isz.Space.X, isz.MinWidth), fit)
	}
	return size
}

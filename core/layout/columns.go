// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"slices"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// This file has the widths of the columns of a container: those of a grid,
// or the items of a row, each of which is a column.

// columnSpan is an item that spans several columns of a grid, with the
// intrinsic widths of it that are needed.
type columnSpan struct {
	col, span   int
	minw, prefw float32
}

// widen widens the given widths of the columns that an item spans evenly,
// as needed for them and the gaps between them to fit the given width.
func (cs *columnSpan) widen(widths []float32, gap, width float32) {
	cols := widths[cs.col : cs.col+cs.span]
	sum := gap * float32(cs.span-1)
	for _, w := range cols {
		sum += w
	}
	if extra := width - sum; extra > 0 {
		for c := range cols {
			cols[c] += extra / float32(cs.span)
		}
	}
}

// gridIntrinsicWidths returns the min-content and max-content widths of the
// content of a grid, as the sums of those of its columns: the largest of the
// items in each, with the items that span columns widening them evenly as
// needed.
func (ct *Container) gridIntrinsicWidths() (minw, prefw float32) {
	n := ct.Shape.X
	if n <= 0 {
		return 0, 0
	}
	mins := make([]float32, n)
	prefs := make([]float32, n)
	var spans []columnSpan
	for i := range ct.Items {
		it := &ct.Items[i]
		c := it.Geom.Cell.X
		if c >= n {
			continue
		}
		sz := &it.Geom.Size
		if span := ct.colSpan(it); span > 1 {
			spans = append(spans, columnSpan{c, span, sz.MinWidth, sz.PrefWidth})
			continue
		}
		mins[c] = max(mins[c], sz.MinWidth)
		prefs[c] = max(prefs[c], sz.PrefWidth)
	}
	for _, sp := range spans {
		sp.widen(mins, ct.Gap.X, sp.minw)
		sp.widen(prefs, ct.Gap.X, sp.prefw)
	}
	gaps := float32(n-1) * ct.Gap.X
	minw, prefw = gaps, gaps
	for c := range n {
		minw += mins[c]
		prefw += max(prefs[c], mins[c])
	}
	return minw, prefw
}

// shrinkWidths returns the widths of the columns of a row or grid, narrowed
// to fit within its allocated width, in proportion to their width and the
// [styles.Style.Shrink] of the items in them, or nil if it fits or none
// shrink. It is not for wrapped layouts. shrunk is whether they were
// narrowed to fit, in which case their widths are final (they do not also
// grow), as in CSS.
func (ct *Container) shrinkWidths() (widths []float32, shrunk bool) {
	sz := &ct.Geom.Size
	rowOrGrid := ct.Style.Display == styles.Grid || (ct.Style.Display == styles.Flex && ct.Style.Direction == styles.Row)
	if ct.Wraps != nil || len(ct.Cells) == 0 || !rowOrGrid || ct.Style.Min.X.IsContent() {
		// (the content of a container as wide as its content is not narrowed)
		return nil, false
	}
	n := ct.Shape.X
	shrink := make([]float32, n)
	pref := make([]float32, n) // the widths of the columns from SizeUp
	any := false
	var spans []columnSpan
	for i := range ct.Items {
		it := &ct.Items[i]
		c := it.Geom.Cell.X
		if c >= n {
			continue
		}
		isz := &it.Geom.Size
		span := ct.colSpan(it)
		if span > 1 {
			// an item that spans columns (as a footer over the columns of a
			// grid) shrinks with them: they shrink when it can, down to
			// the widths that it needs (see below)
			spans = append(spans, columnSpan{col: c, span: span, minw: isz.MinWidth})
		}
		// every item that can be narrower than it is shrinks, by 1
		// unless its style says otherwise
		if isz.MinWidth < isz.Preferred.X {
			sh := it.Style.Shrink.X
			if sh == 0 {
				sh = 1
			}
			for k := c; k < c+span; k++ {
				shrink[k] = max(shrink[k], sh)
			}
			any = true
		}
		if span > 1 {
			continue
		}
		p := isz.Preferred.X
		if it.Style.Grow.X > 0 {
			// an item that grows up to its Max (as for a width in CSS)
			// starts from it, so that those that have the same Max shrink
			// to the same width, as for the flex basis of CSS
			if mw := ct.growMaxWidth(it); mw > 0 {
				p = mw
				if it.GrowsFromContent {
					p = min(mw, isz.PrefWidth)
				}
			}
		}
		pref[c] = max(pref[c], p)
	}
	if !any {
		return nil, false
	}
	// The columns that shrink start from their widths from SizeUp, so
	// that they are as wide as they can be when they were narrower before.
	widths = make([]float32, n)
	cur := float32(0)
	for c := range n {
		widths[c] = ct.Cell(math32.X, c, 0).Size.X
		cur += widths[c]
		if shrink[c] > 0 {
			widths[c] = max(widths[c], pref[c])
		}
	}
	total := float32(0)
	for c := range n {
		total += widths[c]
	}
	deficit := sz.Internal.X - cur + total - sz.Alloc.Content.X
	if deficit <= 0.5 {
		if total > cur+0.5 {
			return widths, false
		}
		return nil, false
	}
	minw := ct.shrinkMinWidths(shrink, widths, spans)
	if bmin := ct.basisMinWidths(shrink, minw, widths); bmin != nil {
		// In a grid (as a table), the columns of cells with a basis (a width
		// in CSS) are narrowed from it only after the others are at their
		// minimum, as in CSS (as a header of a width over two columns of a
		// table, with notes in a column of an automatic width, which wrap).
		deficit = shrinkTo(widths, shrink, bmin, deficit)
		if deficit <= 0.5 {
			return widths, true
		}
	}
	shrinkTo(widths, shrink, minw, deficit)
	return widths, true
}

// growMaxWidth returns the total width of the Max of the given item
// (with its Space), as it is (or will be) for the content width of the
// container, which a parent-relative Max is relative to, or 0 if it has none.
func (ct *Container) growMaxWidth(it *Item) float32 {
	isz := &it.Geom.Size
	mx := it.Style.Max.X
	w := isz.Max.X
	switch mx.Unit {
	case units.UnitPw:
		w = (ct.Geom.Size.Alloc.Content.X - ct.Geom.Size.InnerSpace.X) * 0.01 * mx.Value
		w = max(w-BoxSizingSpace(it.Style).X, 1)
	case units.UnitPh:
		w = (ct.Geom.Size.Alloc.Content.Y - ct.Geom.Size.InnerSpace.Y) * 0.01 * mx.Value
		w = max(w-BoxSizingSpace(it.Style).X, 1)
	}
	if w <= 0 {
		return 0
	}
	return w + isz.Space.X
}

// shrinkMinWidths returns the minimum widths of the columns that shrink
// for [Container.shrinkWidths]: the largest min-content width of the items
// in each, with the given items that span columns widening those that they
// span.
func (ct *Container) shrinkMinWidths(shrink, widths []float32, spans []columnSpan) []float32 {
	n := len(widths)
	minw := make([]float32, n)
	for i := range ct.Items {
		it := &ct.Items[i]
		if c := it.Geom.Cell.X; c < n && ct.colSpan(it) == 1 && shrink[c] > 0 {
			minw[c] = max(minw[c], it.Geom.Size.MinWidth)
		}
	}
	// The columns that an item spans are at least as wide as it needs to be,
	// widened evenly (as in SizeUp), so that its row is not wider than the
	// others (as a header over two columns of a table).
	for _, sp := range spans {
		end := sp.col + sp.span
		sum := ct.Gap.X * float32(sp.span-1)
		nshrink := 0
		for c := sp.col; c < end; c++ {
			if shrink[c] > 0 {
				sum += minw[c]
				nshrink++
			} else {
				sum += widths[c]
			}
		}
		if extra := sp.minw - sum; extra > 0 && nshrink > 0 {
			for c := sp.col; c < end; c++ {
				if shrink[c] > 0 {
					minw[c] += extra / float32(nshrink)
				}
			}
		}
	}
	return minw
}

// basisMinWidths returns the minimum widths of the columns of a grid for
// [Container.shrinkWidths] in which the columns of items with a
// [styles.Style.Basis] are at least as wide as it, which are shrunk to
// before shrinking those columns, or nil if it is not a grid or none have
// one. An item that spans columns widens the columns that shrink evenly.
func (ct *Container) basisMinWidths(shrink, minw, widths []float32) []float32 {
	if ct.Style.Display != styles.Grid {
		return nil
	}
	n := len(minw)
	var bmin []float32
	for i := range ct.Items {
		it := &ct.Items[i]
		c := it.Geom.Cell.X
		if it.Style.Basis.X.Dots <= 0 || c >= n {
			continue
		}
		if bmin == nil {
			bmin = slices.Clone(minw)
		}
		w := BasisWidth(it.Style, &it.Geom.Size)
		end := c + ct.colSpan(it)
		if end-c == 1 {
			if shrink[c] > 0 {
				bmin[c] = max(bmin[c], min(w, widths[c]))
			}
			continue
		}
		// (in proportion to the room that they have to their width, up to it)
		sum := ct.Gap.X * float32(end-c-1)
		room := float32(0)
		for k := c; k < end; k++ {
			if shrink[k] > 0 {
				sum += bmin[k]
				room += widths[k] - bmin[k]
			} else {
				sum += widths[k]
			}
		}
		if extra := min(w-sum, room); extra > 0 {
			for k := c; k < end; k++ {
				if shrink[k] > 0 {
					bmin[k] += extra * (widths[k] - bmin[k]) / room
				}
			}
		}
	}
	return bmin
}

// shrinkTo narrows the given widths of the columns that shrink, in
// proportion to their shrink and width, down to the given minimums, by the
// given deficit, and returns what is left of the deficit.
func shrinkTo(widths, shrink, minw []float32, deficit float32) float32 {
	n := len(widths)
	shr := slices.Clone(shrink)
	for range n + 1 { // again for those that are not at their minimum
		sum := float32(0)
		for c := range n {
			if shr[c] > 0 {
				sum += shr[c] * widths[c]
			}
		}
		if sum <= 0 { // none can shrink any more
			break
		}
		left := deficit
		for c := range n {
			if shr[c] == 0 {
				continue
			}
			w := widths[c]
			nw := max(math32.Round(w-deficit*shr[c]*w/sum), min(minw[c], w))
			left -= w - nw
			widths[c] = nw
			if nw == minw[c] {
				shr[c] = 0 // cannot shrink any more
			}
		}
		deficit = left // those that can shrink more do
		if left <= 0.5 {
			break
		}
	}
	return deficit
}

// frWidths returns the widths of the columns of a grid whose columns all
// grow, from the given width of its content, as the fr tracks of CSS: each
// is its share of the width by its grow, or its minimum (the min-content
// width of the items in it) when that is more, with the others sharing the
// rest, or nil if it is not such a grid. Their preferred widths do not
// count (as the columns of the top stories of bbc.com, whose wider photos
// made their columns wider).
func (ct *Container) frWidths(width float32) []float32 {
	auto := ct.Style.AutoColumns() // its columns are all 1fr
	if !(ct.FrColumns || auto) || ct.Style.Display != styles.Grid || ct.Wraps != nil || ct.Style.Min.X.IsContent() {
		return nil
	}
	n := ct.Shape.X
	if n < 2 || width <= 0 {
		return nil
	}
	grow := ct.frGrow(auto)
	if grow == nil {
		return nil
	}
	minw := make([]float32, n)
	var spans []columnSpan
	for i := range ct.Items {
		it := &ct.Items[i]
		c := it.Geom.Cell.X
		if c >= n {
			continue
		}
		if span := ct.colSpan(it); span > 1 {
			spans = append(spans, columnSpan{col: c, span: span, minw: it.Geom.Size.MinWidth})
		} else {
			minw[c] = max(minw[c], it.Geom.Size.MinWidth)
		}
	}
	for _, sp := range spans { // spread over their columns, as in SizeUp
		sp.widen(minw, ct.Gap.X, sp.minw)
	}
	return shareWidth(width, grow, minw)
}

// frGrow returns the grow of the columns of a grid for [Container.frWidths],
// which are all 1 if auto, or nil if one of the columns that has items does
// not grow.
func (ct *Container) frGrow(auto bool) []float32 {
	n := ct.Shape.X
	// the columns that have no items (as the empty tracks of
	// repeat(auto-fill, minmax(180px, 1fr)) in CSS) grow as the others
	// (all of its tracks are fr), so that the others are as wide as they
	// are with them, as in CSS (they were sized to their content)
	filled := make([]bool, n)
	for i := range ct.Items {
		it := &ct.Items[i]
		for c := it.Geom.Cell.X; c < min(it.Geom.Cell.X+max(ct.colSpan(it), 1), n); c++ {
			filled[c] = true
		}
	}
	grow := make([]float32, n)
	emptyGrow := float32(0)
	for c := range n {
		grow[c] = ct.Cell(math32.X, c, 0).Grow.X
		if auto {
			grow[c] = 1
		}
		if filled[c] {
			if grow[c] <= 0 {
				return nil
			}
			emptyGrow = max(emptyGrow, grow[c])
		}
	}
	if emptyGrow <= 0 {
		return nil
	}
	for c := range n {
		if !filled[c] {
			grow[c] = emptyGrow
		}
	}
	return grow
}

// shareWidth returns the widths of columns that share the given width (which
// is without the gaps between them) by their given grow, except that those
// whose share is less than their given minimum are as wide as that, with
// the others sharing the rest.
func shareWidth(width float32, grow, minw []float32) []float32 {
	n := len(grow)
	fixed := make([]bool, n)
	widths := make([]float32, n)
	for range n {
		left, flex := width, float32(0)
		for c := range n {
			if fixed[c] {
				left -= minw[c]
			} else {
				flex += grow[c]
			}
		}
		if flex <= 0 {
			break
		}
		unit := max(left, 0) / flex
		changed := false
		for c := range n {
			if !fixed[c] && minw[c] > unit*grow[c] {
				fixed[c], changed = true, true
			}
		}
		if changed {
			continue
		}
		for c := range n {
			if fixed[c] {
				widths[c] = minw[c]
			} else {
				widths[c] = unit * grow[c]
			}
		}
		return widths
	}
	return minw
}

// growWidths returns the given widths of the columns of a row or grid (from
// [Container.shrinkWidths], when they fit), grown into the rest of the given
// width by the columns that grow, in proportion to their Grow, up to their
// Max: the width that a column cannot take beyond its Max goes to the others.
func (ct *Container) growWidths(widths []float32, width float32) []float32 {
	n := len(widths)
	grow := make([]float32, n)
	maxw := make([]float32, n) // 0 for none
	hasMax := make([]bool, n)
	for c := range n {
		grow[c] = ct.Cell(math32.X, c, 0).Grow.X
		hasMax[c] = true
	}
	for i := range ct.Items {
		it := &ct.Items[i]
		c := it.Geom.Cell.X
		if c >= n || ct.colSpan(it) > 1 {
			continue
		}
		isz := &it.Geom.Size
		if mx := isz.MaxTotal().X; mx > 0 && isz.Max.X > 0 {
			maxw[c] = max(maxw[c], mx)
		} else {
			hasMax[c] = false
		}
	}
	left := width
	for _, w := range widths {
		left -= w
	}
	grown := slices.Clone(widths)
	for range n { // again when some reach their Max
		if left < 0.5 {
			break
		}
		gsum := float32(0)
		for c := range n {
			gsum += grow[c]
		}
		if gsum <= 0 {
			break
		}
		used := float32(0)
		for c := range n {
			if grow[c] == 0 {
				continue
			}
			nw := grown[c] + left*grow[c]/gsum
			if hasMax[c] && maxw[c] > 0 && nw >= maxw[c] {
				nw = max(grown[c], maxw[c])
				grow[c] = 0 // at its Max
			}
			used += nw - grown[c]
			grown[c] = nw
		}
		left -= used
	}
	for c := range n {
		grown[c] = math32.Floor(grown[c])
	}
	return grown
}

// spanWidth returns the total of the given widths of the columns that an
// item in the given column spans, and the gaps between them.
func (ct *Container) spanWidth(widths []float32, col, span int) float32 {
	if span <= 1 {
		return widths[col]
	}
	w := float32(0)
	for c := col; c < min(col+span, len(widths)); c++ {
		w += widths[c]
	}
	return w + float32(span-1)*ct.Gap.X
}

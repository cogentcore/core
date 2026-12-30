// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// Items with a [styles.Style.Float] float to the left or right side
// of their container, which is a column ([styles.Flex] with [styles.Column]
// and no wrap): they are out of the flow of its layout, at the position
// in the column where they are, and each item after them that starts
// beside them is narrowed and moved to be beside them. (This is a
// simplification of CSS floats, in which each line of text beside a
// float is shortened instead.) [styles.Style.Clear] moves an item below
// the floats on the given sides. The column is as tall as its floats.

// FloatPlace is the place of an item in a column with floats.
type FloatPlace struct {
	// Pos is the position of the item relative to the content of the column.
	Pos math32.Vector2

	// Width is the width allocated to the item.
	Width float32
}

// FloatLayout is the layout of a column that has floats.
type FloatLayout struct {
	// Places has the place of each item, by its [Item.Index].
	Places map[int]FloatPlace

	// Size is the size of the content of the column,
	// with the floats and the space that clearing them adds.
	Size math32.Vector2

	// FloatsWidth is the width that the floats take, on the left and the
	// right side, which is the width of a column that only has floats.
	FloatsWidth float32
}

// floatRect is the place of a float among the others of its container.
type floatRect struct {
	left       bool
	x, y, w, h float32
}

// floats are the floats of a column, for [Container.LayoutFloats].
type floats struct {
	// width is the width of the content of the column.
	width float32

	// rects are the places of the floats, in order.
	rects []floatRect

	// top is the top of the last float.
	top float32

	// line is the top of the last item in the flow, if inline is true,
	// for inline content, whose preferred width (on one line) is linePref.
	inline         bool
	line, linePref float32

	// maxLeft and maxRight are the widths that the floats take on each side.
	maxLeft, maxRight float32
}

// edges returns the edges of the space beside the floats at y.
func (fs *floats) edges(y float32) (left, right float32) {
	left, right = 0, fs.width
	for _, f := range fs.rects {
		if y < f.y || y >= f.y+f.h {
			continue
		}
		if f.left {
			left = max(left, f.x+f.w)
		} else {
			right = min(right, f.x)
		}
	}
	return
}

// clear returns the given y, or the bottom of the floats on the sides that
// the given value clears if that is lower.
func (fs *floats) clear(cl styles.Clears, y float32) float32 {
	left := cl == styles.ClearLeft || cl == styles.ClearBoth
	right := cl == styles.ClearRight || cl == styles.ClearBoth
	for _, f := range fs.rects {
		if (f.left && left) || (!f.left && right) {
			y = max(y, f.y+f.h)
		}
	}
	return y
}

// fitBelow returns the first y from the given one, down below floats, at
// which a float (or another item) of the given width fits.
func (fs *floats) fitBelow(y, w float32) float32 {
	// the widths of the floats are rounded up to whole dots, by less
	// than a dot each: a float fits in a space that is narrower by
	// less than that for the floats before it (as the nine slides of
	// the photos of the postings of craigslist.org, of 442px each in
	// a row of 3978px, the last of which wrapped)
	slack := float32(len(fs.rects))
	for range len(fs.rects) + 1 {
		l, r := fs.edges(y)
		if r-l+slack >= w || l == 0 && r == fs.width {
			break
		}
		next := float32(-1) // the next bottom of a float
		for _, f := range fs.rects {
			if b := f.y + f.h; b > y && (next < 0 || b < next) {
				next = b
			}
		}
		if next < 0 {
			break
		}
		y = next
	}
	return y
}

// add places a float with the given style and size, at the given y or
// below it, and returns its place.
func (fs *floats) add(s *styles.Style, y, w, h float32) floatRect {
	left := s.Float == styles.FloatLeft
	// a float is not higher than the floats before it, as in CSS
	y = max(y, fs.top)
	if !left && fs.inline && s.Clear == styles.ClearNone && fs.line >= fs.top {
		// a right float after content that is on one line is on that
		// line, beside it, if it fits there (as the theme and search
		// box of the header of the Python docs, after its links), as
		// in CSS, where it is on the line of the content before it
		if l, r := fs.edges(fs.line); r-w >= l+fs.linePref {
			y = fs.line
		}
	}
	y = fs.fitBelow(y, w)
	l, r := fs.edges(y)
	f := floatRect{left, l, y, w, h}
	if left {
		fs.maxLeft = max(fs.maxLeft, f.x+w)
	} else {
		f.x = r - w
		fs.maxRight = max(fs.maxRight, fs.width-f.x)
	}
	fs.rects = append(fs.rects, f)
	fs.top = y
	return f
}

// floatWidth returns the width of an item that floats in a column of the
// given width.
func (it *Item) floatWidth(width float32) float32 {
	isz := &it.Geom.Size
	w := min(isz.Actual.Total.X, width)
	switch {
	case it.Style.Grow.X > 0:
		// a growing float (as for a percentage width in CSS) takes
		// the width of the column, up to its Max
		// (a percentage Max is of the column, which it may not
		// have been resolved for yet)
		w = width
		if mx := it.Style.Max.X; mx.Unit == units.UnitPw && mx.Value > 0 {
			w = min(w, width*mx.Value/100+isz.Space.X-BoxSizingSpace(it.Style).X)
		} else if mt := isz.MaxTotal().X; mt > 0 {
			w = min(w, mt)
		}
	case it.IsFrame:
		// A float is as wide as its content (shrink-to-fit, as in
		// CSS): its preferred width, within the column, also when
		// its content is floats (which have no size in its flow), or
		// a block of floats (as the breadcrumbs of the header of
		// craigslist.org, a list of floats in a floating nav, which
		// had no width, so its crumbs were each on a line).
		w = min(max(w, isz.PrefWidth), width)
	}
	return w
}

// LayoutFloats computes the [FloatLayout] of a column with floats from the
// current sizes of its items, which include the floats, sets the allocations
// of the items from it, and returns whether any of them changed.
func (ct *Container) LayoutFloats() bool {
	sz := &ct.Geom.Size
	fs := &floats{width: sz.Alloc.Content.X - sz.InnerSpace.X}
	fl := &FloatLayout{Places: map[int]FloatPlace{}}
	changed := false
	y := float32(0)
	for i := range ct.Items {
		it := &ct.Items[i]
		isz := &it.Geom.Size
		cy := fs.clear(it.Style.Clear, y)
		if it.Style.Float != styles.FloatNone {
			// a float that clears is moved down, but not the flow after it
			f := fs.add(it.Style, cy, it.floatWidth(fs.width), isz.Actual.Total.Y)
			if isz.Alloc.Total.X != f.w {
				changed = true
			}
			isz.Alloc.Total.Set(f.w, f.h)
			isz.SetContentFromTotal(&isz.Alloc)
			if it.IsFrame && isz.Actual.Total.X < f.w {
				// the box of a float is its width (shrink-to-fit), also when
				// it is finally sized before its width is set here (as the
				// breadcrumbs of craigslist.org, a nav of a list of floats,
				// which stayed as wide as nothing)
				isz.Actual.Total.X = f.w
				isz.SetContentFromTotal(&isz.Actual)
			}
			fl.Places[it.Index] = FloatPlace{Pos: math32.Vec2(f.x, f.y), Width: f.w}
			fl.Size.Y = max(fl.Size.Y, f.y+f.h)
			continue
		}
		y = cy
		if len(fs.rects) > 0 {
			// an item that does not fit beside the floats is below them, as
			// in CSS (as the text after a figure of the full width, which
			// had no width, and was each on one long line)
			y = fs.fitBelow(y, min(isz.MinWidth, fs.width))
		}
		l, r := fs.edges(y)
		w := isz.Alloc.Total.X
		if it.Style.Grow.X > 0 || w > r-l {
			w = r - l
		}
		if w != isz.Alloc.Total.X {
			changed = true
			isz.Alloc.Total.X = w
			isz.SetContentFromTotal(&isz.Alloc)
		}
		fl.Places[it.Index] = FloatPlace{Pos: math32.Vec2(l, y), Width: w}
		// only inline content (a text, or a row of inline content that
		// wraps), not a block, which a float after it is below in CSS
		fs.inline = it.IsText || it.Style.Direction == styles.Row && it.Style.Wrap
		fs.line, fs.linePref = y, isz.PrefWidth
		y += isz.Actual.Total.Y + ct.Gap.Y
	}
	fl.Size.Y = max(fl.Size.Y, y-ct.Gap.Y)
	fl.Size.X = fs.width
	fl.FloatsWidth = fs.maxLeft + fs.maxRight
	ct.Floats = fl
	return changed
}

// PositionFloats positions the items of a column with floats, which include
// the floats, from its [FloatLayout].
func (ct *Container) PositionFloats() {
	fl := ct.Floats
	start := styles.AlignPos(ct.Style.Justify.Content, fl.Size.Y, ct.Geom.Size.Actual.Content.Y)
	for i := range ct.Items {
		it := &ct.Items[i]
		pl, ok := fl.Places[it.Index]
		if !ok {
			continue
		}
		align := styles.ItemAlign(ct.Style.Align.Items, it.Style.Align.Self)
		it.Geom.RelPos.X = pl.Pos.X + styles.AlignPos(align, it.Geom.Size.Actual.Total.X, pl.Width)
		it.Geom.RelPos.Y = start + pl.Pos.Y
	}
}

// FloatIntrinsicWidths returns the min-content and max-content widths of the
// content of a column that only has floats, which are its items: it is as
// wide as the widest one at least, and has them side by side when there is
// room for all of them (as in CSS, in which the max-content width of a block
// has its floats on one line), as for a float of floats.
func (ct *Container) FloatIntrinsicWidths() (minw, prefw float32) {
	for i := range ct.Items {
		isz := &ct.Items[i].Geom.Size
		minw = max(minw, isz.MinWidth)
		prefw += isz.PrefWidth
	}
	return minw, prefw
}

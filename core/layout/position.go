// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// PaddingBox returns the position offset (from Pos.Total) and the size
// of the padding box of an element (inside its border).
func PaddingBox(s *styles.Style, g *GeomState) (offset, size math32.Vector2) {
	m := s.TotalMargin() // margin and border
	offset = math32.Vec2(m.Left, m.Top)
	size = g.Size.Alloc.Total.Sub(math32.Vec2(m.Left+m.Right, m.Top+m.Bottom))
	return
}

// AddOutOfFlowExtent adds the extent of an out of flow element with the
// given style and size to the given extent of those of its containing block
// ([State.OutOfFlowExtent]): from the top left of the block to its far side,
// by its inset (and [styles.Style.Translate]), or from the start for an inset
// that is not set. The size is that of its SizeUp, with its text on one line:
// an element that is as wide as the block (see [sizedByBlock]) wraps its
// content in it, so only its min-content width can go beyond the block (as
// for the links over the cards of theguardian.com, whose text on one line
// made the page scroll sideways).
func AddOutOfFlowExtent(s *styles.Style, gsz *GeomSize, ext *math32.Vector2) {
	in := s.Inset.Dots()
	set := s.InsetSet()
	center := s.InsetCenter()
	sz := gsz.Actual.Total
	if sizedByBlock(s, math32.X, set.Left && set.Right && !center[0]) {
		sz.X = min(sz.X, gsz.MinWidth)
	}
	if s.Overflow.Y != styles.OverflowVisible && sizedByBlock(s, math32.Y, set.Top && set.Bottom && !center[1]) {
		sz.Y = 0 // it clips or scrolls its content, which overflows it otherwise
	}
	far := sz.Add(TranslateOffset(s, sz))
	switch {
	case set.Left:
		ext.X = max(ext.X, in.Left+far.X)
	case !set.Right:
		ext.X = max(ext.X, far.X)
	}
	switch {
	case set.Top:
		ext.Y = max(ext.Y, in.Top+far.Y)
	case !set.Bottom:
		ext.Y = max(ext.Y, far.Y)
	}
}

// sizedByBlock returns whether an out of flow element with the given style
// is at most as large as its containing block in the given dimension,
// whatever its content: by both of the opposite sides of its inset, if they
// are set (and do not center it), or by a percentage of the block.
func sizedByBlock(s *styles.Style, d math32.Dims, insets bool) bool {
	if insets {
		return true
	}
	percent := func(v units.Value) bool {
		return v.Value > 0 && v.Value <= 100 && (v.Unit == units.UnitPw || v.Unit == units.UnitPh)
	}
	mn := s.Min.Dim(d)
	return percent(mn) || mn.Value <= 0 && mn.Custom == nil && percent(s.Max.Dim(d))
}

// SizeOutOfFlow allocates an out of flow element with the given style and
// size its actual size, or, in a dimension in which both of the opposite
// sides of its inset are set, the space between them in its containing block,
// which has a padding box of the given size.
func SizeOutOfFlow(s *styles.Style, sz *GeomSize, cbsz math32.Vector2) {
	in := s.Inset.Dots()
	set := s.InsetSet()
	// sizes that are relative to the parent are of the containing block
	space := sz.Space.Sub(BoxSizingSpace(s))
	for d := math32.X; d <= math32.Y; d++ {
		if mn := s.Min.Dim(d); mn.Custom != nil { // (as a calc() of a percentage and a length)
			uc := s.UnitContext
			uc.Paw, uc.Pah = cbsz.X, cbsz.Y
			sz.Actual.Total.SetDim(d, max(math32.Ceil(mn.Custom(&uc)), 0)+space.Dim(d))
			continue
		}
		if mx := s.Max.Dim(d); mx.Custom != nil {
			uc := s.UnitContext
			uc.Paw, uc.Pah = cbsz.X, cbsz.Y
			if v := math32.Ceil(mx.Custom(&uc)); v > 0 {
				sz.Actual.Total.SetDim(d, min(sz.Actual.Total.Dim(d), v+space.Dim(d)))
			}
		}
		for i, v := range []units.Value{s.Min.Dim(d), s.Max.Dim(d)} {
			if v.Value > 0 && (v.Unit == units.UnitPw || v.Unit == units.UnitPh) {
				ref := cbsz.X
				if v.Unit == units.UnitPh {
					ref = cbsz.Y
				}
				tot := ref*v.Value/100 + space.Dim(d)
				if i == 1 && d == math32.Y {
					// a max-height, for a height of its content (as of a
					// dialog); a width is only the Max, with no Min
					tot = min(tot, sz.Actual.Total.Dim(d))
				}
				sz.Actual.Total.SetDim(d, tot)
				break
			}
		}
	}
	center := s.InsetCenter()
	if set.Left && set.Right && !center[0] {
		sz.Actual.Total.X = max(cbsz.X-in.Left-in.Right, 0)
	}
	if set.Top && set.Bottom && !center[1] {
		sz.Actual.Total.Y = max(cbsz.Y-in.Top-in.Bottom, 0)
	}
	sz.SetContentFromTotal(&sz.Actual)
	sz.Alloc = sz.Actual
}

// OutOfFlowPos returns the position of an out of flow element with the given
// style and size, from its inset in its containing block, which has a padding
// box at the given position and of the given size. The given pos is its
// position in the layout, for the dimensions in which no inset is set.
func OutOfFlowPos(s *styles.Style, sz, pos, cbpos, cbsz math32.Vector2) math32.Vector2 {
	in := s.Inset.Dots()
	set := s.InsetSet()
	center := s.InsetCenter()
	switch {
	case set.Left && set.Right && center[0]: // centered between them
		pos.X = cbpos.X + in.Left + math32.Floor((cbsz.X-in.Left-in.Right-sz.X)/2)
	case set.Left:
		pos.X = cbpos.X + in.Left
	case set.Right:
		pos.X = cbpos.X + cbsz.X - in.Right - sz.X
	}
	switch {
	case set.Top && set.Bottom && center[1]:
		pos.Y = cbpos.Y + in.Top + math32.Floor((cbsz.Y-in.Top-in.Bottom-sz.Y)/2)
	case set.Top:
		pos.Y = cbpos.Y + in.Top
	case set.Bottom:
		pos.Y = cbpos.Y + cbsz.Y - in.Bottom - sz.Y
	}
	return pos
}

// RelativeOffset returns the offset of an element with a relative position
// from its position in the layout.
func RelativeOffset(s *styles.Style) math32.Vector2 {
	var off math32.Vector2
	in := s.Inset.Dots()
	set := s.InsetSet()
	switch {
	case set.Left:
		off.X = in.Left
	case set.Right:
		off.X = -in.Right
	}
	switch {
	case set.Top:
		off.Y = in.Top
	case set.Bottom:
		off.Y = -in.Bottom
	}
	return off
}

// StickyOffset returns the offset of a [styles.PositionSticky] element with
// the given style and size at the given position in the layout: it stays at
// its [styles.Style.Inset] from the edges of the given visible part of the
// frame that it scrolls in, within the given content of its parent.
func StickyOffset(s *styles.Style, size, pos math32.Vector2, view, content math32.Box2) math32.Vector2 {
	var off math32.Vector2
	in := s.Inset.Dots()
	set := s.InsetSet()
	for d := math32.X; d <= math32.Y; d++ {
		start, end := set.Left, set.Right
		ins, ine := in.Left, in.Right
		if d == math32.Y {
			start, end = set.Top, set.Bottom
			ins, ine = in.Top, in.Bottom
		}
		p, sz := pos.Dim(d), size.Dim(d)
		np := p
		if start {
			np = max(np, view.Min.Dim(d)+ins)
		}
		if end {
			np = min(np, view.Max.Dim(d)-ine-sz)
		}
		// within the content of its parent (but not before its position
		// in the layout for start, or after it for end)
		if np > p {
			np = max(min(np, content.Max.Dim(d)-sz), p)
		} else if np < p {
			np = min(max(np, content.Min.Dim(d)), p)
		}
		off.SetDim(d, np-p)
	}
	return off
}

// TranslateOffset returns the offset of the [styles.Style.Translate] of an
// element with the given style and size in dots, with percentages of the element width and height of its
// own size.
func TranslateOffset(s *styles.Style, sz math32.Vector2) math32.Vector2 {
	tr := &s.Translate
	if tr.X.Value == 0 && tr.Y.Value == 0 {
		return math32.Vector2{}
	}
	dots := func(v units.Value, size float32) float32 {
		switch v.Unit {
		case units.UnitEw, units.UnitEh:
			return v.Value / 100 * size
		}
		return s.UnitContext.ToDots(v.Value, v.Unit)
	}
	return math32.Vec2(dots(tr.X, sz.X), dots(tr.Y, sz.Y))
}

// StackedPos returns the position of an element with the given style and size
// in a stacked frame with the given size of its content.
func StackedPos(s *styles.Style, size, avail math32.Vector2) math32.Vector2 {
	var pos math32.Vector2
	// a child that is smaller than the stack is aligned in it by its
	// Justify.Self and Align.Self, if they are set (as the logo of
	// Google, in a grid cell that it is centered in)
	for d, al := range []styles.Aligns{s.Justify.Self, s.Align.Self} {
		dim := math32.Dims(d)
		extra := avail.Dim(dim) - size.Dim(dim)
		if extra <= 0 {
			continue
		}
		switch al {
		case styles.Center:
			pos.SetDim(dim, math32.Floor(extra/2))
		case styles.End:
			pos.SetDim(dim, extra)
		}
	}
	return pos
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cmp"
	"slices"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// Widgets with a [styles.Style.Position] of [styles.PositionContainer] or
// [styles.PositionScene] are out of the flow of the layout of their parent:
// they are sized and positioned like the other children, but they take no
// space in the layout of the parent, and they are positioned by their
// [styles.Style.Inset] relative to their containing block.

// outOfFlow returns whether the widget is out of the flow of the
// layout of its parent (absolute or fixed position).
func (wb *WidgetBase) outOfFlow() bool {
	p := wb.Styles.Position
	return p == styles.PositionContainer || p == styles.PositionScene
}

// forFlowChildren calls the given function for the visible children
// that are in the flow of the layout (not [WidgetBase.outOfFlow],
// and not floating, [WidgetBase.isFloat]).
func (wb *WidgetBase) forFlowChildren(fun func(i int, cw Widget, cwb *WidgetBase) bool) {
	wb.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.outOfFlow() || cwb.isFloat() {
			return tree.Continue
		}
		return fun(i, cw, cwb)
	})
}

// FixedContainer is implemented by a widget in which the widgets with a
// fixed position ([styles.PositionScene]) are fixed in a widget other than
// the scene, as a web page in a browser is in the viewport of its tab,
// which does not scroll with it (as with the elements that are the
// containing blocks of their fixed descendants in CSS, as with transforms).
type FixedContainer interface {
	// FixedViewport returns the widget that the fixed widgets in the widget
	// are fixed in.
	FixedViewport() Widget
}

// containingBlock returns the widget that the given out of flow
// widget is positioned relative to: for absolute, the nearest widget
// that it is in that is positioned (not static) or the root of a document
// ([Frame.SizesAbsolute]), or otherwise that scrolls (as the document
// does in a browser); for fixed, the viewport of
// the nearest [FixedContainer] that it is in, or else the scene.
func (wb *WidgetBase) containingBlock() *WidgetBase {
	if wb.Styles.Position == styles.PositionScene {
		if vp := wb.fixedViewport(); vp != nil {
			return vp
		}
	}
	if wb.Styles.Position == styles.PositionContainer {
		var scroller *WidgetBase
		for p := wb.parentWidget(); p != nil; p = p.parentWidget() {
			if p.Styles.Position != styles.PositionInParent {
				return p
			}
			if fr := AsFrame(p.This); fr != nil && fr.SizesAbsolute {
				return p
			}
			if scroller == nil && (p.Styles.Overflow.X >= styles.OverflowAuto || p.Styles.Overflow.Y >= styles.OverflowAuto) {
				scroller = p
			}
		}
		if scroller != nil {
			return scroller
		}
	}
	if wb.Scene != nil {
		return wb.Scene.AsWidget()
	}
	return wb.parentWidget()
}

// addOutOfFlowExtent adds the extent of the widget, after its SizeUp, to
// that of the out of flow widgets of its containing block, if it is
// absolute (see [layout.State.OutOfFlowExtent]): from the top left of the
// block to its far side, by its inset, or from the start for an inset that
// is not set, as its static position is not known yet. As in CSS, the
// absolute widgets of a box that scrolls extend the area that it scrolls,
// as the page of an email from SAP (all of its parts absolute), which was
// cut off at the height of the static content of the message, nothing.
func (wb *WidgetBase) addOutOfFlowExtent() {
	if wb.Styles.Position != styles.PositionContainer {
		return
	}
	cb := wb.containingBlock()
	if cb == nil {
		return
	}
	fr := AsFrame(cb.This)
	if fr == nil {
		return
	}
	in := wb.Styles.Inset.Dots()
	set := wb.Styles.InsetSet()
	sz := wb.Geom.Size.Actual.Total
	ext := &fr.layout.OutOfFlowExtent
	switch {
	case set.Left:
		ext.X = max(ext.X, in.Left+sz.X)
	case !set.Right:
		ext.X = max(ext.X, sz.X)
	}
	switch {
	case set.Top:
		ext.Y = max(ext.Y, in.Top+sz.Y)
	case !set.Bottom:
		ext.Y = max(ext.Y, sz.Y)
	}
}

// fixedViewport returns the viewport of the nearest [FixedContainer] that
// the widget is in, or nil.
func (wb *WidgetBase) fixedViewport() *WidgetBase {
	for p := wb.parentWidget(); p != nil; p = p.parentWidget() {
		if fc, ok := p.This.(FixedContainer); ok {
			if vp := fc.FixedViewport(); vp != nil {
				return vp.AsWidget()
			}
		}
	}
	return nil
}

// paddingBox returns the position offset (from Pos.Total) and the size
// of the padding box of the widget (inside its border).
func (wb *WidgetBase) paddingBox() (offset, size math32.Vector2) {
	m := wb.Styles.TotalMargin() // margin and border
	offset = math32.Vec2(m.Left, m.Top)
	size = wb.Geom.Size.Alloc.Total.Sub(math32.Vec2(m.Left+m.Right, m.Top+m.Bottom))
	return
}

// sizeDownOutOfFlow allocates the out of flow children of the frame their
// actual size, or, in a dimension in which both of the opposite sides of
// their inset are set, the space between them in their containing block.
func (fr *Frame) sizeDownOutOfFlow() {
	fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if !cwb.outOfFlow() {
			return tree.Continue
		}
		sz := &cwb.Geom.Size
		if cwb.styleSizeUpdate() {
			// its percentages are of its containing block (see
			// [WidgetBase.percentBase]), as its margins, which are in
			// the space of its size from before
			cwb.spaceFromStyle()
			sz.SetTotalFromContent(&sz.Actual)
		}
		in := cwb.Styles.Inset.Dots()
		set := cwb.Styles.InsetSet()
		_, cbsz := cwb.containingBlock().paddingBox()
		// sizes that are relative to the parent are of the containing block
		space := sz.Space
		for d := math32.X; d <= math32.Y; d++ {
			for _, v := range []units.Value{cwb.Styles.Min.Dim(d), cwb.Styles.Max.Dim(d)} {
				if v.Value > 0 && (v.Unit == units.UnitPw || v.Unit == units.UnitPh) {
					ref := cbsz.X
					if v.Unit == units.UnitPh {
						ref = cbsz.Y
					}
					sz.Actual.Total.SetDim(d, ref*v.Value/100+space.Dim(d))
					break
				}
			}
		}
		center := cwb.Styles.InsetCenter()
		if set.Left && set.Right && !center[0] {
			sz.Actual.Total.X = max(cbsz.X-in.Left-in.Right, 0)
		}
		if set.Top && set.Bottom && !center[1] {
			sz.Actual.Total.Y = max(cbsz.Y-in.Top-in.Bottom, 0)
		}
		sz.SetContentFromTotal(&sz.Actual)
		sz.Alloc = sz.Actual
		return tree.Continue
	})
}

// setPosOutOfFlow sets the position of the widget, which is out of the flow
// of its parent, from its inset and its containing block, using the given
// position in the parent for the dimensions in which no inset is set.
func (wb *WidgetBase) setPosOutOfFlow(parPos math32.Vector2) {
	cb := wb.containingBlock()
	off, cbsz := cb.paddingBox()
	cbpos := cb.Geom.Pos.Total.Add(off).Add(cb.Geom.Scroll.Round()) // with its content
	if wb.Styles.Position == styles.PositionScene {
		// relative to the scene, or a viewport (as of a web page), which
		// does not scroll with its content
		cbpos = off
		if cb != wb.Scene.AsWidget() {
			cbpos = cb.Geom.Pos.Total.Add(off)
		}
	}
	in := wb.Styles.Inset.Dots()
	set := wb.Styles.InsetSet()
	sz := wb.Geom.Size.Actual.Total
	pos := wb.Geom.RelPos.Add(parPos) // the static position
	center := wb.Styles.InsetCenter()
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
	wb.Geom.Pos.Total = pos
}

// relativeOffset returns the offset of a widget with a relative position
// from its position in the layout.
func (wb *WidgetBase) relativeOffset() math32.Vector2 {
	var off math32.Vector2
	in := wb.Styles.Inset.Dots()
	set := wb.Styles.InsetSet()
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

// stickyOffset returns the offset of a [styles.PositionSticky] widget at
// the given position in the layout of the given parent: the widget stays
// at its [styles.Style.Inset] from the edges of the visible part of the
// frame that it scrolls in (as it is scrolled past them), within the
// content of its parent.
func (wb *WidgetBase) stickyOffset(pwb *WidgetBase, pos math32.Vector2) math32.Vector2 {
	var off math32.Vector2
	sf := wb.parentScrollFrame()
	if sf == nil {
		return off
	}
	in := wb.Styles.Inset.Dots()
	set := wb.Styles.InsetSet()
	size := wb.Geom.Size.Actual.Total
	// the visible part of the scroll frame, and the content of the parent
	// (all of the content of the scroll frame, if it is the parent)
	view := math32.Box2{Min: sf.Geom.Pos.Content, Max: sf.Geom.Pos.Content.Add(sf.Geom.Size.Actual.Content)}
	cmin := pwb.Geom.Pos.Content
	csize := pwb.Geom.Size.Actual.Content
	if pwb == sf.AsWidget() {
		cmin = cmin.Add(sf.Geom.Scroll.Round())
		csize = sf.Geom.Size.Internal
	}
	cmax := cmin.Add(csize)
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
			np = max(min(np, cmax.Dim(d)-sz), p)
		} else if np < p {
			np = min(max(np, cmin.Dim(d)), p)
		}
		off.SetDim(d, np-p)
	}
	return off
}

// translateOffset returns the offset of the [styles.Style.Translate] of the
// widget in dots, with percentages of the element width and height of its
// own size.
func (wb *WidgetBase) translateOffset() math32.Vector2 {
	tr := &wb.Styles.Translate
	if tr.X.Value == 0 && tr.Y.Value == 0 {
		return math32.Vector2{}
	}
	sz := wb.Geom.Size.Actual.Total
	dots := func(v units.Value, size float32) float32 {
		switch v.Unit {
		case units.UnitEw, units.UnitEh:
			return v.Value / 100 * size
		}
		return wb.Styles.UnitContext.ToDots(v.Value, v.Unit)
	}
	return math32.Vec2(dots(tr.X, sz.X), dots(tr.Y, sz.Y))
}

// stacked returns whether the widget is rendered in the order of its
// z-index among its siblings: if it is positioned (not static), or has a
// z-index (see [styles.Style.ZIndex]).
func (wb *WidgetBase) stacked() bool {
	return wb.Styles.Position != styles.PositionInParent || wb.Styles.ZIndex != 0
}

// renderItem is a child widget to sort for [WidgetBase.renderOrder].
type renderItem struct {
	w     Widget
	layer int // -1: negative z-index; 0: static; 1: float; 2: positioned
	z     int
}

// renderOrder returns the children of the widget in the order that they are
// rendered: those that float after the others (over their backgrounds),
// and those that are positioned (not static) after them,
// in the increasing order of their ZIndex, except that those with a negative
// ZIndex are first. It returns nil if they are rendered in order.
func (wb *WidgetBase) renderOrder() []Widget {
	positioned := false
	wb.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.stacked() || cwb.isFloat() {
			positioned = true
			return tree.Break
		}
		return tree.Continue
	})
	if !positioned {
		return nil
	}
	var items []renderItem
	wb.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		it := renderItem{w: cw}
		switch {
		case cwb.stacked():
			it.layer, it.z = 2, cwb.Styles.ZIndex
			if it.z < 0 {
				it.layer = -1
			}
		case cwb.isFloat():
			it.layer = 1
		}
		items = append(items, it)
		return tree.Continue
	})
	slices.SortStableFunc(items, func(a, b renderItem) int {
		if a.layer != b.layer {
			return cmp.Compare(a.layer, b.layer)
		}
		return cmp.Compare(a.z, b.z)
	})
	ws := make([]Widget, len(items))
	for i, it := range items {
		ws[i] = it.w
	}
	return ws
}

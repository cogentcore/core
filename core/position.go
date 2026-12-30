// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cmp"
	"slices"

	"cogentcore.org/core/core/layout"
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
	layout.AddOutOfFlowExtent(&wb.Styles, &wb.Geom.Size, &fr.layout.OutOfFlowExtent)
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

// viewportWidth returns the width of the viewport that the widget is in for
// its units of it ([units.UnitVw]): that of the content of the viewport of
// the nearest [FixedContainer], without its scrollbar, if it has a size, or
// else 0, for that of the scene (as elements of 100vw in a web page in a
// browser, which would otherwise be wider than its tab, and scroll it).
func (wb *WidgetBase) viewportWidth() float32 {
	if vp := wb.fixedViewport(); vp != nil {
		return vp.Geom.Size.Alloc.Content.X
	}
	return 0
}

// viewportWidthUnit returns whether the given width depends on the width of
// the viewport.
func viewportWidthUnit(v units.Value) bool {
	switch v.Unit {
	case units.UnitVw, units.UnitVmin, units.UnitVmax:
		return v.Value != 0
	}
	return false
}

// sizeDownOutOfFlow allocates the out of flow children of the frame their
// actual size, or, in a dimension in which both of the opposite sides of
// their inset are set, the space between them in their containing block.
func (fr *Frame) sizeDownOutOfFlow() {
	fr.layout.Under = false
	fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if !cwb.outOfFlow() {
			return tree.Continue
		}
		if cwb.Styles.ZIndex < 0 {
			fr.layout.Under = true
		}
		sz := &cwb.Geom.Size
		if cwb.styleSizeUpdate() {
			// its percentages are of its containing block (see
			// [WidgetBase.percentBase]), as its margins, which are in
			// the space of its size from before
			layout.SetSpace(&cwb.Styles, &cwb.Geom)
			sz.SetTotalFromContent(&sz.Actual)
		}
		cb := cwb.containingBlock()
		_, cbsz := layout.PaddingBox(&cb.Styles, &cb.Geom)
		layout.SizeOutOfFlow(&cwb.Styles, sz, cbsz)
		return tree.Continue
	})
}

// setPosOutOfFlow sets the position of the widget, which is out of the flow
// of its parent, from its inset and its containing block, using the given
// position in the parent for the dimensions in which no inset is set.
func (wb *WidgetBase) setPosOutOfFlow(parPos math32.Vector2) {
	cb := wb.containingBlock()
	off, cbsz := layout.PaddingBox(&cb.Styles, &cb.Geom)
	cbpos := cb.Geom.Pos.Total.Add(off).Add(cb.Geom.Scroll.Round()) // with its content
	if wb.Styles.Position == styles.PositionScene {
		// relative to the scene, or a viewport (as of a web page), which
		// does not scroll with its content
		cbpos = off
		if cb != wb.Scene.AsWidget() {
			cbpos = cb.Geom.Pos.Total.Add(off)
		}
	}
	wb.Geom.Pos.Total = layout.OutOfFlowPos(&wb.Styles, wb.Geom.Size.Actual.Total, wb.Geom.RelPos.Add(parPos), cbpos, cbsz)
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
	// the visible part of the scroll frame, and the content of the parent
	// (all of the content of the scroll frame, if it is the parent)
	view := math32.Box2{Min: sf.Geom.Pos.Content, Max: sf.Geom.Pos.Content.Add(sf.Geom.Size.Actual.Content)}
	cmin := pwb.Geom.Pos.Content
	csize := pwb.Geom.Size.Actual.Content
	if pwb == sf.AsWidget() {
		cmin = cmin.Add(sf.Geom.Scroll.Round())
		csize = sf.Geom.Size.Internal
	}
	return layout.StickyOffset(&wb.Styles, wb.Geom.Size.Actual.Total, pos, view, math32.Box2{Min: cmin, Max: cmin.Add(csize)})
}

// stacked returns whether the widget is rendered in the order of its
// z-index among its siblings: if it is positioned (not static), or has a
// z-index (see [styles.Style.ZIndex]).
func (wb *WidgetBase) stacked() bool {
	return wb.Styles.Position != styles.PositionInParent || wb.Styles.ZIndex != 0
}

// renderLayer returns the layer of the widget in the order that it is
// rendered among its siblings (see [WidgetBase.renderOrder]): -1 for a
// negative z-index, 0 for static, 1 for floating, and 2 for positioned.
func (wb *WidgetBase) renderLayer() int {
	switch {
	case wb.stacked():
		if wb.Styles.ZIndex < 0 {
			return -1
		}
		return 2
	case wb.isFloat():
		return 1
	}
	return 0
}

// renderOrder returns the children of the widget in the order that they are
// rendered: those that float after the others (over their backgrounds),
// and those that are positioned (not static) after them,
// in the increasing order of their ZIndex, except that those with a negative
// ZIndex are first. It returns nil if they are rendered in order.
func (wb *WidgetBase) renderOrder() []Widget {
	ordered := true
	wb.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		ordered = cwb.renderLayer() == 0
		return ordered
	})
	if ordered {
		return nil
	}
	ws := make([]Widget, 0, len(wb.Children))
	wb.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		ws = append(ws, cw)
		return tree.Continue
	})
	slices.SortStableFunc(ws, func(a, b Widget) int {
		awb, bwb := a.AsWidget(), b.AsWidget()
		return cmp.Or(
			cmp.Compare(awb.renderLayer(), bwb.renderLayer()),
			// (0 for those that are not stacked)
			cmp.Compare(awb.Styles.ZIndex, bwb.Styles.ZIndex),
		)
	})
	return ws
}

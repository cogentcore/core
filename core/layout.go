// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"sync"

	"cogentcore.org/core/base/slicesx"
	"cogentcore.org/core/core/layout"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// The data types of the layout are in the [layout] package, which has the
// parts of the layout that do not depend on widgets.
type (
	// LayoutPasses is used for the SizeFromChildren method,
	// which can potentially compute different sizes for different passes.
	LayoutPasses = layout.Passes

	// GeomSize has all of the relevant Layout sizes.
	GeomSize = layout.GeomSize

	// GeomState contains the the layout geometry state for each widget.
	// Set by the parent Layout during the Layout process.
	GeomState = layout.GeomState
)

const (
	SizeUpPass    = layout.SizeUpPass
	SizeDownPass  = layout.SizeDownPass
	SizeFinalPass = layout.SizeFinalPass
)

// Layouter is an interface containing layout functions
// implemented by all types embedding [Frame].
type Layouter interface {
	Widget

	// AsFrame returns the Layouter as a [Frame].
	AsFrame() *Frame

	// LayoutSpace sets our Space based on Styles, Scroll, and Gap Spacing.
	// Other layout types can change this if they want to.
	LayoutSpace()

	// SizeFromChildren gathers Actual size from kids into our Actual.Content size.
	// Different Layout types can alter this to present different Content
	// sizes for the layout process, e.g., if Content is sized to fit allocation,
	// as in the [Toolbar] and [List] types.
	SizeFromChildren(iter int, pass LayoutPasses) math32.Vector2

	// SizeDownSetAllocs is the key SizeDown step that sets the allocations
	// in the children, based on our allocation.  In the default implementation
	// this calls SizeDownGrow if there is extra space to grow, or
	// SizeDownAllocActual to set the allocations as they currently are.
	SizeDownSetAllocs(iter int)

	// ManageOverflow uses overflow settings to determine if scrollbars
	// are needed, based on difference between ActualOverflow (full actual size)
	// and Alloc allocation.  Returns true if size changes as a result.
	// If updateSize is false, then the Actual and Alloc sizes are NOT
	// updated as a result of change from adding scrollbars
	// (generally should be true, but some cases not)
	ManageOverflow(iter int, updateSize bool) bool

	// ScrollChanged is called in the OnInput event handler for updating
	// when the scrollbar value has changed, for given dimension
	ScrollChanged(d math32.Dims, sb *Slider)

	// ScrollValues returns the maximum size that could be scrolled,
	// the visible size (which could be less than the max size, in which
	// case no scrollbar is needed), and visSize / maxSize as the VisiblePct.
	// This is used in updating the scrollbar and determining whether one is
	// needed in the first place
	ScrollValues(d math32.Dims) (maxSize, visSize, visPct float32)

	// ScrollGeom returns the target position and size for scrollbars
	ScrollGeom(d math32.Dims) (pos, sz math32.Vector2)

	// SetScrollParams sets scrollbar parameters.  Must set Step and PageStep,
	// but can also set others as needed.
	// Max and VisiblePct are automatically set based on ScrollValues maxSize, visPct.
	SetScrollParams(d math32.Dims, sb *Slider)
}

// AsFrame returns the given value as a [Frame] if it implements [Layouter]
// or nil otherwise.
func AsFrame(n tree.Node) *Frame {
	if t, ok := n.(Layouter); ok {
		return t.AsFrame()
	}
	return nil
}

func (fr *Frame) AsFrame() *Frame {
	return fr
}

var _ Layouter = &Frame{}

// contentGrower is a widget whose Max width is only the most that it grows
// to, not a width that it starts from when it shrinks (see
// [layout.Item.GrowsFromContent]).
type contentGrower interface {
	growsFromContent() bool
}

// setLayoutItems sets the properties of the layout container of the frame,
// and its items to the children of the frame that are in the flow of its
// layout. It is called before each of the steps of the layout that use the
// items, as the children can change between them.
func (fr *Frame) setLayoutItems() {
	li := &fr.layout
	li.OnlyFloats = fr.gatherItems(false) && len(li.Items) == 0 && fr.isBlockColumn()
}

// setFloatItems is as [Frame.setLayoutItems], but the items also include the
// children that float, for the methods for floats.
func (fr *Frame) setFloatItems() {
	fr.gatherItems(true)
}

// gatherItems sets the properties and the items of the layout container of
// the frame, with the children that float if floats is true, and returns
// whether there are any that do.
func (fr *Frame) gatherItems(floats bool) bool {
	li := &fr.layout
	li.Style, li.Geom, li.Label = &fr.Styles, &fr.Geom, fr
	li.FrColumns, li.FrLastRow, li.TableSpans = fr.FrColumns, fr.FrLastRow, fr.TableSpans
	li.Root = fr.Parent == nil
	li.ContentSizing = fr.Scene != nil && fr.Scene.hasFlag(sceneContentSizing)
	li.Trace, li.TraceDetail = DebugSettings.LayoutTrace, DebugSettings.LayoutTraceDetail
	// The items are set in place, not appended, as goscript makes a new object
	// for each struct that is appended, even if there is space for it.
	li.Items = slicesx.SetLength(li.Items, len(fr.Children))
	n := 0
	hasFloats := false
	fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.outOfFlow() {
			return tree.Continue
		}
		if cwb.isFloat() {
			hasFloats = true
			if !floats {
				return tree.Continue
			}
		}
		_, frame := cw.(Layouter)
		_, text := cw.(*Text)
		cg, ok := cw.(contentGrower)
		li.Items[n] = layout.Item{
			Style:            &cwb.Styles,
			Geom:             &cwb.Geom,
			Index:            i,
			HasChildren:      cwb.HasChildren(),
			IsFrame:          frame,
			IsText:           text,
			GrowsFromContent: ok && cg.growsFromContent(),
		}
		n++
		return tree.Continue
	})
	li.Items = li.Items[:n]
	// The items after these are cleared, to not keep deleted widgets: those
	// of the last time, which are up to one that is clear already.
	rest := li.Items[n:cap(li.Items)]
	for i := range rest {
		if rest[i].Style == nil {
			break
		}
		rest[i] = layout.Item{}
	}
	return hasFloats
}

// isFloat returns whether the widget floats (see [styles.Style.Float]).
func (wb *WidgetBase) isFloat() bool {
	return wb.Styles.Float != styles.FloatNone && !wb.outOfFlow()
}

// isBlockColumn returns whether the frame is a column that does not wrap,
// in which children can float.
func (fr *Frame) isBlockColumn() bool {
	return fr.Styles.Display == styles.Flex && fr.Styles.Direction == styles.Column && !fr.Styles.Wrap
}

// layoutFloats lays out the children of the frame that float, and those
// beside them, from their current sizes, if it has any, and returns whether
// any of their allocations changed.
func (fr *Frame) layoutFloats() bool {
	if !fr.isBlockColumn() || !fr.gatherItems(true) {
		fr.layout.Floats = nil
		return false
	}
	return fr.layout.LayoutFloats()
}

// StackTopWidget returns the [Frame.StackTop] element as a [WidgetBase].
func (fr *Frame) StackTopWidget() *WidgetBase {
	n := fr.Child(fr.StackTop)
	return AsWidget(n)
}

// SizeUp (bottom-up) gathers Actual sizes from our Children & Parts,
// based on Styles.Min / Max sizes and actual content sizing
// (e.g., text size), along with the intrinsic min-content and preferred
// widths (see [layout.Container.IntrinsicWidths]). Wrapping [Text] starts out at its
// preferred width (on one line), and is re-wrapped to its allocated width
// in SizeDown; flex wrap layouts are wrapped in SizeDown.
func (wb *WidgetBase) SizeUp() {
	wb.SizeUpWidget()
}

// SizeUpWidget is the standard Widget SizeUp pass
func (wb *WidgetBase) SizeUpWidget() {
	layout.SizeFromStyle(&wb.Styles, &wb.Geom)
	wb.sizeUpParts()
	sz := &wb.Geom.Size
	sz.SetTotalFromContent(&sz.Actual)
	layout.SizeAspect(&wb.Styles, &wb.Geom.Size, false)
	wb.sizeUpIntrinsic()
}

// sizeUpIntrinsic sets the intrinsic widths of a widget that has no
// children of its own in the layout: both are its actual width. A widget
// with parts (such as a button, switch, or chooser) is not narrowed, as
// its parts are laid out within its actual size: its label stays on one
// line, and the frame that it is in scrolls if it does not fit.
func (wb *WidgetBase) sizeUpIntrinsic() {
	sz := &wb.Geom.Size
	sz.MinWidth, sz.PrefWidth = sz.Actual.Total.X, sz.Actual.Total.X
}

// specifiedHeight returns the height of the content of the widget that is
// specified by its style, if it is: its Min height in units that are not
// relative to its parent, or a percentage of the specified height of its
// parent, if it has a Min height and no Max height (as for a height in CSS).
func (wb *WidgetBase) specifiedHeight() (float32, bool) {
	s := &wb.Styles
	mn := s.Min.Y
	if mn.Value <= 0 || mn.Custom != nil || s.Max.Y.Value > 0 {
		return 0, false
	}
	switch mn.Unit {
	case units.UnitPw:
		return 0, false
	case units.UnitPh:
		pwb := wb.parentWidget()
		if pwb == nil {
			return 0, false
		}
		ph, ok := pwb.specifiedHeight()
		if !ok {
			return 0, false
		}
		return max(ph*0.01*mn.Value-layout.BoxSizingSpace(s).Y, 0), true
	}
	return math32.Ceil(mn.Dots) - layout.BoxSizingSpace(s).Y, true
}

// updateParentRelSizes updates any parent-relative Min, Max size values
// based on current actual parent sizes.
func (wb *WidgetBase) updateParentRelSizes() bool {
	pwb := wb.parentWidget()
	if pwb == nil {
		return false
	}
	if wb.outOfFlow() {
		// of its containing block (see [WidgetBase.percentBase]), as the
		// max-height of a dialog in an element that is of no height itself
		if cb := wb.containingBlock(); cb != nil {
			if _, sz := layout.PaddingBox(&cb.Styles, &cb.Geom); sz.X > 0 && sz.Y > 0 {
				var cbsz layout.GeomSize
				cbsz.Alloc.Content = sz
				return layout.SizeFromParent(&wb.Styles, &wb.Geom.Size, &cb.Styles, &cbsz, sz.Y, true)
			}
		}
	}
	h, ok := pwb.specifiedHeight()
	return layout.SizeFromParent(&wb.Styles, &wb.Geom.Size, &pwb.Styles, &pwb.Geom.Size, h, ok)
}

// sizeUpParts adjusts the Content size to hold the Parts layout if present
func (wb *WidgetBase) sizeUpParts() {
	if wb.Parts == nil {
		return
	}
	wb.Parts.SizeUp()
	sz := &wb.Geom.Size
	sz.FitSizeMax(&sz.Actual.Content, wb.Parts.Geom.Size.Actual.Total)
}

func (fr *Frame) SizeUp() {
	if !fr.HasChildren() {
		fr.layout.Items = nil // (to not keep deleted widgets, see gatherItems)
		fr.SizeUpWidget()     // behave like a widget
		return
	}
	layout.SizeFromStyle(&fr.Styles, &fr.Geom)
	fr.layout.ScrollSize.SetZero() // we don't know yet
	fr.layout.OutOfFlowExtent.SetZero()
	fr.setInitCells()
	fr.This.(Layouter).LayoutSpace()
	fr.sizeUpChildren() // kids do their own thing
	fr.sizeUpBasis()
	fr.sizeFromChildrenFit(0, SizeUpPass)
	fr.layout.SetIntrinsicWidths(fr.childrenIntrinsicWidths())
	layout.SizeAspect(&fr.Styles, &fr.Geom.Size, false)
	if fr.Parts != nil {
		fr.Parts.SizeUp() // just to get sizes -- no std role in layout
	}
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

// sizeUpBasis sets the width of the children that have a
// [styles.Style.Basis] to it (down to their min-content width), as their
// preferred width, from which they grow and shrink, as a flex item in CSS
// (as the events of the current events portal of Wikipedia, of flex: 100 1
// 200px, which started from their text on one line), and as a table cell
// of a width in CSS, whose column is narrowed from it to fit its table.
func (fr *Frame) sizeUpBasis() {
	if fr.Styles.Display == styles.Stacked {
		return
	}
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.Styles.Basis.X.Dots <= 0 {
			return tree.Continue
		}
		sz := &cwb.Geom.Size
		w := layout.BasisWidth(&cwb.Styles, sz)
		sz.Actual.Total.X = w
		sz.SetContentFromTotal(&sz.Actual)
		sz.Preferred.X = w
		sz.PrefWidth = max(sz.PrefWidth, w)
		return tree.Continue
	})
}

// LayoutSpace sets our Space based on Styles and Scroll.
// Other layout types can change this if they want to.
func (fr *Frame) LayoutSpace() {
	layout.SetSpace(&fr.Styles, &fr.Geom)
	fr.Geom.Size.Space.SetAdd(fr.layout.ScrollSize)
}

// sizeUpChildren calls SizeUp on all the children of this node
func (fr *Frame) sizeUpChildren() {
	if fr.Styles.Display == styles.Stacked && !fr.LayoutStackTopOnly {
		fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			cw.SizeUp()
			return tree.Continue
		})
		return
	}
	fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cw.SizeUp()
		cwb.addOutOfFlowExtent()
		return tree.Continue
	})
}

// setInitCells sets the initial default assignment of cell indexes
// to each widget, based on layout type.
func (fr *Frame) setInitCells() {
	if fr.Styles.Display != styles.Flex && fr.Styles.Display != styles.Grid {
		fr.UpdateStackedVisibility()
	}
	fr.setLayoutItems()
	fr.layout.PlaceItems(len(fr.Children))
}

// UpdateStackedVisibility updates the visibility for Stacked layouts
// so the StackTop widget is visible, and others are Invisible.
func (fr *Frame) UpdateStackedVisibility() {
	fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cwb.SetState(i == fr.StackTop, states.Displayable)
		cwb.Geom.Cell = image.Point{0, 0}
		return tree.Continue
	})
}

// sizeFromChildrenFit gathers Actual size from kids, and calls [layout.Container.FitContent]
// to update Actual and Internal size based on this.
func (fr *Frame) sizeFromChildrenFit(iter int, pass LayoutPasses) {
	ksz := fr.This.(Layouter).SizeFromChildren(iter, pass)
	fr.layout.FitRounding(&ksz)
	fsz := ksz // of the children in the flow
	if fr.SizesAbsolute {
		for d := math32.X; d <= math32.Y; d++ {
			if fr.Styles.Overflow.Dim(d) < styles.OverflowAuto { // (scrolls to them otherwise)
				ksz.SetDim(d, max(ksz.Dim(d), fr.layout.OutOfFlowExtent.Dim(d)))
			}
		}
	}
	fr.layout.AbsoluteExtra = ksz.Sub(fsz)
	fr.setLayoutItems()
	fr.layout.FitContent(ksz, pass)
	fr.layout.SizeOverflow()
	if DebugSettings.LayoutTrace {
		sz := &fr.Geom.Size
		fmt.Println(fr, pass, "FromChildren:", ksz, "Content:", sz.Actual.Content, "Internal:", sz.Internal)
	}
}

// SizeFromChildren gathers Actual size from kids.
// Different Layout types can alter this to present different Content
// sizes for the layout process, e.g., if Content is sized to fit allocation,
// as in the [Toolbar] and [List] types.
func (fr *Frame) SizeFromChildren(iter int, pass LayoutPasses) math32.Vector2 {
	var ksz math32.Vector2
	if fr.Styles.Display == styles.Stacked {
		ksz = fr.sizeFromChildrenStacked()
	} else {
		fr.setLayoutItems()
		ksz = fr.layout.SizeCells(iter, pass)
	}
	return ksz
}

// sizeFromChildrenStacked for stacked case
func (fr *Frame) sizeFromChildrenStacked() math32.Vector2 {
	fr.layout.InitCells()
	kwb := fr.StackTopWidget()
	li := &fr.layout
	var ksz math32.Vector2
	if kwb != nil {
		ksz = kwb.Geom.Size.Actual.Total
		kgrw := kwb.Styles.Grow
		for ma := math32.X; ma <= math32.Y; ma++ { // main axis = X then Y
			md := li.Cell(ma, 0, 0)
			if md == nil {
				continue
			}
			md.Size = ksz
			md.Grow = kgrw
		}
	}
	return ksz
}

// SizeDown (top-down, multiple iterations possible) provides top-down
// size allocations based initially on Scene available size and
// the SizeUp Actual sizes.  If there is extra space available, it is
// allocated according to the Grow factors.
// Flexible elements (e.g., Flex Wrap layouts and Text with word wrap)
// update their Actual size based on available Alloc size (re-wrap),
// to fit the allocated shape vs. the initial bottom-up guess.
// However, do NOT grow the Actual size to match Alloc at this stage,
// as Actual sizes must always represent the minimums (see Position).
// Returns true if any change in Actual size occurred.
func (wb *WidgetBase) SizeDown(iter int) bool {
	wb.updateParentRelSizes()
	aspect := layout.SizeAspect(&wb.Styles, &wb.Geom.Size, true)
	redo := wb.sizeDownParts(iter)
	return redo || aspect
}

func (wb *WidgetBase) sizeDownParts(iter int) bool {
	if wb.Parts == nil {
		return false
	}
	sz := &wb.Geom.Size
	psz := &wb.Parts.Geom.Size
	pgrow, _ := layout.GrowToAlloc(&wb.Styles, sz.Actual.Content, sz.Alloc.Content, sz.Max)
	psz.Alloc.Total = pgrow // parts = content
	psz.SetContentFromTotal(&psz.Alloc)
	redo := wb.Parts.SizeDown(iter)
	if redo && DebugSettings.LayoutTrace {
		fmt.Println(wb, "Parts triggered redo")
	}
	return redo
}

// sizeDownChildren calls SizeDown on the Children.
// The kids must have their Size.Alloc set prior to this, which
// is what Layout type does.  Other special widget types can
// do custom layout and call this too.
func (wb *WidgetBase) sizeDownChildren(iter int) bool {
	redo := false
	wb.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		re := cw.SizeDown(iter)
		if re && DebugSettings.LayoutTrace {
			fmt.Println(wb, "SizeDownChildren child:", cwb.Name, "triggered redo")
		}
		redo = redo || re
		return tree.Continue
	})
	return redo
}

// sizeDownChildren calls SizeDown on the Children.
// The kids must have their Size.Alloc set prior to this, which
// is what Layout type does.  Other special widget types can
// do custom layout and call this too.
func (fr *Frame) sizeDownChildren(iter int) bool {
	if fr.Styles.Display == styles.Stacked && !fr.LayoutStackTopOnly {
		redo := false
		fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			re := cw.SizeDown(iter)
			if i == fr.StackTop {
				redo = redo || re
			}
			return tree.Continue
		})
		return redo
	}
	return fr.WidgetBase.sizeDownChildren(iter)
}

func (fr *Frame) SizeDown(iter int) bool {
	redo := fr.sizeDownFrame(iter)
	if redo && DebugSettings.LayoutTrace {
		fmt.Println(fr, "SizeDown redo")
	}
	return redo
}

// sizeDownFrame is the [Frame] standard SizeDown pass, returning true if another
// iteration is required.  It allocates sizes to fit given parent-allocated
// total size.
func (fr *Frame) sizeDownFrame(iter int) bool {
	if !fr.HasChildren() || !fr.layout.ShapeCheck() {
		return fr.WidgetBase.SizeDown(iter) // behave like a widget
	}
	fr.updateParentRelSizes()
	if iter == 0 { // the sizes of the children from SizeUp
		fr.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			cwb.Geom.Size.Preferred = cwb.Geom.Size.Actual.Total
			return tree.Continue
		})
	}
	sz := &fr.Geom.Size
	if fr.Parent != nil {
		// A frame is never allocated less than its Min (as a min-width in
		// CSS), even when its parent narrows it (as a block in a column):
		// its children are laid out in at least that, and it then
		// overflows its parent, which scrolls if it can.
		styles.SetClampMinVector(&sz.Alloc.Content, sz.Min)
	}
	styles.SetClampMaxVector(&sz.Alloc.Content, sz.Max) // can't be more than max..
	sz.SetTotalFromContent(&sz.Alloc)
	// as high as its aspect ratio makes it, for its children too
	aspect := layout.SizeAspect(&fr.Styles, &fr.Geom.Size, true)
	if DebugSettings.LayoutTrace {
		fmt.Println(fr, "Managing Alloc:", sz.Alloc.Content)
	}
	chg := fr.This.(Layouter).ManageOverflow(iter, true) // this must go first.
	wrapped := false
	if iter <= 1 && fr.Styles.IsFlexWrap() {
		fr.setLayoutItems()
		wrapped = fr.layout.WrapItems(iter) // first recompute wrap
		if iter == 0 {
			wrapped = true // always update
		}
	}
	if iter <= 1 && fr.Styles.AutoColumns() {
		fr.setLayoutItems()
		wrapped = fr.layout.FitColumns(iter) || iter == 0
	}
	fr.This.(Layouter).SizeDownSetAllocs(iter)
	fr.sizeDownOutOfFlow()
	floatsChanged := fr.layoutFloats()
	redo := fr.sizeDownChildren(iter) || floatsChanged
	if redo || wrapped {
		fr.sizeFromChildrenFit(iter, SizeDownPass)
	}
	fr.sizeDownParts(iter)                                   // no std role, just get sizes
	if layout.SizeAspect(&fr.Styles, &fr.Geom.Size, false) { // after its content (which can make it higher)
		aspect = true
	}
	return chg || wrapped || redo || aspect
}

// SizeDownSetAllocs is the key SizeDown step that sets the allocations
// in the children, based on our allocation.  In the default implementation
// this calls SizeDownGrow if there is extra space to grow, or
// SizeDownAllocActual to set the allocations as they currrently are.
func (fr *Frame) SizeDownSetAllocs(iter int) {
	sz := &fr.Geom.Size
	extra := sz.Alloc.Content.Sub(fr.layout.FlowSize()) // note: critical to use internal to be accurate
	// Children that grow only grow within the space of the frame.
	fr.setLayoutItems()
	fr.layout.SetGrowExtra()
	if extra.X > 0 || extra.Y > 0 {
		if DebugSettings.LayoutTrace {
			fmt.Println(fr, "SizeDown extra:", extra, "Internal:", sz.Internal, "Alloc:", sz.Alloc.Content)
		}
		fr.sizeDownGrow(iter, extra)
	} else {
		fr.sizeDownAllocActual() // set allocations as is
	}
	fr.layout.ShrinkColumnHeights()
}

// ManageOverflow uses overflow settings to determine if scrollbars
// are needed (Internal > Alloc).  Returns true if size changes as a result.
// If updateSize is false, then the Actual and Alloc sizes are NOT
// updated as a result of change from adding scrollbars
// (generally should be true, but some cases not)
func (fr *Frame) ManageOverflow(iter int, updateSize bool) bool {
	sz := &fr.Geom.Size
	sbw := math32.Ceil(fr.Styles.ScrollbarWidth.Dots)
	change := false
	// The scene is being sized to fit its content, from no size,
	// so it does not overflow: scrollbars would only make it bigger.
	sizing := fr.Parent == nil && fr.Scene != nil && fr.Scene.hasFlag(sceneContentSizing)
	if iter == 0 {
		fr.layout.ScrollSize.SetZero()
		fr.setScrollsOff()
		for d := math32.X; d <= math32.Y; d++ {
			if fr.Styles.Overflow.Dim(d) == styles.OverflowScroll {
				if !fr.HasScroll[d] {
					change = true
				}
				fr.HasScroll[d] = true
				fr.layout.ScrollSize.SetDim(d.Other(), sbw)
			}
		}
	}
	for d := math32.X; d <= math32.Y; d++ {
		maxSize, visSize, _ := fr.This.(Layouter).ScrollValues(d)
		if d == math32.X {
			maxSize = fr.overflowWidth(iter, maxSize)
		}
		ofd := maxSize - visSize
		switch fr.Styles.Overflow.Dim(d) {
		// case styles.OverflowVisible:
		// note: this shouldn't happen -- just have this in here for monitoring
		// fmt.Println(ly, "OverflowVisible ERROR -- shouldn't have overflow:", d, ofd)
		case styles.OverflowAuto:
			if ofd < 0.5 || sizing {
				if fr.HasScroll[d] {
					if DebugSettings.LayoutTrace {
						fmt.Println(fr, "turned off scroll", d)
					}
					change = true
					fr.HasScroll[d] = false
					fr.layout.ScrollSize.SetDim(d.Other(), 0)
				}
				continue
			}
			if !fr.HasScroll[d] {
				change = true
			}
			fr.HasScroll[d] = true
			fr.layout.ScrollSize.SetDim(d.Other(), sbw)
			if change && DebugSettings.LayoutTrace {
				fmt.Println(fr, "OverflowAuto enabling scrollbars for dim for overflow:", d, ofd, "alloc:", sz.Alloc.Content.Dim(d), "internal:", sz.Internal.Dim(d))
			}
		}
	}
	fr.This.(Layouter).LayoutSpace() // adds the scroll space
	if updateSize {
		sz.SetTotalFromContent(&sz.Actual)
		sz.SetContentFromTotal(&sz.Alloc) // alloc is *decreased* from any increase in space
	}
	if change && DebugSettings.LayoutTrace {
		fmt.Println(fr, "ManageOverflow changed")
	}
	return change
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

// sizeDownGrow grows the element sizes based on total extra and Grow
func (fr *Frame) sizeDownGrow(iter int, extra math32.Vector2) {
	// The Max of a child relative to the size of this frame (a percentage
	// or a calc of one), which its SizeUp could not know, is of the size
	// allocated to this frame before its children grow, so that the width
	// that one of them cannot take goes to the others (as the bars of the
	// parties of the election results of nytimes.com, of 55% and 44%, which
	// were halves of the width up to the 44%).
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if layout.RelativeMax(&cwb.Styles) {
			cwb.updateParentRelSizes()
		}
		return tree.Continue
	})
	if fr.Styles.Display == styles.Stacked {
		fr.sizeDownGrowStacked()
	} else {
		fr.layout.GrowItems(iter, extra)
	}
}

// sizeDownAllocActual sets Alloc to Actual for no-extra case.
func (fr *Frame) sizeDownAllocActual() {
	if fr.Styles.Display == styles.Stacked {
		fr.sizeDownAllocActualStacked()
		return
	}
	// todo: wrap needs special case
	fr.layout.AllocActual()
}

// sizeDownGrowStacked allocates all of the allocation of a stacked frame to
// its children.
func (fr *Frame) sizeDownGrowStacked() {
	// todo: could actually use the grow factors to decide if growing here?
	fr.allocStacked(fr.Geom.Size.Alloc.Content)
}

// sizeDownAllocActualStacked allocates all of the actual size of a stacked
// frame to its children.
func (fr *Frame) sizeDownAllocActualStacked() {
	fr.allocStacked(fr.Geom.Size.Actual.Content)
}

// allocStacked allocates the given size to the children of a stacked frame.
func (fr *Frame) allocStacked(size math32.Vector2) {
	if fr.LayoutStackTopOnly {
		if kwb := fr.StackTopWidget(); kwb != nil {
			ksz := &kwb.Geom.Size
			ksz.Alloc.Total = size
			ksz.SetContentFromTotal(&ksz.Alloc)
		}
		return
	}
	// note: allocate everyone in case they are flipped to top
	// need a new layout if size is actually different
	fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		ksz := &cwb.Geom.Size
		ksz.Alloc.Total = size
		ksz.SetContentFromTotal(&ksz.Alloc)
		return tree.Continue
	})
}

// sizeFinalUpdateChildrenSizes can optionally be called for layouts
// that dynamically create child elements based on final layout size.
// It ensures that the children are properly sized.
func (fr *Frame) sizeFinalUpdateChildrenSizes() {
	fr.SizeUp()
	iter := 3 // late stage..
	fr.This.(Layouter).SizeDownSetAllocs(iter)
	fr.sizeDownChildren(iter)
	fr.sizeDownParts(iter) // no std role, just get sizes
}

// SizeFinal is (bottom-up) similar to SizeUp but done at the end of the
// Sizing phase: first grows widget Actual sizes based on their Grow
// factors, up to their Alloc sizes.  Then gathers this updated final
// actual Size information for layouts to register their actual sizes
// prior to positioning, which requires accurate Actual vs. Alloc
// sizes to perform correct alignment calculations.
func (wb *WidgetBase) SizeFinal() {
	wb.Geom.RelPos.SetZero()
	sz := &wb.Geom.Size
	sz.Internal = sz.Actual.Content // keep it before we grow
	wb.growToAlloc()
	layout.SizeAspect(&wb.Styles, &wb.Geom.Size, false) // for its final width
	wb.styleSizeUpdate()                                // now that sizes are stable, ensure styling based on size is updated
	wb.sizeFinalParts()
	sz.SetTotalFromContent(&sz.Actual)
}

// growToAlloc grows our Actual size up to current Alloc size
// for any dimension with a non-zero Grow factor.
// If Grow is < 1, then the size is increased in proportion, but
// any factor > 1 produces a full fill along that dimension.
// Returns true if this resulted in a change in our Total size.
func (wb *WidgetBase) growToAlloc() bool {
	if (wb.Scene != nil && wb.Scene.hasFlag(sceneContentSizing)) || wb.Styles.GrowWrap {
		return false
	}
	sz := &wb.Geom.Size
	act, change := layout.GrowToAlloc(&wb.Styles, sz.Actual.Total, sz.Alloc.Total, sz.MaxTotal())
	if change {
		if DebugSettings.LayoutTrace {
			fmt.Println(wb, "GrowToAlloc:", sz.Alloc.Total, "from actual:", sz.Actual.Total)
		}
		sz.Actual.Total = act // already has max constraint
		sz.SetContentFromTotal(&sz.Actual)
	}
	return change
}

// sizeFinalParts adjusts the Content size to hold the Parts Final sizes
func (wb *WidgetBase) sizeFinalParts() {
	if wb.Parts == nil {
		return
	}
	wb.Parts.SizeFinal()
	sz := &wb.Geom.Size
	sz.FitSizeMax(&sz.Actual.Content, wb.Parts.Geom.Size.Actual.Total)
}

func (fr *Frame) SizeFinal() {
	if !fr.HasChildren() || !fr.layout.ShapeCheck() {
		fr.WidgetBase.SizeFinal() // behave like a widget
		return
	}
	fr.Geom.RelPos.SetZero()
	fr.sizeFinalChildren() // kids do their own thing
	fr.sizeDownOutOfFlow() // their final size is still that of their inset
	fr.layoutFloats()      // with the final sizes
	fr.sizeFromChildrenFit(0, SizeFinalPass)
	fr.growToAlloc()
	fr.dropFittingScroll()
	layout.SizeAspect(&fr.Styles, &fr.Geom.Size, false) // for its final width
	fr.styleSizeUpdate()                                // now that sizes are stable, ensure styling based on size is updated
	fr.sizeFinalParts()
}

// dropFittingScroll turns off the scrolling in width of a frame with an
// auto overflow whose content fits it once it has its final size (within
// the rounding of sizes, as the width of a scrollbar that is rounded up,
// up to a pixel and a half beyond it): rows that wrap deeper in it are
// only sized to fit after it decides to scroll (see [Frame.ManageOverflow]),
// as the row of links of the footer of pkg.go.dev, which made its page
// scroll by a pixel or less. The space of the scrollbar is given to its
// content.
func (fr *Frame) dropFittingScroll() {
	if !fr.HasScroll[math32.X] || fr.Styles.Overflow.X != styles.OverflowAuto {
		return
	}
	maxSize, visSize, _ := fr.This.(Layouter).ScrollValues(math32.X)
	if maxSize-visSize > 1.5 {
		return
	}
	sz := &fr.Geom.Size
	fr.HasScroll[math32.X] = false
	fr.layout.ScrollSize.SetDim(math32.Y, 0)
	fr.This.(Layouter).LayoutSpace()
	sz.SetContentFromTotal(&sz.Actual)
	sz.SetContentFromTotal(&sz.Alloc)
}

// sizeFinalChildren calls SizeFinal on all the children of this node
func (wb *WidgetBase) sizeFinalChildren() {
	wb.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cw.SizeFinal()
		return tree.Continue
	})
}

// sizeFinalChildren calls SizeFinal on all the children of this node
func (fr *Frame) sizeFinalChildren() {
	if fr.Styles.Display == styles.Stacked && !fr.LayoutStackTopOnly {
		fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			cw.SizeFinal()
			return tree.Continue
		})
		return
	}
	fr.WidgetBase.sizeFinalChildren()
}

// styleSizeUpdate updates styling size values for widget and its parent,
// which should be called after these are updated. Returns true if any changed.
func (wb *WidgetBase) styleSizeUpdate() bool {
	pwb := wb.parentWidget()
	if pwb == nil {
		return false
	}
	wb.updateParentRelSizes()
	scsz := math32.FromPoint(wb.Scene.SceneGeom.Size)
	if vw := wb.viewportWidth(); vw > 0 {
		scsz.X = vw
	}
	s := &wb.Styles
	viewportSized := s.UnitContext.Vpw != scsz.X && (viewportWidthUnit(s.Min.X) || viewportWidthUnit(s.Max.X))
	sz := wb.Geom.Size.Alloc.Content
	psz := wb.percentBase(pwb)
	chg := wb.Styles.UnitContext.SetSizes(scsz.X, scsz.Y, sz.X, sz.Y, psz.X, psz.Y)
	if chg {
		wb.Styles.ToDots()
		// padding and margins of percentages that changed were not those
		// of the layout (as the padding-bottom: 56.25% of the boxes of
		// the images of edition.cnn.com that its scripts make, which were
		// of the width of the page before it was laid out), nor were sizes
		// of the width of a viewport whose scrollbar was only added in it
		if space := wb.Styles.BoxSpace().Size().Ceil(); math32.Abs(space.X-wb.Geom.Size.Space.X) > 0.5 || math32.Abs(space.Y-wb.Geom.Size.Space.Y) > 0.5 || viewportSized {
			wb.Scene.spaceChanged = true
		}
	}
	return chg
}

// Position uses the final sizes to set relative positions within layouts
// according to alignment settings.
func (wb *WidgetBase) Position() {
	wb.positionParts()
}

func (wb *WidgetBase) positionParts() {
	if wb.Parts == nil {
		return
	}
	sz := &wb.Geom.Size
	pgm := &wb.Parts.Geom
	pgm.RelPos.X = styles.AlignPos(wb.Parts.Styles.Justify.Content, pgm.Size.Actual.Total.X, sz.Actual.Content.X)
	pgm.RelPos.Y = styles.AlignPos(wb.Parts.Styles.Align.Content, pgm.Size.Actual.Total.Y, sz.Actual.Content.Y)
	if DebugSettings.LayoutTrace {
		fmt.Println(wb.Parts, "parts align pos:", pgm.RelPos)
	}
	wb.Parts.This.(Widget).Position()
}

// positionChildren runs Position on the children
func (wb *WidgetBase) positionChildren() {
	wb.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cw.Position()
		return tree.Continue
	})
}

// Position uses the final sizes to position everything within layouts
// according to alignment settings.
func (fr *Frame) Position() {
	if !fr.HasChildren() || !fr.layout.ShapeCheck() {
		fr.WidgetBase.Position() // behave like a widget
		return
	}
	if fr.Parent == nil {
		root := layout.Item{Style: &fr.Styles, Geom: &fr.Geom}
		root.Align(&fr.Styles, math32.Y, math32.Vector2{}, 0)
	}
	fr.ConfigScrolls() // and configure the scrolls
	if fr.Styles.Display == styles.Stacked {
		fr.positionStacked()
	} else {
		fr.positionItems()
		fr.positionStatic()
		fr.positionChildren()
	}
	fr.positionParts()
}

// positionItems sets the positions of the children of the frame that are
// in the flow of its layout, or float in it.
func (fr *Frame) positionItems() {
	if fr.Styles.Display == styles.Flex && fr.Styles.Direction == styles.Column && fr.layout.Floats != nil {
		fr.setFloatItems()
		fr.layout.PositionFloats()
		return
	}
	fr.setLayoutItems()
	li := &fr.layout
	for i := range li.Items {
		it := &li.Items[i]
		if li.AlignsBaseline(it) {
			it.Baseline, it.HasBaseline = AsWidget(fr.Child(it.Index)).firstBaseline()
		}
	}
	li.PositionItems()
}

// positionStatic sets the positions in the layout of the children of the
// frame that are out of its flow (absolute and fixed ones), which they have
// in the dimensions in which their inset is not set (their static position
// in CSS): right after the child in the flow before them, below it in a
// column (as the dropdown panels of the menus of MDN, below their buttons,
// which covered them), and beside it in a row, or at the start.
func (fr *Frame) positionStatic() {
	var prev *WidgetBase
	column := fr.Styles.Display != styles.Grid && fr.Styles.Direction == styles.Column
	fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if !cwb.StateIs(states.Displayable) {
			return tree.Continue
		}
		if !cwb.outOfFlow() {
			prev = cwb
			return tree.Continue
		}
		var pos math32.Vector2
		if prev != nil {
			pos = prev.Geom.RelPos
			if b, ok := cwb.This.(Baseliner); ok && !column && fr.Styles.Align.Items == styles.Baseline {
				if pb, ok := prev.firstBaseline(); ok { // on the line of the text before it
					pos.Y += pb - b.Baseline()
				}
			}
			if column {
				pos.X = 0
				pos.Y += prev.Geom.Size.Actual.Total.Y
			} else {
				pos.X += prev.Geom.Size.Actual.Total.X
			}
		}
		cwb.Geom.RelPos = pos
		return tree.Continue
	})
}

// Baseliner is implemented by widgets that render text themselves, for
// aligning them with others on the baseline of their (first line of) text.
type Baseliner interface {

	// Baseline returns the distance from the top of the widget to the
	// baseline, once it has its size.
	Baseline() float32
}

// firstBaseline returns the distance from the top of the widget to the
// baseline of its first line of text: that of a [Text], or of the first
// child of a [Frame] that has one, and whether there is one.
func (wb *WidgetBase) firstBaseline() (float32, bool) {
	top := wb.Styles.BoxSpace().Top
	switch w := wb.This.(type) {
	case Baseliner:
		return w.Baseline(), true
	case *Text:
		if w.paintText == nil || len(w.paintText.Lines) == 0 {
			return 0, false
		}
		ls := w.paintText
		return top + ls.Lines[0].Offset.Y - ls.Bounds.Min.Y, true
	case *TextField:
		// its line of text, at the top of its content (as the search
		// field of the Python docs, beside the text of its label)
		if w.renderAll == nil || len(w.renderAll.Lines) == 0 {
			return 0, false
		}
		ls := w.renderAll
		return top + ls.Lines[0].Offset.Y - ls.Bounds.Min.Y, true
	}
	// a frame, or a widget that is one (as a chooser, whose text is the
	// baseline of the select of the Python docs, beside its label)
	fr := AsFrame(wb.This)
	if fr == nil {
		return 0, false
	}
	if b, ok := fr.rowBaseline(); ok {
		return top + b, true
	}
	var base float32
	found := false
	content := fr.Geom.Size.Actual.Content.Y
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if b, ok := cwb.firstBaseline(); ok {
			// a child of a row that is centered (as the text of a chooser)
			// is lower by half of the space around it
			if fr.Styles.Direction == styles.Row && styles.ItemAlign(fr.Styles.Align.Items, cwb.Styles.Align.Self) == styles.Center {
				b += max(content-cwb.Geom.Size.Actual.Total.Y, 0) / 2
			}
			base, found = top+b, true
			return tree.Break
		}
		return tree.Continue
	})
	return base, found
}

// rowBaseline returns the baseline of the first line of a frame that is
// a row aligned on baselines (see [layout.Container.AlignsBaseline]), from the top of
// its content, and whether it has one: where its items with text are
// aligned, in the line of the size of its largest item.
func (fr *Frame) rowBaseline() (float32, bool) {
	if fr.Styles.Direction != styles.Row || fr.Styles.Align.Items != styles.Baseline {
		return 0, false
	}
	var cross, desc float32
	found := false
	idx := 0
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.Geom.Cell.X == 0 && idx > 0 {
			return tree.Break // the first line only
		}
		idx++
		h := cwb.Geom.Size.Actual.Total.Y
		cross = max(cross, h)
		if styles.ItemAlign(fr.Styles.Align.Items, cwb.Styles.Align.Self) != styles.Baseline {
			return tree.Continue
		}
		if b, ok := cwb.firstBaseline(); ok {
			desc, found = max(desc, h-b), true
		}
		return tree.Continue
	})
	if !found {
		return 0, false
	}
	return cross - desc, true
}

func (fr *Frame) positionStacked() {
	avail := fr.Geom.Size.Alloc.Content.Sub(fr.Geom.Size.InnerSpace)
	fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cwb.Geom.RelPos = layout.StackedPos(&cwb.Styles, cwb.Geom.Size.Actual.Total, avail)
		if !fr.LayoutStackTopOnly || i == fr.StackTop {
			cw.Position()
		}
		return tree.Continue
	})
}

// ApplyScenePos computes scene-based absolute positions and final BBox
// bounding boxes for rendering, based on relative positions from
// Position step and parents accumulated position and scroll offset.
// This is the only step needed when scrolling (very fast).
func (wb *WidgetBase) ApplyScenePos() {
	wb.setPosFromParent()
	wb.setBBoxes()
}

// setContentPosFromPos sets the Pos.Content position based on current Pos
// plus the BoxSpace position offset.
func (wb *WidgetBase) setContentPosFromPos() {
	wb.Geom.Pos.Content = wb.Geom.Pos.Total.Add(wb.Geom.ContentOffset)
}

func (wb *WidgetBase) setPosFromParent() {
	pwb := wb.parentWidget()
	pos := wb.Geom.RelPos
	if pwb != nil {
		pos = pwb.childPos(wb)
	}
	switch {
	case pwb != nil && wb.outOfFlow():
		wb.setPosOutOfFlow(pos)
	case wb.Styles.Position == styles.PositionRelative:
		wb.Geom.Pos.Total = pos.Add(layout.RelativeOffset(&wb.Styles))
	case pwb != nil && wb.Styles.Position == styles.PositionSticky:
		wb.Geom.Pos.Total = pos.Add(wb.stickyOffset(pwb, pos))
	default:
		wb.Geom.Pos.Total = pos
	}
	wb.Geom.Pos.Total.SetAdd(layout.TranslateOffset(&wb.Styles, wb.Geom.Size.Actual.Total))
	wb.setContentPosFromPos()
	if DebugSettings.LayoutTrace {
		fmt.Println(wb, "pos:", wb.Geom.Pos.Total, "flow:", pos)
	}
}

// setBBoxesFromAllocs sets BBox and ContentBBox from Geom.Pos and .Size
// This does NOT intersect with parent content BBox, which is done in SetBBoxes.
// Use this for elements that are dynamically positioned outside of parent BBox.
func (wb *WidgetBase) setBBoxesFromAllocs() {
	wb.Geom.TotalBBox = wb.Geom.TotalRect()
	wb.Geom.ContentBBox = wb.Geom.ContentRect()
}

// childClipBBox returns the bounding box that the children of the widget
// are clipped to: its content box, or, if it does not clip its children
// ([styles.Style.NoClip]), that of the nearest widget that it is in that does,
// going from a widget out of flow to its containing block, as in CSS, where
// the boxes between them do not clip it. The children are those that are out
// of flow (positioned in the padding box of the widget) if outOfFlow is true,
// which are clipped to its padding box (see [WidgetBase.paddingBBox]).
func (wb *WidgetBase) childClipBBox(outOfFlow bool) image.Rectangle {
	clip := wb
	for clip.noClip() {
		var p *WidgetBase
		if clip.outOfFlow() {
			p = clip.containingBlock()
			outOfFlow = true
		} else {
			p = clip.parentWidget()
			outOfFlow = false
		}
		if p == nil || p == clip {
			break
		}
		clip = p
	}
	if outOfFlow {
		return clip.paddingBBox()
	}
	return clip.Geom.ContentBBox
}

// paddingBBox returns the visible part of the padding box of the widget,
// which clips the widgets positioned in it (absolute and fixed), as in CSS:
// a box can be only padding, as one of an aspect ratio that has a padding of
// a percentage of its width, and no height, with an absolute image over it
// (as the examples of threejs.org, whose images were not shown). It is the
// content box of a frame that has scrollbars, which are not in it.
func (wb *WidgetBase) paddingBBox() image.Rectangle {
	if fr := AsFrame(wb.This); fr != nil && (fr.HasScroll[math32.X] || fr.HasScroll[math32.Y]) {
		return wb.Geom.ContentBBox
	}
	m := wb.Styles.TotalMargin() // margin and border
	pos := wb.Geom.Pos.Total.Add(math32.Vec2(m.Left, m.Top))
	size := wb.Geom.Size.Actual.Total.Sub(math32.Vec2(m.Left+m.Right, m.Top+m.Bottom))
	return wb.Geom.TotalBBox.Intersect(math32.RectFromPosSizeMax(pos, size))
}

// noClip returns whether the widget does not clip its children
// ([styles.Style.NoClip], with overflow that does not scroll).
func (wb *WidgetBase) noClip() bool {
	s := &wb.Styles
	return s.NoClip && s.Overflow.X < styles.OverflowAuto && s.Overflow.Y < styles.OverflowAuto
}

func (wb *WidgetBase) setBBoxes() {
	pwb := wb.parentWidget()
	var parBB image.Rectangle
	if pwb == nil { // scene
		sz := &wb.Geom.Size
		wb.Geom.TotalBBox = math32.RectFromPosSizeMax(math32.Vector2{}, sz.Alloc.Total)
		wb.Geom.ContentBBox = math32.RectFromPosSizeMax(wb.Geom.ContentOffset, sz.Alloc.Content)
		if DebugSettings.LayoutTrace {
			fmt.Println(wb, "Total BBox:", wb.Geom.TotalBBox)
			fmt.Println(wb, "Content BBox:", wb.Geom.ContentBBox)
		}
	} else {
		clip := pwb
		if wb.outOfFlow() {
			// clipped as its containing block clips (see [WidgetBase.RenderWidget]),
			// not by the widgets between them, as in CSS (as the page of an
			// email from SAP, absolute in a frame without static content,
			// which was cut off at the height of that frame)
			if cb := wb.containingBlock(); cb != nil && cb != wb {
				clip = cb
			} else if gp := pwb.parentWidget(); gp != nil {
				clip = gp
			}
		}
		parBB = clip.childClipBBox(wb.outOfFlow())
		bb := wb.Geom.TotalRect()
		if m := wb.Styles.Margin.Dots(); m.Left < 0 || m.Right < 0 || m.Top < 0 || m.Bottom < 0 {
			// The box inside negative margins (as for a CSS float pulled
			// beside another with a negative margin) is larger than the
			// total box: it is visible where it is, not only in that.
			pos := wb.Geom.Pos.Total.Add(math32.Vec2(m.Left, m.Top))
			sz := wb.Geom.Size.Actual.Total.Sub(math32.Vec2(m.Left+m.Right, m.Top+m.Bottom))
			bb = bb.Union(math32.RectFromPosSizeMax(pos, sz))
		}
		wb.Geom.TotalBBox = parBB.Intersect(bb)
		if DebugSettings.LayoutTrace {
			fmt.Println(wb, "Total BBox:", bb, "parBB:", parBB, "BBox:", wb.Geom.TotalBBox)
		}

		cbb := wb.Geom.ContentRect()
		wb.Geom.ContentBBox = parBB.Intersect(cbb)
		if DebugSettings.LayoutTrace {
			fmt.Println(wb, "Content BBox:", cbb, "parBB:", parBB, "BBox:", wb.Geom.ContentBBox)
		}
	}
	wb.applyScenePosParts()
}

func (wb *WidgetBase) applyScenePosParts() {
	if wb.Parts == nil {
		return
	}
	wb.Parts.ApplyScenePos()
}

// applyScenePosChildren runs ApplyScenePos on the children
func (wb *WidgetBase) applyScenePosChildren() {
	wb.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cw.ApplyScenePos()
		return tree.Continue
	})
}

// applyScenePosChildren runs ScenePos on the children
func (fr *Frame) applyScenePosChildren() {
	if fr.Styles.Display == styles.Stacked && !fr.LayoutStackTopOnly {
		fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			cw.ApplyScenePos()
			return tree.Continue
		})
		return
	}
	fr.WidgetBase.applyScenePosChildren()
}

// ApplyScenePos computes the scene-based position and final BBox based on
// parents accumulated position and scrollbar position.
// This step can be performed when scrolling after updating Scroll.
func (fr *Frame) ApplyScenePos() {
	fr.applyPendingScroll()
	fr.scrollResetIfNone()
	// note: ly.Geom.Scroll has the X, Y scrolling offsets, set by Layouter.ScrollChanged function
	if !fr.HasChildren() || !fr.layout.ShapeCheck() {
		fr.WidgetBase.ApplyScenePos() // behave like a widget
		return
	}
	fr.WidgetBase.ApplyScenePos()
	fr.applyScenePosChildren()
	fr.PositionScrolls()
	fr.applyScenePosParts() // in case they fit inside parent
	// otherwise handle separately like scrolls on layout
}

// scrollResetIfNone resets the scroll offsets if there are no scrollbars
func (fr *Frame) scrollResetIfNone() {
	for d := math32.X; d <= math32.Y; d++ {
		if !fr.HasScroll[d] {
			fr.Geom.Scroll.SetDim(d, 0)
		}
	}
}

// DirectRenderDrawBBoxes returns the destination and source bounding boxes
// for RenderDraw call for widgets that do direct rendering.
// The destBBox.Min point can be passed as the dp destination point for Draw
// function, and srcBBox is the source region.  Empty flag indicates if either
// of the srcBBox dimensions are <= 0.
func (wb *WidgetBase) DirectRenderDrawBBoxes(srcFullBBox image.Rectangle) (destBBox, srcBBox image.Rectangle, empty bool) {
	tbb := wb.Geom.TotalBBox
	destBBox = tbb.Add(wb.Scene.SceneGeom.Pos)
	srcBBox = srcFullBBox
	pos := wb.Geom.Pos.Total.ToPoint()
	if pos.X < tbb.Min.X { // scrolled off left
		srcBBox.Min.X = tbb.Min.X - pos.X
	}
	if pos.Y < tbb.Min.Y { // scrolled off top
		srcBBox.Min.Y = tbb.Min.Y - pos.Y
	}
	sz := srcBBox.Size()
	if sz.X <= 0 || sz.Y <= 0 {
		empty = true
	}
	return
}

// PreLayout returns a function that styles and lays out a widget that is
// in no scene (as the new content of a page, made in another goroutine),
// as it would be as the only child of the given parent widget in this
// scene, in a scene of its own that shares the text shaper of the window
// of this scene, and so its caches. Laying the widget out again once it is
// added to the parent (with the lock of this scene held) is then much
// quicker, as the texts in it are shaped and wrapped from the caches.
//
// PreLayout is called with the lock of the scene held (as it gets the
// state of the scene and the parent), and the function that it returns is
// called without it, in any goroutine, before the widget is added to the
// parent. It returns nil if the scene is not in a window yet.
func (sc *Scene) PreLayout(parent Widget) func(w Widget) {
	rc := sc.renderContext()
	if rc == nil || rc.textShaper == nil {
		return nil
	}
	off := &renderContext{Mutex: &sync.Mutex{}, logicalDPI: rc.logicalDPI, textShaper: rc.textShaper, visible: true}
	sceneSize := sc.SceneGeom.Size
	pwb := parent.AsWidget()
	pst := pwb.Styles // a copy, for the inherited styles
	size := pwb.Geom.Size.Alloc.Content
	return func(w Widget) {
		psc := NewScene("pre-layout")
		psc.offscreen = off
		psc.SceneGeom.Size = sceneSize
		psc.Styler(func(s *styles.Style) {
			s.Padding.Zero()
			s.Gap.Zero()
		})
		host := NewFrame(psc) // as the parent
		host.Styler(func(s *styles.Style) {
			// the styles of the parent, which its children inherit, in the
			// size of its content
			st := s.State
			*s = pst
			s.State = st
			s.Padding.Zero()
			s.Margin.Zero()
			s.Border.Width.Zero()
			s.Min.Set(units.Dot(size.X), units.Dot(size.Y))
			s.Max.Set(units.Dot(size.X), units.Dot(size.Y))
			s.Overflow.Set(styles.OverflowAuto)
		})
		host.AddChild(w)
		psc.StyleTree()
		psc.LayoutScene()
		// the widget is taken out of the scene, to be added to the parent
		host.Children = nil
		w.AsTree().Parent = nil
	}
}

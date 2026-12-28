// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"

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
	li.ContentSizing = fr.Scene != nil && fr.Scene.hasFlag(sceneContentSizing)
	li.Trace, li.TraceDetail = DebugSettings.LayoutTrace, DebugSettings.LayoutTraceDetail
	li.Items = li.Items[:0]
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
		li.Items = append(li.Items, layout.Item{
			Style:            &cwb.Styles,
			Geom:             &cwb.Geom,
			Index:            i,
			HasChildren:      cwb.HasChildren(),
			IsFrame:          frame,
			IsText:           text,
			GrowsFromContent: ok && cg.growsFromContent(),
		})
		return tree.Continue
	})
	clear(li.Items[len(li.Items):cap(li.Items)]) // (not keeping deleted widgets)
	return hasFloats
}

// StackTopWidget returns the [Frame.StackTop] element as a [WidgetBase].
func (fr *Frame) StackTopWidget() *WidgetBase {
	n := fr.Child(fr.StackTop)
	return AsWidget(n)
}

// laySetContentFitOverflow sets Internal and Actual.Content size to fit given
// new content size, depending on the Styles Overflow: Auto and Scroll types do NOT
// expand Actual and remain at their current styled actual values,
// absorbing the extra content size within their own scrolling zone
// (full size recorded in Internal).
func (fr *Frame) laySetContentFitOverflow(nsz math32.Vector2, pass LayoutPasses) {
	sz := &fr.Geom.Size
	asz := &sz.Actual.Content
	isz := &sz.Internal
	sz.SetInitContentMin(sz.Min) // start from style
	if fr.Styles.Basis.X.Dots > 0 && pass != SizeUpPass && sz.Alloc.Content.X > 0 {
		// its basis, as it has in SizeUp (see [Frame.sizeUpBasis]), within
		// the width that it is given, down to its content
		asz.X = max(asz.X, min(layout.BasisWidth(&fr.Styles, sz)-sz.Space.X, sz.Alloc.Content.X))
	}
	*isz = nsz // internal is always accurate!
	oflow := &fr.Styles.Overflow
	// wrapped content is sized by its allocation, except that wrapped
	// rows that shrink are as wide as they are on one line, until then
	nosz := pass == SizeUpPass && fr.Styles.IsFlexWrap() &&
		!(fr.Styles.Shrink.X > 0 && fr.Styles.Direction == styles.Row)
	mx := sz.Max
	// a grid whose number of columns is automatic is as wide as it is
	// allocated (as many columns as fit in it)
	autoX := pass == SizeUpPass && fr.Styles.AutoColumns()
	for d := math32.X; d <= math32.Y; d++ {
		if nosz || fr.sizeAsEmpty(d) || (autoX && d == math32.X) {
			continue // (contained: as if it had no content)
		}
		// a frame that scrolls is as large as its style, unless it shrinks
		// in width (as in CSS, where it starts at the width of its content,
		// and is narrowed to fit, down to nothing: see sizeUpIntrinsicFrame),
		// which is then as wide as its content up to its allocation
		shrinks := d == math32.X && fr.Styles.Shrink.X > 0
		scrolls := (fr.Scene == nil || !fr.Scene.hasFlag(sceneContentSizing)) && oflow.Dim(d) >= styles.OverflowAuto && fr.Parent != nil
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

// SizeUp (bottom-up) gathers Actual sizes from our Children & Parts,
// based on Styles.Min / Max sizes and actual content sizing
// (e.g., text size), along with the intrinsic min-content and preferred
// widths (see layoutintrinsic.go). Wrapping [Text] starts out at its
// preferred width (on one line), and is re-wrapped to its allocated width
// in SizeDown; flex wrap layouts are wrapped in SizeDown.
func (wb *WidgetBase) SizeUp() {
	wb.SizeUpWidget()
}

// SizeUpWidget is the standard Widget SizeUp pass
func (wb *WidgetBase) SizeUpWidget() {
	wb.sizeFromStyle()
	wb.sizeUpParts()
	sz := &wb.Geom.Size
	sz.SetTotalFromContent(&sz.Actual)
	wb.sizeAspect(false)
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

// spaceFromStyle sets the Space based on Style BoxSpace().Size(),
// and the content offset from its position.
func (wb *WidgetBase) spaceFromStyle() {
	space := wb.Styles.BoxSpace()
	wb.Geom.Size.Space = space.Size().Ceil()
	wb.Geom.ContentOffset = space.Pos().Floor()
}

// sizeFromStyle sets the initial Actual Sizes from Style.Min, Max.
// Required first call in SizeUp.
func (wb *WidgetBase) sizeFromStyle() {
	sz := &wb.Geom.Size
	s := &wb.Styles
	wb.spaceFromStyle()
	wb.Geom.Size.InnerSpace.SetZero()
	sz.Min = s.Min.Dots().Ceil()
	sz.Max = s.Max.Dots().Ceil()
	if s.Min.X.Unit == units.UnitPw || s.Min.X.Unit == units.UnitPh {
		sz.Min.X = 0
	}
	if s.Min.Y.Unit == units.UnitPw || s.Min.Y.Unit == units.UnitPh {
		sz.Min.Y = 0
	}
	if s.Max.X.Unit == units.UnitPw || s.Max.X.Unit == units.UnitPh {
		sz.Max.X = 0
	}
	if s.Max.Y.Unit == units.UnitPw || s.Max.Y.Unit == units.UnitPh {
		sz.Max.Y = 0
	}
	if bs := wb.boxSizingSpace(); bs != (math32.Vector2{}) {
		for d := math32.X; d <= math32.Y; d++ {
			if m := sz.Min.Dim(d); m > 0 {
				sz.Min.SetDim(d, max(m-bs.Dim(d), 0))
			}
			if m := sz.Max.Dim(d); m > 0 {
				sz.Max.SetDim(d, max(m-bs.Dim(d), 1))
			}
		}
	}
	sz.Internal.SetZero()
	sz.SetInitContentMin(sz.Min)
	sz.SetTotalFromContent(&sz.Actual)
	if DebugSettings.LayoutTrace && (sz.Actual.Content.X > 0 || sz.Actual.Content.Y > 0) {
		fmt.Println(wb, "SizeUp from Style:", sz.Actual.Content.String())
	}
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
		return max(ph*0.01*mn.Value-wb.boxSizingSpace().Y, 0), true
	}
	return math32.Ceil(mn.Dots) - wb.boxSizingSpace().Y, true
}

// styleMinDots returns the Min size of the style in dots, rounded up,
// without the dimensions that are relative to the size of the parent
// (pw and ph units), which are not known until the parent is sized (see
// [WidgetBase.updateParentRelSizes]), as in [WidgetBase.sizeFromStyle]:
// their dots are of the size of the parent when the widget was styled (as
// the scene, for a text field of a height of 100% of the search box of
// duckduckgo.com, which was as high as the window).
func (wb *WidgetBase) styleMinDots() math32.Vector2 {
	s := &wb.Styles
	m := s.Min.Dots().Ceil()
	if s.Min.X.Unit == units.UnitPw || s.Min.X.Unit == units.UnitPh {
		m.X = 0
	}
	if s.Min.Y.Unit == units.UnitPw || s.Min.Y.Unit == units.UnitPh {
		m.Y = 0
	}
	return m
}

// boxSizingSpace returns the size of the padding and border of the widget
// if its Min and Max sizes include them ([styles.Style.BorderBox]), which is
// subtracted from them for the size of the content, or zero otherwise.
func (wb *WidgetBase) boxSizingSpace() math32.Vector2 {
	return layout.BoxSizingSpace(&wb.Styles)
}

// updateParentRelSizes updates any parent-relative Min, Max size values
// based on current actual parent sizes.
func (wb *WidgetBase) updateParentRelSizes() bool {
	pwb := wb.parentWidget()
	if pwb == nil {
		return false
	}
	sz := &wb.Geom.Size
	effmin := sz.Min
	s := &wb.Styles
	psz := pwb.Geom.Size.Alloc.Content.Sub(pwb.Geom.Size.InnerSpace)
	// A percentage Max width of a child of a grid that spans columns (and
	// that is not also its Min, as for the percentage tracks of grids and
	// the widths of the columns of tables, which are of the grid, as are
	// those of the cells of one column of tables) is of its grid area, the
	// columns that it spans with the gaps between them, as in CSS, not of
	// the grid without all of its gaps (as a max-width of 100% of a child
	// of 12 columns of nytimes.com/wirecutter, which was narrower than the
	// grid by its 11 gaps).
	maxBase := psz.X
	if pwb.Styles.Display == styles.Grid && sz.Alloc.Total.X > 0 && s.Min.X.Unit != units.UnitPw && s.ColSpan > 1 {
		maxBase = sz.Alloc.Total.X
	}
	if h, ok := pwb.specifiedHeight(); ok {
		// a percentage of the height of the parent is of its specified
		// height, as in CSS, not of the height that it is given, which can
		// be that of its content: with that, a text field of a height of
		// 100% in frames of 100% (as the search box of duckduckgo.com)
		// made them higher by its padding on each pass
		psz.Y = h
	}
	bs := wb.boxSizingSpace()
	got := false
	for d := math32.X; d <= math32.Y; d++ {
		if s.Min.Dim(d).Unit == units.UnitPw {
			got = true
			effmin.SetDim(d, max(psz.X*0.01*s.Min.Dim(d).Value-bs.Dim(d), 0))
		}
		if s.Min.Dim(d).Unit == units.UnitPh {
			got = true
			effmin.SetDim(d, max(psz.Y*0.01*s.Min.Dim(d).Value-bs.Dim(d), 0))
		}
		if s.Max.Dim(d).Unit == units.UnitPw {
			got = true
			base := psz.X
			if d == math32.X {
				base = maxBase
			}
			sz.Max.SetDim(d, max(base*0.01*s.Max.Dim(d).Value-bs.Dim(d), 1))
		}
		if s.Max.Dim(d).Unit == units.UnitPh {
			got = true
			sz.Max.SetDim(d, max(psz.Y*0.01*s.Max.Dim(d).Value-bs.Dim(d), 1))
		}
		// custom sizes are computed with the size of the parent too (as a
		// calc() of CSS with a percentage and a length, as the width of
		// calc(100% - 256px) of the grids of github.com)
		if mn := s.Min.Dim(d); mn.Custom != nil {
			got = true
			uc := s.UnitContext
			uc.Paw, uc.Pah = psz.X, psz.Y
			v := max(math32.Ceil(mn.Custom(&uc))-bs.Dim(d), 0)
			effmin.SetDim(d, v)
			sz.Min.SetDim(d, v)
		}
		if mx := s.Max.Dim(d); mx.Custom != nil {
			got = true
			uc := s.UnitContext
			uc.Paw, uc.Pah = psz.X, psz.Y
			sz.Max.SetDim(d, max(math32.Ceil(mx.Custom(&uc))-bs.Dim(d), 1))
		}
	}
	if got {
		// the min is of the content, and the total has the space around it
		// (as the padding of the 21.5% navigation of pkg.go.dev, which was
		// narrower by its padding)
		effmin = effmin.Add(sz.Space)
		sz.FitTotalMax(&sz.Actual.Total, effmin)
		sz.FitTotalMax(&sz.Alloc.Total, effmin)
		sz.SetContentFromTotal(&sz.Actual)
		sz.SetContentFromTotal(&sz.Alloc)
	}
	return got
}

// sizeAsEmpty returns whether the size of the widget in the given dimension
// does not depend on its content ([styles.Style.SizeAsEmpty]).
func (wb *WidgetBase) sizeAsEmpty(d math32.Dims) bool {
	return wb.Styles.SizeAsEmpty.Dim(d)
}

// aspectHeight returns the height of the content of the widget for its
// [styles.Style.AspectRatio] at the given width of its content, or 0 if
// it has none, or if its height is set (by its Min).
func (wb *WidgetBase) aspectHeight(w float32) float32 {
	r := wb.Styles.AspectRatio
	if r <= 0 || w <= 0 || wb.Styles.Min.Y.Value > 0 {
		return 0
	}
	if wb.Styles.BorderBox {
		bs := wb.boxSizingSpace()
		return max(math32.Ceil((w+bs.X)/r-bs.Y), 0)
	}
	return math32.Ceil(w / r)
}

// sizeAspect makes the actual height of the content of the widget at
// least the height for its aspect ratio at its actual width (see
// [WidgetBase.aspectHeight]), and its allocated height too if alloc,
// for its children (in SizeDown). It returns whether the actual height
// changed.
func (wb *WidgetBase) sizeAspect(alloc bool) bool {
	sz := &wb.Geom.Size
	w := sz.Actual.Content.X
	if alloc && wb.Styles.Grow.X > 0 && sz.Alloc.Content.X > w {
		w = sz.Alloc.Content.X // as wide as its allocation (as a block)
		if sz.Max.X > 0 {
			w = min(w, sz.Max.X)
		}
	}
	h := wb.aspectHeight(w)
	if h <= 0 {
		return false
	}
	if alloc && sz.Alloc.Content.Y < h {
		sz.Alloc.Content.Y = h
		sz.SetTotalFromContent(&sz.Alloc)
	}
	if sz.Actual.Content.Y >= h {
		return false
	}
	sz.Actual.Content.Y = h
	sz.SetTotalFromContent(&sz.Actual)
	return true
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
		fr.SizeUpWidget() // behave like a widget
		return
	}
	fr.sizeFromStyle()
	fr.layout.ScrollSize.SetZero() // we don't know yet
	fr.layout.OutOfFlowExtent.SetZero()
	fr.setInitCells()
	fr.This.(Layouter).LayoutSpace()
	fr.sizeUpChildren() // kids do their own thing
	fr.sizeUpBasis()
	fr.sizeFromChildrenFit(0, SizeUpPass)
	fr.sizeUpIntrinsicFrame()
	fr.sizeAspect(false)
	if fr.Parts != nil {
		fr.Parts.SizeUp() // just to get sizes -- no std role in layout
	}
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
	fr.spaceFromStyle()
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

// sizeFromChildrenFit gathers Actual size from kids, and calls LaySetContentFitOverflow
// to update Actual and Internal size based on this.
func (fr *Frame) sizeFromChildrenFit(iter int, pass LayoutPasses) {
	ksz := fr.This.(Layouter).SizeFromChildren(iter, pass)
	fr.layout.FitRounding(&ksz)
	if fr.SizesAbsolute {
		for d := math32.X; d <= math32.Y; d++ {
			if fr.Styles.Overflow.Dim(d) < styles.OverflowAuto { // (scrolls to them otherwise)
				ksz.SetDim(d, max(ksz.Dim(d), fr.layout.OutOfFlowExtent.Dim(d)))
			}
		}
	}
	fr.laySetContentFitOverflow(ksz, pass)
	fr.setLayoutItems()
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
	aspect := wb.sizeAspect(true)
	redo := wb.sizeDownParts(iter)
	return redo || aspect
}

func (wb *WidgetBase) sizeDownParts(iter int) bool {
	if wb.Parts == nil {
		return false
	}
	sz := &wb.Geom.Size
	psz := &wb.Parts.Geom.Size
	pgrow, _ := wb.growToAllocSize(sz.Actual.Content, sz.Alloc.Content, sz.Max)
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

// growToAllocSize returns the potential size that widget could grow,
// for any dimension with a non-zero Grow factor.
// If Grow is < 1, then the size is increased in proportion, but
// any factor > 1 produces a full fill along that dimension.
// Returns true if this resulted in a change.
// The given max is the Max size for the given sizes, which are both either
// Content or Total sizes, with 0 for no Max.
func (wb *WidgetBase) growToAllocSize(act, alloc, mx math32.Vector2) (math32.Vector2, bool) {
	change := false
	for d := math32.X; d <= math32.Y; d++ {
		grw := wb.Styles.Grow.Dim(d)
		allocd := alloc.Dim(d)
		actd := act.Dim(d)
		if grw > 0 && allocd > actd {
			grw := min(1, grw)
			nsz := math32.Ceil(actd + grw*(allocd-actd))
			styles.SetClampMax(&nsz, mx.Dim(d))
			if nsz != actd {
				change = true
			}
			act.SetDim(d, nsz)
		}
	}
	return act.Ceil(), change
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
	aspect := fr.sizeAspect(true)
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
	fr.sizeDownParts(iter)    // no std role, just get sizes
	if fr.sizeAspect(false) { // after its content (which can make it higher)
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
	extra := sz.Alloc.Content.Sub(sz.Internal) // note: critical to use internal to be accurate
	// Children that grow only grow within the space of the frame.
	fr.setLayoutItems()
	fr.layout.GrowExtra = fr.childSpace().Sub(sz.Internal)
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

// childSpace returns the content size that the frame allocates to its
// children: its allocation in the dimensions in which it grows, and
// otherwise its actual size, which is all that it takes up even when it
// is allocated more (for example, as the width of the column that it is
// in), so that its children only grow within it.
func (fr *Frame) childSpace() math32.Vector2 {
	sz := &fr.Geom.Size
	csz := sz.Alloc.Content
	if fr.Parent == nil || (fr.Scene != nil && fr.Scene.hasFlag(sceneContentSizing)) {
		return csz
	}
	for d := math32.X; d <= math32.Y; d++ {
		grows := fr.Styles.Grow.Dim(d) > 0 || (d == math32.X && fr.Styles.GrowWrap)
		if !grows && fr.Styles.Overflow.Dim(d) < styles.OverflowAuto {
			csz.SetDim(d, min(csz.Dim(d), sz.Actual.Content.Dim(d)))
		}
	}
	return csz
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

// sizeDownGrow grows the element sizes based on total extra and Grow
func (fr *Frame) sizeDownGrow(iter int, extra math32.Vector2) {
	// The Max of a child relative to the size of this frame (a percentage
	// or a calc of one), which its SizeUp could not know, is of the size
	// allocated to this frame before its children grow, so that the width
	// that one of them cannot take goes to the others (as the bars of the
	// parties of the election results of nytimes.com, of 55% and 44%, which
	// were halves of the width up to the 44%).
	fr.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if relativeMax(&cwb.Styles) {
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
	wb.sizeAspect(false) // for its final width
	wb.styleSizeUpdate() // now that sizes are stable, ensure styling based on size is updated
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
	act, change := wb.growToAllocSize(sz.Actual.Total, sz.Alloc.Total, sz.MaxTotal())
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
	fr.sizeAspect(false) // for its final width
	fr.styleSizeUpdate() // now that sizes are stable, ensure styling based on size is updated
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
	scsz := wb.Scene.SceneGeom.Size
	sz := wb.Geom.Size.Alloc.Content
	psz := wb.percentBase(pwb)
	chg := wb.Styles.UnitContext.SetSizes(float32(scsz.X), float32(scsz.Y), sz.X, sz.Y, psz.X, psz.Y)
	if chg {
		wb.Styles.ToDots()
		// padding and margins of percentages that changed were not those
		// of the layout (as the padding-bottom: 56.25% of the boxes of
		// the images of edition.cnn.com that its scripts make, which were
		// of the width of the page before it was laid out)
		if space := wb.Styles.BoxSpace().Size().Ceil(); math32.Abs(space.X-wb.Geom.Size.Space.X) > 0.5 || math32.Abs(space.Y-wb.Geom.Size.Space.Y) > 0.5 {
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

// firstBaseline returns the distance from the top of the widget to the
// baseline of its first line of text: that of a [Text], or of the first
// child of a [Frame] that has one, and whether there is one.
func (wb *WidgetBase) firstBaseline() (float32, bool) {
	top := wb.Styles.BoxSpace().Top
	switch w := wb.This.(type) {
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
		cwb.Geom.RelPos.SetZero()
		// a child that is smaller than the stack is aligned in it by its
		// Justify.Self and Align.Self, if they are set (as the logo of
		// Google, in a grid cell that it is centered in)
		for d, al := range []styles.Aligns{cwb.Styles.Justify.Self, cwb.Styles.Align.Self} {
			dim := math32.Dims(d)
			extra := avail.Dim(dim) - cwb.Geom.Size.Actual.Total.Dim(dim)
			if extra <= 0 {
				continue
			}
			switch al {
			case styles.Center:
				cwb.Geom.RelPos.SetDim(dim, math32.Floor(extra/2))
			case styles.End:
				cwb.Geom.RelPos.SetDim(dim, extra)
			}
		}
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
	var parPos math32.Vector2
	if pwb != nil {
		// critical that parent adds here but not to self; the scroll
		// offset is in whole dots, so that the content is always at the
		// same position relative to the pixels (otherwise lines thinner
		// than a pixel come and go while scrolling)
		parPos = pwb.Geom.Pos.Content.Add(pwb.Geom.Scroll.Add(pwb.Geom.Swipe).Round())
	}
	switch {
	case pwb != nil && wb.outOfFlow():
		wb.setPosOutOfFlow(parPos)
	case wb.Styles.Position == styles.PositionRelative:
		wb.Geom.Pos.Total = wb.Geom.RelPos.Add(parPos).Add(wb.relativeOffset())
	case pwb != nil && wb.Styles.Position == styles.PositionSticky:
		wb.Geom.Pos.Total = wb.Geom.RelPos.Add(parPos).Add(wb.stickyOffset(pwb, wb.Geom.RelPos.Add(parPos)))
	default:
		wb.Geom.Pos.Total = wb.Geom.RelPos.Add(parPos)
	}
	wb.Geom.Pos.Total.SetAdd(wb.translateOffset())
	wb.setContentPosFromPos()
	if DebugSettings.LayoutTrace {
		fmt.Println(wb, "pos:", wb.Geom.Pos.Total, "parPos:", parPos)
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
// the boxes between them do not clip it.
func (wb *WidgetBase) childClipBBox() image.Rectangle {
	clip := wb
	for clip.noClip() {
		var p *WidgetBase
		if clip.outOfFlow() {
			p = clip.containingBlock()
		} else {
			p = clip.parentWidget()
		}
		if p == nil || p == clip {
			break
		}
		clip = p
	}
	return clip.Geom.ContentBBox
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
		parBB = clip.childClipBBox()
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

// relativeMax returns whether the Max size of the given style is relative
// to the size of the parent (a percentage of it, or a calc of one).
func relativeMax(s *styles.Style) bool {
	for d := math32.X; d <= math32.Y; d++ {
		mx := s.Max.Dim(d)
		if mx.Custom != nil || mx.Unit == units.UnitPw || mx.Unit == units.UnitPh {
			return true
		}
	}
	return false
}

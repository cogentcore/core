// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// Toolbar is a [Frame] that is useful for holding [Button]s that do things.
// It automatically moves items that do not fit into an overflow menu, and
// manages additional items that are always placed onto this overflow menu.
// Toolbars are frequently added in [Body.AddTopBar]. All toolbars use the
// [WidgetBase.Maker] system, so you cannot directly add widgets; see
// https://cogentcore.org/core/toolbar.
type Toolbar struct {
	Frame

	// OverflowMenus are functions for configuring the overflow menu of the
	// toolbar. You can use [Toolbar.AddOverflowMenu] to add them.
	// These are processed in reverse order (last in, first called)
	// so that the default items are added last.
	OverflowMenus []func(m *Scene, pos image.Point) `set:"-" json:"-" xml:"-"`

	// allItemsPlan has all the items, during layout sizing
	allItemsPlan *tree.Plan

	// overflowItems are items moved from the main toolbar that will be
	// shown in the overflow menu.
	overflowItems []*tree.PlanItem

	// overflowButton is the widget to pull up the overflow menu.
	overflowButton *Button

	// MoveFunc, if set, makes the items of the toolbar draggable to other
	// places in it: an item dropped onto another one moves to its place.
	// It is called with the index of the item and the index that it then
	// has, among the items of the toolbar (as made by its [WidgetBase.Maker]
	// functions, not counting the overflow menu), to move whatever the
	// items are made from accordingly, as the toolbar is then updated.
	MoveFunc func(from, to int) `set:"-" json:"-" xml:"-"`

	// CanMove, if set, returns whether the given item can be moved with the
	// [Toolbar.MoveFunc], and other items to its place. Dragging the items
	// that cannot be moved does what it does without a MoveFunc, as moving
	// the window from its top bar. By default, all of the items can be moved.
	CanMove func(w Widget) bool `set:"-" json:"-" xml:"-"`
}

// ToolbarMaker is an interface that types can implement to make a toolbar plan.
// It is automatically used when making [Value] dialogs.
type ToolbarMaker interface {
	MakeToolbar(p *tree.Plan)
}

func (tb *Toolbar) Init() {
	tb.Frame.Init()
	ToolbarStyles(tb)
	styleItem := tb.OnChildAdded
	tb.SetOnChildAdded(func(n tree.Node) {
		styleItem(n)
		tb.initItemDrag(n)
	})
	tb.FinalMaker(func(p *tree.Plan) { // must go at end
		tree.AddAt(p, "overflow-menu", func(w *Button) {
			ic := icons.MoreVert
			if tb.Styles.Direction != styles.Row {
				ic = icons.MoreHoriz
			}
			w.SetIcon(ic).SetTooltip("Additional menu items")
			w.Updater(func() {
				tb, ok := w.Parent.(*Toolbar)
				if ok {
					w.Menu = tb.overflowMenu
				}
			})
		})
	})
}

func (tb *Toolbar) SizeUp() {
	if tb.Styles.Wrap {
		tb.getOverflowButton()
		tb.setOverflowMenuVisibility()
		tb.Frame.SizeUp()
		return
	}
	tb.allItemsToChildren()
	tb.Frame.SizeUp()
}

func (tb *Toolbar) SizeDown(iter int) bool {
	if tb.Styles.Wrap {
		return tb.Frame.SizeDown(iter)
	}
	redo := tb.Frame.SizeDown(iter)
	if iter == 0 {
		return true // ensure a second pass
	}
	// The items that do not fit are moved to the overflow menu in the
	// iterations of the layout that redo (not in those after them, in
	// which it only settles), as they are only moved and not moved back.
	// When items are moved, the others are laid out again without them,
	// as those that grow then grow into their space.
	if tb.Scene.showIter > 0 && iter < layoutIters && tb.moveToOverflow() {
		redo = true
	}
	return redo
}

func (tb *Toolbar) SizeFromChildren(iter int, pass LayoutPasses) math32.Vector2 {
	csz := tb.Frame.SizeFromChildren(iter, pass)
	if pass == SizeUpPass || (pass == SizeDownPass && iter == 0) {
		dim := tb.Styles.Direction.Dim()
		ovsz := tb.Styles.UnitContext.FontEm * 2
		if tb.overflowButton != nil {
			ovsz = tb.overflowButton.Geom.Size.Actual.Total.Dim(dim)
		}
		csz.SetDim(dim, ovsz) // present the minimum size initially
		return csz
	}
	return csz
}

// SizeDownSetAllocs grows the items that grow from the size of the items
// before they grow, when they fit at that size, not from the size of the
// overflow button that [Toolbar.SizeFromChildren] presents at first, nor
// from the sizes that they grew to in an earlier iteration (with items
// that have since been moved to the overflow menu), so that they take only
// the space that is left, as a [Stretch] before items at the right end.
func (tb *Toolbar) SizeDownSetAllocs(iter int) {
	if tb.Styles.Wrap {
		tb.Frame.SizeDownSetAllocs(iter)
		return
	}
	sz := &tb.Geom.Size
	ma := tb.Styles.Direction.Dim()

	// the items that grow are put back to their sizes before growing,
	// for the cells of the layout to have the sizes of the items
	type growing struct {
		ksz    *GeomSize
		actual geomCT
	}
	var grows []growing
	tb.forFlowChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		ksz := &cwb.Geom.Size
		if cwb.Styles.Grow.Dim(ma) == 0 || ksz.Actual.Total.Dim(ma) <= ksz.preferred.Dim(ma) {
			return tree.Continue
		}
		grows = append(grows, growing{ksz, ksz.Actual})
		ksz.Actual.Total.SetDim(ma, ksz.preferred.Dim(ma))
		ksz.SetContentFromTotal(&ksz.Actual)
		return tree.Continue
	})
	isz := sz.Internal
	its := tb.Frame.SizeFromChildren(iter, SizeDownPass)

	// when the items do not fit, they are left as they are, for the
	// items that do not fit to be moved to the overflow menu
	if its.Dim(ma) > sz.Alloc.Content.Dim(ma) {
		for _, g := range grows {
			g.ksz.Actual = g.actual
		}
		if len(grows) > 0 {
			tb.Frame.SizeFromChildren(iter, SizeDownPass)
		}
	} else {
		sz.Internal.SetDim(ma, its.Dim(ma))
	}
	tb.Frame.SizeDownSetAllocs(iter)
	sz.Internal = isz
}

// allItemsToChildren moves the overflow items back to the children,
// so the full set is considered for the next layout round,
// and ensures the overflow button is made and moves it
// to the end of the list.
func (tb *Toolbar) allItemsToChildren() {
	tb.overflowItems = nil
	tb.allItemsPlan = &tree.Plan{}
	tb.Make(tb.allItemsPlan)
	np := len(tb.allItemsPlan.Children)
	if tb.NumChildren() == np {
		return
	}
	// Remake the items that the last layout moved to the overflow menu,
	// and update and style them so that they are ready for SizeUp.
	// This is like [WidgetBase.Update], but without requesting another
	// layout, as we are already in one; nothing must be rendered here,
	// as the geometry of the scene is only partly computed.
	for cw, cwb := range tb.AllWidgets() {
		cwb.UpdateWidget()
		cw.Style()
	}
}

// parentSize returns the size available for the content of the toolbar
// along its direction: that of the content of its parent, limited by the
// Max size of the toolbar, if it has one (s.Max.X.Em(10)).
func (tb *Toolbar) parentSize() float32 {
	ma := tb.Styles.Direction.Dim()
	pw := tb.parentWidget()
	psz := pw.Geom.Size.Alloc.Content.Sub(tb.Geom.Size.Space)
	avail := psz.Dim(ma)
	// in a row (or column) with other widgets, as with the window buttons
	// in the top bar of a borderless window, they and the gaps between
	// them take their space
	if pf := AsFrame(pw.This); pf != nil && pf.Styles.Display == styles.Flex && pf.Styles.Direction.Dim() == ma && !pf.Styles.Wrap {
		pf.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
			if cwb.This == tb.This || cwb.displayNone || !cwb.IsDisplayable() {
				return tree.Continue
			}
			sz := cwb.Geom.Size.Actual.Total.Dim(ma)
			if cwb.Styles.Grow.Dim(ma) > 0 { // only its size before growing
				sz = min(sz, cwb.Geom.Size.preferred.Dim(ma))
			}
			avail -= sz + pf.layout.Gap.Dim(ma)
			return tree.Continue
		})
	}
	if mx := tb.Geom.Size.Max.Dim(ma); mx > 0 {
		avail = min(avail, mx)
	}
	return avail
}

func (tb *Toolbar) getOverflowButton() {
	tb.overflowButton = nil
	li := tb.Children[tb.NumChildren()-1]
	if li == nil {
		return
	}
	if ob, ok := li.(*Button); ok {
		tb.overflowButton = ob
	}
}

// moveToOverflow moves overflow out of children to the OverflowItems list,
// returning whether it moved any.
func (tb *Toolbar) moveToOverflow() bool {
	if !tb.HasChildren() {
		return false
	}
	ma := tb.Styles.Direction.Dim()
	avail := tb.parentSize()
	tb.getOverflowButton()
	if tb.overflowButton == nil {
		return false
	}
	ovsz := tb.overflowButton.Geom.Size.Actual.Total.Dim(ma)
	avsz := avail - ovsz
	sz := &tb.Geom.Size
	sz.Alloc.Total.SetDim(ma, avail)
	sz.SetContentFromTotal(&sz.Alloc)
	n := len(tb.Children)
	pn := len(tb.allItemsPlan.Children)
	ovidx := n - 1
	hasOv := false
	szsum := float32(0)
	tb.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if i >= n-1 {
			return tree.Break
		}
		ksz := cwb.Geom.Size.Alloc.Total.Dim(ma)
		if cwb.Styles.Grow.Dim(ma) > 0 {
			// one that grows takes only its size before growing, which is
			// nothing for a [Stretch] with no minimum size
			ksz = min(ksz, cwb.Geom.Size.preferred.Dim(ma))
		}
		szsum += ksz
		if szsum > avsz {
			if !hasOv {
				ovidx = i
				hasOv = true
			}
			pi := tb.allItemsPlan.Children[i]
			tb.overflowItems = append(tb.overflowItems, pi)
		}
		return tree.Continue
	})
	if hasOv {
		p := &tree.Plan{}
		p.Children = tb.allItemsPlan.Children[:ovidx]
		p.Children = append(p.Children, tb.allItemsPlan.Children[pn-1]) // ovm
		p.Update(tb)
	}
	if len(tb.overflowItems) == 0 && len(tb.OverflowMenus) == 0 {
		tb.overflowButton.SetState(false, states.Displayable)
	} else {
		tb.overflowButton.SetState(true, states.Displayable)
		tb.overflowButton.Update()
	}
	tb.setOverflowMenuVisibility()
	return hasOv
}

func (tb *Toolbar) setOverflowMenuVisibility() {
	if tb.overflowButton == nil {
		return
	}
	if len(tb.overflowItems) == 0 && len(tb.OverflowMenus) == 0 {
		tb.overflowButton.SetState(false, states.Displayable)
	} else {
		tb.overflowButton.SetState(true, states.Displayable)
		tb.overflowButton.UpdateRender()
	}
}

// overflowMenu adds the overflow menu to the given Scene.
func (tb *Toolbar) overflowMenu(m *Scene, pos image.Point) {
	nm := len(tb.OverflowMenus)
	ni := len(tb.overflowItems)
	if ni > 0 {
		p := &tree.Plan{}
		p.Children = tb.overflowItems
		p.Update(m)
		if nm > 1 { // default includes sep
			NewSeparator(m)
		}
	}
	// reverse order so defaults are last
	for i := nm - 1; i >= 0; i-- {
		fn := tb.OverflowMenus[i]
		fn(m, pos)
	}
}

// AddOverflowMenu adds the given menu function to the overflow menu list.
// These functions are called in reverse order such that the last added function
// is called first when constructing the menu.
func (tb *Toolbar) AddOverflowMenu(fun func(m *Scene, pos image.Point)) {
	tb.OverflowMenus = append(tb.OverflowMenus, fun)
}

// ToolbarStyles styles the given widget to have standard toolbar styling.
func ToolbarStyles(w Widget) {
	wb := w.AsWidget()
	wb.Styler(func(s *styles.Style) {
		s.Border.Radius = styles.BorderRadiusFull
		s.Background = colors.Scheme.SurfaceContainer
		s.Gap.Zero()
		s.Align.Items = styles.Center
		if len(wb.Children) == 0 {
			// we must not render toolbars with no children
			s.Display = styles.DisplayNone
		} else {
			s.Display = styles.Flex
		}
	})
	wb.FinalStyler(func(s *styles.Style) {
		if s.Direction == styles.Row {
			s.Grow.Set(1, 0)
			s.Padding.SetHorizontal(units.Dp(16))
		} else {
			s.Grow.Set(0, 1)
			s.Padding.SetVertical(units.Dp(16))
		}
	})
	wb.SetOnChildAdded(func(n tree.Node) {
		if bt := AsButton(n); bt != nil {
			bt.Type = ButtonAction
			return
		}
		if sp, ok := n.(*Separator); ok {
			sp.Styler(func(s *styles.Style) {
				s.Direction = wb.Styles.Direction.Other()
			})
		}
	})
}

// toolbarDrag is the data of the drag of an item of a [Toolbar] with a
// [Toolbar.MoveFunc].
type toolbarDrag struct {
	toolbar *Toolbar
	item    Widget
}

// DragMovesDefault returns that a drag of an item of the toolbar moves it
// (see [DragMover]).
func (tb *Toolbar) DragMovesDefault() bool { return tb.MoveFunc != nil }

// itemIndex returns the index of the given item among the items of the
// toolbar, or -1 if it is not one of them (as the overflow menu).
func (tb *Toolbar) itemIndex(w Widget) int {
	if w.AsTree().Parent != tb.This || w.AsTree().Name == "overflow-menu" {
		return -1
	}
	return w.AsTree().IndexInParent()
}

// canMove returns whether the given item of the toolbar can be moved
// (see [Toolbar.MoveFunc] and [Toolbar.CanMove]).
func (tb *Toolbar) canMove(w Widget) bool {
	return tb.MoveFunc != nil && tb.itemIndex(w) >= 0 && (tb.CanMove == nil || tb.CanMove(w))
}

// initItemDrag makes the given new item of the toolbar draggable to other
// places in it, and a target of drops of its other items, if the toolbar
// has a [Toolbar.MoveFunc].
func (tb *Toolbar) initItemDrag(n tree.Node) {
	w, ok := n.(Widget)
	if !ok || n.AsTree().Name == "overflow-menu" {
		return
	}
	wb := w.AsWidget()
	wb.FinalStyler(func(s *styles.Style) {
		if tb.canMove(w) {
			s.SetAbilities(true, abilities.Draggable, abilities.Droppable)
		}
	})
	dragged := func() *toolbarDrag {
		td, ok := tb.Scene.Events.dragData.(*toolbarDrag)
		if !ok || td.toolbar != tb {
			return nil
		}
		return td
	}
	wb.On(events.DragStart, func(e events.Event) {
		if !tb.canMove(w) {
			return
		}
		e.SetHandled()
		tb.Scene.Events.DragStart(w, &toolbarDrag{toolbar: tb, item: w}, e)
	})
	wb.On(events.DragEnter, func(e events.Event) {
		if dragged() != nil {
			wb.SetState(true, states.DragHovered)
			wb.NeedsRender()
			e.SetHandled()
		}
	})
	wb.On(events.DragLeave, func(e events.Event) {
		wb.SetState(false, states.DragHovered)
		wb.NeedsRender()
	})
	wb.On(events.Drop, func(e events.Event) {
		td, ok := e.(*events.DragDrop).Data.(*toolbarDrag)
		if !ok || td.toolbar != tb || !tb.canMove(w) {
			return
		}
		e.SetHandled()
		from, to := tb.itemIndex(td.item), tb.itemIndex(w)
		if from < 0 || to < 0 || from == to {
			return
		}
		tb.MoveFunc(from, to)
		tb.Update()
	})
}

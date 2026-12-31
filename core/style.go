// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"reflect"
	"sync"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/core/layout"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/tree"
)

// Styler adds the given function for setting the style properties of the widget
// to [WidgetBase.Stylers.Normal]. It is one of the main ways to specify the styles of
// a widget, in addition to FirstStyler and FinalStyler, which add stylers that
// are called before and after the stylers added by this function, respectively.
func (wb *WidgetBase) Styler(s func(s *styles.Style)) {
	wb.Stylers.Normal = append(wb.Stylers.Normal, s)
}

// FirstStyler adds the given function for setting the style properties of the widget
// to [WidgetBase.Stylers.First]. It is one of the main ways to specify the styles of
// a widget, in addition to Styler and FinalStyler, which add stylers that
// are called after the stylers added by this function.
func (wb *WidgetBase) FirstStyler(s func(s *styles.Style)) {
	wb.Stylers.First = append(wb.Stylers.First, s)
}

// FinalStyler adds the given function for setting the style properties of the widget
// to [WidgetBase.Stylers.Final]. It is one of the main ways to specify the styles of
// a widget, in addition to FirstStyler and Styler, which add stylers that are called
// before the stylers added by this function.
func (wb *WidgetBase) FinalStyler(s func(s *styles.Style)) {
	wb.Stylers.Final = append(wb.Stylers.Final, s)
}

// Style updates the style properties of the widget based on [WidgetBase.Stylers].
// To specify the style properties of a widget, use [WidgetBase.Styler].
func (wb *WidgetBase) Style() {
	if wb.This == nil {
		return
	}

	pw := wb.parentWidget()

	// we do these things even if we are overriding the style
	defer func() {
		// Invisible is only un-set here if it was set here, for Display
		// none, as other things can set it too (as the stacks of a Frame).
		if wb.Styles.Display == styles.DisplayNone {
			wb.SetState(false, states.Displayable)
			wb.displayNone = true
		} else if wb.displayNone {
			wb.SetState(true, states.Displayable)
			wb.displayNone = false
			if pw != nil { // its parent is laid out again, with it
				pw.NeedsLayout()
			}
		}
		psz := math32.Vector2{}
		if pw != nil {
			psz = wb.percentBase(pw)
		}
		setUnitContext(&wb.Styles, wb.Scene, wb.viewportWidth(), wb.Geom.Size.Alloc.Content, psz)
	}()

	wb.inheritAbilities()
	if wb.OverrideStyle {
		return
	}
	wb.resetStyleWidget()

	if pw != nil {
		wb.Styles.InheritFields(&pw.Styles)
	}

	wb.resetStyleSettings()
	wb.runStylers()
	wb.mirrorSides()
	wb.styleSettings()
}

// inheritAbilities updates whether the widget is enabled and editable for
// its parent (see [styles.Style.InheritAbilities]). It is done before
// updating the widget too, as it can depend on them what is made in it.
func (wb *WidgetBase) inheritAbilities() {
	if pw := wb.parentWidget(); pw != nil {
		wb.Styles.InheritAbilities(&pw.Styles)
	} else {
		wb.Styles.InheritAbilities(nil)
	}
}

// resetStyleWidget resets the widget styles and applies the basic
// default styles specified in [styles.Style.Defaults]
// (see [styles.Style.Reset]).
func (wb *WidgetBase) resetStyleWidget() {
	s := &wb.Styles
	s.Reset()

	// default to state layer associated with the state,
	// which the developer can override in their stylers
	// wb.Transition(&s.StateLayer, s.State.StateLayer(), 200*time.Millisecond, LinearTransition)
	if s.IsEnabled() {
		s.StateLayer = s.State.StateLayer()
	}
	s.Font.Family = rich.SansSerif
}

// StyleLockProperty is the name of the property of a widget that, if it
// is a [sync.Locker], is held while the stylers of the widget run, as for
// the widgets of web pages, whose stylers read the styles of their
// elements, which are found again (in another goroutine) as the scripts of
// the page change it, without the lock of the widgets (see
// htmlcore.Context.PrepareReread).
const StyleLockProperty = "style-lock"

// runStylers runs the [WidgetBase.Stylers].
func (wb *WidgetBase) runStylers() {
	if l, ok := wb.Property(StyleLockProperty).(sync.Locker); ok {
		l.Lock()
		defer l.Unlock()
	}
	wb.Stylers.Do(func(s *[]func(s *styles.Style)) {
		for _, f := range *s {
			f(&wb.Styles)
		}
	})
}

// resetStyleSettings reverses the effects of [WidgetBase.styleSettings]
// for the widget's font size so that it does not create cascading
// inhereted font size values. It only does this for non-root elements,
// as the root element must receive the larger font size so that
// all other widgets inherit it. It must be called before
// [WidgetBase.runStylers] and [WidgetBase.styleSettings].
func (wb *WidgetBase) resetStyleSettings() {
	if tree.IsRoot(wb) {
		return
	}
	fsz := AppearanceSettings.FontSize / 100
	wb.Styles.Font.Size.Value /= fsz
}

// styleSettings applies [AppearanceSettingsData.Spacing] (unless
// [styles.Style.FixedSpacing]) and [AppearanceSettingsData.FontSize]
// to the style values for the widget.
func (wb *WidgetBase) styleSettings() {
	s := &wb.Styles
	if !s.FixedSpacing {
		spc := AppearanceSettings.Spacing / 100
		s.Margin.Top.Value *= spc
		s.Margin.Right.Value *= spc
		s.Margin.Bottom.Value *= spc
		s.Margin.Left.Value *= spc
		s.Padding.Top.Value *= spc
		s.Padding.Right.Value *= spc
		s.Padding.Bottom.Value *= spc
		s.Padding.Left.Value *= spc
		s.Gap.X.Value *= spc
		s.Gap.Y.Value *= spc
	}

	fsz := AppearanceSettings.FontSize / 100
	s.Font.Size.Value *= fsz
}

// StyleTree calls [WidgetBase.Style] on every widget in tree
// underneath and including this widget.
func (wb *WidgetBase) StyleTree() {
	wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if cwb != wb && isHiddenStackChild(cwb) {
			return tree.Break
		}
		cw.Style()
		return tree.Continue
	})
}

// Restyle ensures that the styling of the widget and all of its children
// is updated and rendered by calling [WidgetBase.StyleTree] and
// [WidgetBase.NeedsRender]. It does not trigger a new update or layout
// pass, so it should only be used for non-structural styling changes.
func (wb *WidgetBase) Restyle() {
	wb.StyleTree()
	wb.NeedsRender()
}

// setUnitContext sets the unit context based on size of scene, element, and parent
// element (from bbox) and then caches everything out in terms of raw pixel
// dots for rendering.
// The given width of the viewport is that of the scene if it is 0.
// Zero values for element and parent size are ignored.
func setUnitContext(st *styles.Style, sc *Scene, vw float32, el, parent math32.Vector2) {
	var rc *renderContext
	sz := image.Point{1920, 1080}
	if sc != nil {
		rc = sc.renderContext()
		sz = sc.SceneGeom.Size
	}
	if rc != nil {
		st.UnitContext.DPI = rc.logicalDPI
	} else {
		st.UnitContext.DPI = 160
	}
	if st.Zoom > 0 {
		st.UnitContext.DPI *= st.Zoom
	}
	if vw <= 0 {
		vw = float32(sz.X)
	}
	st.UnitContext.SetSizes(vw, float32(sz.Y), el.X, el.Y, parent.X, parent.Y)
	st.Font.ToDots(&st.UnitContext) // key to set first
	st.Font.SetUnitContext(&st.UnitContext)
	st.ToDots()
}

// ChildBackground returns the background color (Image) for the given child Widget.
// By default, this is just our [styles.Style.ActualBackground] but it can be computed
// specifically for the child (e.g., for zebra stripes in [ListGrid])
func (wb *WidgetBase) ChildBackground(child Widget) image.Image {
	return wb.Styles.ActualBackground
}

// parentActualBackground returns the actual background of
// the parent of the widget. If it has no parent, it returns nil.
func (wb *WidgetBase) parentActualBackground() image.Image {
	pwb := wb.parentWidget()
	if pwb == nil {
		return nil
	}
	return pwb.This.(Widget).ChildBackground(wb.This.(Widget))
}

// setFromTag uses the given tags to call the given set function for the given tag.
func setFromTag(tags reflect.StructTag, tag string, set func(v float32)) {
	if v, ok := tags.Lookup(tag); ok {
		f, err := reflectx.ToFloat32(v)
		if errors.Log(err) == nil {
			set(f)
		}
	}
}

// styleFromTags adds a [WidgetBase.Styler] to the given widget
// to set its style properties based on the given [reflect.StructTag].
// Width, height, and grow properties are supported, and also new-window,
// and drag-moves for the lists of slices (see [ListBase.DragMoves]).
func styleFromTags(w Widget, tags reflect.StructTag) {
	w.AsWidget().Styler(func(s *styles.Style) {
		setFromTag(tags, "width", s.Min.X.Ch)
		setFromTag(tags, "max-width", s.Max.X.Ch)
		setFromTag(tags, "height", s.Min.Y.Em)
		setFromTag(tags, "max-height", s.Max.Y.Em)
		setFromTag(tags, "grow", func(v float32) { s.Grow.X = v })
		setFromTag(tags, "grow-y", func(v float32) { s.Grow.Y = v })
		setFromTag(tags, "icon-width", s.IconSize.X.Em)
		setFromTag(tags, "icon-height", s.IconSize.Y.Em)
	})
	if tags.Get("new-window") == "+" {
		w.AsWidget().setFlag(true, widgetValueNewWindow)
	}
	if tags.Get("drag-moves") == "+" {
		switch x := w.(type) {
		case *ListButton:
			x.DragMoves = true
		case Lister:
			x.AsListBase().DragMoves = true
		}
	}
}

// percentBase returns the size that the percentages of the parent's size
// (as [units.UnitPw]) of the widget, with the given parent, are of: that of
// the content of its parent, or, for a widget that is out of flow (absolute
// or fixed), that of the padding box of its containing block, as in CSS
// (as for the margin of 50% of the dot under the bookmark icon of
// Wikipedia, of its item, which was a long bar as a margin of its parent).
func (wb *WidgetBase) percentBase(pw *WidgetBase) math32.Vector2 {
	if wb.outOfFlow() {
		if cb := wb.containingBlock(); cb != nil && cb != pw {
			if _, sz := layout.PaddingBox(&cb.Styles, &cb.Geom); sz.X > 0 || sz.Y > 0 {
				return sz
			}
		}
	}
	return pw.Geom.Size.Alloc.Content
}

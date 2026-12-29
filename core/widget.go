// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package core provides the core GUI functionality of Cogent Core.
package core

//go:generate core generate

import (
	"fmt"
	"image"
	"iter"
	"log/slog"
	"slices"
	"time"

	"cogentcore.org/core/base/tiered"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/tree"
	"golang.org/x/image/draw"
)

// Widget is the interface that all Cogent Core widgets satisfy.
// The core widget functionality is defined on [WidgetBase],
// and all higher-level widget types must embed it. This
// interface only contains the methods that higher-level
// widget types may need to override. You can call
// [Widget.AsWidget] to get the [WidgetBase] of a Widget
// and access the core widget functionality.
type Widget interface {
	tree.Node

	// AsWidget returns the [WidgetBase] of this Widget. Most
	// core widget functionality is implemented on [WidgetBase].
	AsWidget() *WidgetBase

	// Style updates the style properties of the widget based on [WidgetBase.Stylers].
	// To specify the style properties of a widget, use [WidgetBase.Styler].
	// Widgets can implement this method if necessary to add additional styling behavior,
	// such as calling [units.Value.ToDots] on a custom [units.Value] field.
	Style()

	// SizeUp (bottom-up) gathers Actual sizes from our Children & Parts,
	// based on Styles.Min / Max sizes and actual content sizing
	// (e.g., text size).  Flexible elements (e.g., [Text], Flex Wrap,
	// [Toolbar]) should reserve the _minimum_ size possible at this stage,
	// and then Grow based on SizeDown allocation.
	SizeUp()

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
	SizeDown(iter int) bool

	// SizeFinal: (bottom-up) similar to SizeUp but done at the end of the
	// Sizing phase: first grows widget Actual sizes based on their Grow
	// factors, up to their Alloc sizes.  Then gathers this updated final
	// actual Size information for layouts to register their actual sizes
	// prior to positioning, which requires accurate Actual vs. Alloc
	// sizes to perform correct alignment calculations.
	SizeFinal()

	// Position uses the final sizes to set relative positions within layouts
	// according to alignment settings, and Grow elements to their actual
	// Alloc size per Styles settings and widget-specific behavior.
	Position()

	// ApplyScenePos computes scene-based absolute positions and final BBox
	// bounding boxes for rendering, based on relative positions from
	// Position step and parents accumulated position and scroll offset.
	// This is the only step needed when scrolling (very fast).
	ApplyScenePos()

	// Render is the method that widgets should implement to define their
	// custom rendering steps. It should not typically be called outside of
	// [Widget.RenderWidget], which also does other steps applicable
	// for all widgets. The base [WidgetBase.Render] implementation
	// renders the standard box model.
	Render()

	// RenderWidget renders the widget and any parts and children that it has.
	// It does not render if the widget is invisible. It calls [Widget.Render]
	// for widget-specific rendering.
	RenderWidget()

	// WidgetTooltip returns the tooltip text that should be used for this
	// widget, and the window-relative position to use for the upper-left corner
	// of the tooltip. The current mouse position in scene-local coordinates
	// is passed to the function; if it is {-1, -1}, that indicates that
	// WidgetTooltip is being called in a Style function to determine whether
	// the widget should be [abilities.LongHoverable] and [abilities.LongPressable]
	// (if the return string is not "", then it will have those abilities
	// so that the tooltip can be displayed).
	//
	// By default, WidgetTooltip just returns [WidgetBase.Tooltip]
	// and [WidgetBase.DefaultTooltipPos], but widgets can override
	// it to do different things. For example, buttons add their
	// shortcut to the tooltip here.
	WidgetTooltip(pos image.Point) (string, image.Point)

	// ContextMenuPos returns the default position for popup menus;
	// by default in the middle its Bounding Box, but can be adapted as
	// appropriate for different widgets.
	ContextMenuPos(e events.Event) image.Point

	// ShowContextMenu displays the context menu of various actions
	// to perform on a Widget, activated by default on the ShowContextMenu
	// event, triggered by a Right mouse click.
	// Returns immediately, and actions are all executed directly
	// (later) via the action signals. Calls ContextMenu and
	// ContextMenuPos.
	ShowContextMenu(e events.Event)

	// ChildBackground returns the background color (Image) for the given child Widget.
	// By default, this is just our [styles.Style.ActualBackground] but it can be computed
	// specifically for the child (e.g., for zebra stripes in [ListGrid]).
	ChildBackground(child Widget) image.Image

	// RenderSource returns the self-contained [composer.Source] for
	// rendering this widget. The base widget returns nil, and the [Scene]
	// widget returns the [paint.Painter] rendering results.
	// Widgets that do direct rendering instead of drawing onto
	// the Scene painter should return a suitable render source.
	// Use [Scene.AddDirectRender] to register such widgets with the Scene.
	// The given draw operation is the suggested way to Draw onto existing images.
	RenderSource(op draw.Op) composer.Source

	// TextRunes returns any text content associated with the widget, to be used
	// for Search for example. If this is nil, then it is excluded from search.
	TextRunes() []rune

	// Search returns text search results for this widget, searching for
	// the find string with given case sensitivity. It is up to each widget
	// to define the meaning of the Region line, char values for the matches.
	// The bool return value indicates whether this widget handled the search,
	// thereby excluding further searching within the elements under it.
	Search(find string, useCase CaseSensitive) ([]textpos.Match, bool)

	// HighlightMatches does highlighting of the given matches within this widget,
	// where the matches are as returned from the Search method.
	// Passing a nil causes matches to be reset.
	// Any existing highlighting should always be reset first regardless.
	// The bool return value indicates whether this widget handled the search,
	// thereby excluding further searching within the elements under it.
	HighlightMatches(matches []textpos.Match) bool

	// SelectMatch selects match at given index from among those returned
	// from the Search method. scroll = scroll widget into view.
	// reset = clear selection instead of selecting (does not scroll).
	SelectMatch(matches []textpos.Match, index int, scroll SelectionScroll, reset SelectionReset)
}

// WidgetBase implements the [Widget] interface and provides the core functionality
// of a widget. You must use WidgetBase as an embedded struct in all higher-level
// widget types. It renders the standard box model, but does not layout or render
// any children; see [Frame] for that.
type WidgetBase struct {
	tree.NodeBase

	// Tooltip is the text for the tooltip for this widget,
	// which can use HTML formatting.
	Tooltip string `json:",omitempty"`

	// Parts are a separate tree of sub-widgets that can be used to store
	// orthogonal parts of a widget when necessary to separate them from children.
	// For example, [Tree]s use parts to separate their internal parts from
	// the other child tree nodes. Composite widgets like buttons should
	// NOT use parts to store their components; parts should only be used when
	// absolutely necessary. Use [WidgetBase.newParts] to make the parts.
	Parts *Frame `copier:"-" json:"-" xml:"-" set:"-"`

	// Geom has the full layout geometry for size and position of this widget.
	Geom GeomState `edit:"-" copier:"-" json:"-" xml:"-" set:"-"`

	// OverrideStyle, if true, indicates override the computed styles of the widget
	// and allow directly editing [WidgetBase.Styles]. It is typically only set in
	// the inspector.
	OverrideStyle bool `copier:"-" json:"-" xml:"-" set:"-"`

	// displayNone is whether the widget is not [states.Displayable] because its
	// [styles.Style.Display] is [styles.DisplayNone], so that it is shown
	// again when its Display is no longer none (see [WidgetBase.Style]).
	displayNone bool

	// Styles are styling settings for this widget. They are set by
	// [WidgetBase.Stylers] in [WidgetBase.Style].
	Styles styles.Style `json:"-" xml:"-" set:"-"`

	// Stylers is a tiered set of functions that are called in sequential
	// ascending order (so the last added styler is called last and
	// thus can override all other stylers) to style the element.
	// These should be set using the [WidgetBase.Styler], [WidgetBase.FirstStyler],
	// and [WidgetBase.FinalStyler] functions.
	Stylers tiered.Tiered[[]func(s *styles.Style)] `copier:"-" json:"-" xml:"-" set:"-" edit:"-" display:"add-fields"`

	// Listeners is a tiered set of event listener functions for processing events on this widget.
	// They are called in sequential descending order (so the last added listener
	// is called first). They should be added using the [WidgetBase.On], [WidgetBase.OnFirst],
	// and [WidgetBase.OnFinal] functions, or any of the various On{EventType} helper functions.
	Listeners tiered.Tiered[events.Listeners] `copier:"-" json:"-" xml:"-" set:"-" edit:"-" display:"add-fields"`

	// ContextMenus is a slice of menu functions to call to construct
	// the widget's context menu on an [events.ContextMenu]. The
	// functions are called in reverse order such that the elements
	// added in the last function are the first in the menu.
	// Context menus should be added through [WidgetBase.AddContextMenu].
	// Separators will be added between each context menu function.
	// [Scene.ContextMenus] apply to all widgets in the scene.
	ContextMenus []func(m *Scene, pos image.Point) `copier:"-" json:"-" xml:"-" set:"-" edit:"-"`

	// Deferred is a slice of functions to call after the next [Scene] update/render.
	// In each function event sending etc will work as expected. Use
	// [WidgetBase.Defer] to add a function.
	Deferred []func() `copier:"-" json:"-" xml:"-" set:"-" edit:"-"`

	// raised are the out of flow widgets with a positive z-index in this
	// widget, as their stacking context, that are rendered after it (see
	// [WidgetBase.raised]), collected while it renders.
	raised []Widget

	// Scene is the overall Scene to which we belong. It is automatically
	// by widgets whenever they are added to another widget parent.
	Scene *Scene `copier:"-" json:"-" xml:"-" set:"-"`

	// ValueUpdate is a function set by [Bind] that is called in
	// [WidgetBase.UpdateWidget] to update the widget's value from the bound value.
	// It should not be accessed by end users.
	ValueUpdate func() `copier:"-" json:"-" xml:"-" set:"-"`

	// ValueOnChange is a function set by [Bind] that is called when
	// the widget receives an [events.Change] event to update the bound value
	// from the widget's value. It should not be accessed by end users.
	ValueOnChange func() `copier:"-" json:"-" xml:"-" set:"-"`

	// ValueTitle is the title to display for a dialog for this [Value].
	ValueTitle string

	// flags are bit flags for [WidgetBase] state. They are only accessed
	// in the event loop or with the lock of the render context, as with
	// [WidgetBase.AsyncLock].
	flags widgetFlags
}

// widgetFlags are bit flags for [WidgetBase] state.
type widgetFlags int32 //enums:bitflag -trim-prefix widget

const (
	// widgetValueNewWindow indicates that the dialog of a [Value] should be opened
	// as a new window, instead of a typical full window in the same current window.
	// This is set by [InitValueButton] and handled by [openValueDialog].
	// This is triggered by holding down the Shift key while clicking on a
	// [Value] button. Certain values such as [FileButton] may set this to true
	// in their [InitValueButton] function.
	widgetValueNewWindow widgetFlags = iota

	// widgetNeedsRender is whether the widget needs to be rendered on the next render iteration.
	widgetNeedsRender

	// widgetChildNeedsRender is whether any widget inside of the widget, such as
	// a child or a scrollbar, needs to be rendered on the next render iteration,
	// so that the render iteration only goes into the parts of the tree that do.
	widgetChildNeedsRender

	// widgetInLayer is whether the widget was rendered into the layer of its
	// scene (see [sceneLayer]) by the last render of the whole scene.
	widgetInLayer

	// widgetHasLayer is whether a widget inside of the widget was rendered
	// into the layer of its scene (see [sceneLayer]) by the last render of
	// the whole scene, while the widget itself was not.
	widgetHasLayer
)

// hasFlag returns whether the given flag is set.
func (wb *WidgetBase) hasFlag(f widgetFlags) bool {
	// This is equivalent to [widgetFlags.HasFlag] without converting the
	// flag to an [enums.BitFlag], since it is called very frequently.
	return wb.flags&(1<<uint32(f)) != 0
}

// setFlag sets the given flags to the given value.
func (wb *WidgetBase) setFlag(on bool, f ...enums.BitFlag) {
	wb.flags.SetFlag(on, f...)
}

// Init should be called by every [Widget] type in its custom
// Init if it has one to establish all the default styling
// and event handling that applies to all widgets.
func (wb *WidgetBase) Init() {
	// widgets are displayable, enabled and editable unless turned off
	wb.Styles.State.SetFlag(true, states.Displayable)
	wb.Styles.Abilities |= abilities.Defaults
	// (about what the widget types and their users add)
	wb.Stylers.Normal = slices.Grow(wb.Stylers.Normal, 4)
	wb.Stylers.Final = slices.Grow(wb.Stylers.Final, 4)
	wb.Styler(func(s *styles.Style) {
		s.MaxBorder.Style.Set(styles.BorderSolid)
		s.MaxBorder.Color.Set(colors.Scheme.Primary.Base)
		s.MaxBorder.Width.Set(units.Dp(1))

		// if we are disabled, we do not react to any state changes,
		// and instead always have the same gray colors, other than showing
		// what is selected, as the current one of disabled tabs
		if !s.IsEnabled() {
			s.Cursor = cursors.NotAllowed
			s.Opacity = 0.38
		} else {
			// TODO(kai): what about context menus on mobile?
			tt, _ := wb.This.(Widget).WidgetTooltip(image.Pt(-1, -1))
			s.SetAbilities(tt != "", abilities.LongHoverable, abilities.LongPressable)
		}

		if s.Is(states.Selected) {
			s.Background = colors.Scheme.Select.Container
			s.Color = colors.Scheme.Select.OnContainer
		}
	})
	wb.FinalStyler(func(s *styles.Style) {
		if s.Is(states.Focused) {
			s.Border.Style = s.MaxBorder.Style
			s.Border.Color = s.MaxBorder.Color
			s.Border.Width = s.MaxBorder.Width
		}
		// (only where windows can be moved, so that slides scroll on mobile)
		if s.AbilityIs(abilities.WindowDrag) && movablePlatforms[TheApp.Platform()] {
			s.SetAbilities(true, abilities.Slideable, abilities.DoubleClickable)
		}
		if !s.AbilityIs(abilities.Focusable) {
			// never need bigger border if not focusable
			s.MaxBorder = s.Border
		}
	})

	wb.Listeners.Normal.Grow(32) // (about what these and the widget types add)

	// TODO(kai): maybe move all of these event handling functions into one function
	wb.handleWidgetClick()
	wb.handleWindowDrag()
	wb.handleWidgetStateFromMouse()
	wb.handleLongHoverTooltip()
	wb.handleWidgetStateFromFocus()
	wb.handleWidgetStateFromAttend()
	wb.handleWidgetContextMenu()
	wb.handleWidgetMagnify()
	wb.handleValueOnChange()

	wb.Updater(wb.UpdateFromMake)
}

// OnAdd is called when widgets are added to a parent.
// It sets the scene of the widget to its widget parent.
// It should be called by all other OnAdd functions defined
// by widget types.
func (wb *WidgetBase) OnAdd() {
	if pwb := wb.parentWidget(); pwb != nil {
		if pwb.Scene != nil && pwb.Scene != wb.Scene {
			// A subtree added as a whole (for example, a clone or a moved
			// widget) has descendants that must now be in the new scene.
			// A parent without a scene, as when a body is added to an
			// external parent, leaves the scenes of the descendants alone.
			wb.setDescendantScenes(pwb.Scene)
		}
		if wb.Scene != pwb.Scene {
			// (not written when it is the same, as for a body added to its
			// scene when its window is run, while another goroutine can
			// wait in [WidgetBase.AsyncLock] for the scene to be shown)
			wb.Scene = pwb.Scene
		}
		if wb.hasFlag(widgetNeedsRender) || wb.hasFlag(widgetChildNeedsRender) {
			wb.setParentsChildNeedsRender()
		}
	}
	if wb.Parts != nil {
		// the Scene of the Parts may not have been set yet if they were made in Init
		wb.Parts.Scene = wb.Scene
	}
	if wb.Scene != nil && wb.Scene.WidgetInit != nil {
		wb.Scene.WidgetInit(wb.This.(Widget))
	}
}

// setDescendantScenes sets the [WidgetBase.Scene] of all of the descendants
// of this widget, including those in parts, to the given scene. Descendants
// that had no scene before, such as those of a clone, have not been
// initialized for any scene yet, so it calls its [Scene.WidgetInit] on them,
// as [WidgetBase.OnAdd] does for each widget.
func (wb *WidgetBase) setDescendantScenes(sc *Scene) {
	set := func(kwb *WidgetBase) {
		hadScene := kwb.Scene != nil
		kwb.Scene = sc
		kwb.setDescendantScenes(sc)
		if !hadScene && sc != nil && sc.WidgetInit != nil {
			sc.WidgetInit(kwb.This.(Widget))
		}
	}
	for _, k := range wb.Children {
		if kwb := AsWidget(k); kwb != nil {
			set(kwb)
		}
	}
	if wb.Parts != nil {
		set(wb.Parts.AsWidget())
	}
	// the scrollbars of a frame, which are not its children, are rendered
	// with its scene (they were rendered in the scene of the page that a web
	// page was read in, and not shown, once it was moved into its own)
	if fr := AsFrame(wb.This); fr != nil {
		for _, sb := range fr.Scrolls {
			if sb != nil {
				sb.Scene = sc
			}
		}
	}
}

// SetScene sets the Scene pointer for this widget and all of its children.
// This can be necessary when creating widgets outside the usual New* paradigm,
// e.g., when reading from a JSON file.
func (wb *WidgetBase) SetScene(sc *Scene) {
	for _, cwb := range wb.AllWidgets() {
		cwb.Scene = sc
	}
}

// AsWidget returns the given [tree.Node] as a [WidgetBase] or nil.
func AsWidget(n tree.Node) *WidgetBase {
	if w, ok := n.(Widget); ok {
		return w.AsWidget()
	}
	return nil
}

func (wb *WidgetBase) AsWidget() *WidgetBase {
	return wb
}

func (wb *WidgetBase) CopyFieldsFrom(from tree.Node) {
	wb.NodeBase.CopyFieldsFrom(from)
	frm := AsWidget(from)

	n := len(wb.ContextMenus)
	if len(frm.ContextMenus) > n {
		wb.ContextMenus = append(wb.ContextMenus, frm.ContextMenus[n:]...)
	}

	wb.Stylers.DoWith(&frm.Stylers, func(to, from *[]func(s *styles.Style)) {
		n := len(*to)
		if len(*from) > n {
			*to = append(*to, (*from)[n:]...)
		}
	})

	wb.Listeners.DoWith(&frm.Listeners, func(to, from *events.Listeners) {
		to.CopyFromExtra(*from)
	})
}

func (wb *WidgetBase) Destroy() {
	wb.deleteParts()
	wb.NodeBase.Destroy()
}

// deleteParts deletes the widget's parts (and the children of the parts).
func (wb *WidgetBase) deleteParts() {
	if wb.Parts != nil {
		wb.Parts.Destroy()
	}
	wb.Parts = nil
}

// newParts makes the [WidgetBase.Parts] if they don't already exist.
// It returns the parts regardless.
func (wb *WidgetBase) newParts() *Frame {
	if wb.Parts != nil {
		return wb.Parts
	}
	wb.Parts = NewFrame()
	wb.Parts.SetName("parts")
	tree.SetParent(wb.Parts, wb) // don't add to children list
	wb.Parts.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.RenderBox = false
	})
	return wb.Parts
}

// parentWidget returns the parent as a [WidgetBase] or nil
// if this is the root and has no parent.
func (wb *WidgetBase) parentWidget() *WidgetBase {
	if wb.Parent == nil {
		return nil
	}
	pw, ok := wb.Parent.(Widget)
	if ok {
		return pw.AsWidget()
	}
	return nil // the parent may be a non-widget in [tree.UnmarshalRootJSON]
}

// IsDisplayable returns whether the widget has the potential of being displayed.
// If it or any of its parents are deleted or not [states.Displayable], it is not
// displayable. Otherwise, it is displayable.
//
// This does *not* check if the widget is actually currently visible, for which you
// can use [WidgetBase.IsVisible]. In other words, if a widget is currently offscreen
// but can be scrolled onscreen, it is still displayable, but it is not visible until
// its bounding box is actually onscreen.
//
// Widgets that are not displayable are automatically not rendered and do not get
// window events.
//
// [styles.DisplayNone] can be set for [styles.Style.Display] to make a widget
// not displayable.
func (wb *WidgetBase) IsDisplayable() bool {
	if wb == nil || wb.This == nil || !wb.StateIs(states.Displayable) || wb.Scene == nil {
		return false
	}
	if wb.Parent == nil {
		return true
	}
	return wb.parentWidget().IsDisplayable()
}

// IsVisible returns whether the widget is actually currently visible.
// A widget is visible if and only if it is both [WidgetBase.IsDisplayable]
// and it has a non-empty rendering bounding box (ie: it is currently onscreen).
// This means that widgets currently not visible due to scrolling will return false
// for this function, even though they are still displayable and return true for
// [WidgetBase.IsDisplayable].
func (wb *WidgetBase) IsVisible() bool {
	// The bounding box is checked first, as it is much faster than checking
	// all of the parents, and most widgets are offscreen in a long scene.
	return wb != nil && !wb.Geom.TotalBBox.Empty() && wb.IsDisplayable()
}

// RenderSource returns the self-contained [composer.Source] for
// rendering this widget. The base widget returns nil, and the [Scene]
// widget returns the [paint.Painter] rendering results.
// Widgets that do direct rendering instead of drawing onto
// the Scene painter should return a suitable render source.
// Use [Scene.AddDirectRender] to register such widgets with the Scene.
// The given draw operation is the suggested way to Draw onto existing images.
func (wb *WidgetBase) RenderSource(op draw.Op) composer.Source { return nil }

// NodeWalkDown extends [tree.Node.WalkDown] to [WidgetBase.Parts],
// which is key for getting full tree traversal to work when updating,
// configuring, and styling. This implements [tree.Node.NodeWalkDown].
func (wb *WidgetBase) NodeWalkDown(fun func(tree.Node) bool) {
	if wb.Parts == nil {
		return
	}
	wb.Parts.WalkDown(fun)
}

// ForWidgetChildren iterates through the children as widgets, calling the given function.
// Return [tree.Continue] (true) to continue, and [tree.Break] (false) to terminate.
func (wb *WidgetBase) ForWidgetChildren(fun func(i int, cw Widget, cwb *WidgetBase) bool) {
	for i, c := range wb.Children {
		if tree.IsNil(c) {
			continue
		}
		w := c.(Widget)
		if !fun(i, w, w.AsWidget()) {
			break
		}
	}
}

// forVisibleChildren iterates through the children,as widgets, calling the given function,
// excluding any without the *local* [states.Displayable] flag (does not check parents).
// This is used e.g., for layout functions to exclude non-visible direct children.
// Return [tree.Continue] (true) to continue, and [tree.Break] (false) to terminate.
func (wb *WidgetBase) forVisibleChildren(fun func(i int, cw Widget, cwb *WidgetBase) bool) {
	for i, c := range wb.Children {
		if tree.IsNil(c) {
			continue
		}
		w := c.(Widget)
		cwb := w.AsWidget()
		if !cwb.StateIs(states.Displayable) {
			continue
		}
		cont := fun(i, w, cwb)
		if !cont {
			break
		}
	}
}

// WidgetWalkDown is a version of [tree.NodeBase.WalkDown] that operates on [Widget] types,
// calling the given function on the Widget and all of its children in a depth-first manner.
// Return [tree.Continue] to continue into the children of a widget, and [tree.Break]
// to skip them (the walk continues with the rest of the tree). To visit all of the
// widgets, or to stop at the first one that matches, range over [WidgetBase.AllWidgets].
func (wb *WidgetBase) WidgetWalkDown(fun func(cw Widget, cwb *WidgetBase) bool) {
	wb.WalkDown(func(n tree.Node) bool {
		cw, cwb := n.(Widget), AsWidget(n)
		return fun(cw, cwb)
	})
}

// AllWidgets returns an iterator over this widget and all of its descendant
// widgets (including their parts), in depth-first order, as [tree.NodeBase.All]
// does for nodes. Breaking out of the loop stops the iteration:
//
//	for cw, cwb := range wb.AllWidgets() {
func (wb *WidgetBase) AllWidgets() iter.Seq2[Widget, *WidgetBase] {
	return func(yield func(Widget, *WidgetBase) bool) {
		for n := range wb.All() {
			if !yield(n.(Widget), AsWidget(n)) {
				return
			}
		}
	}
}

// widgetNext returns the next widget in the tree,
// including Parts, which are considered to come after Children.
// returns nil if no more.
func widgetNext(w Widget) Widget {
	wb := w.AsWidget()
	if !wb.HasChildren() && wb.Parts == nil {
		return widgetNextSibling(w)
	}
	if wb.HasChildren() {
		return wb.Child(0).(Widget)
	}
	if wb.Parts != nil {
		return widgetNext(wb.Parts.This.(Widget))
	}
	return nil
}

// widgetNextSibling returns next sibling or nil if none,
// including Parts, which are considered to come after Children.
func widgetNextSibling(w Widget) Widget {
	wb := w.AsWidget()
	if wb.Parent == nil {
		return nil
	}
	parent := wb.Parent.(Widget)
	myidx := wb.IndexInParent()
	if myidx >= 0 && myidx < wb.Parent.AsTree().NumChildren()-1 {
		return parent.AsTree().Child(myidx + 1).(Widget)
	}
	return widgetNextSibling(parent)
}

// widgetPrev returns the previous widget in the tree,
// including Parts, which are considered to come after Children.
// nil if no more.
func widgetPrev(w Widget) Widget {
	wb := w.AsWidget()
	if wb.Parent == nil {
		return nil
	}
	parent := wb.Parent.(Widget)
	myidx := wb.IndexInParent()
	if myidx > 0 {
		nn := parent.AsTree().Child(myidx - 1).(Widget)
		return widgetLastChildParts(nn) // go to parts
	}
	// we were children, done
	return parent
}

// widgetLastChildParts returns the last child under given node,
// or node itself if no children.  Starts with Parts,
func widgetLastChildParts(w Widget) Widget {
	wb := w.AsWidget()
	if wb.Parts != nil && wb.Parts.HasChildren() {
		return widgetLastChildParts(wb.Parts.Child(wb.Parts.NumChildren() - 1).(Widget))
	}
	if wb.HasChildren() {
		return widgetLastChildParts(wb.Child(wb.NumChildren() - 1).(Widget))
	}
	return w
}

// widgetNextFunc returns the next widget in the tree,
// including Parts, which are considered to come after children,
// continuing until the given function returns true.
// nil if no more.
func widgetNextFunc(w Widget, fun func(w Widget) bool) Widget {
	for {
		nw := widgetNext(w)
		if nw == nil {
			return nil
		}
		if fun(nw) {
			return nw
		}
		if nw == w {
			slog.Error("WidgetNextFunc", "start", w, "nw == wi", nw)
			return nil
		}
		w = nw
	}
}

// widgetPrevFunc returns the previous widget in the tree,
// including Parts, which are considered to come after children,
// continuing until the given function returns true.
// nil if no more.
func widgetPrevFunc(w Widget, fun func(w Widget) bool) Widget {
	for {
		pw := widgetPrev(w)
		if pw == nil {
			return nil
		}
		if fun(pw) {
			return pw
		}
		if pw == w {
			slog.Error("WidgetPrevFunc", "start", w, "pw == wi", pw)
			return nil
		}
		w = pw
	}
}

// WidgetTooltip is the base implementation of [Widget.WidgetTooltip],
// which just returns [WidgetBase.Tooltip] and [WidgetBase.DefaultTooltipPos].
func (wb *WidgetBase) WidgetTooltip(pos image.Point) (string, image.Point) {
	return wb.Tooltip, wb.DefaultTooltipPos()
}

// TextRunes returns any text content associated with the widget, to be used
// for Search for example. If this is nil, then it is excluded from search.
func (wb *WidgetBase) TextRunes() []rune {
	return nil
}

// Search returns text search results for this widget, searching for
// the find string with given case sensitivity. It is up to each widget
// to define the meaning of the Region line, char values for the matches.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (wb *WidgetBase) Search(find string, useCase CaseSensitive) ([]textpos.Match, bool) {
	return nil, false
}

// HighlightMatches does highlighting of the given matches within this widget,
// where the matches are as returned from the Search method.
// Passing a nil causes matches to be reset.
// Any existing highlighting should always be reset first regardless.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (wb *WidgetBase) HighlightMatches(matches []textpos.Match) bool {
	return false
}

// SelectMatch selects match at given index from among those returned
// from the Search method. scroll = scroll widget into view.
// reset = clear selection instead of selecting (does not scroll).
func (wb *WidgetBase) SelectMatch(matches []textpos.Match, index int, scroll SelectionScroll, reset SelectionReset) {

}

// StateIs returns whether the widget has the given [states.States] flag set.
func (wb *WidgetBase) StateIs(state states.States) bool {
	// This is equivalent to [states.States.HasFlag] without converting the
	// flag to an [enums.BitFlag], since it is called very frequently.
	return wb.Styles.State&(1<<uint32(state)) != 0
}

// AbilityIs returns whether the widget has the given [abilities.Abilities] flag set.
func (wb *WidgetBase) AbilityIs(able abilities.Abilities) bool {
	return wb.Styles.Abilities.HasFlag(able)
}

// SetState sets the given [states.State] flags to the given value.
func (wb *WidgetBase) SetState(on bool, state ...states.States) *WidgetBase {
	bfs := make([]enums.BitFlag, len(state))
	for i, st := range state {
		bfs[i] = st
	}
	wb.Styles.State.SetFlag(on, bfs...)
	return wb
}

// SetSelected sets the [states.Selected] flag to given value for the entire Widget
// and calls [WidgetBase.Restyle] to apply any resultant style changes.
func (wb *WidgetBase) SetSelected(sel bool) *WidgetBase {
	wb.SetState(sel, states.Selected)
	wb.Restyle()
	return wb
}

// CanFocus returns whether this node can receive keyboard focus.
func (wb *WidgetBase) CanFocus() bool {
	return wb.Styles.Abilities.HasFlag(abilities.Focusable)
}

// SetEnabled sets the [abilities.Enabled] ability to the given value:
// a widget that is not enabled (disabled) displays grayed out, and the
// user cannot interact with it. It is kept as the widget is styled again.
// The widgets in it are not enabled either, whatever their own setting is,
// once they are styled, as with [WidgetBase.Update] or [WidgetBase.Restyle].
func (wb *WidgetBase) SetEnabled(enabled bool) *WidgetBase {
	wb.Styles.SetEnabled(enabled)
	return wb
}

// IsDisabled returns whether this widget does not have the
// [abilities.Enabled] ability, itself or because a widget that it is in
// does not. If so, behave and style appropriately.
func (wb *WidgetBase) IsDisabled() bool {
	return !wb.Styles.IsEnabled()
}

// IsReadOnly returns whether the user cannot edit this widget: it does
// not have the [abilities.Editable] ability, or is disabled
// (see [WidgetBase.IsDisabled]).
func (wb *WidgetBase) IsReadOnly() bool {
	return wb.Styles.IsReadOnly()
}

// SetReadOnly turns off the [abilities.Editable] ability if the given
// value is true, and on otherwise. It is kept as the widget is styled again.
// The widgets in it are read-only too, whatever their own setting is,
// once they are styled, as with [WidgetBase.Update] or [WidgetBase.Restyle],
// except for those that do not inherit it (see [styles.Style.SetInherited]).
func (wb *WidgetBase) SetReadOnly(ro bool) *WidgetBase {
	wb.Styles.SetReadOnly(ro)
	return wb
}

// HasStateWithin returns whether this widget or any
// of its children have the given state flag.
func (wb *WidgetBase) HasStateWithin(state states.States) bool {
	got := false
	for _, cwb := range wb.AllWidgets() {
		if cwb.StateIs(state) {
			got = true
			break
		}
	}
	return got
}

// UpdateWidget updates the widget by running [WidgetBase.Updaters] in
// sequential descending (reverse) order after calling [WidgetBase.ValueUpdate].
// This includes applying the result of [WidgetBase.Make].
//
// UpdateWidget differs from [WidgetBase.Update] in that it only updates the widget
// itself and not any of its children. Also, it does not restyle the widget or trigger
// a new layout pass, while [WidgetBase.Update] does. End-user code should typically
// call [WidgetBase.Update], not UpdateWidget.
func (wb *WidgetBase) UpdateWidget() *WidgetBase {
	wb.inheritAbilities()
	if wb.ValueUpdate != nil {
		wb.ValueUpdate()
	}
	wb.RunUpdaters()
	return wb
}

// UpdateTree calls [WidgetBase.UpdateWidget] on every widget in the tree
// starting with this one and going down.
func (wb *WidgetBase) UpdateTree() {
	wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if cwb != wb && isHiddenStackChild(cwb) {
			return tree.Break
		}
		cwb.UpdateWidget()
		return tree.Continue
	})
}

// Update updates the widget and all of its children by running [WidgetBase.UpdateWidget]
// and [WidgetBase.Style] on each one, and triggering a new layout pass with
// [WidgetBase.NeedsLayout]. It is the main way that end users should trigger widget
// updates, and it is guaranteed to fully update a widget to the current state.
// For example, it should be called after making any changes to the core properties
// of a widget, such as the text of [Text], the icon of a [Button], or the slice
// of a [Table].
//
// Update differs from [WidgetBase.UpdateWidget] in that it updates the widget and all
// of its children down the tree, whereas [WidgetBase.UpdateWidget] only updates the widget
// itself. Also, Update also calls [WidgetBase.Style] and [WidgetBase.NeedsLayout],
// whereas [WidgetBase.UpdateWidget] does not. End-user code should typically call Update,
// not [WidgetBase.UpdateWidget].
//
// If you are calling this in a separate goroutine outside of the main
// configuration, rendering, and event handling structure, you need to
// call [WidgetBase.AsyncLock] and [WidgetBase.AsyncUnlock] before and
// after this, respectively.
func (wb *WidgetBase) Update() { //types:add
	if DebugSettings.UpdateTrace {
		fmt.Println("\tDebugSettings.UpdateTrace Update:", wb)
	}
	wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if cwb != wb && isHiddenStackChild(cwb) {
			return tree.Break
		}
		cwb.UpdateWidget()
		cw.Style()
		return tree.Continue
	})
	wb.NeedsLayout()
}

// UpdateRender is the same as [WidgetBase.Update], except that it calls
// [WidgetBase.NeedsRender] instead of [WidgetBase.NeedsLayout].
// This should be called when the changes made to the widget do not
// require a new layout pass (if you change the size, spacing, alignment,
// or other layout properties of the widget, you need a new layout pass
// and should call [WidgetBase.Update] instead).
func (wb *WidgetBase) UpdateRender() {
	wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if cwb != wb && isHiddenStackChild(cwb) {
			return tree.Break
		}
		cwb.UpdateWidget()
		cw.Style()
		return tree.Continue
	})
	wb.NeedsRender()
}

// isHiddenStackChild returns whether the given widget is a child of a frame
// that only lays out its stack top ([Frame.LayoutStackTopOnly]) other than its
// stack top, such as the content of a tab that is not selected. Updates and
// styling skip it until it becomes the stack top, whose frame is then updated.
func isHiddenStackChild(cwb *WidgetBase) bool {
	fr := AsFrame(cwb.Parent)
	if fr == nil || !fr.LayoutStackTopOnly {
		return false
	}
	return fr.Child(fr.StackTop) != cwb.This
}

// Animation represents the data for a widget animation.
// You can call [WidgetBase.Animate] to create a widget animation.
// Animations are stored on the [Scene].
type Animation struct {

	// Func is the animation function, which is run every time the [Scene]
	// receives a paint tick, which is usually at the same rate as the refresh
	// rate of the monitor. It receives the [Animation] object so that
	// it can references things such as [Animation.Dt] and set things such as
	// [Animation.Done].
	Func func(a *Animation)

	// Widget is the widget associated with the animation. The animation will
	// pause if the widget is not visible, and it will end if the widget is destroyed.
	Widget *WidgetBase

	// Dt is the amount of time in milliseconds that has passed since the
	// last animation frame/step/tick.
	Dt float32

	// Done can be set to true to permanently stop the animation; the [Animation] object
	// will be removed from the [Scene] at the next frame.
	Done bool

	// lastTime is the last time this animation was run.
	lastTime time.Time
}

// Animate adds a new [Animation] to the [Scene] for the widget. The given function is run
// at every tick, and it receives the [Animation] object so that it can reference and modify
// things on it; see the [Animation] docs for more information on things such as [Animation.Dt]
// and [Animation.Done].
func (wb *WidgetBase) Animate(f func(a *Animation)) {
	a := &Animation{
		Func:   f,
		Widget: wb,
	}
	wb.Scene.Animations = append(wb.Scene.Animations, a)
	wb.Scene.wake() // (they run at every paint event)
}

// runAnimations runs the [Scene.Animations].
func (sc *Scene) runAnimations() {
	if len(sc.Animations) == 0 {
		return
	}

	for _, a := range sc.Animations {
		if a.Widget == nil || a.Widget.This == nil {
			a.Done = true
		}
		if a.Done || !a.Widget.IsVisible() {
			continue
		}
		if a.lastTime.IsZero() {
			a.Dt = 16.66666667 // 60 FPS fallback
		} else {
			a.Dt = float32(time.Since(a.lastTime).Seconds()) * 1000
		}
		a.Func(a)
		a.lastTime = time.Now()
	}

	sc.Animations = slices.DeleteFunc(sc.Animations, func(a *Animation) bool {
		return a.Done
	})
}

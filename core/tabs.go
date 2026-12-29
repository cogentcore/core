// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"log/slog"
	"slices"
	"sync"

	"cogentcore.org/core/base/elide"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// Tabber is an interface for getting the parent Tabs of tab buttons.
type Tabber interface {
	// AsCoreTabs returns the underlying Tabs implementation.
	AsCoreTabs() *Tabs
}

// Tabs divide widgets into logical groups and give users the ability
// to freely navigate between them using tab buttons.
type Tabs struct {
	Frame

	// Type is the styling type of the tabs. If it is changed after
	// the tabs are first configured, Update needs to be called on
	// the tabs.
	Type TabTypes

	// NewTabButton is whether to show a new tab button at the end of the list of tabs.
	NewTabButton bool

	// SwipeTabs is whether a horizontal swipe in the content of the tabs
	// selects the next or previous tab: a slide of a touch on mobile, or
	// a swipe of two fingers on a trackpad (see [Swipe]). Scrolling in
	// the tabs keeps working, as the direction of the gesture is that of
	// its start, and frames in them that scroll horizontally keep their
	// horizontal gestures.
	SwipeTabs bool

	// NewTabFunc is a function that will be called when the NewTabButton
	// is clicked to create a new tab, with the index of this new tab.
	// This can be used to update the new tab contents.
	NewTabFunc func(index int)

	// CloseTabFunc is a function that will be called when a tab is closed.
	// with the index of the tab that was closed.
	// This can be used to manage any additional resources associated with the tab.
	CloseTabFunc func(index int)

	// maxChars is the maximum number of characters to include in the tab text.
	// It elides text that are longer than that.
	maxChars int

	// CloseIcon is the icon used for tab close buttons.
	// If it is "" or [icons.None], the tab is not closeable.
	// The default value is [icons.Close].
	// Only [FunctionalTabs] can be closed; all other types of
	// tabs will not render a close button and can not be closed.
	CloseIcon icons.Icon

	// DragToWindow, if set, makes a tab of [FunctionalTabs] that is
	// dragged out of its window move into a new window, which then moves
	// with the mouse until the drag ends, on desktop platforms, as in web
	// browsers. It is called with the body of the new window, which it
	// initializes as any new window of the app (as a new browser window),
	// and returns the tabs in it that the tab is moved into (at their end),
	// or nil to not move it. The last tab is not moved. Tabs of
	// [FunctionalTabs] can always be dragged to other places in their
	// tabs, and to other tabs of [FunctionalTabs] in the same window.
	// See also [Tabs.MoveTabFunc].
	DragToWindow func(b *Body) *Tabs

	// MoveTabFunc is a function that is called when a tab has been moved
	// from the given index, by dragging it or by [Tabs.MoveTabIndex], to
	// the given index in the given tabs: these tabs, or other tabs (as
	// those of a new window, for [Tabs.DragToWindow]). It can be used to
	// keep any additional resources associated with the tabs in their order,
	// and to move them to those of the other tabs.
	MoveTabFunc func(from int, to *Tabs, at int)

	// MoveInFunc is a function that is called when a tab of other tabs
	// has been moved into these tabs, at the given index, as by dragging it
	// from another window (after [Tabs.MoveTabFunc] of the other tabs). It
	// can be used to take on any additional resources associated with the
	// tab, which are in its content.
	MoveInFunc func(index int)

	// mu is a mutex protecting updates to tabs. Tabs can be driven
	// programmatically and via user input so need extra protection.
	mu sync.Mutex

	tabs, frame *Frame

	// lastFocus has the widgets that last had the focus in the frames of
	// the tabs, when other tabs were selected with the keys for them,
	// which get it back when their tabs are selected again with the keys.
	lastFocus map[*Frame]Widget
}

// TabTypes are the different styling types of tabs.
type TabTypes int32 //enums:enum

const (
	// StandardTabs indicates to render the standard type
	// of Material Design style tabs.
	StandardTabs TabTypes = iota

	// FunctionalTabs indicates to render functional tabs
	// like those in Google Chrome. These tabs take up less
	// space and are the only kind that can be closed, and they
	// can be dragged to new positions (see also [Tabs.DragToWindow]).
	FunctionalTabs

	// NavigationAuto indicates to render the tabs as either
	// [NavigationBar] or [NavigationDrawer] if
	// [WidgetBase.SizeClass] is [SizeCompact] or not, respectively.
	// NavigationAuto should typically be used instead of one of the
	// specific navigation types for better cross-platform compatability.
	NavigationAuto

	// NavigationBar indicates to render the tabs as a
	// bottom navigation bar with text and icons.
	NavigationBar

	// NavigationDrawer indicates to render the tabs as a
	// side navigation drawer with text and icons.
	NavigationDrawer
)

// effective returns the effective tab type in the context
// of the given widget, handling [NavigationAuto] based on
// [WidgetBase.SizeClass].
func (tt TabTypes) effective(w Widget) TabTypes {
	if tt != NavigationAuto {
		return tt
	}
	switch w.AsWidget().SizeClass() {
	case SizeCompact:
		return NavigationBar
	default:
		return NavigationDrawer
	}
}

// isColumn returns whether the tabs should be arranged in a column.
func (tt TabTypes) isColumn() bool {
	return tt == NavigationDrawer
}

func (ts *Tabs) AsCoreTabs() *Tabs { return ts }

func (ts *Tabs) Init() {
	ts.Frame.Init()
	ts.maxChars = 16
	ts.CloseIcon = icons.Close
	ts.Styler(func(s *styles.Style) {
		s.Color = colors.Scheme.OnSurface
		s.Grow.Set(1, 1)
		if ts.Type.effective(ts).isColumn() {
			s.Direction = styles.Row
		} else {
			s.Direction = styles.Column
		}
	})

	// The keys for the next and previous tabs ([keymap.NextTab] and
	// [keymap.PrevTab]) select them when no widget in the tabs handles them,
	// or the tabs have the focus themselves, which a press in them gives
	// them, quietly, when no widget in them has the focus (as in a tab
	// whose content is not focusable).
	ts.On(events.KeyChord, ts.handleTabKeys)
	ts.OnFinal(events.KeyChord, ts.handleTabKeys)
	ts.On(events.MouseDown, func(e events.Event) {
		if em := ts.Events(); em != nil && !ts.ContainsFocus() {
			em.setFocusQuiet(ts.This.(Widget))
		}
	})

	ts.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "tabs", func(w *Frame) {
			ts.tabs = w
			w.Styler(func(s *styles.Style) {
				s.Overflow.Set(styles.OverflowHidden) // no scrollbars!
				s.Gap.Set(units.Dp(4))

				if ts.Type.effective(ts).isColumn() {
					s.Direction = styles.Column
					s.Grow.Set(0, 1)
				} else {
					s.Direction = styles.Row
					s.Grow.Set(1, 0)
					s.Wrap = true
				}
			})
			ts.initStripDrop(w)
			w.Updater(func() {
				if !ts.NewTabButton {
					w.DeleteChildByName("new-tab-button")
					return
				}
				if w.ChildByName("new-tab-button") != nil {
					return
				}
				ntb := NewButton(w).SetType(ButtonAction).SetIcon(icons.Add)
				ntb.SetTooltip("Add a new tab").SetName("new-tab-button")
				ntb.OnClick(func(e events.Event) {
					ts.NewTab("New tab")
					idx := ts.NumTabs() - 1
					if ts.NewTabFunc != nil {
						ts.NewTabFunc(idx)
					}
					ts.SelectTabIndex(idx)
				})
			})
		})
		tree.AddAt(p, "frame", func(w *Frame) {
			ts.frame = w
			w.LayoutStackTopOnly = true // key for allowing each tab to have its own size
			w.Updater(func() {
				if has := w.swipes[math32.X] != nil; has == ts.SwipeTabs {
					return
				}
				if !ts.SwipeTabs {
					w.SetSwipe(&Swipe{Dim: math32.X}) // (none)
					return
				}
				w.SetSwipe(&Swipe{
					Dim: math32.X,
					Can: func(dir int) bool {
						_, idx := ts.CurrentTab()
						next := idx + dir
						return idx >= 0 && next >= 0 && next < ts.NumTabs()
					},
					Swiped: func(dir int) {
						_, idx := ts.CurrentTab()
						ts.SelectTabIndex(idx + dir)
					},
				})
			})
			w.Styler(func(s *styles.Style) {
				s.Display = styles.Stacked
				s.Min.Set(units.Dp(160), units.Dp(96))
				s.Grow.Set(1, 1)
			})
		})
		// frame comes before tabs in bottom navigation bar
		if ts.Type.effective(ts) == NavigationBar {
			p.Children[0], p.Children[1] = p.Children[1], p.Children[0]
		}
	})
}

// NumTabs returns the number of tabs.
func (ts *Tabs) NumTabs() int {
	fr := ts.getFrame()
	if fr == nil {
		return 0
	}
	return len(fr.Children)
}

// CurrentTab returns currently selected tab and its index; returns nil if none.
func (ts *Tabs) CurrentTab() (Widget, int) {
	if ts.NumTabs() == 0 {
		return nil, -1
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	fr := ts.getFrame()
	if fr.StackTop < 0 {
		return nil, -1
	}
	w := fr.Child(fr.StackTop).(Widget)
	return w, fr.StackTop
}

// NewTab adds a new tab with the given label and returns the resulting tab frame
// and associated tab button, which can be further customized as needed.
// It is the main end-user API for creating new tabs.
func (ts *Tabs) NewTab(label string) (*Frame, *Tab) {
	fr := ts.getFrame()
	idx := len(fr.Children)
	return ts.insertTab(label, idx, nil)
}

// NewLazyTab adds a new tab with the given label whose content is made
// by the given function when the tab is first shown, and returns the
// tab frame and button as [Tabs.NewTab] does. The content of the selected
// tab is made right away. This saves the time of making and styling the
// content of tabs that are not shown, such as at the startup of an app;
// once a tab has been shown, it is the same as a tab made with [Tabs.NewTab]
// and filled with the same function.
func (ts *Tabs) NewLazyTab(label string, build func(tab *Frame)) (*Frame, *Tab) {
	fr := ts.getFrame()
	return ts.insertTab(label, len(fr.Children), build)
}

// insertTab inserts a new tab with the given label at the given index position
// within the list of tabs and returns the resulting tab frame and button.
// If build is non-nil, it makes the content of the tab when the tab is first
// updated: updates skip the content of tabs that are not selected, so that is
// when the tab is first shown.
func (ts *Tabs) insertTab(label string, idx int, build func(tab *Frame)) (*Frame, *Tab) {
	tfr := ts.getFrame()
	alreadyExists := tfr.ChildByName(label) != nil
	frame := NewFrame()
	tfr.InsertChild(frame, idx)
	frame.SetName(label)
	frame.Styler(func(s *styles.Style) {
		// tab frames must scroll independently and grow
		s.Overflow.Set(styles.OverflowAuto)
		s.Grow.Set(1, 1)
		s.Direction = styles.Column
	})
	if build != nil {
		built := false
		frame.FirstUpdater(func() {
			if !built {
				built = true
				build(frame)
			}
		})
	}
	button := ts.insertTabButtonAt(label, idx)
	if alreadyExists {
		tree.SetUniqueName(frame)  // prevent duplicate names
		button.SetName(frame.Name) // must be the same name
	}
	ts.Update()
	return frame, button
}

// insertTabButtonAt inserts just the tab button at given index, after the panel has
// already been added to the frame; assumed to be wrapped in update. Generally
// for internal use only.
func (ts *Tabs) insertTabButtonAt(label string, idx int) *Tab {
	tb := ts.getTabs()
	tab := tree.New[Tab]()
	tb.InsertChild(tab, idx)
	tab.SetName(label)
	tab.SetText(label).SetType(ts.Type).SetCloseIcon(ts.CloseIcon).SetTooltip(label)
	tab.maxChars = ts.maxChars
	tab.OnClick(func(e events.Event) {
		// (by its index, as another tab can have the same name)
		if idx := tab.IndexInParent(); idx >= 0 {
			ts.SelectTabIndex(idx)
		}
	})
	fr := ts.getFrame()
	if len(fr.Children) == 1 {
		fr.StackTop = 0
		tab.SetSelected(true)
		// } else {
		// 	frame.SetState(false, states.Displayable) // new tab is invisible until selected
	}
	return tab
}

// TabAtIndex returns content frame and tab button at given index, nil if
// index out of range (emits log message).
func (ts *Tabs) TabAtIndex(idx int) (*Frame, *Tab) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	fr := ts.getFrame()
	tb := ts.getTabs()
	sz := len(fr.Children)
	if idx < 0 || idx >= sz {
		slog.Error("Tabs: index out of range for number of tabs", "index", idx, "numTabs", sz)
		return nil, nil
	}
	tab := tb.Child(idx).(*Tab)
	frame := fr.Child(idx).(*Frame)
	return frame, tab
}

// SelectTabIndex selects the tab at the given index, returning it or nil.
// This is the final tab selection path.
func (ts *Tabs) SelectTabIndex(idx int) *Frame {
	frame, tab := ts.TabAtIndex(idx)
	if frame == nil {
		return nil
	}
	fr := ts.getFrame()
	if fr.StackTop == idx {
		return frame
	}
	ts.mu.Lock()
	ts.unselectOtherTabs(idx)
	tab.SetSelected(true)
	fr.StackTop = idx
	ts.mu.Unlock()
	fr.Update()
	frame.DeferShown()
	return frame
}

// TabByName returns the tab [Frame] with the given widget name
// (nil if not found). The widget name is the original full tab label,
// prior to any eliding.
func (ts *Tabs) TabByName(name string) *Frame {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	fr := ts.getFrame()
	frame, _ := fr.ChildByName(name).(*Frame)
	return frame
}

// tabIndexByName returns the tab index for the given tab widget name
// and -1 if it can not be found.
// The widget name is the original full tab label, prior to any eliding.
func (ts *Tabs) tabIndexByName(name string) int {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	tb := ts.getTabs()
	tab := tb.ChildByName(name)
	if tab == nil {
		return -1
	}
	return tab.AsTree().IndexInParent()
}

// SelectTabByName selects the tab by widget name, returning it.
// The widget name is the original full tab label, prior to any eliding.
func (ts *Tabs) SelectTabByName(name string) *Frame {
	idx := ts.tabIndexByName(name)
	if idx < 0 {
		return nil
	}
	ts.SelectTabIndex(idx)
	fr := ts.getFrame()
	return fr.Child(idx).(*Frame)
}

// RecycleTab returns a tab with the given name, first by looking for an existing one,
// and if not found, making a new one. It returns the frame for the tab.
func (ts *Tabs) RecycleTab(name string) *Frame {
	frame := ts.TabByName(name)
	if frame == nil {
		frame, _ = ts.NewTab(name)
	}
	ts.SelectTabByName(name)
	return frame
}

// RecycleTabWidget returns a tab with the given widget type in the tab frame,
// first by looking for an existing one with the given name, and if not found,
// making and configuring a new one. It returns the resulting widget.
func RecycleTabWidget[T tree.NodeValue](ts *Tabs, name string) *T {
	fr := ts.RecycleTab(name)
	if fr.HasChildren() {
		return any(fr.Child(0)).(*T)
	}
	w := tree.New[T](fr)
	any(w).(Widget).AsWidget().UpdateWidget()
	return w
}

// DeleteTabIndex deletes the tab at the given index, returning whether it was successful.
func (ts *Tabs) DeleteTabIndex(idx int) bool {
	frame, _ := ts.TabAtIndex(idx)
	if frame == nil {
		return false
	}

	ts.mu.Lock()
	fr := ts.getFrame()
	sz := len(fr.Children)
	tb := ts.getTabs()
	// the tab to select after the deletion, by its index after it
	nidx := -1
	cur := fr.StackTop
	switch {
	case cur == idx: // the one before it, or the next one for the first
		if idx > 0 {
			nidx = idx - 1
		} else if idx < sz-1 {
			nidx = idx
		}
	case cur > idx: // the current tab, which moves down by one
		nidx = cur - 1
	case cur >= 0: // the current tab, which stays where it is
		nidx = cur
	case sz > 1: // no current tab: one next to the deleted one
		nidx = max(idx-1, 0)
	}
	fr.DeleteChildAt(idx)
	tb.DeleteChildAt(idx)
	ts.mu.Unlock()

	if nidx >= 0 {
		ts.SelectTabIndex(nidx)
	}
	ts.NeedsLayout()
	if ts.CloseTabFunc != nil {
		ts.CloseTabFunc(idx)
	}
	return true
}

// getTabs returns the [Frame] containing the tabs (the first element within us).
// It configures the [Tabs] if necessary.
func (ts *Tabs) getTabs() *Frame {
	if ts.tabs == nil {
		ts.UpdateWidget()
	}
	return ts.tabs
}

// Frame returns the stacked [Frame] (the second element within us).
// It configures the Tabs if necessary.
func (ts *Tabs) getFrame() *Frame {
	if ts.frame == nil {
		ts.UpdateWidget()
	}
	return ts.frame
}

// unselectOtherTabs turns off all the tabs except given one
func (ts *Tabs) unselectOtherTabs(idx int) {
	sz := ts.NumTabs()
	tbs := ts.getTabs()
	for i := range sz {
		if i == idx {
			continue
		}
		tb := tbs.Child(i).(*Tab)
		if tb.StateIs(states.Selected) {
			tb.SetSelected(false)
		}
	}
}

// Tab is a tab button that contains one or more of a label, an icon,
// and a close icon. Tabs should be made using the [Tabs.NewTab] function.
type Tab struct { //core:no-new
	Frame

	// Type is the styling type of the tab. This property
	// must be set on the parent [Tabs] for it to work correctly.
	Type TabTypes

	// Text is the text for the tab. If it is blank, no text is shown.
	// Text is never shown for [NavigationRail] tabs.
	Text string

	// Icon is the icon for the tab.
	// If it is "" or [icons.None], no icon is shown.
	Icon icons.Icon

	// CloseIcon is the icon used as a close button for the tab.
	// If it is "" or [icons.None], the tab is not closeable.
	// The default value is [icons.Close].
	// Only [FunctionalTabs] can be closed; all other types of
	// tabs will not render a close button and can not be closed.
	CloseIcon icons.Icon

	// TODO(kai): replace this with general text overflow property (#778)

	// maxChars is the maximum number of characters to include in tab text.
	// It elides text that is longer than that.
	maxChars int
}

func (tb *Tab) Init() {
	tb.Frame.Init()
	tb.maxChars = 16
	tb.CloseIcon = icons.Close
	tb.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Activatable, abilities.Focusable, abilities.Hoverable)

		if !tb.IsReadOnly() {
			s.Cursor = cursors.Pointer
		}

		if tb.Type.effective(tb).isColumn() {
			s.Grow.X = 1
			s.Border.Radius = styles.BorderRadiusFull
			s.Padding.Set(units.Dp(16))
		} else {
			s.Border.Radius = styles.BorderRadiusSmall
			s.Padding.Set(units.Dp(10))
		}

		s.Gap.Zero()
		s.Align.Content = styles.Center
		s.Align.Items = styles.Center

		s.Font.Size.Dp(14)
		s.IconSize.Set(units.Em(18.0 / 14))

		if tb.StateIs(states.Selected) {
			s.Color = colors.Scheme.Select.OnContainer
		} else {
			s.Color = colors.Scheme.OnSurfaceVariant
			if tb.Type.effective(tb) == FunctionalTabs {
				s.Background = colors.Scheme.SurfaceContainer
			}
		}
	})

	tb.SendClickOnEnter()

	tb.initDrag()

	tb.Maker(func(p *tree.Plan) {
		if tb.maxChars > 0 { // TODO: find a better time to do this?
			tb.Text = elide.Middle(tb.Text, tb.maxChars)
		}

		if tb.Icon.IsSet() {
			tree.AddAt(p, "icon", func(w *Icon) {
				w.Updater(func() {
					w.SetIcon(tb.Icon)
				})
			})
			if tb.Text != "" {
				tree.AddAt(p, "space", func(w *Space) {})
			}
		}
		if tb.Text != "" {
			tree.AddAt(p, "text", func(w *Text) {
				w.Styler(func(s *styles.Style) {
					s.SetNonSelectable()
					s.SetTextWrap(false)
					s.FillMargin = false
					s.Font.Size = tb.Styles.Font.Size // Directly inherit to override the [Text.Type]-based default
				})
				w.Updater(func() {
					if tb.Type.effective(tb) == FunctionalTabs {
						w.SetType(TextBodyMedium)
					} else {
						w.SetType(TextLabelLarge)
					}
					w.SetText(tb.Text)
				})
			})
		}
		if tb.Type.effective(tb) == FunctionalTabs && tb.CloseIcon.IsSet() {
			tree.AddAt(p, "close-space", func(w *Space) {})
			tree.AddAt(p, "close", func(w *Button) {
				w.SetType(ButtonAction)
				w.Styler(func(s *styles.Style) {
					s.Padding.Zero()
					s.Border.Radius = styles.BorderRadiusFull
				})
				w.OnClick(func(e events.Event) {
					ts := tb.tabs()
					idx := ts.tabIndexByName(tb.Name)
					// if OnlyCloseActiveTab is on, only process delete when already selected
					if AppearanceSettings.OnlyCloseActiveTab && !tb.StateIs(states.Selected) {
						ts.SelectTabIndex(idx)
					} else {
						ts.DeleteTabIndex(idx)
					}
				})
				w.Updater(func() {
					w.SetIcon(tb.CloseIcon)
				})
			})
		}
	})
}

// tabs returns the parent [Tabs] of this [Tab].
func (tb *Tab) tabs() *Tabs {
	if tbr, ok := tb.Parent.AsTree().Parent.(Tabber); ok {
		return tbr.AsCoreTabs()
	}
	return nil
}

func (tb *Tab) Label() string {
	if tb.Text != "" {
		return tb.Text
	}
	return tb.Name
}

// TabKeys gives the given key event to the tabs that the given widget is
// in, innermost first, for the keys for the next and previous tabs
// ([keymap.NextTab] and [keymap.PrevTab]), marking it as handled if they
// select a tab. It is for widgets that would otherwise handle these keys
// (as editors, for selecting), but leave them to the tabs, as terminals
// do at their command line.
func TabKeys(w Widget, e events.Event) {
	for ts := tree.ParentByType[*Tabs](w); ts != nil && !e.IsHandled(); ts = tree.ParentByType[*Tabs](ts) {
		ts.handleTabKeys(e)
	}
}

// handleTabKeys selects the next or previous tab, after the last one the
// first, for the keys for them ([keymap.NextTab] and [keymap.PrevTab]), and
// focuses it (see [Tabs.focusTab]). With only one tab, the key is left for
// any tabs that these are in.
func (ts *Tabs) handleTabKeys(e events.Event) {
	delta := 0
	switch keymap.OfFallback(e.KeyChord()) {
	case keymap.NextTab:
		delta = 1
	case keymap.PrevTab:
		delta = -1
	default:
		return
	}
	if ts.NumTabs() < 2 {
		return
	}
	e.SetHandled()
	ts.SelectTabDelta(delta)
}

// SelectTabDelta selects the tab the given number of tabs after the
// current one (before it if negative), cycling around, and focuses it
// (see [Tabs.focusTab]), as the keys for the next and previous tabs do
// ([keymap.NextTab] and [keymap.PrevTab]).
func (ts *Tabs) SelectTabDelta(delta int) {
	n := ts.NumTabs()
	if n == 0 {
		return
	}
	cur, idx := ts.CurrentTab()
	if fr, ok := cur.(*Frame); ok {
		if em := ts.Events(); em != nil && !tree.IsNil(em.focus) && isParentOf(fr, em.focus) {
			if ts.lastFocus == nil {
				ts.lastFocus = map[*Frame]Widget{}
			}
			ts.lastFocus[fr] = em.focus
		}
	}
	fr := ts.SelectTabIndex(((idx+delta)%n + n) % n)
	if em := ts.Events(); em != nil {
		em.setFocusQuiet(ts.This.(Widget)) // (not in the hidden tab)
	}
	ts.Defer(func() { ts.focusTab(fr) }) // (once it is shown)
}

// focusTab focuses the given selected frame of a tab, once it is shown,
// if the tabs still have the focus, which they get quietly when it is
// selected: the widget that last had the focus in it (see
// [Tabs.lastFocus]), or else its first focusable widget that is shown, or
// else the tabs keep it, so that the keys for the tabs keep working.
func (ts *Tabs) focusTab(fr *Frame) {
	em := ts.Events()
	if fr == nil || em == nil || em.focus != ts.This.(Widget) {
		return // (focused elsewhere since)
	}
	if w := ts.lastFocus[fr]; w != nil && w.AsTree().This != nil && isParentOf(fr, w) {
		w.AsWidget().SetFocus()
		return
	}
	var foc Widget
	fr.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if foc != nil || !cwb.IsDisplayable() {
			return tree.Break
		}
		if cwb.AbilityIs(abilities.Focusable) && !cwb.IsDisabled() {
			foc = cw
			return tree.Break
		}
		return tree.Continue
	})
	if foc != nil {
		foc.AsWidget().SetFocus()
	}
}

// tabMimeType is the MIME type of the data of a tab that is dragged out of
// its window by the operating system (see [Tab.osDragData]), which other
// apps ignore, and which a window of this app drops into its tabs.
const tabMimeType = "application/x-cogentcore-tab"

// MoveTabIndex moves the tab at the given index to the given index (the
// one that it then has), returning whether it was successful. The
// selected tab stays selected.
func (ts *Tabs) MoveTabIndex(from, to int) bool {
	ts.mu.Lock()
	fr := ts.getFrame()
	tb := ts.getTabs()
	n := len(fr.Children)
	if from < 0 || from >= n || to < 0 || to >= n {
		ts.mu.Unlock()
		slog.Error("Tabs: index out of range for number of tabs", "from", from, "to", to, "numTabs", n)
		return false
	}
	if from == to {
		ts.mu.Unlock()
		return true
	}
	moveChild(fr, from, to)
	moveChild(tb, from, to)
	switch top := fr.StackTop; {
	case top == from:
		fr.StackTop = to
	case from < top && to >= top:
		fr.StackTop--
	case from > top && to <= top:
		fr.StackTop++
	}
	ts.mu.Unlock()
	ts.NeedsLayout()
	if ts.MoveTabFunc != nil {
		ts.MoveTabFunc(from, ts, to)
	}
	return true
}

// moveChild moves the child of the given node at the given index to the
// other given index, without deleting it.
func moveChild(n tree.Node, from, to int) {
	nb := n.AsTree()
	k := nb.Children[from]
	nb.Children = slices.Delete(nb.Children, from, from+1)
	nb.Children = slices.Insert(nb.Children, to, k)
}

// MoveTabTo moves the tab at the given index (its content and its button)
// into the given other tabs, at the given index there, where it is
// selected, returning the index that it has there, or -1 if it was not
// moved. The tab next to it is selected in these tabs, as when it is
// deleted, but it is not closed: [Tabs.CloseTabFunc] is not called, and
// [Tabs.MoveTabFunc] of these tabs and [Tabs.MoveInFunc] of the other
// tabs are. The tabs must be in the same window (or one not yet shown).
func (ts *Tabs) MoveTabTo(idx int, other *Tabs, at int) int {
	if other == ts || idx < 0 || idx >= ts.NumTabs() {
		return -1
	}
	at = min(max(at, 0), other.NumTabs())
	return other.attachTab(ts.detachTab(idx, other, at), at)
}

// detachedTab is a tab that has been removed from its tabs, to be added to
// other tabs (see [Tabs.detachTab]).
type detachedTab struct {
	frame                *Frame
	label, text, tooltip string
	icon                 icons.Icon

	// directRenders are the widgets in the frame that render directly to
	// the window, which go to the scene of the other tabs.
	directRenders []Widget
}

// detachTab removes the tab at the given index, which moves to the given
// index in the given other tabs, keeping its content for them, selects the
// tab next to it, as when it is deleted, and calls [Tabs.MoveTabFunc].
func (ts *Tabs) detachTab(idx int, other *Tabs, at int) *detachedTab {
	frame, tab := ts.TabAtIndex(idx)
	if frame == nil {
		return nil
	}
	dt := &detachedTab{frame: frame, label: tab.Name, text: tab.Text, tooltip: tab.Tooltip, icon: tab.Icon}
	if f := ts.Scene.Events.focus; f != nil && (tree.Node(f) == frame || isParentOf(frame, f)) {
		ts.Scene.Events.focusClear() // (not to send events to it here)
	}
	dt.directRenders = ts.Scene.takeDirectRenders(frame, other.Scene)
	ts.mu.Lock()
	fr := ts.getFrame()
	nidx := -1
	if len(fr.Children) > 1 {
		switch {
		case fr.StackTop == idx:
			nidx = max(idx-1, 0)
		case fr.StackTop > idx:
			nidx = fr.StackTop - 1
		default:
			nidx = fr.StackTop
		}
	}
	ts.getTabs().DeleteChildAt(idx)
	fr.Children = slices.Delete(fr.Children, idx, idx+1)
	fr.StackTop = -1 // (selected again below)
	ts.mu.Unlock()
	if nidx >= 0 {
		ts.SelectTabIndex(nidx)
	}
	ts.NeedsLayout()
	if ts.MoveTabFunc != nil {
		ts.MoveTabFunc(idx, other, at)
	}
	return dt
}

// attachTab adds the given detached tab at the given index, where it is
// selected, calls [Tabs.MoveInFunc], and returns the index.
func (ts *Tabs) attachTab(dt *detachedTab, at int) int {
	if dt == nil {
		return -1
	}
	ts.mu.Lock()
	fr := ts.getFrame()
	at = min(max(at, 0), len(fr.Children))
	// its name is unique in these tabs, whose tabs are found by name
	label := dt.label
	for n := 2; fr.ChildByName(label) != nil; n++ {
		label = fmt.Sprintf("%s-%d", dt.label, n)
	}
	dt.label = label
	dt.frame.SetName(label)
	fr.AddChild(dt.frame) // (in the scene of these tabs)
	for _, w := range dt.directRenders {
		ts.Scene.AddDirectRender(w)
	}
	moveChild(fr, len(fr.Children)-1, at)
	nt := ts.insertTabButtonAt(dt.label, at)
	if dt.text != "" { // (as shown, which may have changed from its label)
		nt.SetText(dt.text)
	}
	nt.SetIcon(dt.icon)
	nt.SetTooltip(dt.tooltip)
	if len(fr.Children) > 1 && fr.StackTop >= at {
		fr.StackTop++ // (it is after the new tab)
	}
	ts.mu.Unlock()
	ts.SelectTabIndex(at)
	ts.Update()
	if ts.MoveInFunc != nil {
		ts.MoveInFunc(at)
	}
	return at
}

// transferTab moves the tab of the given button of the given tabs to the
// given index in the other given tabs, which may be in another window,
// from the event loop of the given widget. Each window only has its own
// lock, so the tab is removed in the event loop of the window of its tabs,
// and then added in that of the other tabs (see [WidgetBase.runInWindow]).
// A window whose last tab is dragged into another window is closed.
func transferTab(from *WidgetBase, src *Tabs, tab *Tab, dst *Tabs, at int) {
	src.runInWindow(from, func() {
		idx := tab.IndexInParent()
		if idx < 0 || tab.tabs() != src {
			return
		}
		srw, drw := src.Scene.RenderWindow(), dst.Scene.RenderWindow()
		if srw == drw {
			src.MoveTabTo(idx, dst, at)
			return
		}
		dt := src.detachTab(idx, dst, at)
		dst.runInWindow(src.AsWidget(), func() { dst.attachTab(dt, at) })
		if src.NumTabs() == 0 && src.DragToWindow != nil {
			src.Scene.Close()
		}
	})
}

// isParentOf returns whether the given node is in the given parent node.
func isParentOf(parent tree.Node, n tree.Node) bool {
	for p := n.AsTree().Parent; p != nil; p = p.AsTree().Parent {
		if p == parent {
			return true
		}
	}
	return false
}

// tabDrag is the data of the drag of a tab.
type tabDrag struct {
	// tabs are the tabs of the dragged tab.
	tabs *Tabs

	// tab is the button of the dragged tab.
	tab *Tab
}

// dropAt moves the dragged tab to the given index in the given tabs, into
// which it was dropped: in its own tabs, it moves there (the index that it
// then has), and from other tabs, it is inserted there, also from those
// of another window, as a drag of the operating system.
func (td *tabDrag) dropAt(ts *Tabs, at int) {
	if td.tabs == ts {
		if from := td.tab.IndexInParent(); from >= 0 {
			ts.MoveTabIndex(from, min(at, ts.NumTabs()-1))
		}
		return
	}
	if ts.Type.effective(ts) == FunctionalTabs {
		transferTab(ts.AsWidget(), td.tabs, td.tab, ts, at)
	}
}

// dropIndex returns the index in the tabs at which a tab dropped at the
// given position in the window goes: before the first tab whose middle it
// is before, in the row of tabs that it is in, or that is in a later row
// (as the tabs wrap), or at the end.
func (ts *Tabs) dropIndex(pos image.Point) int {
	n := ts.NumTabs()
	tb := ts.getTabs()
	for i := range n {
		bb := AsWidget(tb.Child(i)).Geom.TotalBBox
		if pos.Y < bb.Min.Y || pos.Y < bb.Max.Y && pos.X < (bb.Min.X+bb.Max.X)/2 {
			return i
		}
	}
	return n
}

// initStripDrop makes the given list of tabs a target of drops of tabs,
// for [FunctionalTabs]: one dropped between tabs goes there, and one
// dropped after them goes to the end (see [Tabs.dropIndex]).
func (ts *Tabs) initStripDrop(w *Frame) {
	w.On(events.DragEnter, func(e events.Event) { e.SetHandled() })
	w.On(events.DragLeave, func(e events.Event) { e.SetHandled() })
	w.On(events.Drop, func(e events.Event) {
		td, ok := e.(*events.DragDrop).Data.(*tabDrag)
		if !ok {
			return
		}
		e.SetHandled()
		td.dropAt(ts, ts.dropIndex(e.Pos()))
	})
	w.FinalStyler(func(s *styles.Style) {
		s.SetAbilities(ts.Type.effective(ts) == FunctionalTabs, abilities.Droppable)
	})
}

// initDrag makes the tab draggable, and a target of drops of tabs, for
// [FunctionalTabs].
func (tb *Tab) initDrag() {
	tb.FinalStyler(func(s *styles.Style) {
		s.SetAbilities(tb.Type.effective(tb) == FunctionalTabs, abilities.Draggable, abilities.Droppable)
	})
	tb.On(events.DragStart, func(e events.Event) {
		ts := tb.tabs()
		if ts == nil || !tb.AbilityIs(abilities.Draggable) {
			return
		}
		e.SetHandled()
		tb.Scene.Events.DragStart(tb.This.(Widget), &tabDrag{tabs: ts, tab: tb}, e)
	})
	tb.On(events.DragEnter, func(e events.Event) {
		if draggingTab(tb.Scene) {
			tb.SetState(true, states.DragHovered)
			tb.NeedsRender()
			e.SetHandled()
		}
	})
	tb.On(events.DragLeave, func(e events.Event) {
		tb.SetState(false, states.DragHovered)
		tb.NeedsRender()
		e.SetHandled()
	})
	tb.On(events.Drop, func(e events.Event) {
		td, ok := e.(*events.DragDrop).Data.(*tabDrag)
		ts := tb.tabs()
		if !ok || ts == nil {
			return
		}
		e.SetHandled()
		td.dropAt(ts, tb.IndexInParent())
	})
}

// draggingTab returns whether a tab is being dragged over the given scene:
// within its window, or from another window of the app, by the operating
// system.
func draggingTab(sc *Scene) bool {
	if _, ok := sc.Events.dragData.(*tabDrag); ok {
		return true
	}
	osDrag.Lock()
	defer osDrag.Unlock()
	_, ok := osDrag.data.(*tabDrag)
	return ok
}

// DragMovesDefault returns that a drag of a tab moves it (see [DragMover]).
func (tb *Tab) DragMovesDefault() bool { return true }

// osDragData returns the data of a drag of a tab of tabs with
// [Tabs.DragToWindow] that leaves its window, which the operating system
// then drags (see [osDragger]), to be dropped into the tabs of another
// window of the app, or into a new window where nothing accepts it (see
// [Tab.droppedNowhere]), and nil for other tabs.
func (tb *Tab) osDragData() mimedata.Mimes {
	ts := tb.tabs()
	if ts == nil || ts.DragToWindow == nil || ts.Type.effective(ts) != FunctionalTabs {
		return nil
	}
	return mimedata.Mimes{{Type: tabMimeType, Data: []byte(tb.Name)}}
}

// droppedNowhere moves the tab into a new window when it was dragged out of
// its window by the operating system and dropped where nothing accepted it
// (as onto the desktop), at the given position on the screen, with its tab
// under the drop, as in web browsers (see [osDropper]). The window of a last
// tab moves there instead.
func (tb *Tab) droppedNowhere(e events.Event, screen image.Point) {
	ts := tb.tabs()
	if ts == nil || ts.DragToWindow == nil {
		return
	}
	src := ts.Scene.RenderWindow()
	idx := tb.IndexInParent()
	if src == nil || src.SystemWindow == nil || idx < 0 {
		return
	}
	dpr := screenPixelRatio(src.SystemWindow)
	if ts.NumTabs() == 1 {
		// the place of the press in the window goes to the drop
		src.SystemWindow.SetPos(screen.Sub(scalePoint(e.StartPos(), 1/dpr)), nil)
		return
	}
	// the place of the press in the tab, which goes to the drop, as in the
	// new window (initialized as this one) the tabs start where they do here
	in := e.StartPos().Sub(tb.Geom.TotalBBox.Min)
	start := ts.getTabs().Geom.TotalBBox.Min
	// (moved into the new tabs before their window runs)
	// (titled as the tab is shown, not by its name, which is unique, as
	// "New tab-4" for a tab of a web browser that was new)
	title := tb.Text
	if title == "" {
		title = tb.Name
	}
	bd := NewBody(title)
	nt := ts.DragToWindow(bd)
	if nt == nil {
		return
	}
	if nt.DragToWindow == nil { // (so that it closes when its tab is dragged away)
		nt.DragToWindow = ts.DragToWindow
	}
	if ts.MoveTabTo(idx, nt, nt.NumTabs()) < 0 {
		return
	}
	bd.NewWindow().Run()
	if win := bd.Scene.RenderWindow(); win != nil && win.SystemWindow != nil {
		// of the size of the window of the tabs, as in web browsers
		pos := screen.Sub(scalePoint(start.Add(in), 1/dpr))
		win.SystemWindow.SetGeometry(false, pos, src.SystemWindow.Size(), nil)
		win.SystemWindow.Raise()
	}
}

// dropInScene moves the dragged tab, dropped by the operating system where
// nothing in the given scene took it (as onto the content of a page), into
// the first tabs of the scene with [Tabs.DragToWindow], at their end, if
// it is in another window, as in web browsers.
func (td *tabDrag) dropInScene(sc *Scene) {
	if td.tabs.Scene.RenderWindow() == sc.RenderWindow() {
		return // (back in its own window)
	}
	var dst *Tabs
	for cw := range sc.AllWidgets() {
		tbr, ok := cw.(Tabber) // (also a type that embeds Tabs)
		if !ok {
			continue
		}
		if ts := tbr.AsCoreTabs(); ts.DragToWindow != nil && ts.Type.effective(ts) == FunctionalTabs {
			dst = ts
			break
		}
	}
	if dst != nil {
		td.dropAt(dst, dst.NumTabs())
	}
}

// Pages is a frame that can easily swap its content between that of
// different possible pages.
type Pages struct {
	Frame

	// Page is the currently open page.
	Page string

	// Pages is a map of page names to functions that configure a page.
	Pages map[string]func(pg *Pages) `set:"-"`

	// page is the currently rendered page.
	page string
}

func (pg *Pages) Init() {
	pg.Frame.Init()
	pg.Pages = map[string]func(pg *Pages){}
	pg.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
	})
	pg.Updater(func() {
		if len(pg.Pages) == 0 {
			return
		}
		if pg.page == pg.Page {
			return
		}
		pg.DeleteChildren()
		fun, ok := pg.Pages[pg.Page]
		if !ok {
			ErrorSnackbar(pg, fmt.Errorf("page %q not found", pg.Page))
			return
		}
		pg.page = pg.Page
		fun(pg)
		pg.DeferShown()
	})
}

// AddPage adds a page with the given name and configuration function.
// If [Pages.Page] is currently unset, it will be set to the given name.
func (pg *Pages) AddPage(name string, f func(pg *Pages)) {
	pg.Pages[name] = f
	if pg.Page == "" {
		pg.Page = name
	}
}

// Open sets the current page to the given name and updates the display.
// In comparison, [Pages.SetPage] does not update the display and should typically
// only be called at the start.
func (pg *Pages) Open(name string) *Pages {
	pg.SetPage(name)
	pg.Update()
	return pg
}

// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"slices"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/system"
)

// BarFuncs are functions for creating control bars,
// attached to different sides of a [Scene]. Functions
// are called in forward order so first added are called first.
type BarFuncs []func(bar *Frame)

// Add adds the given function for configuring a control bar
func (bf *BarFuncs) Add(fun func(bar *Frame)) *BarFuncs {
	*bf = append(*bf, fun)
	return bf
}

// call calls all the functions for configuring given widget
func (bf *BarFuncs) call(bar *Frame) {
	for _, fun := range *bf {
		fun(bar)
	}
}

// isEmpty returns true if there are no functions added
func (bf *BarFuncs) isEmpty() bool {
	return len(*bf) == 0
}

// makeSceneBars configures the side control bars, for main scenes.
func (sc *Scene) makeSceneBars() {
	sc.addDefaultBars()
	if !sc.Bars.Top.isEmpty() {
		head := NewFrame(sc)
		head.SetName("top-bar")
		head.Styler(func(s *styles.Style) {
			s.Align.Items = styles.Center
			s.Grow.Set(1, 0)
			// the top bar of a window moves it, as a title bar
			s.SetAbilities(sc.hasOwnWindow(), abilities.WindowDrag)
		})
		sc.Bars.Top.call(head)
	}
	if !sc.Bars.Left.isEmpty() || !sc.Bars.Right.isEmpty() {
		mid := NewFrame(sc)
		mid.SetName("body-area")
		if !sc.Bars.Left.isEmpty() {
			left := NewFrame(mid)
			left.SetName("left-bar")
			left.Styler(func(s *styles.Style) {
				s.Direction = styles.Column
				s.Align.Items = styles.Center
				s.Grow.Set(0, 1)
			})
			sc.Bars.Left.call(left)
		}
		if sc.Body != nil {
			mid.AddChild(sc.Body)
		}
		if !sc.Bars.Right.isEmpty() {
			right := NewFrame(mid)
			right.SetName("right-bar")
			right.Styler(func(s *styles.Style) {
				s.Direction = styles.Column
				s.Align.Items = styles.Center
				s.Grow.Set(0, 1)
			})
			sc.Bars.Right.call(right)
		}
	} else {
		if sc.Body != nil {
			sc.AddChild(sc.Body)
		}
	}
	if !sc.Bars.Bottom.isEmpty() {
		foot := NewFrame(sc)
		foot.SetName("bottom-bar")
		foot.Styler(func(s *styles.Style) {
			s.Justify.Content = styles.End
			s.Align.Items = styles.Center
			s.Grow.Set(1, 0)
		})
		sc.Bars.Bottom.call(foot)
	}
}

// hasOwnWindow returns whether the scene is that of a stage with its own
// window, on a platform whose windows can be moved by the user (desktop),
// so that its top bar moves the window, as a title bar.
func (sc *Scene) hasOwnWindow() bool {
	st := sc.Stage
	return st != nil && st.NewWindow && movablePlatforms[TheApp.Platform()]
}

func (sc *Scene) addDefaultBars() {
	st := sc.Stage
	if st.Borderless && sc.hasOwnWindow() {
		if TheApp.Platform() == system.MacOS {
			sc.Bars.Top = slices.Insert(sc.Bars.Top, 0, sc.makeWindowButtons)
		} else {
			sc.Bars.Top.Add(sc.makeWindowButtons)
		}
	}
	addBack := st.hasBackButton(st.Mains == nil || st.Mains.stack.Len() != 0)
	if addBack || st.DisplayTitle {
		sc.Bars.Top = slices.Insert(sc.Bars.Top, 0, func(bar *Frame) {
			if addBack {
				back := NewButton(bar).SetIcon(icons.ArrowBack).SetKey(keymap.HistPrev)
				back.SetType(ButtonAction).SetTooltip("Back")
				back.OnClick(func(e events.Event) {
					sc.Close()
				})
			}
			if st.DisplayTitle {
				title := NewText(bar).SetType(TextHeadlineSmall)
				title.Updater(func() {
					title.SetText(sc.Body.Title)
				})
			}
		})
	}
}

// makeWindowButtons makes the buttons to close, minimize, and maximize
// the window of a [Stage.Borderless] stage in its top bar, as on a title
// bar: on the left on macOS, and on the right elsewhere, in the order of
// the platform. They are not shown if the window has decorations after
// all (as on Wayland).
func (sc *Scene) makeWindowButtons(bar *Frame) {
	fr := NewFrame(bar)
	fr.SetName("window-buttons")
	fr.Styler(func(s *styles.Style) {
		s.Gap.Zero()
		s.Align.Items = styles.Center
		if rw := sc.RenderWindow(); rw != nil && !rw.SystemWindow.Is(system.Borderless) {
			s.Display = styles.DisplayNone
		}
	})
	button := func(icon icons.Icon, tooltip string, fun func()) {
		bt := NewButton(fr).SetIcon(icon).SetType(ButtonAction).SetTooltip(tooltip)
		bt.OnClick(func(e events.Event) { fun() })
	}
	closeButton := func() {
		button(icons.Close, "Close", func() {
			if rw := sc.RenderWindow(); rw != nil {
				rw.closeReq() // as the close button of the window manager
			}
		})
	}
	mac := TheApp.Platform() == system.MacOS
	if mac {
		closeButton()
	}
	button(icons.Minimize, "Minimize", sc.Minimize)
	button(icons.CropSquare, "Maximize or restore", func() {
		sc.SetMaximized(!sc.IsMaximized())
	})
	if !mac {
		closeButton()
	}
}

////////  Scene wrappers

// AddTopBar adds the given function for configuring a control bar
// at the top of the window
func (bd *Body) AddTopBar(fun func(bar *Frame)) {
	bd.Scene.Bars.Top.Add(fun)
}

// AddLeftBar adds the given function for configuring a control bar
// on the left of the window
func (bd *Body) AddLeftBar(fun func(bar *Frame)) {
	bd.Scene.Bars.Left.Add(fun)
}

// AddRightBar adds the given function for configuring a control bar
// on the right of the window
func (bd *Body) AddRightBar(fun func(bar *Frame)) {
	bd.Scene.Bars.Right.Add(fun)
}

// AddBottomBar adds the given function for configuring a control bar
// at the bottom of the window
func (bd *Body) AddBottomBar(fun func(bar *Frame)) {
	bd.Scene.Bars.Bottom.Add(fun)
}

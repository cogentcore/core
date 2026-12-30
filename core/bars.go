// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image/color"
	"slices"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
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
	titleBar := st.Borderless && sc.hasOwnWindow() // the top bar is one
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
				if titleBar {
					title.SetType(TextTitleMedium)
					title.Styler(func(s *styles.Style) {
						s.SetTextWrap(false)
						s.Margin.SetHorizontal(units.Dp(8))
						// leaves room for the toolbar
						s.Max.X.Em(24)
						s.Text.Ellipsis = true
					})
				}
				title.Updater(func() {
					title.SetText(translateTitle(sc.Body.Title))
				})
			}
		})
	}
	if titleBar { // after the above, so that they are at the edge
		if isMacWindowButtons() {
			sc.Bars.Top = slices.Insert(sc.Bars.Top, 0, sc.makeWindowButtons)
		} else {
			sc.Bars.Top.Add(sc.makeWindowButtons)
		}
	}
}

// macWindowButtons makes the window buttons as on macOS on all platforms,
// for tests.
var macWindowButtons bool

// isMacWindowButtons returns whether to make the window buttons as on macOS.
func isMacWindowButtons() bool {
	return macWindowButtons || TheApp.Platform() == system.MacOS
}

// makeWindowButtons makes the buttons to close, minimize, and maximize
// the window of a [Stage.Borderless] stage in its top bar, as on a title
// bar: on the left on macOS, and on the right elsewhere, in the order of
// the platform. They are not shown if the window has decorations after
// all.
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
	mac := isMacWindowButtons()
	// screenPoints returns the given size in the points of the screen
	// (independent of the Zoom setting), in dots.
	screenPoints := func(pt float32) units.Value {
		dpr := float32(1)
		if rw := sc.RenderWindow(); rw != nil {
			dpr = rw.SystemWindow.Screen().DevicePixelRatio
		}
		return units.Dot(pt * dpr)
	}
	hovered := false // whether the mouse is over the buttons
	if mac {
		// colored circles, whose icons show when the mouse is over any of them
		fr.Styler(func(s *styles.Style) {
			s.SetAbilities(true, abilities.Hoverable)
			// in the points of the screen, as the native buttons, which do
			// not change with the Zoom or Spacing settings
			s.FixedSpacing = true
			s.Gap.Set(screenPoints(9))
			s.Padding.Set(units.Zero(), screenPoints(6), units.Zero(), screenPoints(3))
		})
		// (the Hovered state is set after these handlers run)
		fr.On(events.MouseEnter, func(e events.Event) { hovered = true; fr.Restyle() })
		fr.On(events.MouseLeave, func(e events.Event) { hovered = false; fr.Restyle() })
	}
	macColors := map[icons.Icon]color.RGBA{
		icons.Close:      {0xff, 0x5f, 0x57, 0xff},
		icons.Minimize:   {0xfe, 0xbc, 0x2e, 0xff},
		icons.CropSquare: {0x28, 0xc8, 0x40, 0xff},
	}
	button := func(icon icons.Icon, tooltip string, fun func()) {
		bt := NewButton(fr).SetIcon(icon).SetType(ButtonAction)
		bt.SetTooltip(tooltip)
		bt.OnClick(func(e events.Event) { fun() })
		if !mac {
			return
		}
		switch icon { // as the buttons of macOS
		case icons.Minimize:
			bt.SetIcon(icons.Remove)
		case icons.CropSquare:
			bt.SetIcon(icons.Add)
		}
		bt.Styler(func(s *styles.Style) {
			s.SetAbilities(false, abilities.Focusable)
			s.Min.Set(screenPoints(14))
			s.Max.Set(screenPoints(14))
			s.Padding.Zero()
			s.Margin.Zero()
			s.Border.Radius = styles.BorderRadiusFull
			s.Border.Width.Zero()
			s.MaxBorder.Width.Zero()
			s.StateLayer = 0
			s.IconSize.Set(screenPoints(11))
			s.Background = colors.Uniform(macColors[icon])
			s.Color = colors.Uniform(color.RGBA{})
			if hovered {
				s.Color = colors.Uniform(color.RGBA{0, 0, 0, 0x99})
			}
		})
	}
	closeButton := func() {
		button(icons.Close, "Close", func() {
			if rw := sc.RenderWindow(); rw != nil {
				rw.closeReq() // as the close button of the window manager
			}
		})
	}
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

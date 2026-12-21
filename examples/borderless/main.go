// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command borderless shows a window without the decorations of the window
// manager, with a custom title bar that moves it, and edges that resize it.
package main

import (
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
)

func main() {
	b := core.NewBody("Borderless")
	b.Styler(func(s *styles.Style) {
		s.Padding.Zero()
		s.Gap.Zero()
	})

	// the title bar moves the window when it is dragged, and maximizes
	// it when it is double clicked
	bar := core.NewFrame(b)
	bar.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.WindowDrag)
		s.Grow.Set(1, 0)
		s.Align.Items = styles.Center
		s.Padding.Set(units.Dp(4), units.Dp(8))
		s.Background = colors.Scheme.SurfaceContainerHigh
	})
	core.NewText(bar).SetType(core.TextTitleMedium).SetText("Borderless window")
	core.NewStretch(bar)
	core.NewButton(bar).SetIcon(icons.Minimize).SetType(core.ButtonAction).
		SetTooltip("Minimize").OnClick(func(e events.Event) {
		b.Scene.Minimize()
	})
	core.NewButton(bar).SetIcon(icons.Fullscreen).SetType(core.ButtonAction).
		SetTooltip("Maximize or restore").OnClick(func(e events.Event) {
		b.Scene.SetMaximized(!b.Scene.IsMaximized())
	})
	core.NewButton(bar).SetIcon(icons.Close).SetType(core.ButtonAction).
		SetTooltip("Close").OnClick(func(e events.Event) {
		b.Scene.Close()
	})

	content := core.NewFrame(b)
	content.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
		s.Padding.Set(units.Dp(16))
	})
	core.NewText(content).SetText("Drag the title bar to move the window, and its edges to resize it.")
	core.NewTextField(content).SetPlaceholder("Type here")

	b.NewWindow().SetBorderless(true).RunMain()
}

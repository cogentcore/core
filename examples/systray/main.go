// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command systray shows an app that is used from its icon in the system
// tray, with a menu that shows and hides its window, which stays open
// when it is closed.
package main

import (
	"fmt"
	"image"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/core/systray"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/system"
)

func main() {
	b := core.NewBody("Systray")
	count := 0
	text := core.NewText(b).SetText("Use the icon in the system tray to show and hide this window.")
	core.NewButton(b).SetText("Hide").OnClick(func(e events.Event) {
		b.Scene.Hide()
	})

	inTaskbar := true
	tray := systray.NewTray().SetIcon(icons.Notifications).SetTooltip("Systray example")
	tray.SetMenu(func(m *core.Scene) {
		core.NewButton(m).SetText("Show window").OnClick(func(e events.Event) {
			b.Scene.Show()
		})
		core.NewButton(m).SetText("Hide window").OnClick(func(e events.Event) {
			b.Scene.Hide()
		})
		core.NewSeparator(m)
		core.NewButton(m).SetText("Count").SetTooltip("Adds one to the count in the window").
			OnClick(func(e events.Event) {
				b.AsyncLock()
				count++
				text.SetText(fmt.Sprintf("Count: %d (at %s)", count, time.Now().Format(time.TimeOnly))).Update()
				b.AsyncUnlock()
			})
		tb := core.NewButton(m).SetText("Show in taskbar")
		tb.Styler(func(s *styles.Style) {
			s.SetAbilities(true, abilities.Checkable)
		})
		tb.SetState(inTaskbar, states.Checked)
		tb.OnClick(func(e events.Event) {
			inTaskbar = tb.StateIs(states.Checked)
			system.TheApp.SetShowInTaskbar(inTaskbar)
		})
		core.NewButton(m).SetText("More").SetMenu(func(m *core.Scene, pos image.Point) {
			core.NewButton(m).SetText("Raise").OnClick(func(e events.Event) {
				b.Scene.Show()
			})
		})
		core.NewSeparator(m)
		core.NewButton(m).SetText("Quit").OnClick(func(e events.Event) {
			core.TheApp.Quit()
		})
	})
	tray.Run()

	// closing the window hides it, and the app stays in the tray
	b.NewWindow().SetHideOnClose(true).RunMain()
}

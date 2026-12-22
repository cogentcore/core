// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package systray adds an icon of the app to the system tray (the
// notification area of Windows, the menu bar of macOS, and the status
// notifier area of Linux desktops), with a menu, on desktop platforms,
// using [fyne.io/systray]. Elsewhere it does nothing. It is a separate
// package so that apps that do not use it do not include it.
//
// The icon may not be visible: macOS hides the icons that do not fit in the
// menu bar, as those behind the notch of a laptop, of which a new one is
// the first; Windows puts new icons in the overflow menu of the taskbar; and
// GNOME only shows icons with the AppIndicator extension, which Ubuntu has.
// So an app should have another way to show its window.
//
// An app that is used from its icon in the tray can stay running when its
// window is closed, with [core.Stage.HideOnClose], show it again with
// [core.Scene.Show], and have no icon in the taskbar or dock, with
// [system.App.SetShowInTaskbar].
package systray

import (
	"image"

	"cogentcore.org/core/core"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
)

const (
	checkable = abilities.Checkable
	checked   = states.Checked
)

// Tray is the icon of the app in the system tray, with its menu. Make one
// with [NewTray], set its fields, and call [Tray.Run]. Call [Tray.Update]
// after changing them.
type Tray struct {

	// Icon is the icon in the tray. It defaults to [core.AppIcon]. On
	// macOS, an icon with one color, as the standard icons, is used as a
	// template image, which the menu bar colors for its light or dark
	// appearance (see [Tray.Template]). Elsewhere, it is drawn in the
	// color of the text of the system theme (light or dark), and in white
	// on GNOME, whose top bar is always dark.
	Icon icons.Icon

	// Template is whether the icon has one color, so that it is drawn in
	// the color of the system theme (on macOS, as a template image). It is
	// set by default for the icons of the icons package, and not for
	// [core.AppIcon].
	Template bool

	// Tooltip is the tooltip of the icon, which defaults to the name of
	// the app.
	Tooltip string

	// Menu makes the menu of the icon, as for [core.Button.Menu]: its
	// [core.Button]s are its items, with their text, tooltips, and
	// enabled and checked states (for checkable buttons, as made with
	// [core.Button.SetType] [core.ButtonAction] and the Checkable ability),
	// whose OnClick handlers run when they are chosen, and buttons with a
	// menu are submenus. [core.Separator]s separate the items. The menu
	// is made again by [Tray.Update].
	Menu func(m *core.Scene)

	// OnClick, if it is set, is called when the icon is clicked with the
	// primary mouse button, and the menu is shown for the secondary
	// button, instead of both, as to show the window of the app. It is not
	// supported by all Linux desktops.
	OnClick func()

	// OnClick handlers, of the items and the icon, run in their own
	// goroutine, so they must use [core.WidgetBase.AsyncLock] to change
	// widgets of windows.
}

// NewTray returns a new [Tray] for the app icon, with the app name as its
// tooltip.
func NewTray() *Tray {
	return &Tray{Icon: icons.Icon(core.AppIcon), Tooltip: core.TheApp.Name()}
}

// SetIcon sets the [Tray.Icon], with [Tray.Template] set if it is not
// [core.AppIcon].
func (t *Tray) SetIcon(icon icons.Icon) *Tray {
	t.Icon = icon
	t.Template = icon != icons.Icon(core.AppIcon)
	return t
}

// SetTooltip sets the [Tray.Tooltip].
func (t *Tray) SetTooltip(tooltip string) *Tray {
	t.Tooltip = tooltip
	return t
}

// SetMenu sets the [Tray.Menu].
func (t *Tray) SetMenu(menu func(m *core.Scene)) *Tray {
	t.Menu = menu
	return t
}

// SetOnClick sets the [Tray.OnClick] function.
func (t *Tray) SetOnClick(fun func()) *Tray {
	t.OnClick = fun
	return t
}

// item is an item of the menu of a [Tray], made from a [core.Button] or
// [core.Separator] of [Tray.Menu].
type item struct {
	text, tooltip      string
	separator          bool
	disabled           bool
	checkable, checked bool

	// button is the button whose OnClick handlers run when it is chosen.
	button *core.Button

	// items are the items of its submenu.
	items []*item
}

// menuItems returns the items of the menu made by the given function.
func menuItems(menu func(m *core.Scene)) []*item {
	if menu == nil {
		return nil
	}
	sc := core.NewScene("systray-menu")
	menu(sc)
	sc.Update()
	var its []*item
	for _, c := range sc.Children {
		switch w := c.(type) {
		case *core.Separator:
			its = append(its, &item{separator: true})
		case *core.Button:
			it := &item{text: w.Text, tooltip: w.Tooltip, button: w}
			if it.text == "" {
				it.text = w.Tooltip
			}
			it.disabled = w.IsDisabled()
			it.checkable = w.AbilityIs(checkable)
			it.checked = w.StateIs(checked)
			if w.Menu != nil {
				it.items = menuItems(func(m *core.Scene) { w.Menu(m, image.Point{}) })
			}
			its = append(its, it)
		}
	}
	return its
}

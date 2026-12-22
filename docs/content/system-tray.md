+++
Categories = ["Platforms"]
+++

On desktop platforms, an app can have an icon in the **system tray** (the notification area of Windows, the menu bar of macOS, and the status area of Linux desktops), with a menu, using the [[doc:system/systray]] package. On other platforms, it does nothing.

The menu is made as other [[menu]]s are: its [[button]]s are its items, with their text, tooltips, and enabled and checked states, and their `OnClick` handlers run when they are chosen. Buttons with a menu are submenus, and [[doc:core.Separator]]s separate the items. The icon defaults to the icon of the app, and can be any of the standard [[icons]]:

```go
tray := systray.NewTray().SetIcon(icons.Notifications)
tray.SetMenu(func(m *core.Scene) {
    core.NewButton(m).SetText("Show").OnClick(func(e events.Event) {
        b.Scene.Show()
    })
    core.NewSeparator(m)
    core.NewButton(m).SetText("Quit").OnClick(func(e events.Event) {
        core.TheApp.Quit()
    })
})
tray.Run()
```

The handlers run in their own goroutine, so they must use [[doc:core.WidgetBase.AsyncLock]] to change widgets, as in [[async]] updating. Call [[doc:system/systray.Tray.Update]] after changing the icon or what the menu makes. With [[doc:system/systray.Tray.OnClick]], a click on the icon calls a function, as to show the window of the app, and the menu is shown for the secondary mouse button.

An app that is used from its icon in the tray can keep running when its window is closed, with [[doc:core.Stage.HideOnClose]], and show it again with [[doc:core.Scene.Show]]:

```go
b.NewWindow().SetHideOnClose(true).RunMain()
```

On Linux and Windows, the close button in the top bar of the app then hides the window, but closing it from the system, as with Quit in the dock, Close window in the taskbar, or `Alt+F4`, still closes it.

It can also have no icon in the taskbar (on Windows and Linux with X11) or the dock (on macOS, where the app then has no menu bar), with [[doc:system.App.SetShowInTaskbar]]:

```go
system.TheApp.SetShowInTaskbar(false)
```

See the `examples/systray` example for an app that uses all of these. On macOS, a menu bar with many icons hides those that do not fit, as behind the camera of laptops, where new icons are added.

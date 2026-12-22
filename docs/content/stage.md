+++
Categories = ["Concepts"]
+++

A **stage** is a window, dialog, or popup in which a [[scene]] takes place. It manages the options for that, such as sizing and positioning ([[doc:core.Stage]]).

A stage is *not* a widget. The scene is the root widget, and the stage is a non-widget object that manages the scene. Metaphorically, a scene "takes place" on a stage.

In simple end-user code, you never interact with a stage, since the [[body]] provides helper methods that handle everything:

```Go
b := core.NewBody("My App")
core.NewButton(b).SetText("Click me")
b.RunMainWindow()
```

However, under the hood, [[doc:core.Body.RunMainWindow]] is making a stage. Here is the expanded code:

```Go
b := core.NewBody("My App")
core.NewButton(b).SetText("Click me")
b.NewWindow().RunMain()
```

That call to [[doc:core.Body.NewWindow]] returns a [[doc:core.Stage]], which you can customize as documented below.

## Options

There are various options that you can set on a stage. For example, this code makes a fullscreen window on the second monitor:

```go
b.NewWindow().SetScreen(1).SetFullscreen(true).RunMain()
```

That code is for the main window. For a secondary window, you would replace `RunMain()` with `Run()`.

## Borderless windows

On desktop platforms, a window with a top bar ([[doc:core.Body.AddTopBar]]) has no decorations of the window manager (no border, title bar, or buttons to close it), as its top bar is its title bar. This is [[doc:core.Stage.Borderless]], which [[doc:core.Body.NewWindow]] and [[doc:core.Body.NewWindowDialog]] (for a [[dialog]] in its own window) set if the body has a top bar at that point, so add the top bar before making the window. As such a window does not show its title, [[doc:core.Body.RunWindow]], which is for secondary windows, shows it in the top bar ([[doc:core.Stage.DisplayTitle]]).

For a window with the decorations of the window manager, turn it off:

```go
b := core.NewBody("Decorated")
b.AddTopBar(func(bar *core.Frame) {
    core.NewToolbar(bar).Maker(myToolbar)
})
b.NewWindow().SetBorderless(false).RunMain()
```

Dragging a widget with the [[doc:styles/abilities.WindowDrag]] ability moves the window, as with a title bar, and double clicking it maximizes or restores the window. The texts in it, as its title, are part of it, while buttons in it work as usual. The top bar of a window has this ability by default, in all windows, and in a borderless window, it has buttons to close, minimize, and maximize the window, on the left on macOS and on the right elsewhere. If the window is [[doc:core.Stage.Resizable]] (the default), dragging its edges resizes it. On macOS, a borderless window is a normal window whose content fills all of it, under a hidden title bar, so that it keeps the rounded corners, shadow, and native resizing and maximizing of macOS windows, and its window buttons are the colored circles of macOS. On Linux with Wayland, the compositor moves and resizes the window, as apps cannot set the positions of their windows there. The top corners of the window are rounded there, and it has a shadow, unless it is maximized or fullscreen.

A window without a top bar can be borderless too, as for a splash screen, or with any other widget as its title bar:

```go
b := core.NewBody("Borderless")
bar := core.NewFrame(b)
bar.Styler(func(s *styles.Style) {
    s.SetAbilities(true, abilities.WindowDrag)
})
core.NewText(bar).SetText("My title bar")
core.NewStretch(bar)
core.NewButton(bar).SetIcon(icons.Close).OnClick(func(e events.Event) {
    b.Scene.Close()
})
b.NewWindow().SetBorderless(true).RunMain()
```

## Methods

You can also update the geometry of a window that is already running. For example, this code moves an already running window to the second monitor with position (30, 100) and size (1000, 1000):

```go
myWidget.Scene.SetGeometry(false, image.Pt(30, 100), image.Pt(1000, 1000), 1)
```

On desktop platforms, [[doc:core.Scene.SetMaximized]] maximizes or restores a window, [[doc:core.Scene.Minimize]] minimizes it, [[doc:core.Scene.Hide]] hides it without an icon in the taskbar or dock, and [[doc:core.Scene.Show]] shows it again and raises it to the top, as for an app in the [[system tray]].

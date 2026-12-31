// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"path/filepath"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo/apps"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
)

// StyleMenuScene configures the default styles
// for the given pop-up menu frame with the given parent.
// It should be called on menu frames when they are created.
func StyleMenuScene(msc *Scene) {
	msc.Styler(func(s *styles.Style) {
		s.Grow.Set(0, 0)
		s.Padding.Set(units.Dp(2))
		s.Border.Radius = styles.BorderRadiusExtraSmall
		s.Background = colors.Scheme.SurfaceContainer
		s.BoxShadow = styles.BoxShadow2()
		s.Gap.Zero()
	})
	msc.SetOnChildAdded(func(n tree.Node) {
		if bt := AsButton(n); bt != nil {
			bt.Type = ButtonMenu
			bt.OnKeyChord(func(e events.Event) {
				kf := keymap.Of(e.KeyChord())
				switch bt.directionKey(kf) {
				case keymap.MoveRight:
					if bt.openMenu(e) {
						e.SetHandled()
					}
				case keymap.MoveLeft:
					// need to be able to use arrow keys to navigate in completer
					if msc.Stage.Type != CompleterStage {
						msc.Stage.ClosePopup()
						e.SetHandled()
					}
				}
			})
			return
		}
		if sp, ok := n.(*Separator); ok {
			sp.Styler(func(s *styles.Style) {
				s.Direction = styles.Row
			})
		}
	})
}

// newMenuScene constructs a [Scene] for displaying a menu, using the
// given menu constructor function. If no name is provided, it defaults
// to "menu".  If no menu items added, returns nil.
func newMenuScene(menu func(m *Scene, pos image.Point), pos image.Point, name ...string) *Scene {
	nm := "menu"
	if len(name) > 0 {
		nm = name[0] + "-menu"
	}
	msc := NewScene(nm)
	StyleMenuScene(msc)
	menu(msc, pos)
	if !msc.HasChildren() {
		return nil
	}

	hasSelected := false
	for cw, cwb := range msc.AllWidgets() {
		if cw == msc {
			continue
		}
		if bt := AsButton(cw); bt != nil {
			if bt.Menu == nil {
				bt.handleClickDismissMenu()
			}
		}
		if !hasSelected && cwb.StateIs(states.Selected) {
			// fmt.Println("start focus sel:", cwb)
			msc.Events.SetStartFocusQuiet(cwb)
			hasSelected = true
		}
	}
	if !hasSelected && msc.HasChildren() {
		// fmt.Println("start focus first:", msc.Child(0).(Widget))
		msc.Events.SetStartFocusQuiet(msc.Child(0).(Widget))
	}
	if menuHeader != "" {
		addMenuHeader(msc, menuHeader)
		menuHeader = ""
	}
	return msc
}

// menuHeader is the header of the next menu that [newMenuScene] makes,
// which is the tooltip of a widget whose context menu is opened by a long
// press on mobile, where the tooltip is shown as the header of the menu
// (see [WidgetBase.handleLongHoverTooltip]). It is only set while the
// context menu event is sent, on the event loop.
var menuHeader string

// addMenuHeader adds the given header text, a tooltip, at the top of the
// given menu scene, with a separator after it, which is not an item of
// the menu: it is not clickable or focused.
func addMenuHeader(msc *Scene, header string) {
	sep := NewSeparator()
	msc.InsertChild(sep, 0)
	tx := NewText().SetType(TextBodyMedium).SetText(header)
	tx.SetName("menu-header")
	tx.Styler(func(s *styles.Style) {
		s.SetTextWrap(true)
		s.Max.X.Em(20)
		s.Padding.Set(units.Dp(8), units.Dp(12))
		s.Color = colors.Scheme.OnSurfaceVariant
	})
	msc.InsertChild(tx, 0)
}

// NewMenuStage returns a new Menu stage with given scene contents,
// in connection with given widget, which provides key context
// for constructing the menu, at given RenderWindow position
// (e.g., use ContextMenuPos or WinPos method on ctx Widget).
// Make further configuration choices using Set* methods, which
// can be chained directly after the New call.
// Use Run call at the end to start the Stage running.
func NewMenuStage(sc *Scene, ctx Widget, pos image.Point) *Stage {
	if sc == nil || !sc.HasChildren() {
		return nil
	}
	st := NewPopupStage(MenuStage, sc, ctx)
	if pos != (image.Point{}) {
		st.Pos = pos
	}
	return st
}

// NewMenu returns a new menu stage based on the given menu constructor
// function, in connection with given widget, which provides key context
// for constructing the menu at given RenderWindow position
// (e.g., use ContextMenuPos or WinPos method on ctx Widget).
// Make further configuration choices using Set* methods, which
// can be chained directly after the New call.
// Use Run call at the end to start the Stage running.
func NewMenu(menu func(m *Scene, pos image.Point), ctx Widget, pos image.Point) *Stage {
	return NewMenuStage(newMenuScene(menu, pos, ctx.AsTree().Name), ctx, pos)
}

// AddContextMenu adds the given context menu to [WidgetBase.ContextMenus].
// It is the main way that code should modify a widget's context menus.
// Context menu functions are run in reverse order, and separators are
// automatically added between each context menu function. [Scene.ContextMenus]
// apply to all widgets in the scene.
func (wb *WidgetBase) AddContextMenu(menu func(m *Scene, pos image.Point)) {
	wb.ContextMenus = append(wb.ContextMenus, menu)
}

// applyContextMenus adds the [WidgetBase.ContextMenus] and [Scene.ContextMenus]
// to the given menu scene in reverse order. It also adds separators between each
// context menu function that adds any items.
func (wb *WidgetBase) applyContextMenus(m *Scene, pos image.Point) {
	do := func(cms []func(m *Scene, pos image.Point)) {
		for ri := len(cms) - 1; ri >= 0; ri-- {
			cm := cms[ri]
			n := m.NumChildren()
			if n > 0 {
				NewSeparator(m)
			}
			cm(m, pos)
			if n > 0 && m.NumChildren() == n+1 { // it has no items here
				m.DeleteChildAt(n)
			}
		}
	}
	do(wb.ContextMenus)
	if wb.This != wb.Scene {
		do(wb.Scene.ContextMenus)
	}
}

// ContextMenuPos returns the default position for the context menu
// upper left corner.  The event will be from a mouse ContextMenu
// event if non-nil: should handle both cases.
func (wb *WidgetBase) ContextMenuPos(e events.Event) image.Point {
	if e != nil && e.HasPos() {
		return e.WindowPos()
	}
	return wb.winPos(.5, .5) // center, such as for the keyboard
}

func (wb *WidgetBase) handleWidgetContextMenu() {
	wb.On(events.ContextMenu, func(e events.Event) {
		wi := wb.This.(Widget)
		wi.ShowContextMenu(e)
	})
}

func (wb *WidgetBase) ShowContextMenu(e events.Event) {
	e.SetHandled() // always
	if wb == nil || wb.This == nil {
		return
	}
	wi := wb.This.(Widget)
	nm := NewMenu(wi.AsWidget().applyContextMenus, wi, wi.ContextMenuPos(e))
	if nm == nil { // no items
		return
	}
	nm.Run()
}

// NewMenuFromStrings constructs a new menu from given list of strings,
// calling the given function with the index of the selected string.
// if string == sel, that menu item is selected initially.
func NewMenuFromStrings(strs []string, sel string, fun func(idx int)) *Scene {
	return newMenuScene(func(m *Scene, pos image.Point) {
		for i, s := range strs {
			b := NewButton(m).SetText(s)
			b.OnClick(func(e events.Event) {
				fun(i)
			})
			if s == sel {
				b.SetSelected(true)
			}
		}
	}, image.Point{})
}

var (
	// webCanInstall is whether the app can be installed on the web platform
	webCanInstall bool

	// webInstall installs the app on the web platform
	webInstall func()
)

// MenuSearcher is an interface that [Widget]s can implement
// to customize the items of the menu search chooser created
// by the default [Scene] context menu in [Scene.MenuSearchDialog].
type MenuSearcher interface {
	MenuSearch(items *[]ChooserItem)
}

// NewWindowFunc is, if set, a function that returns the body of a new window of the app, as
// for its main window, made from the window of the given scene, which it
// can take settings from, as a directory. The new window is run with the
// size of the window from which it is made, below and to the right of it,
// as in web browsers. It is called
// by the New window item at the top of the Window menu of the standard
// context menu of scenes, and by the [keymap.New] key when no widget handles
// it, on desktop platforms.
var NewWindowFunc func(from *Scene) *Body

// canNewWindow returns whether a new window of the app can be made
// (see [NewWindowFunc]).
func canNewWindow() bool {
	return NewWindowFunc != nil && !TheApp.Platform().IsMobile() && TheApp.Platform() != system.Web
}

// newWindowFrom makes and runs a new window of the app (see [NewWindowFunc])
// from the window of the given scene.
func newWindowFrom(sc *Scene) {
	bd := NewWindowFunc(sc)
	if bd == nil {
		return
	}
	bd.NewWindow().Run()
	src := sc.RenderWindow()
	win := bd.Scene.RenderWindow()
	if src == nil || src.SystemWindow == nil || win == nil || win.SystemWindow == nil {
		return
	}
	off := image.Pt(30, 30) // (in window manager units)
	win.SystemWindow.SetGeometry(false, src.SystemWindow.Position(nil).Add(off), src.SystemWindow.Size(), nil)
	win.SystemWindow.Raise()
}

// standardContextMenu adds standard context menu items for the [Scene].
func (sc *Scene) standardContextMenu(m *Scene, pos image.Point) { //types:add
	sdesc := "Search for text within all widgets in current scene."
	NewButton(m).SetText("Search").SetIcon(icons.Search).SetKey(keymap.Find).SetTooltip(sdesc).OnClick(func(e events.Event) {
		Search(sc, LastSearch, LastUseCase)
	})
	msdesc := "Search for menu buttons and other app actions"
	NewButton(m).SetText("Menu search").SetIcon(icons.Search).SetKey(keymap.Menu).SetTooltip(msdesc).OnClick(func(e events.Event) {
		sc.MenuSearchDialog("Menu search", msdesc)
	})
	if AppHelp != nil {
		NewButton(m).SetText("Help").SetIcon(icons.Help).SetTooltip(translate.Sprintf("The documentation of %s", TheApp.Name())).OnClick(func(e events.Event) {
			AppHelp(sc)
		})
	}
	NewButton(m).SetText("About").SetIcon(icons.Info).OnClick(func(e events.Event) {
		d := NewBody(TheApp.Name())
		d.Styler(func(s *styles.Style) {
			s.CenterAll()
		})
		NewText(d).SetType(TextHeadlineLarge).SetText(TheApp.Name())
		if AppIcon != "" {
			errors.Log(NewSVG(d).ReadString(AppIcon))
		}
		if AppAbout != "" {
			NewText(d).SetText(AppAbout)
		}
		NewText(d).SetText(translate.Sprintf("App version: %s", system.AppVersion))
		NewText(d).SetText(translate.Sprintf("Core version: %s", system.CoreVersion))
		d.AddOKOnly().NewDialog(sc).SetDisplayTitle(false).Run()
	})
	NewFuncButton(m).SetFunc(SettingsWindow).SetText("Settings").SetIcon(icons.Settings).SetShortcut("Command+,")
	if webCanInstall {
		icon := icons.InstallDesktop
		if TheApp.SystemPlatform().IsMobile() {
			icon = icons.InstallMobile
		}
		NewFuncButton(m).SetFunc(webInstall).SetText("Install").SetIcon(icon).SetTooltip("Install this app to your device as a Progressive Web App (PWA)")
	}
	NewButton(m).SetText("Inspect").SetIcon(icons.Edit).SetShortcut("Command+Shift+I").
		SetTooltip("Developer tools for inspecting the content of the app").
		OnClick(func(e events.Event) {
			InspectorWindow(sc)
		})

	// No window menu on mobile platforms
	if TheApp.Platform().IsMobile() && TheApp.Platform() != system.Web {
		return
	}
	NewButton(m).SetText("Window").SetMenu(func(m *Scene, pos image.Point) {
		if canNewWindow() {
			NewButton(m).SetText("New window").SetIcon(icons.NewWindow).SetKey(keymap.New).
				OnClick(func(e events.Event) {
					newWindowFrom(sc)
				})
			NewSeparator(m)
		}
		if sc.IsFullscreen() {
			NewButton(m).SetText("Exit fullscreen").SetIcon(icons.Fullscreen).OnClick(func(e events.Event) {
				sc.SetFullscreen(false)
			})
		} else {
			NewButton(m).SetText("Fullscreen").SetIcon(icons.Fullscreen).OnClick(func(e events.Event) {
				sc.SetFullscreen(true)
			})
		}
		NewButton(m).SetText("Snapshot").SetIcon(icons.Screenshot).SetMenu(func(m *Scene, pos image.Point) {
			sc.snapshotMenu(m)
		})
		// Only do fullscreen and snapshots on web
		if TheApp.Platform() == system.Web {
			return
		}
		NewButton(m).SetText("Focus next").SetIcon(icons.CenterFocusStrong).
			SetKey(keymap.WinFocusNext).OnClick(func(e events.Event) {
			AllRenderWindows.focusNext()
		})
		NewButton(m).SetText("Minimize").SetIcon(icons.Minimize).
			OnClick(func(e events.Event) {
				win := sc.RenderWindow()
				if win != nil {
					win.minimize()
				}
			})
		NewSeparator(m)
		NewButton(m).SetText("Close window").SetIcon(icons.Close).SetKey(keymap.WinClose).
			OnClick(func(e events.Event) {
				win := sc.RenderWindow()
				if win != nil {
					win.closeReq()
				}
			})
		quit := NewButton(m).SetText("Quit").SetIcon(icons.Close).SetShortcut("Command+Q")
		quit.OnClick(func(e events.Event) {
			go TheApp.QuitReq()
		})
	})
}

// MenuSearchDialog runs the menu search dialog for the scene with
// the given title and description text. It includes scenes, toolbar buttons,
// and [MenuSearcher]s.
func (sc *Scene) MenuSearchDialog(title, text string) {
	d := NewBody(title)
	NewText(d).SetType(TextSupporting).SetText(text)
	w := NewChooser(d).SetEditable(true).SetIcon(icons.Search)
	w.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
	})
	w.AddItemsFunc(func() {
		// The stages of other windows are read under the lock of their
		// stack, and raised in the event loop of their window.
		for _, rw := range AllRenderWindows.Windows() {
			for _, st := range rw.mains.list() {
				// we do not include ourself
				if st == sc.Stage || st == w.Scene.Stage {
					continue
				}
				w.Items = append(w.Items, ChooserItem{
					Text:    st.Title,
					Icon:    icons.Toolbar,
					Tooltip: translate.Sprintf("Show %s", translateTitle(st.Title)),
					Func: func() {
						if stsc := st.Scene; stsc != nil {
							stsc.runInWindow(w.AsWidget(), st.raise)
						}
					},
				})
			}
		}
	})
	w.AddItemsFunc(func() {
		addButtonItems(&w.Items, sc, sc, "")
		tmps := menuSearchScene(sc)
		sc.applyContextMenus(tmps, image.Point{})
		addButtonItems(&w.Items, sc, tmps, "")
	})
	w.OnFinal(events.Change, func(e events.Event) {
		d.Close()
	})
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
	})
	d.RunDialog(sc)
}

// menuSearchScene returns a new scene for the items of a menu found by the
// menu search of the given scene, which is not shown, but belongs to the
// window of the scene, as a menu of it does, so that the dialogs and other
// popups of its buttons, which use them as their context, are shown there.
func menuSearchScene(sc *Scene) *Scene {
	m := NewScene()
	main := sc.Stage
	if main != nil && main.Main != nil { // (a popup)
		main = main.Main
	}
	if main != nil && main.Mains != nil {
		NewPopupStage(MenuStage, m, sc).setPopups(main)
	}
	return m
}

// addButtonItems adds to the given items all of the buttons under
// the given parent, for the menu search of the given scene. It navigates
// through button menus to find other buttons using a recursive approach
// that updates path with context about the original button menu.
// Consumers of this function should typically set path to "".
func addButtonItems(items *[]ChooserItem, sc *Scene, parent tree.Node, path string) {
	for n := range parent.AsTree().All() {
		if ms, ok := n.(MenuSearcher); ok {
			ms.MenuSearch(items)
		}
		bt := AsButton(n)
		if bt == nil || bt.IsDisabled() {
			continue
		}
		_, isTb := bt.Parent.(*Toolbar)
		_, isSc := bt.Parent.(*Scene)
		if !isTb && !isSc {
			continue
		}
		if bt.Text == "Menu search" {
			continue
		}
		label := bt.Text
		if label == "" {
			// the tooltip of a button with only an icon can be long, so a
			// func button uses the name of its function
			if fb, ok := n.(*FuncButton); ok {
				label = fb.Label()
			} else {
				label = bt.Tooltip
			}
		}
		if bt.HasMenu() {
			tmps := menuSearchScene(sc)
			bt.Menu(tmps, image.Point{})
			npath := path
			if npath != "" {
				npath += " > "
			}
			if bt.Name != "overflow-menu" {
				npath += label
			}
			addButtonItems(items, sc, tmps, npath)
			continue
		}
		if path != "" {
			label = path + " > " + label
		}
		*items = append(*items, ChooserItem{
			Text:    label,
			Icon:    bt.Icon,
			Tooltip: bt.Tooltip,
			Func: func() {
				bt.Send(events.Click)
			},
		})
	}
}

// OpenWithMenuItems adds the context menu items for opening the given file,
// which is not a directory, with the apps of the system, as in the
// [FilePicker] and the file tree: Open with, a menu of the apps that can
// open it, with the default one first, and Other..., to choose from all of
// the apps, and Change default app. It adds nothing on platforms that do
// not support that (see [apps.For]).
func OpenWithMenuItems(m *Scene, file string) {
	as, err := apps.For(file)
	if err != nil {
		return // not supported
	}
	NewButton(m).SetText("Open with").SetIcon(icons.Open).
		SetMenu(func(m *Scene, pos image.Point) {
			ctx := mainContext(m)
			for _, app := range as {
				text := app.Name
				if app.Default {
					text += " (default)"
				}
				NewButton(m).SetText(text).OnClick(func(e events.Event) {
					ErrorSnackbar(ctx, apps.OpenWith(file, app))
				})
			}
			if len(as) > 0 {
				NewSeparator(m)
			}
			NewButton(m).SetText(otherApps).
				SetTooltip("Open the file with one of all of the apps").
				OnClick(func(e events.Event) {
					openWithOther(m, file)
				})
		}).SetTooltip("Open the file with one of the apps that can open it")
	NewButton(m).SetText("Change default app").SetIcon(icons.Edit).
		SetTooltip("Change the default app for this type of file").
		OnClick(func(e events.Event) {
			changeDefaultApp(m, file, as)
		})
}

// mainContext returns the scene of the main stage of the given context,
// which outlasts a menu the context is in.
func mainContext(ctx Widget) Widget {
	if st := ctx.AsWidget().Scene.Stage; st != nil && st.Main != nil && st.Main.Scene != nil {
		return st.Main.Scene
	}
	return ctx
}

// otherApps is the text of the choices of all of the apps.
const otherApps = "Other..."

// newAppChooser makes a chooser of the given apps, with an Other... item
// at the end, which replaces them with all of the apps, or of all of the
// apps if there are none. It can be typed in to find an app.
func newAppChooser(parent Widget, as []apps.App) *Chooser {
	ch := NewChooser(parent).SetEditable(true)
	setApps := func(as []apps.App, other bool) {
		ch.Items = ch.Items[:0]
		for _, app := range as {
			ch.Items = append(ch.Items, ChooserItem{Value: app, Text: app.Name})
		}
		if other {
			ch.Items = append(ch.Items, ChooserItem{Value: otherApps, Text: otherApps,
				Tooltip: "Choose from all of the apps"})
		}
		if len(ch.Items) > 0 {
			ch.SetCurrentIndex(0) // the default, if any, is first
		}
	}
	all := func() {
		all, err := apps.All()
		ErrorSnackbar(ch, err)
		setApps(all, false)
	}
	if len(as) == 0 {
		all()
	} else {
		setApps(as, true)
	}
	ch.OnChange(func(e events.Event) {
		if ch.CurrentItem.Value == otherApps {
			all()
			ch.Update()
		}
	})
	return ch
}

// chosenApp returns the app chosen in the given chooser of [newAppChooser].
func chosenApp(ch *Chooser) (apps.App, bool) {
	app, ok := ch.CurrentItem.Value.(apps.App)
	return app, ok
}

// openWithOther shows a dialog to choose one of all of the apps
// to open the given file with.
func openWithOther(ctx Widget, file string) {
	ctx = mainContext(ctx)
	d := NewBody("Open with")
	NewText(d).SetType(TextSupporting).
		SetText(translate.Sprintf("The app to open %s with: it may not open this type of file", filepath.Base(file)))
	ch := newAppChooser(d, nil)
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar).SetText("Open").OnClick(func(e events.Event) {
			if app, ok := chosenApp(ch); ok {
				ErrorSnackbar(ctx, apps.OpenWith(file, app))
			}
		})
	})
	d.RunDialog(ctx)
}

// changeDefaultApp shows a dialog to choose the default app for the type of
// the given file from the given apps that can open it, or from all of them.
func changeDefaultApp(ctx Widget, file string, as []apps.App) {
	ctx = mainContext(ctx)
	d := NewBody("Default app")
	typ := filepath.Ext(file)
	if typ == "" {
		typ = filepath.Base(file)
	}
	NewText(d).SetType(TextSupporting).
		SetText(translate.Sprintf("The default app for files like %s, which opens them in all apps", typ))
	ch := newAppChooser(d, as)
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar).SetText("Set default").OnClick(func(e events.Event) {
			if app, ok := chosenApp(ch); ok {
				ErrorSnackbar(ctx, apps.SetDefault(file, app))
			}
		})
	})
	d.RunDialog(ctx)
}

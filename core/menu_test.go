// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/apps"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The menu search dialog lists the stages of other windows while their
// stacks change, and raises a stage of another window in the event loop
// of that window. This test is also for the race detector.
func TestMenuSearchOtherWindow(t *testing.T) {
	skipOnWeb(t, "there is one window")
	a := NewBody("Window A")
	a.runAndShowNewWindow()
	b := NewBody("Window B")
	b.runAndShowNewWindow()
	rwa, rwb := a.Scene.RenderWindow(), b.Scene.RenderWindow()

	// A dialog in the window of b, which is raised from the search.
	b.AsyncLock()
	NewBody("Dialog B").RunDialog(b)
	b.AsyncUnlock()
	b.waitNoEvents(rwb)

	// Meanwhile, the window of b opens and closes other dialogs.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			b.AsyncLock()
			d := NewBody("Temporary")
			d.RunDialog(b)
			b.AsyncUnlock()
			b.AsyncLock()
			d.Close()
			b.AsyncUnlock()
		}
	})

	a.AsyncLock()
	a.Scene.MenuSearchDialog("Search", "Search for a stage")
	a.AsyncUnlock()
	a.waitNoEvents(rwa)

	var ch *Chooser
	var raise func()
	a.AsyncLock()
	rwa.mains.top().Scene.WalkDown(func(n tree.Node) bool {
		if c, ok := n.(*Chooser); ok {
			ch = c
			return tree.Break
		}
		return tree.Continue
	})
	for range 20 {
		ch.Items = nil
		ch.CallItemsFuncs()
	}
	for _, it := range ch.Items {
		if it.Text == "Dialog B" {
			raise = it.Func
		}
	}
	a.AsyncUnlock()
	close(stop)
	wg.Wait()
	if !assert.NotNil(t, raise, "the dialog of the other window is not listed") {
		return
	}

	// The window of b is made the top again by another dialog, and then
	// the dialog is raised from the event loop of a.
	b.AsyncLock()
	NewBody("Other").RunDialog(b)
	b.AsyncUnlock()
	b.waitNoEvents(rwb)
	a.AsyncLock()
	raise()
	a.AsyncUnlock()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b.AsyncLock()
		title := rwb.mains.top().Title
		b.AsyncUnlock()
		if title == "Dialog B" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the dialog was not raised: the top stage is %q", title)
		}
		time.Sleep(10 * time.Millisecond)
	}

	for _, bd := range []*Body{a, b} {
		rc := bd.Scene.renderContext()
		rc.Lock()
		bd.Close()
		rc.Unlock()
	}
}

// TestMenuSearchItemDialog tests that a dialog opened by an item of a menu
// found by the menu search, with the item as its context, is shown in the
// window, although the menus of the search are not shown.
func TestMenuSearchItemDialog(t *testing.T) {
	b := NewBody("Window")
	NewToolbar(b).Maker(func(p *tree.Plan) {
		tree.Add(p, func(w *Button) {
			w.SetText("Menu").SetMenu(func(m *Scene, pos image.Point) {
				it := NewButton(m).SetText("Item")
				it.OnClick(func(e events.Event) {
					NewBody("Item dialog").RunDialog(it)
				})
			})
		})
	})
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.AsyncLock()
	var items []ChooserItem
	addButtonItems(&items, b.Scene, b.Scene, "")
	i := slices.IndexFunc(items, func(it ChooserItem) bool { return it.Text == "Menu > Item" })
	if !assert.GreaterOrEqual(t, i, 0, "the item is found") {
		b.AsyncUnlock()
		return
	}
	items[i].Func()
	b.AsyncUnlock()
	b.waitNoEvents(rw)
	b.AsyncLock()
	assert.Equal(t, "Item dialog", rw.mains.top().Title)
	b.AsyncUnlock()

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// TestMenuInDialogAtPosition tests that a menu for a widget in a dialog,
// as the completion menu of its text field, is at its position below the
// field, in the window, with the full height of its items, when it is wider
// than the dialog. It was put at the corner of the dialog as a big popup,
// as wide as the dialog, with a horizontal scroll bar taking its height.
func TestMenuInDialogAtPosition(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(1000), units.Dp(700))
	})
	NewText(b).SetText("main")
	var tf *TextField
	var menu *Stage
	var item *Button
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		d := NewBody("Search")
		tf = NewTextField(d)
		d.AddBottomBar(func(bar *Frame) { d.AddCancel(bar) })
		d.RunDialog(b)
	}, func() {
		// the dialog is rendered until its position is final, as the menu is
		// placed at the field (it could move after, when CI is slow)
		rw := b.Scene.RenderWindow()
		for range 5 {
			rw.waitRenderDone()
			rw.renderWindow()
		}
		rw.waitRenderDone()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		long := "(*PathParams) SynScale [func(ctx *Context, rlay *Layer, slay *Layer, path *Path) " + strings.Repeat("x", 200) + "]"
		bb := tf.Geom.TotalBBox.Add(tf.Scene.SceneGeom.Pos) // (in the window)
		menu = NewMenu(func(m *Scene, _ image.Point) {
			item = NewButton(m).SetText(long)
		}, tf, image.Pt(bb.Min.X, bb.Max.Y))
		menu.Run()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		win := b.Scene.SceneGeom
		dlg := tf.Scene.SceneGeom
		mg := menu.Scene.SceneGeom
		fieldBottom := tf.Geom.TotalBBox.Max.Y + dlg.Pos.Y
		assert.Equal(t, fieldBottom, mg.Pos.Y, "below the field")
		assert.Greater(t, mg.Size.X, dlg.Size.X, "wider than the dialog")
		assert.LessOrEqual(t, mg.Pos.X+mg.Size.X, win.Size.X, "in the window")
		assert.GreaterOrEqual(t, mg.Size.Y, int(item.Geom.Size.Actual.Total.Y+menu.Scene.Styles.ScrollbarWidth.Dots), "the item and the scroll bar fit")
	})
}

func updateFiles() {}

// TestMenuSearchFuncButtonLabel tests that the menu search item of a func
// button with only an icon has the name of its function as its text, not
// its tooltip, which can be long.
func TestMenuSearchFuncButtonLabel(t *testing.T) {
	b := NewBody()
	tb := NewToolbar(b)
	fb := NewFuncButton(tb)
	fb.WarnUnadded = false
	fb.SetFunc(updateFiles).SetText("").SetIcon(icons.Refresh).SetTooltip("Updates the files, with a long explanation of what that does")
	NewButton(tb).SetIcon(icons.Add).SetTooltip("Add")
	assert.Equal(t, "Update files", fb.Label())
	var items []ChooserItem
	addButtonItems(&items, b.Scene, b, "")
	var texts []string
	for _, it := range items {
		texts = append(texts, it.Text)
	}
	assert.Equal(t, []string{"Update files", "Add"}, texts)
}

// menuTest is a body with a button with a menu, for testing menus with
// mouse events sent to its window.
type menuTest struct {
	t       *testing.T
	b       *Body
	bt      *Button
	clicked []string
}

// newMenuTest returns a new [menuTest], with a button with a menu made by
// the given function, which can add items with [menuTest.item].
func newMenuTest(t *testing.T, menu func(mt *menuTest, m *Scene)) *menuTest {
	mt := &menuTest{t: t, b: NewBody()}
	mt.b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
	mt.bt = NewButton(mt.b).SetText("Menu")
	mt.bt.SetMenu(func(m *Scene, pos image.Point) { menu(mt, m) })
	return mt
}

// item adds an item with the given text to the given menu, which records
// its clicks, and has the given submenu, if it is not nil.
func (mt *menuTest) item(m *Scene, text string, sub func(m *Scene)) {
	b := NewButton(m).SetText(text)
	if sub != nil {
		b.SetMenu(func(m *Scene, pos image.Point) { sub(m) })
		return
	}
	b.OnClick(func(e events.Event) { mt.clicked = append(mt.clicked, text) })
}

// menus returns the texts of the first items of the open menus,
// from the bottom one.
func (mt *menuTest) menus() []string {
	mt.b.AsyncLock()
	defer mt.b.AsyncUnlock()
	var texts []string
	ps := mt.b.Scene.Stage.popups
	for i := range ps.stack.Len() {
		st := ps.stack.Values[i]
		if st.Type == MenuStage && st.Scene.HasChildren() {
			texts = append(texts, AsButton(st.Scene.Child(0)).Text)
		}
	}
	return texts
}

// center returns the center of the button with the given text, in the
// window: the menu button, or an item in the top menu with it.
func (mt *menuTest) center(text string) image.Point {
	mt.b.AsyncLock()
	defer mt.b.AsyncUnlock()
	var w *WidgetBase
	if text == mt.bt.Text {
		w = mt.bt.AsWidget()
	} else {
		ps := mt.b.Scene.Stage.popups
		for i := ps.stack.Len() - 1; i >= 0 && w == nil; i-- {
			for _, kid := range ps.stack.Values[i].Scene.Children {
				if b := AsButton(kid); b != nil && b.Text == text {
					w = b.AsWidget()
					break
				}
			}
		}
	}
	require.NotNil(mt.t, w, text)
	bb := w.winBBox()
	return bb.Min.Add(bb.Max).Div(2)
}

// wait waits for the open menus to have the given first items.
func (mt *menuTest) wait(want ...string) {
	for range 100 {
		if got := mt.menus(); assert.ObjectsAreEqual(want, got) || (len(want) == 0 && len(got) == 0) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	assert.Equal(mt.t, want, mt.menus())
}

// TestMenuPressDrag tests opening a menu by pressing the mouse button on
// its button, dragging to an item, and releasing it on the item, which
// clicks it; and that a click on the button leaves the menu open, and
// releasing it elsewhere after dragging closes it.
func TestMenuPressDrag(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "A", nil)
		mt.item(m, "B", nil)
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, mt.b, "menu-press-drag", func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		btc := mt.center("Menu")
		src.MouseButton(events.MouseDown, events.Left, btc, 0)
		mt.wait("A") // open while pressed
		bc := mt.center("B")
		src.MouseMove(btc.Add(image.Pt(0, 2)))
		src.MouseMove(bc)
		src.MouseButton(events.MouseUp, events.Left, bc, 0)
		mt.wait()
		assert.Equal(t, []string{"B"}, mt.clicked)

		// a click leaves it open, and an item can then be clicked
		src.MouseButton(events.MouseDown, events.Left, btc, 0)
		src.MouseButton(events.MouseUp, events.Left, btc, 0)
		mt.wait("A")
		time.Sleep(100 * time.Millisecond)
		mt.wait("A")
		ac := mt.center("A")
		src.MouseMove(ac)
		src.MouseButton(events.MouseDown, events.Left, ac, 0)
		src.MouseButton(events.MouseUp, events.Left, ac, 0)
		mt.wait()
		assert.Equal(t, []string{"B", "A"}, mt.clicked)

		// releasing it elsewhere closes it
		src.MouseButton(events.MouseDown, events.Left, btc, 0)
		mt.wait("A")
		off := image.Pt(btc.X+300, btc.Y+300)
		src.MouseMove(off)
		src.MouseButton(events.MouseUp, events.Left, off, 0)
		mt.wait()
		assert.Equal(t, []string{"B", "A"}, mt.clicked)
	})
}

// TestSubmenuParentClick tests that clicking on an item of a menu with an
// open submenu clicks it: the submenu of another item opens in place of
// the open one, and another item is clicked, closing all of the menus.
func TestSubmenuParentClick(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "Sub1", func(m *Scene) { mt.item(m, "X", nil) })
		mt.item(m, "Sub2", func(m *Scene) { mt.item(m, "Y", nil) })
		mt.item(m, "Plain", nil)
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, mt.b, "submenu-parent-click", func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		click := func(text string) {
			p := mt.center(text)
			src.MouseMove(p)
			src.MouseButton(events.MouseDown, events.Left, p, 0)
			src.MouseButton(events.MouseUp, events.Left, p, 0)
		}
		click("Menu")
		mt.wait("Sub1")
		click("Sub1")
		mt.wait("Sub1", "X")
		click("Sub2")
		mt.wait("Sub1", "Y")
		click("Sub1")
		mt.wait("Sub1", "X")
		click("Plain")
		mt.wait()
		assert.Equal(t, []string{"Plain"}, mt.clicked)
	})
}

// TestSubmenuParentHighlight tests that only the item of the open submenu
// is highlighted in the parent menu, after clicking on those of other
// submenus, and on moving from one submenu to another item.
func TestSubmenuParentHighlight(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "Sub1", func(m *Scene) { mt.item(m, "X", nil) })
		mt.item(m, "Sub2", func(m *Scene) { mt.item(m, "Y", nil) })
		mt.item(m, "Sub3", func(m *Scene) { mt.item(m, "Z", nil) })
	})
	RenderImage(mt.b, func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		highlighted := func() []string {
			mt.b.AsyncLock()
			defer mt.b.AsyncUnlock()
			var res []string
			for _, kid := range mt.b.Scene.Stage.popups.stack.Values[0].Scene.Children {
				if bt := AsButton(kid); bt != nil && bt.Styles.State.StateLayer() > 0 {
					res = append(res, bt.Text)
					t.Log(bt.Text, bt.Styles.State)
				}
			}
			return res
		}
		click := func(text string) {
			p := mt.center(text)
			src.MouseMove(p)
			src.MouseButton(events.MouseDown, events.Left, p, 0)
			src.MouseButton(events.MouseUp, events.Left, p, 0)
		}
		click("Menu")
		mt.wait("Sub1")
		for _, it := range [][2]string{{"Sub1", "X"}, {"Sub2", "Y"}, {"Sub3", "Z"}, {"Sub1", "X"}} {
			click(it[0])
			mt.wait("Sub1", it[1])
			time.Sleep(50 * time.Millisecond)
			assert.Equal(t, []string{it[0]}, highlighted())
			src.MouseMove(mt.center(it[1])) // to the submenu, and back
			time.Sleep(50 * time.Millisecond)
			assert.Equal(t, []string{it[0]}, highlighted())
		}
	})
}

// TestMenuPressDragSubmenu tests dragging through submenus with the mouse
// button pressed on the menu button: dragging over an item with a submenu
// opens it, in place of another, and releasing over an item of a submenu,
// or of the menu after dragging back into it, clicks it.
func TestMenuPressDragSubmenu(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "Sub1", func(m *Scene) { mt.item(m, "X", nil) })
		mt.item(m, "Sub2", func(m *Scene) { mt.item(m, "Y", nil) })
		mt.item(m, "Plain", nil)
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, mt.b, "menu-press-drag-submenu", func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		drag := func(text string) image.Point {
			p := mt.center(text)
			src.MouseMove(p)
			return p
		}
		btc := mt.center("Menu")
		src.MouseButton(events.MouseDown, events.Left, btc, 0)
		mt.wait("Sub1")
		drag("Sub1")
		mt.wait("Sub1", "X")
		drag("Sub1") // stays open
		mt.wait("Sub1", "X")
		drag("Sub2")
		mt.wait("Sub1", "Y")
		p := drag("Y")
		src.MouseButton(events.MouseUp, events.Left, p, 0)
		mt.wait()
		assert.Equal(t, []string{"Y"}, mt.clicked)

		src.MouseButton(events.MouseDown, events.Left, btc, 0)
		mt.wait("Sub1")
		drag("Sub2")
		mt.wait("Sub1", "Y")
		p = drag("Plain") // closes the submenu
		mt.wait("Sub1")
		src.MouseButton(events.MouseUp, events.Left, p, 0)
		mt.wait()
		assert.Equal(t, []string{"Y", "Plain"}, mt.clicked)
	})
}

// TestMenuPressDragTooltip tests dragging into a submenu with a tooltip
// shown on top of the menus (which crashed).
func TestMenuPressDragTooltip(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "Sub1", func(m *Scene) { mt.item(m, "X", nil) })
		mt.item(m, "Plain", nil)
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, mt.b, "menu-press-drag-tooltip", func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		btc := mt.center("Menu")
		src.MouseButton(events.MouseDown, events.Left, btc, 0)
		mt.wait("Sub1")
		mt.b.AsyncLock()
		tip := NewScene("tip")
		NewText(tip).SetText("A tooltip")
		NewPopupStage(TooltipStage, tip, mt.bt).Run()
		mt.b.AsyncUnlock()
		p := mt.center("Sub1")
		src.MouseMove(p)
		mt.wait("Sub1", "X")
		p = mt.center("X")
		src.MouseMove(p)
		src.MouseButton(events.MouseUp, events.Left, p, 0)
		mt.wait()
		assert.Equal(t, []string{"X"}, mt.clicked)
	})
}

// TestMenuItemContextMenu tests the context menu of an item of a menu,
// which is opened on top of the menu by right-clicking the item, and whose
// items can be clicked, such as to edit a script of the commands.
func TestMenuItemContextMenu(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "A", nil)
		b := NewButton(m).SetText("B")
		b.AddContextMenu(func(m *Scene, pos image.Point) { mt.item(m, "Edit B", nil) })
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, mt.b, "menu-item-context-menu", func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		click := func(text string, but events.Buttons) {
			p := mt.center(text)
			src.MouseMove(p)
			src.MouseButton(events.MouseDown, but, p, 0)
			src.MouseButton(events.MouseUp, but, p, 0)
		}
		click("Menu", events.Left)
		mt.wait("A")
		click("B", events.Right)
		mt.wait("A", "Edit B")
		click("Edit B", events.Left)
		mt.wait()
		assert.Equal(t, []string{"Edit B"}, mt.clicked)
	})
}

// TestContextMenuKeyMaps tests the context menu bindings of the standard
// key maps: Shift+F10 and the Menu key, and on macOS Option+Return.
func TestContextMenuKeyMaps(t *testing.T) {
	for _, km := range keymap.StandardMaps {
		chords := []key.Chord{"Shift+F10", "ContextMenu"}
		if strings.HasPrefix(km.Name, "Mac") {
			chords = append(chords, "Alt+ReturnEnter")
		}
		for _, ch := range chords {
			assert.Equal(t, keymap.ContextMenu, km.Map[ch], "%s: %s", km.Name, ch)
		}
	}
}

// TestContextMenuKey tests that the context menu key functions show the
// context menu of the focused widget, at the widget.
func TestContextMenuKey(t *testing.T) {
	b := NewBody()
	NewButton(b).SetText("First")
	bt := NewButton(b).SetText("Button")
	bt.AddContextMenu(func(m *Scene, pos image.Point) {
		NewButton(m).SetText("Item")
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, b, "context-menu-key", func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		var shift key.Modifiers
		shift.SetFlag(true, key.Shift)
		menu := func() *Stage {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return b.Scene.Stage.popups.top()
		}
		for _, ch := range []struct {
			name string
			code key.Codes
			mods key.Modifiers
		}{
			{"Shift+F10", key.CodeF10, shift},
			{"ContextMenu", key.CodeContextMenu, 0},
		} {
			assert.Equal(t, keymap.ContextMenu, keymap.Of(key.Chord(ch.name)), ch.name)
			b.AsyncLock()
			bt.SetFocus()
			b.AsyncUnlock()
			src.Key(events.KeyDown, 0, ch.code, ch.mods)
			src.Key(events.KeyUp, 0, ch.code, ch.mods)
			var st *Stage
			for range 100 {
				if st = menu(); st != nil {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			require.NotNil(t, st, ch.name)
			b.AsyncLock()
			bb := bt.winBBox()
			assert.Equal(t, MenuStage, st.Type, ch.name)
			assert.True(t, st.Pos.In(bb.Inset(-1)) || st.Pos == bb.Max, "%s: the menu at %v is at the button %v", ch.name, st.Pos, bb)
			st.ClosePopup()
			b.AsyncUnlock()
			for range 100 {
				if menu() == nil {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
	})
}

// TestNewWindow tests that the Window menu of the standard context menu
// starts with New window, with the New key, when the app sets
// [NewWindowFunc], and that the New key, sent to the window, makes a new
// window with it, from the scene of the window.
func TestNewWindow(t *testing.T) {
	skipOnWeb(t, "there is one window")
	b := NewBody() // (loads the settings, with the key map, the first time)
	NewText(b).SetText("Main")
	prevMap := keymap.ActiveMapName
	keymap.SetActiveMapName("MacStandard")
	defer keymap.SetActiveMapName(prevMap)
	var from *Scene
	var made []*Body
	NewWindowFunc = func(sc *Scene) *Body {
		from = sc
		nb := NewBody("New")
		NewText(nb).SetText("New window")
		made = append(made, nb)
		return nb
	}
	defer func() { NewWindowFunc = nil }()
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		m := NewScene()
		b.Scene.standardContextMenu(m, image.Point{})
		var win *Button
		for _, c := range m.Children {
			if bt, ok := c.(*Button); ok && bt.Text == "Window" {
				win = bt
			}
		}
		require.NotNil(t, win)
		wm := NewScene()
		win.Menu(wm, image.Point{})
		first, ok := wm.Child(0).(*Button)
		require.True(t, ok)
		assert.Equal(t, "New window", first.Text)
		assert.Equal(t, keymap.New.Chord(), first.Shortcut)
	}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		var meta key.Modifiers
		meta.SetFlag(true, key.Meta)
		src.Key(events.KeyDown, 'n', key.CodeN, meta)
		src.Key(events.KeyUp, 'n', key.CodeN, meta)
		assert.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return len(made) == 1 && made[0].Scene.RenderWindow() != nil
		}, 3*time.Second, 20*time.Millisecond, "a new window")
		b.AsyncLock()
		assert.Equal(t, b.Scene, from)
		b.AsyncUnlock()
		if len(made) == 1 {
			made[0].AsyncLock()
			made[0].Close()
			made[0].AsyncUnlock()
		}
	})
}

// TestMenuQuietFocus tests that a menu opened by a click does not show its
// first item as focused, though it has the keyboard focus, and that the
// first key that moves the focus shows it there, from which the next one
// moves it, and enter presses the item with the focus (#936).
func TestMenuQuietFocus(t *testing.T) {
	mt := newMenuTest(t, func(mt *menuTest, m *Scene) {
		mt.item(m, "A", nil)
		mt.item(m, "B", nil)
		mt.item(m, "C", nil)
	})
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, mt.b, "menu-quiet-focus", func() {
		src := mt.b.Scene.RenderWindow().SystemWindow.Events()
		p := mt.center("Menu")
		src.MouseMove(p)
		src.MouseButton(events.MouseDown, events.Left, p, 0)
		src.MouseButton(events.MouseUp, events.Left, p, 0)
		mt.wait("A")
		// focused returns the item with the focus, and whether it is shown
		focused := func() (string, bool) {
			mt.b.AsyncLock()
			defer mt.b.AsyncUnlock()
			st := mt.b.Scene.Stage.popups.top()
			if st == nil {
				return "", false
			}
			f := AsButton(st.Scene.Events.focus)
			if f == nil {
				return "", false
			}
			return f.Text, f.StateIs(states.Focused)
		}
		// waitFocus waits for the given focus
		waitFocus := func(text string, shown bool) {
			t.Helper()
			for range 100 {
				if gt, gs := focused(); gt == text && gs == shown {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			gt, gs := focused()
			assert.Equal(t, text, gt)
			assert.Equal(t, shown, gs, "shown")
		}
		press := func(code key.Codes) {
			src.Key(events.KeyDown, 0, code, 0)
			src.Key(events.KeyUp, 0, code, 0)
		}
		waitFocus("A", false)
		press(key.CodeDownArrow)
		waitFocus("A", true)
		press(key.CodeDownArrow)
		waitFocus("B", true)
		press(key.CodeReturnEnter)
		mt.wait()
		assert.Equal(t, []string{"B"}, mt.clicked)
	})
}

// TestContextMenuSeparators tests that a context menu function that adds
// no items does not add a separator.
func TestContextMenuSeparators(t *testing.T) {
	b := NewBody()
	b.Scene.ContextMenus = nil
	fr := NewFrame(b)
	add := func(text string) {
		fr.AddContextMenu(func(m *Scene, pos image.Point) {
			if text != "" {
				NewButton(m).SetText(text)
			}
		})
	}
	for _, text := range []string{"", "Two", "", "One", ""} { // in reverse order
		add(text)
	}
	m := NewScene()
	fr.applyContextMenus(m, image.Point{})
	require.Equal(t, 3, m.NumChildren())
	assert.Equal(t, "One", m.Child(0).(*Button).Text)
	assert.IsType(t, &Separator{}, m.Child(1))
	assert.Equal(t, "Two", m.Child(2).(*Button).Text)
}

// menuTexts returns the texts of the buttons of the given menu.
func menuTexts(menus ...func(m *Scene, pos image.Point)) []string {
	m := NewScene()
	for _, menu := range menus {
		menu(m, image.Point{})
	}
	var items []string
	for _, c := range m.Children {
		if bt, ok := c.(*Button); ok {
			items = append(items, bt.Text)
		}
	}
	return items
}

// TestOpenWith tests the items of [OpenWithMenuItems], with the apps that
// open a file, and the chooser of the apps, when the system has apps for
// text files, and that the [FilePicker] has them for files only.
func TestOpenWith(t *testing.T) {
	skipOnWeb(t, "opens files of the operating system with its apps")
	dir := t.TempDir()
	file := filepath.Join(dir, "b.txt")
	require.NoError(t, os.WriteFile(file, []byte("b"), 0644))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0750))
	as, _ := apps.For(file)
	if len(as) == 0 {
		t.Skip("no apps for text files on this system")
	}
	items := []string{"Open with", "Change default app"}
	assert.Equal(t, items, menuTexts(func(m *Scene, pos image.Point) { OpenWithMenuItems(m, file) }))

	// the menu of the apps
	m := NewScene()
	OpenWithMenuItems(m, file)
	m.Child(0).(*Button).Menu(m, image.Point{}) // adds the apps to m
	var sub []string
	for _, c := range m.Children[2:] {
		if bt, ok := c.(*Button); ok {
			sub = append(sub, bt.Text)
		}
	}
	first := as[0].Name
	if as[0].Default { // not on linux without a default app for the type
		first += " (default)"
	}
	assert.Equal(t, first, sub[0])
	assert.Len(t, sub, len(as)+1)
	assert.Equal(t, otherApps, sub[len(sub)-1])

	// the chooser of the apps has all of them for Other...
	ch := newAppChooser(NewBody(), as)
	assert.Len(t, ch.Items, len(as)+1)
	app, ok := chosenApp(ch)
	assert.True(t, ok)
	assert.Equal(t, as[0], app, "the default")
	ch.SetCurrentValue(otherApps)
	ch.SendChange()
	all, err := apps.All()
	require.NoError(t, err)
	assert.Len(t, ch.Items, len(all))
	assert.Greater(t, len(all), len(as))
	assert.Len(t, newAppChooser(NewBody(), nil).Items, len(all), "all, with no apps for the file")

	// the file picker, for files only
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
	RenderImage(b, func() {}, Locked(b, func() {
		tb := fp.filesTable
		index := func(name string) int {
			return slices.IndexFunc(fp.files, func(fi *fileinfo.FileInfo) bool { return fi.Name == name })
		}
		tb.selectedSliceRow = index("b.txt")
		assert.Subset(t, menuTexts(tb.ContextMenus...), items)
		tb.selectedSliceRow = index("sub")
		assert.NotContains(t, menuTexts(tb.ContextMenus...), items[0])
	}))
}

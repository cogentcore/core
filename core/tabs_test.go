// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTabs(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	ts.NewTab("First")
	ts.NewTab("Second")
	AssertRender(t, b, "tabs/basic")
}

func TestTabsWidgets(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	first, _ := ts.NewTab("First")
	NewText(first).SetText("I am first!")
	second, _ := ts.NewTab("Second")
	NewText(second).SetText("I am second!")
	AssertRender(t, b, "tabs/widgets")
}

func TestTabsClick(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	first, _ := ts.NewTab("First")
	NewText(first).SetText("I am first!")
	second, _ := ts.NewTab("Second")
	NewText(second).SetText("I am second!")
	AssertRender(t, b, "tabs/click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ts.getTabs().Child(1).(Widget).AsWidget().Send(events.Click)
	})
}

func TestTabsUpdateSelected(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	first, _ := ts.NewTab("First")
	NewText(first).SetText("I am first!")
	second, _ := ts.NewTab("Second")
	updates := 0
	text := NewText(second)
	text.Updater(func() {
		updates++
		text.SetText("I am second!")
	})
	AssertRender(t, b, "tabs/click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		// The content of a tab is updated when it is selected, not before.
		assert.Zero(t, updates)
		ts.getTabs().Child(1).(Widget).AsWidget().Send(events.Click)
	})
	assert.NotZero(t, updates)
}

func TestTabsLazy(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	builds := 0
	ts.NewLazyTab("First", func(tab *Frame) {
		builds++
		NewText(tab).SetText("I am first!")
	})
	ts.NewLazyTab("Second", func(tab *Frame) {
		builds++
		NewText(tab).SetText("I am second!")
	})
	// Only the content of the selected tab is made, and only once.
	assert.Equal(t, 1, builds)
	AssertRender(t, b, "tabs/click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, 1, builds)
		ts.getTabs().Child(1).(Widget).AsWidget().Send(events.Click)
	})
	assert.Equal(t, 2, builds)
	ts.SelectTabIndex(0)
	ts.SelectTabIndex(1)
	assert.Equal(t, 2, builds)
}

func TestTabsMany(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	ts.NewTab("First")
	ts.NewTab("Second")
	ts.NewTab("Third")
	ts.NewTab("Fourth")
	AssertRender(t, b, "tabs/many")
}

func TestTabsIcons(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	_, tb := ts.NewTab("First")
	tb.SetIcon(icons.Home)
	_, tb = ts.NewTab("Second")
	tb.SetIcon(icons.Explore)
	AssertRender(t, b, "tabs/icons")
}

func TestTabsFunctional(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b).SetType(FunctionalTabs)
	ts.NewTab("First")
	ts.NewTab("Second")
	ts.NewTab("Third")
	AssertRender(t, b, "tabs/functional")
}

func TestTabsNavigation(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b).SetType(NavigationAuto)
	_, tb := ts.NewTab("First")
	tb.SetIcon(icons.Home)
	_, tb = ts.NewTab("Second")
	tb.SetIcon(icons.Explore)
	_, tb = ts.NewTab("Third")
	tb.SetIcon(icons.History)
	AssertRender(t, b, "tabs/navigation")
}

func TestTabsNew(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b).SetNewTabButton(true)
	ts.NewTab("First")
	ts.NewTab("Second")
	AssertRender(t, b, "tabs/new")
}

func TestTabsNewClick(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b).SetNewTabButton(true)
	ts.NewTab("First")
	ts.NewTab("Second")
	AssertRender(t, b, "tabs/new-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		AsWidget(ts.getTabs().ChildByName("new-tab-button")).Send(events.Click)
		assert.Equal(t, ts.NumTabs(), 3)
	})
}

// TestTabsShowBeforeShown tests that the widgets of a tab that is selected
// before its window is shown get the show event once its scene has been
// shown, when they can be updated from other goroutines
// (AsyncLockIfShown), not before (as the scripts of the pages of the tabs
// of the web browser of Cogent, which were stopped as their page seemed
// to be gone).
func TestTabsShowBeforeShown(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	ts.NewTab("First")
	second, _ := ts.NewTab("Second")
	tx := NewText(second).SetText("second")
	var shows, early int
	tx.OnShow(func(e events.Event) {
		shows++
		if !tx.Scene.hasShown.Load() {
			early++
		}
	})
	ts.SelectTabIndex(1)
	RenderImage(b)
	assert.Equal(t, 0, early, "shown before its scene was")
	assert.GreaterOrEqual(t, shows, 1)
}

// TestTabsKeys tests that the keys for the next and previous tabs
// (Shift+RightArrow and Shift+LeftArrow), sent to the window, select them
// when no widget in the tabs handles them: after a press in a tab whose
// content is not focusable, which gives the tabs the focus, cycling around
// and focusing the text field of a tab, which handles them (selecting),
// and the button of another, which does not.
func TestTabsKeys(t *testing.T) {
	b := NewBody() // (loads the settings, with the key map, the first time)
	prevMap := keymap.ActiveMapName
	keymap.SetActiveMapName("MacStandard")
	defer keymap.SetActiveMapName(prevMap)
	ts := NewTabs(b)
	f0, _ := ts.NewTab("Field")
	tf := NewTextField(f0).SetText("text")
	f1, _ := ts.NewTab("Text")
	tx := NewText(f1).SetText("Not focusable")
	f2, _ := ts.NewTab("Other")
	bt := NewButton(f2).SetText("Button")
	var shift key.Modifiers
	shift.SetFlag(true, key.Shift)
	current := func() int {
		b.AsyncLock()
		defer b.AsyncUnlock()
		_, idx := ts.CurrentTab()
		return idx
	}
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ts.SelectTabIndex(1)
	}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		press := func(code key.Codes) {
			src.Key(events.KeyDown, 0, code, shift)
			src.Key(events.KeyUp, 0, code, shift)
			time.Sleep(100 * time.Millisecond)
		}
		b.AsyncLock()
		pt := tx.Geom.TotalBBox.Min.Add(image.Pt(2, 2))
		b.AsyncUnlock()
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		src.MouseButton(events.MouseUp, events.Left, pt, 0)
		time.Sleep(100 * time.Millisecond)
		press(key.CodeRightArrow)
		assert.Equal(t, 2, current(), "next")
		press(key.CodeRightArrow)
		assert.Equal(t, 0, current(), "next, around")
		b.AsyncLock()
		assert.True(t, tf.StateIs(states.Focused), "the text field of the tab is focused")
		b.AsyncUnlock()
		press(key.CodeRightArrow)
		assert.Equal(t, 0, current(), "the text field handles it")
		b.AsyncLock()
		ts.Events().setFocusQuiet(ts) // (as by a press in the tabs)
		b.AsyncUnlock()
		press(key.CodeLeftArrow)
		assert.Equal(t, 2, current(), "previous, around")
		b.AsyncLock()
		assert.True(t, bt.StateIs(states.Focused), "the button of the tab is focused")
		b.AsyncUnlock()
		press(key.CodeLeftArrow)
		assert.Equal(t, 1, current(), "previous, from the button, which does not handle it")
	})
}

// tabNames returns the names of the tab buttons and of the tab frames of
// the given tabs, which must be the same.
func tabNames(t *testing.T, ts *Tabs) []string {
	t.Helper()
	var names []string
	fr := ts.getFrame()
	for i := range ts.NumTabs() {
		_, tab := ts.TabAtIndex(i)
		require.Equal(t, tab.Name, fr.Child(i).AsTree().Name, "the button and the frame of tab %d", i)
		names = append(names, tab.Name)
	}
	return names
}

// selectedTab returns the name of the selected tab of the given tabs, and
// whether only its button is selected.
func selectedTab(ts *Tabs) (string, bool) {
	w, idx := ts.CurrentTab()
	if w == nil {
		return "", false
	}
	n := 0
	for i := range ts.NumTabs() {
		_, tab := ts.TabAtIndex(i)
		if tab.StateIs(states.Selected) {
			n++
			if i != idx {
				return w.AsTree().Name, false
			}
		}
	}
	return w.AsTree().Name, n == 1
}

func newDragTabs(b *Body, names ...string) *Tabs {
	ts := NewTabs(b).SetType(FunctionalTabs)
	for _, n := range names {
		fr, _ := ts.NewTab(n)
		NewText(fr).SetText("content of " + n)
	}
	return ts
}

func TestTabsMoveTabIndex(t *testing.T) {
	b := NewBody()
	ts := newDragTabs(b, "A", "B", "C", "D")
	var moves [][2]int
	ts.MoveTabFunc = func(from int, to *Tabs, at int) {
		assert.Same(t, ts, to)
		moves = append(moves, [2]int{from, at})
	}
	ts.SelectTabIndex(1)
	assert.True(t, ts.MoveTabIndex(0, 2))
	assert.Equal(t, []string{"B", "C", "A", "D"}, tabNames(t, ts))
	sel, one := selectedTab(ts)
	assert.Equal(t, "B", sel, "the selected tab stays selected")
	assert.True(t, one)
	assert.True(t, ts.MoveTabIndex(0, 3))
	assert.Equal(t, []string{"C", "A", "D", "B"}, tabNames(t, ts))
	sel, _ = selectedTab(ts)
	assert.Equal(t, "B", sel)
	assert.True(t, ts.MoveTabIndex(3, 1))
	assert.Equal(t, []string{"C", "B", "A", "D"}, tabNames(t, ts))
	sel, _ = selectedTab(ts)
	assert.Equal(t, "B", sel)
	assert.False(t, ts.MoveTabIndex(0, 4))
	assert.Equal(t, [][2]int{{0, 2}, {0, 3}, {3, 1}}, moves)
}

// TestTabsDragReorder tests that a tab of [FunctionalTabs] that is dragged
// with the mouse onto another tab moves to its place.
func TestTabsDragReorder(t *testing.T) {
	prev := DynamicsSettings.DragStartTime
	DynamicsSettings.DragStartTime = 0
	defer func() { DynamicsSettings.DragStartTime = prev }()
	b := NewBody()
	ts := newDragTabs(b, "First", "Second", "Third")
	center := func(i int) image.Point {
		_, tab := ts.TabAtIndex(i)
		bb := tab.Geom.TotalBBox
		return bb.Min.Add(bb.Size().Div(2))
	}
	RenderImage(b, func() {
		b.AsyncLock()
		from, to := center(0), center(2)
		b.AsyncUnlock()
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Left, from, 0)
		time.Sleep(20 * time.Millisecond)
		for i := 1; i <= 10; i++ {
			ev.MouseMove(from.Add(to.Sub(from).Mul(i).Div(10)))
			time.Sleep(10 * time.Millisecond)
		}
		ev.MouseButton(events.MouseUp, events.Left, to, 0)
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, []string{"Second", "Third", "First"}, tabNames(t, ts))
		sel, one := selectedTab(ts)
		assert.Equal(t, "First", sel)
		assert.True(t, one)
	})
}

// TestTabsMoveTabTo tests that a tab moves into other tabs (as into those
// of a new window, for [Tabs.DragToWindow]), with its content, which is
// then in their scene and selected, and that the tab next to it is
// selected in its tabs.
func TestTabsMoveTabTo(t *testing.T) {
	b := NewBody()
	ts := newDragTabs(b, "A", "B", "C")
	ts.SelectTabIndex(1)
	b2 := NewBody()
	other := newDragTabs(b2, "X", "Y")
	frame, _ := ts.TabAtIndex(1)
	moved := false
	ts.MoveTabFunc = func(from int, to *Tabs, at int) {
		moved = true
		assert.Equal(t, 1, from)
		assert.Same(t, other, to)
		assert.Equal(t, 1, at)
	}
	assert.Equal(t, 1, ts.MoveTabTo(1, other, 1))
	assert.True(t, moved)
	assert.Equal(t, []string{"A", "C"}, tabNames(t, ts))
	assert.Equal(t, []string{"X", "B", "Y"}, tabNames(t, other))
	sel, one := selectedTab(ts)
	assert.Equal(t, "A", sel)
	assert.True(t, one)
	sel, one = selectedTab(other)
	assert.Equal(t, "B", sel)
	assert.True(t, one)
	assert.Same(t, b2.Scene, frame.Scene, "the content is in the scene of the other tabs")
	assert.Same(t, b2.Scene, AsWidget(frame.Child(0)).Scene)
}

// TestTabsMoveTabSameName tests that a tab moved into tabs that have a tab
// of the same name gets a unique name, and that clicking on either selects
// it, not the other one.
func TestTabsMoveTabSameName(t *testing.T) {
	b := NewBody()
	ts := newDragTabs(b, "A", "B")
	b2 := NewBody()
	other := newDragTabs(b2, "B", "X")
	assert.Equal(t, 2, ts.MoveTabTo(1, other, 2))
	assert.Equal(t, []string{"B", "X", "B-2"}, tabNames(t, other))
	_, tab := other.TabAtIndex(2)
	assert.Equal(t, "B", tab.Text, "its text is kept")
	AssertRender(t, b2, "tabs/move-same-name", func() {
		b2.AsyncLock() // (it is rendered meanwhile)
		defer b2.AsyncUnlock()
		other.SelectTabIndex(0)
		tab.Send(events.Click)
		sel, one := selectedTab(other)
		assert.Equal(t, "B-2", sel)
		assert.True(t, one)
		_, first := other.TabAtIndex(0)
		first.Send(events.Click)
		sel, _ = selectedTab(other)
		assert.Equal(t, "B", sel)
	})
}

// TestTabsOSDragData tests that a tab is dragged by the operating system
// out of its window only when its tabs have [Tabs.DragToWindow].
func TestTabsOSDragData(t *testing.T) {
	b := NewBody()
	ts := newDragTabs(b, "A", "B")
	_, tab := ts.TabAtIndex(0)
	assert.Nil(t, tab.osDragData())
	ts.DragToWindow = func(b *Body) *Tabs { return NewTabs(b).SetType(FunctionalTabs) }
	md := tab.osDragData()
	require.Len(t, md, 1)
	assert.Equal(t, tabMimeType, md[0].Type)
	assert.Equal(t, "A", string(md[0].Data))
}

// TestTabsDroppedNowhere tests that a tab dropped where nothing accepted it
// (as onto the desktop) moves into a new window, initialized by
// [Tabs.DragToWindow], and that the last tab does not (its window moves).
func TestTabsDroppedNowhere(t *testing.T) {
	skipOnWeb(t, "there is one window")
	b := NewBody("one")
	ts := newDragTabs(b, "A", "B")
	var nt *Tabs
	ts.DragToWindow = func(nb *Body) *Tabs {
		nt = NewTabs(nb).SetType(FunctionalTabs)
		return nt
	}
	b.runAndShowNewWindow()
	b.AsyncLock()
	_, tab := ts.TabAtIndex(0)
	tab.SetText("Shown") // (as a web page sets its title)
	end := events.NewMouse(events.MouseUp, events.Left, image.Pt(-50, -50), 0)
	tab.droppedNowhere(end, image.Pt(300, 300))
	require.NotNil(t, nt)
	assert.Equal(t, []string{"B"}, tabNames(t, ts))
	assert.Equal(t, []string{"A"}, tabNames(t, nt))
	assert.NotNil(t, nt.DragToWindow, "the new tabs can be dragged too")
	assert.Equal(t, "Shown", nt.Scene.Body.Title, "titled as the tab is shown")
	_, ntab := nt.TabAtIndex(0)
	assert.Equal(t, "Shown", ntab.Text)
	nw := nt.Scene.RenderWindow()
	assert.NotNil(t, nw, "in a new window")
	assert.NotSame(t, b.Scene.RenderWindow(), nw)
	// the last tab does not move into another window
	nt = nil
	_, tab = ts.TabAtIndex(0)
	tab.droppedNowhere(end, image.Pt(300, 300))
	assert.Nil(t, nt)
	assert.Equal(t, []string{"B"}, tabNames(t, ts))
	b.Close()
	b.AsyncUnlock()
}

// TestTabsTransferWindows tests that a tab dropped into the tabs of another
// window (as by a drag of the operating system, or of a new window onto
// them) moves into them, in the event loops of the windows, and that its
// window closes when it was its last tab.
func TestTabsTransferWindows(t *testing.T) {
	skipOnWeb(t, "there is one window")
	drag := func(b *Body) *Tabs { return NewTabs(b).SetType(FunctionalTabs) }
	b1 := NewBody("one")
	src := newDragTabs(b1, "A")
	src.DragToWindow = drag
	b2 := NewBody("two")
	dst := newDragTabs(b2, "X", "Y")
	dst.DragToWindow = drag
	movedIn := -1
	dst.MoveInFunc = func(index int) { movedIn = index }
	b1.runAndShowNewWindow()
	b2.runAndShowNewWindow()
	w1 := b1.Scene.RenderWindow()
	require.NotSame(t, w1, b2.Scene.RenderWindow())
	b2.AsyncLock()
	_, tab := src.TabAtIndex(0)
	tabsDrop := &tabDrag{tabs: src, tab: tab}
	// (a drop between X and Y, in the event loop of the second window)
	tabsDrop.dropAt(dst, 1)
	// (a drop onto the content of the window is not a second move)
	tabsDrop.dropInScene(b1.Scene)
	b2.AsyncUnlock()
	assert.Eventually(t, func() bool {
		b2.AsyncLock()
		defer b2.AsyncUnlock()
		return dst.NumTabs() == 3
	}, 5*time.Second, 10*time.Millisecond)
	b2.AsyncLock()
	assert.Equal(t, []string{"X", "A", "Y"}, tabNames(t, dst))
	assert.Equal(t, 1, movedIn)
	frame, _ := dst.TabAtIndex(1)
	assert.Same(t, b2.Scene, frame.Scene)
	sel, _ := selectedTab(dst)
	assert.Equal(t, "A", sel)
	b2.AsyncUnlock()
	assert.Eventually(t, func() bool { return w1.isClosed() }, 5*time.Second, 10*time.Millisecond, "the window of its last tab is closed")
	b2.AsyncLock()
	b2.Close()
	b2.AsyncUnlock()
}

// TestTabsDropIndex tests the index at which a tab dropped onto the list of
// tabs goes.
func TestTabsDropIndex(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.X.Dp(500) }) // (one row of tabs)
	ts := newDragTabs(b, "A", "B", "C")
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		_, tab := ts.TabAtIndex(1)
		bb := tab.Geom.TotalBBox
		mid := bb.Min.Add(bb.Size().Div(2))
		assert.Equal(t, 1, ts.dropIndex(mid.Sub(image.Pt(2, 0))))
		assert.Equal(t, 2, ts.dropIndex(mid.Add(image.Pt(2, 0))))
		assert.Equal(t, 3, ts.dropIndex(image.Pt(ts.getTabs().Geom.TotalBBox.Max.X-1, mid.Y)))
	})
}

// TestTabsDropInScene tests that a tab of another window dropped by the
// operating system onto a window where nothing takes it (as onto the
// content of a page) moves to the end of its tabs.
func TestTabsDropInScene(t *testing.T) {
	skipOnWeb(t, "there is one window")
	drag := func(b *Body) *Tabs { return NewTabs(b).SetType(FunctionalTabs) }
	b1 := NewBody("one")
	src := newDragTabs(b1, "A", "B")
	src.DragToWindow = drag
	b2 := NewBody("two")
	NewText(b2).SetText("content")
	dst := newDragTabs(b2, "X")
	dst.DragToWindow = drag
	b1.runAndShowNewWindow()
	b2.runAndShowNewWindow()
	b2.AsyncLock()
	_, tab := src.TabAtIndex(1)
	(&tabDrag{tabs: src, tab: tab}).dropInScene(b2.Scene)
	b2.AsyncUnlock()
	assert.Eventually(t, func() bool {
		b2.AsyncLock()
		defer b2.AsyncUnlock()
		return dst.NumTabs() == 2
	}, 5*time.Second, 10*time.Millisecond)
	b2.AsyncLock()
	assert.Equal(t, []string{"X", "B"}, tabNames(t, dst))
	b2.Close()
	b2.AsyncUnlock()
	b1.AsyncLock()
	assert.Equal(t, []string{"A"}, tabNames(t, src), "its window stays, with another tab")
	b1.Close()
	b1.AsyncUnlock()
}

// currentTabName returns the name of the current tab.
func currentTabName(ts *Tabs) string {
	w, _ := ts.CurrentTab()
	if w == nil {
		return ""
	}
	return w.AsTree().Name
}

// TestTabsByName tests finding, selecting, and recycling tabs by name.
func TestTabsByName(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	ts.NewTab("A")
	ts.NewTab("B")
	RenderImage(b, Locked(b, func() {
		assert.NotNil(t, ts.TabByName("B"))
		assert.Nil(t, ts.TabByName("Z"))
		assert.Equal(t, 1, ts.tabIndexByName("B"))
		assert.Equal(t, -1, ts.tabIndexByName("Z"))
		assert.NotNil(t, ts.SelectTabByName("B"))
		assert.Equal(t, "B", currentTabName(ts))
		assert.Nil(t, ts.SelectTabByName("Z"))

		fr := ts.RecycleTab("A")
		assert.Same(t, ts.TabByName("A"), fr, "an existing tab")
		assert.Equal(t, "A", currentTabName(ts))
		ts.RecycleTab("C")
		assert.Equal(t, 3, ts.NumTabs(), "a new tab")
		assert.Equal(t, "C", currentTabName(ts))

		tx := RecycleTabWidget[Text](ts, "D")
		require.NotNil(t, tx)
		assert.Same(t, tx, RecycleTabWidget[Text](ts, "D"), "the widget of the existing tab")
		_, tab := ts.TabAtIndex(3)
		assert.Equal(t, "D", tab.Label())
	}))
}

// TestTabsDelete tests that deleting a tab keeps the current tab, unless
// it is the one deleted, which selects the one before it.
func TestTabsDelete(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	for _, n := range []string{"A", "B", "C", "D"} {
		ts.NewTab(n)
	}
	closed := -1
	ts.CloseTabFunc = func(idx int) { closed = idx }
	RenderImage(b, Locked(b, func() {
		ts.SelectTabByName("C")
		require.True(t, ts.DeleteTabIndex(0))
		assert.Equal(t, 0, closed)
		assert.Equal(t, "C", currentTabName(ts), "deleting a tab before the current one keeps it")
		require.True(t, ts.DeleteTabIndex(2))
		assert.Equal(t, "C", currentTabName(ts), "deleting a tab after the current one keeps it")
		require.True(t, ts.DeleteTabIndex(1))
		assert.Equal(t, "B", currentTabName(ts), "deleting the current tab selects the one before")
		assert.False(t, ts.DeleteTabIndex(5))
		require.True(t, ts.DeleteTabIndex(0))
		assert.Equal(t, 0, ts.NumTabs())
		w, idx := ts.CurrentTab()
		assert.Nil(t, w)
		assert.Equal(t, -1, idx)
	}))
}

// TestTabKeys tests the keys for the next and previous tabs, which cycle,
// given to the tabs that a widget is in.
func TestTabKeys(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	fa, _ := ts.NewTab("A")
	ts.NewTab("B")
	tf := NewTextField(fa)
	RenderImage(b, Locked(b, func() {
		ts.SelectTabByName("A")
		e := keyEventOf(keymap.NextTab)
		TabKeys(tf, e)
		assert.True(t, e.IsHandled())
		assert.Equal(t, "B", currentTabName(ts))
		TabKeys(tf, keyEventOf(keymap.NextTab))
		assert.Equal(t, "A", currentTabName(ts), "cycles to the first")
		TabKeys(tf, keyEventOf(keymap.PrevTab))
		assert.Equal(t, "B", currentTabName(ts), "and back to the last")
		other := keyEventOf(keymap.Copy)
		TabKeys(tf, other)
		assert.False(t, other.IsHandled())
	}))
}

// keyEventOf returns a key chord event for the first chord of the given
// key function in the active keymap.
func keyEventOf(kf keymap.Functions) *events.Key {
	rn, code, mods, _ := kf.Chord().Decode()
	return events.NewKey(events.KeyChord, rn, code, mods)
}

// directWidget is a widget that renders directly to the window, and counts
// the calls of its LeaveWindow.
type directWidget struct {
	WidgetBase
	left int
}

func (dw *directWidget) LeaveWindow() { dw.left++ }

// TestTabsMoveDirectRender tests that a widget that renders directly to the
// window moves to the scene of the tabs that its tab moves into, and that it
// only leaves its window when those are in another one.
func TestTabsMoveDirectRender(t *testing.T) {
	skipOnWeb(t, "there is one window")
	b := NewBody()
	ts := newDragTabs(b, "A", "B")
	same := newDragTabs(b, "X")
	fr, _ := ts.TabAtIndex(0)
	dw := &directWidget{}
	fr.AddChild(dw)
	b.runAndShowNewWindow()
	b.AsyncLock()
	b.Scene.AddDirectRender(dw)
	other := NewText(b)
	b.Scene.AddDirectRender(other)

	assert.Equal(t, 1, ts.MoveTabTo(0, same, 1))
	assert.Equal(t, []Widget{other, dw}, b.Scene.directRenders)
	assert.Equal(t, 0, dw.left, "in the same window")

	nb := NewBody()
	nt := newDragTabs(nb)
	assert.Equal(t, 0, same.MoveTabTo(1, nt, 0))
	assert.Equal(t, []Widget{other}, b.Scene.directRenders)
	assert.Equal(t, []Widget{dw}, nb.Scene.directRenders)
	assert.Same(t, nb.Scene, dw.Scene)
	assert.Equal(t, 1, dw.left)
	b.Scene.DeleteDirectRender(other)
	b.Close()
	b.AsyncUnlock()
}

// embedTabs is a type that embeds [Tabs], as those of Cogent Lab.
type embedTabs struct{ Tabs }

// TestTabsDropInSceneEmbedded is as [TestTabsDropInScene], for tabs of a type
// that embeds [Tabs].
func TestTabsDropInSceneEmbedded(t *testing.T) {
	skipOnWeb(t, "there is one window")
	b1 := NewBody("one")
	src := newDragTabs(b1, "A", "B")
	b2 := NewBody("two")
	dst := tree.New[embedTabs](b2)
	dst.SetType(FunctionalTabs)
	dst.DragToWindow = func(b *Body) *Tabs { return nil }
	b1.runAndShowNewWindow()
	b2.runAndShowNewWindow()
	b2.AsyncLock()
	_, tab := src.TabAtIndex(1)
	(&tabDrag{tabs: src, tab: tab}).dropInScene(b2.Scene)
	b2.AsyncUnlock()
	assert.Eventually(t, func() bool {
		b2.AsyncLock()
		defer b2.AsyncUnlock()
		return dst.NumTabs() == 1
	}, 5*time.Second, 10*time.Millisecond)
	for _, b := range []*Body{b1, b2} {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}
}

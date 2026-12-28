// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"github.com/stretchr/testify/assert"
)

// tempSplitsFile makes the splits be saved in a temporary file
// for the test.
func tempSplitsFile(t *testing.T) {
	t.Helper()
	skipOnWeb(t, "uses temporary directories of the operating system")
	path := filepath.Join(t.TempDir(), "splits.json")
	old := splitsFilePath
	splitsFilePath = func() string { return path }
	t.Cleanup(func() { splitsFilePath = old })
}

// setScreenName sets the name of the (only) screen of the offscreen
// app for the test.
func setScreenName(t *testing.T, name string) {
	sc := TheApp.Screen(0)
	old := sc.Name
	sc.Name = name
	t.Cleanup(func() { sc.Name = old })
}

// sendWindowEvent sends a window event of the given action to the
// window of the given body, and waits for it to be handled.
func sendWindowEvent(b *Body, act events.WinActions) {
	b.Scene.RenderWindow().SystemWindow.Events().Window(act)
	time.Sleep(100 * time.Millisecond)
}

func TestSplitsLayout(t *testing.T) {
	_, sp := makeSplits(3, 40, 20)
	sp.SetTiles(TileSpan, TileSplit)
	sp.updateSplits()
	sp.SubSplits[1][0], sp.SubSplits[1][1] = 0.25, 0.75
	sp.ToggleHandle(0)
	l := sp.Layout()
	assert.Equal(t, []SplitsTiles{TileSpan, TileSplit}, l.Tiles)
	assert.Equal(t, []float32{0, 1}, l.TileSplits)
	assert.Equal(t, []CollapsedSplit{{-1, 0, 0.5}}, l.Collapsed)

	sp.SetLayout(SplitsLayout{Name: "Row", Tiles: []SplitsTiles{TileSpan, TileSpan, TileSpan}, Splits: []float32{0.2, 0.3, 0.5}})
	assertSplits(t, sp, 0.2, 0.3, 0.5)
	assert.Equal(t, "Row", sp.LayoutName())
	assert.Empty(t, sp.collapsed)

	sp.SetLayout(l)
	assert.Equal(t, l, sp.Layout())
	sp.ToggleHandle(0) // expands it to its size, as it was saved
	assert.Equal(t, []float32{0.5, 0.5}, sp.TileSplits)
}

// TestSplitsSaveName tests saving and restoring the layout of splits
// for each screen, and named layouts.
func TestSplitsSaveName(t *testing.T) {
	tempSplitsFile(t)
	setScreenName(t, "laptop")
	b, sp := makeSplits(3, 40, 20)
	sp.SaveName = "main"
	sp.Layouts = []SplitsLayout{
		{Name: "Wide", Splits: []float32{0.2, 0.4, 0.4}},
		{Name: "Compact", Tiles: []SplitsTiles{TileSpan, TileSplit}, TileSplits: []float32{0.3, 0.7}, SubSplits: [][]float32{{1}, {0.6, 0.4}}},
	}
	var changes int
	sp.OnScreenChange(func(e events.Event) { changes++ })
	AssertRender(t, b, "splits/save-name", func() {
		b.AsyncLock()
		assert.True(t, sp.ApplyLayout("Compact"))
		assert.False(t, sp.ApplyLayout("None"))
		assert.Equal(t, []SplitsTiles{TileSpan, TileSplit}, sp.Tiles)
		assert.Len(t, sp.Parts.Children, 2, "the handles for the tiles")
		b.AsyncUnlock()

		setScreenName(t, "big")
		sendWindowEvent(b, events.WinMove) // moves it to the big screen

		b.AsyncLock()
		assert.Equal(t, 1, changes)
		assert.Equal(t, "Compact", sp.LayoutName(), "no layout for the screen yet")
		sp.ApplyLayout("Wide")
		sp.ToggleHandle(0)
		assertSplits(t, sp, 0, 0.6, 0.4)
		b.AsyncUnlock()

		setScreenName(t, "laptop")
		sendWindowEvent(b, events.WinMove)

		b.AsyncLock()
		assert.Equal(t, 2, changes)
		assert.Equal(t, "Compact", sp.LayoutName(), "restored for the laptop")
		assert.Equal(t, []SplitsTiles{TileSpan, TileSplit}, sp.Tiles)
		assert.InDeltaSlice(t, []float32{0.6, 0.4}, sp.SubSplits[1], 1e-6)
		sp.SaveLayoutAs("Mine")
		assert.Equal(t, []string{"Wide", "Compact", "Mine"}, layoutNames(sp.AllLayouts()))
		b.AsyncUnlock()

		setScreenName(t, "big")
		sendWindowEvent(b, events.WinMove)
		sendWindowEvent(b, events.WinMove) // (same screen: no change)

		b.AsyncLock()
		assert.Equal(t, 3, changes)
		assert.Equal(t, "Wide", sp.LayoutName(), "restored for the big screen")
		assertSplits(t, sp, 0, 0.6, 0.4)
		assert.Equal(t, map[splitSlot]float32{{-1, 0}: 0.2}, sp.collapsed, "with its collapsed size")
		b.AsyncUnlock()
	})

	// a new window of the app has the layout of its screen
	b2, sp2 := makeSplits(3, 40, 20)
	sp2.SaveName = "main"
	AssertRender(t, b2, "splits/save-name-new", func() {
		b2.AsyncLock()
		defer b2.AsyncUnlock()
		assert.Equal(t, "Wide", sp2.LayoutName())
		assertSplits(t, sp2, 0, 0.6, 0.4)
		sp2.layoutName = "Mine"
		sp2.DeleteLayout("Mine")
		assert.Equal(t, "", sp2.LayoutName(), "no longer a named layout")
		assert.Empty(t, sp2.savedSplits().Layouts)
	})
}

// layoutNames returns the names of the given layouts.
func layoutNames(ls []SplitsLayout) []string {
	var names []string
	for _, l := range ls {
		names = append(names, l.Name)
	}
	return names
}

// TestWindowFocusEvents tests that the widgets of a window get
// [events.WindowFocus] and [events.WindowFocusLost] when the window
// gets and loses the focus, only when it changes.
func TestWindowFocusEvents(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Focus")
	var focus, lost int
	tx.OnWindowFocus(func(e events.Event) { focus++ })
	tx.OnWindowFocusLost(func(e events.Event) { lost++ })
	AssertRender(t, b, "events/window-focus", func() {
		assert.Equal(t, 0, focus, "not before it is shown")
		sendWindowEvent(b, events.WinFocusLost)
		sendWindowEvent(b, events.WinFocusLost)
		assert.Equal(t, 1, lost)
		sendWindowEvent(b, events.WinFocus)
		sendWindowEvent(b, events.WinFocus)
		assert.Equal(t, 1, focus)
	})
}

// TestSplitsHandleMenu tests the items of the context menu of handles.
func TestSplitsHandleMenu(t *testing.T) {
	tempSplitsFile(t)
	setScreenName(t, "laptop")
	_, sp := makeSplits(3, 40, 20)
	sp.SetSplits(0, 0.5, 0.5)
	items := func() []string {
		m := NewScene()
		sp.handleMenu(m, 0)
		var texts []string
		for _, c := range m.Children {
			switch w := c.(type) {
			case *FuncButton:
				texts = append(texts, w.Text)
			case *Button:
				texts = append(texts, w.Text)
			case *Separator:
				texts = append(texts, "-")
			}
		}
		return texts
	}
	assert.Equal(t, []string{"Expand left", "Collapse right", "Even sizes"}, items())
	sp.Layouts = []SplitsLayout{{Name: "Wide", Splits: []float32{0.2, 0.4, 0.4}}}
	sp.SaveName = "menu"
	assert.Equal(t, []string{"Expand left", "Collapse right", "Even sizes", "-", "Wide", "Save layout as"}, items())
	sp.SaveLayoutAs("Mine")
	assert.Equal(t, []string{"Expand left", "Collapse right", "Even sizes", "-", "Wide", "Mine", "Save layout as", "Delete layout"}, items())
}

// TestSplitsNewWindow tests that the saved layout is restored in a new
// window, whose scene is first updated before there is a window, and that a
// change is sent for it. The scene is updated again once there is a window on
// the offscreen platform, unlike on desktop, so the first update is tested.
func TestSplitsNewWindow(t *testing.T) {
	skipOnWeb(t, "there is one window")
	tempSplitsFile(t)
	setScreenName(t, "laptop")
	first := "" // the layout at the first update
	run := func() (*Body, *Splits, *atomic.Int32) {
		first = ""
		b, sp := makeSplits(3, 40, 20)
		sp.SaveName = "main"
		sp.Layouts = []SplitsLayout{
			{Name: "Wide", Splits: []float32{0.2, 0.4, 0.4}},
			{Name: "Compact", Tiles: []SplitsTiles{TileSpan, TileSplit}, Splits: []float32{0.3, 0.6, 0.4}},
		}
		sp.SetLayout(sp.Layouts[0])
		changes := &atomic.Int32{}
		sp.OnChange(func(e events.Event) { changes.Add(1) })
		sp.Parts.Updater(func() { // (after that of the splits)
			if first == "" {
				first = sp.LayoutName()
				assert.Nil(t, sp.Scene.RenderWindow())
			}
		})
		b.NewWindow().Run()
		b.AsyncLock() // (once it is shown)
		b.AsyncUnlock()
		return b, sp, changes
	}
	b, sp, changes := run()
	b.AsyncLock()
	assert.Equal(t, "Wide", sp.LayoutName(), "nothing is saved")
	assert.Zero(t, changes.Load())
	sp.ApplyLayout("Compact")
	sw := b.Scene.RenderWindow().SystemWindow
	b.AsyncUnlock()
	sw.CloseReq()

	b, sp, changes = run()
	assert.Eventually(t, func() bool { return changes.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	b.AsyncLock()
	assert.Equal(t, "Compact", sp.LayoutName())
	assert.Equal(t, "Compact", first)
	assertSplits(t, sp, 0.3, 0.6, 0.4)
	sw = b.Scene.RenderWindow().SystemWindow
	b.AsyncUnlock()
	sw.CloseReq()
}

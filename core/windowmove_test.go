// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/driver/offscreen"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// TestWindowDragTitle tests that a widget with [abilities.WindowDrag], as a
// custom title bar, gets the slides and double clicks over its title text,
// which would otherwise select the text, while a button in it still gets
// its clicks.
func TestWindowDragTitle(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be moved")
	movablePlatforms[system.Offscreen] = true
	defer delete(movablePlatforms, system.Offscreen)
	b := NewBody()
	bar := NewFrame(b)
	bar.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.WindowDrag)
	})
	title := NewText(bar).SetText("A custom title bar")
	bt := NewButton(bar).SetText("Close")
	slides, doubles, clicks := 0, 0, 0
	bar.On(events.SlideStart, func(e events.Event) { slides++ })
	bar.On(events.DoubleClick, func(e events.Event) { doubles++ })
	bt.OnClick(func(e events.Event) { clicks++ })
	var tp, bp image.Point
	center := func(w Widget) image.Point {
		bb := w.AsWidget().Geom.TotalBBox
		return bb.Min.Add(bb.Max).Div(2)
	}
	RenderImage(b, Locked(b, func() {
		assert.True(t, bar.AbilityIs(abilities.Slideable), "window drag widgets are slideable")
		tp, bp = center(title), center(bt)
	}), func() {
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Left, tp, 0)
		for i := 1; i <= 10; i++ {
			time.Sleep(20 * time.Millisecond)
			ev.MouseMove(tp.Add(image.Pt(5*i, 0)))
		}
		ev.MouseButton(events.MouseUp, events.Left, tp.Add(image.Pt(50, 0)), 0)
		time.Sleep(DynamicsSettings.DoubleClickInterval + 50*time.Millisecond)
		for range 2 {
			ev.MouseButton(events.MouseDown, events.Left, tp, 0)
			ev.MouseButton(events.MouseUp, events.Left, tp, 0)
		}
		time.Sleep(DynamicsSettings.DoubleClickInterval + 50*time.Millisecond)
		ev.MouseButton(events.MouseDown, events.Left, bp, 0)
		ev.MouseButton(events.MouseUp, events.Left, bp, 0)
		time.Sleep(100 * time.Millisecond)
	}, Locked(b, func() {
		assert.Equal(t, 1, slides, "the drag over the title slides the bar")
		assert.Equal(t, 1, doubles, "the double click on the title goes to the bar")
		assert.Equal(t, 1, clicks, "the button gets its click")
	}))
}

// TestBorderlessEdges tests the edges of a resizable [Stage.Borderless]
// window, which resize it, and the cursors for them.
func TestBorderlessEdges(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be moved")
	movablePlatforms[system.Offscreen] = true
	defer delete(movablePlatforms, system.Offscreen)
	b := NewBody()
	NewText(b).SetText("Borderless")
	b.Scene.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(200))
	})
	RenderImage(b, Locked(b, func() {
		w := b.Scene.RenderWindow()
		sw := w.SystemWindow
		assert.Equal(t, windowEdges(0), w.borderlessEdges(image.Pt(0, 0)), "not borderless")
		flags := &sw.(*offscreen.Window).Flgs
		flags.SetFlag(true, system.Borderless)
		sz := sw.Size()
		m := sz.Div(2)
		assert.Equal(t, windowEdges(0), w.borderlessEdges(m))
		assert.Equal(t, edgeLeft, w.borderlessEdges(image.Pt(1, m.Y)))
		assert.Equal(t, edgeRight, w.borderlessEdges(image.Pt(sz.X-1, m.Y)))
		assert.Equal(t, edgeTop|edgeLeft, w.borderlessEdges(image.Pt(0, 0)))
		assert.Equal(t, edgeBottom|edgeRight, w.borderlessEdges(sz.Sub(image.Pt(1, 1))))
		assert.Equal(t, image.Pt(-1, -1), (edgeTop | edgeLeft).direction())
		assert.Equal(t, image.Pt(1, 0), edgeRight.direction())
		assert.Equal(t, image.Pt(0, 1), edgeBottom.direction())
		assert.Equal(t, cursors.ResizeNWSE, edgesCursor(edgeTop|edgeLeft))
		assert.Equal(t, cursors.ResizeNESW, edgesCursor(edgeTop|edgeRight))
		assert.Equal(t, cursors.ResizeEW, edgesCursor(edgeRight))
		flags.SetFlag(true, system.FixedSize)
		assert.Equal(t, windowEdges(0), w.borderlessEdges(image.Pt(0, 0)), "not resizable")
	}))
}

// TestBorderlessTopBar tests that the top bar of a window moves it, and
// that that of a [Stage.Borderless] window has the buttons to close,
// minimize, and maximize it.
func TestBorderlessTopBar(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be moved")
	movablePlatforms[system.Offscreen] = true
	defer delete(movablePlatforms, system.Offscreen)
	b := NewBody()
	NewText(b).SetText("Main")
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	d := NewBody("Borderless")
	d.AddTopBar(func(bar *Frame) {
		NewToolbar(bar).Maker(func(p *tree.Plan) {
			tree.Add(p, func(w *Button) { w.SetText("Action") })
		})
	})
	NewText(d).SetText("Content")
	b.AsyncLock()
	d.RunWindow() // borderless by default, as it has a top bar
	b.AsyncUnlock()
	b.waitNoEvents(rw)
	time.Sleep(200 * time.Millisecond)
	d.AsyncLock()
	defer d.AsyncUnlock()
	bar := d.Scene.ChildByName("top-bar").(*Frame)
	assert.True(t, bar.AbilityIs(abilities.WindowDrag), "the top bar moves the window")
	wb := bar.ChildByName("window-buttons").(*Frame)
	assert.Equal(t, 3, wb.NumChildren())
	assert.NotEqual(t, styles.DisplayNone, wb.Styles.Display)
	assert.True(t, wb == bar.Child(bar.NumChildren()-1), "the window buttons are on the right")
	title, ok := bar.Child(0).(*Text)
	if assert.True(t, ok, "a secondary window shows its title") {
		assert.Equal(t, "Borderless", title.Text)
	}
	d.Scene.SetMaximized(false) // (does nothing offscreen)
	d.Close()
}

// TestBorderlessDefault tests that a window is [Stage.Borderless] by default
// if it has a top bar, and that only secondary ones display their title.
func TestBorderlessDefault(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be moved")
	topBar := func() *Body {
		b := NewBody("Title")
		b.AddTopBar(func(bar *Frame) {})
		return b
	}
	assert.False(t, NewBody().NewWindow().Borderless)
	st := topBar().NewWindow()
	assert.True(t, st.Borderless)
	assert.False(t, st.DisplayTitle)
	assert.False(t, st.displayBorderlessTitle().DisplayTitle, "only on desktop platforms")

	movablePlatforms[system.Offscreen] = true
	defer delete(movablePlatforms, system.Offscreen)
	assert.True(t, topBar().NewWindow().displayBorderlessTitle().DisplayTitle)
	assert.False(t, topBar().NewWindow().SetBorderless(false).displayBorderlessTitle().DisplayTitle)
	assert.False(t, NewBody().NewWindow().displayBorderlessTitle().DisplayTitle)
}

// TestBorderlessDialogDefault tests that a dialog in its own window is
// [Stage.Borderless] by default if it has a top bar, as other windows,
// and that dialogs within a window are not.
func TestBorderlessDialogDefault(t *testing.T) {
	ctx := NewBody()
	topBar := func() *Body {
		b := NewBody("Title")
		b.AddTopBar(func(bar *Frame) {})
		return b
	}
	assert.True(t, topBar().NewWindowDialog(ctx).Borderless)
	assert.False(t, NewBody("Title").NewWindowDialog(ctx).Borderless)
	assert.False(t, topBar().NewFullDialog(ctx).Borderless)
	assert.False(t, topBar().NewDialog(ctx).Borderless)
}

// TestMacWindowButtons tests that the window buttons of macOS show
// their icons when the mouse is over them.
func TestMacWindowButtons(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be moved")
	movablePlatforms[system.Offscreen] = true
	macWindowButtons = true
	defer func() {
		delete(movablePlatforms, system.Offscreen)
		macWindowButtons = false
	}()
	b := NewBody()
	NewText(b).SetText("Main")
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	d := NewBody("Borderless")
	d.AddTopBar(func(bar *Frame) {
		NewToolbar(bar).Maker(func(p *tree.Plan) {
			tree.Add(p, func(w *Button) { w.SetText("Action") })
		})
	})
	NewText(d).SetText("Content")
	b.AsyncLock()
	d.RunWindow() // (with its title, as a secondary window)
	b.AsyncUnlock()
	b.waitNoEvents(rw)
	time.Sleep(200 * time.Millisecond)
	d.AsyncLock()
	bar := d.Scene.ChildByName("top-bar").(*Frame)
	wb := bar.ChildByName("window-buttons").(*Frame)
	assert.True(t, wb == bar.Child(0), "the window buttons are on the left")
	_, ok := bar.Child(1).(*Text)
	assert.True(t, ok, "the title is after them")
	close := wb.Child(0).(*Button)
	iconAlpha := func() uint8 {
		_, _, _, a := close.Styles.Color.At(0, 0).RGBA()
		return uint8(a >> 8)
	}
	assert.Zero(t, iconAlpha(), "no icons until the mouse is over the buttons")
	pos := close.Geom.TotalBBox.Min.Add(close.Geom.TotalBBox.Size().Div(2))
	d.AsyncUnlock()
	ev := d.Scene.RenderWindow().SystemWindow.Events()
	ev.MouseMove(pos)
	time.Sleep(300 * time.Millisecond)
	d.AsyncLock()
	assert.NotZero(t, iconAlpha(), "icons with the mouse over the buttons")
	d.AsyncUnlock()
	ev.MouseMove(image.Pt(pos.X+120, pos.Y+40)) // (in the content)
	time.Sleep(300 * time.Millisecond)
	d.AsyncLock()
	assert.Zero(t, iconAlpha(), "no icons once the mouse leaves")
	d.Close()
	d.AsyncUnlock()
}

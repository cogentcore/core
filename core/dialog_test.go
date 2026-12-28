// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"slices"
	"strconv"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDialogMessage(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300))
	})
	AssertRender(t, b, "dialog/message", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		MessageDialog(b, "Something happened", "Message")
	})
}

// TestDialogMinSize tests that the [Stage.MinSize] of a dialog sets its
// minimum initial size, in dp, larger than its content.
func TestDialogMinSize(t *testing.T) {
	defer TrackWindows()()
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1000), units.Dp(800)) })
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	sizeOf := func(minSize math32.Vector2) image.Point {
		d := NewBody()
		NewText(d).SetText("Small")
		b.AsyncLock()
		st := d.NewDialog(b).SetMinSize(minSize).Run()
		b.AsyncUnlock()
		b.waitNoEvents(rw)
		b.AsyncLock()
		defer b.AsyncUnlock()
		sz := st.Scene.SceneGeom.Size
		st.ClosePopup()
		d.Close()
		return sz
	}
	dp := b.Scene.Styles.UnitContext.Dp(1)
	small := sizeOf(math32.Vector2{})
	assert.Less(t, float32(small.X), 700*dp, "the default")
	big := sizeOf(math32.Vec2(700, 500))
	assert.GreaterOrEqual(t, float32(big.X), 700*dp)
	assert.GreaterOrEqual(t, float32(big.Y), 500*dp)
}

// TestDialogNoMinSize tests that a dialog without [Stage.UseMinSize] is
// the size of its content, so that a text field that grows is only as wide
// as the other content, a grid of buttons (#1326).
func TestDialogNoMinSize(t *testing.T) {
	defer TrackWindows()()
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1000), units.Dp(800)) })
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	d := NewBody()
	tf := NewTextField(d)
	tf.Styler(func(s *styles.Style) { s.Min.X.Zero() })
	grid := NewFrame(d)
	grid.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 3
	})
	for i := range 9 {
		NewButton(grid).SetText(strconv.Itoa(i))
	}
	b.AsyncLock()
	st := d.NewDialog(b).SetUseMinSize(false).Run()
	b.AsyncUnlock()
	b.waitNoEvents(rw)
	b.AsyncLock()
	defer b.AsyncUnlock()
	gw := grid.Geom.Size.Actual.Total.X
	assert.InDelta(t, gw, tf.Geom.Size.Actual.Total.X, 2, "the text field is as wide as the grid")
	st.ClosePopup()
	d.Close()
}

// TestDialogWindowCloseFromOwnLoop tests that a dialog in a new window that
// is closed by its own event loop, as by a key that presses its OK button,
// is removed from the windows, and its event loop stops: its system window
// is closed before the loop gets the close event, so it cannot be locked
// then. It stayed, keeping the keyboard focus of the system from the
// window behind it.
func TestDialogWindowCloseFromOwnLoop(t *testing.T) {
	skipOnWeb(t, "there is one window")
	b := NewBody()
	b.runAndShowNewWindow()
	defer func() {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}()
	d := NewBody("dialog")
	NewText(d).SetText("Dialog")
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar)
	})
	showed := make(chan struct{})
	d.OnFinal(events.Show, func(e events.Event) { close(showed) })
	b.AsyncLock()
	d.NewWindowDialog(b).Run()
	b.AsyncUnlock()
	<-showed
	dw := d.Scene.RenderWindow()
	assert.NotSame(t, b.Scene.RenderWindow(), dw, "in a new window")
	dw.SystemWindow.Events().KeyChord(0, key.CodeReturnEnter, key.Meta) // the OK button
	deadline := time.Now().Add(5 * time.Second)
	for slices.Contains(AllRenderWindows.windows(), dw) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.NotContains(t, AllRenderWindows.windows(), dw, "the dialog window is closed")
}

// TestDialogMoveResize tests moving and resizing a dialog in its window by
// dragging its move and resize handles, which keep sliding when the mouse
// leaves the dialog.
func TestDialogMoveResize(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(500)) })
	var st *Stage
	var pos0, pos1 image.Point
	var size0 image.Point
	handle := func(name string) image.Point {
		b.AsyncLock()
		defer b.AsyncUnlock()
		h := st.Scene.Parts.ChildByName(name)
		require.NotNil(t, h, name)
		bb := h.(Widget).AsWidget().Geom.TotalBBox
		return bb.Min.Add(bb.Max).Div(2).Add(st.Scene.SceneGeom.Pos) // the center
	}
	RenderImage(b, Locked(b, func() { // (the image is not compared: the assertions check the geometry)
		d := NewBody("Dialog")
		NewText(d).SetText("Move and resize me")
		st = d.NewDialog(b).Run()
	}), Locked(b, func() {
		pos0 = st.Scene.SceneGeom.Pos
		size0 = st.Scene.SceneGeom.Size
	}), func() {
		from := handle("move")
		DragMouse(b, from, from.Add(image.Pt(-40, -30)))
	}, Locked(b, func() {
		pos1 = st.Scene.SceneGeom.Pos
		assert.Less(t, pos1.X, pos0.X, "moved left")
		assert.Less(t, pos1.Y, pos0.Y, "moved up")
	}), func() {
		from := handle("resize")
		DragMouse(b, from, from.Add(image.Pt(30, 20)))
	}, Locked(b, func() {
		assert.Greater(t, st.Scene.SceneGeom.Size.X, size0.X, "wider")
		assert.Greater(t, st.Scene.SceneGeom.Size.Y, size0.Y, "taller")
	}), func() {
		from := handle("move")
		// beyond the left edge, quickly (from where it is, as the window is
		// larger on the web)
		DragMouse(b, from, from.Add(image.Pt(-pos1.X-50, -60)))
	}, Locked(b, func() {
		pos := st.Scene.SceneGeom.Pos
		assert.Equal(t, 0, pos.X, "kept in the window")
		assert.Less(t, pos.Y, pos1.Y, "moved up")
		assert.GreaterOrEqual(t, pos.Y, 0, "kept in the window")
	}))
}

// TestTopScene tests getting the scene on top of a window: the window,
// a dialog in it, and a menu over the dialog.
func TestTopScene(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300)) })
	RenderImage(b, Locked(b, func() {
		assert.Equal(t, b.Scene, TopScene(b))
		d := NewBody("Dialog")
		bt := NewButton(d).SetText("Menu")
		bt.SetMenu(func(m *Scene, _ image.Point) { NewButton(m).SetText("Item") })
		d.AddBottomBar(func(bar *Frame) { d.AddOK(bar) })
		d.RunDialog(b)
	}), Locked(b, func() {
		top := TopScene(b)
		require.NotNil(t, top)
		assert.Equal(t, "Dialog", top.Body.Title)
		bt := ButtonByText(top, "Menu")
		require.NotNil(t, bt)
		bt.Send(events.Click)
	}), Locked(b, func() {
		top := TopScene(b)
		require.NotNil(t, ButtonByText(top, "Item"), "the menu")
		assert.Nil(t, ButtonByText(top, "Menu"))
	}))
}

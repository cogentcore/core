// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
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
	for slices.Contains(AllRenderWindows.Windows(), dw) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.NotContains(t, AllRenderWindows.Windows(), dw, "the dialog window is closed")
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

func newBodyForSnackbar() *Body {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300))
	})
	return b
}

func TestSnackbarCustom(t *testing.T) {
	b := newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "text"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").RunSnackbar(b)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "button"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").AddSnackbarButton("Refresh").RunSnackbar(b)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "icon"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").AddSnackbarIcon(icons.Close).RunSnackbar(b)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "button-icon"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").AddSnackbarButton("Refresh").AddSnackbarIcon(icons.Close).RunSnackbar(b)
	})
}

func TestSnackbarMessage(t *testing.T) {
	b := newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "message"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		MessageSnackbar(b, "New messages loaded")
	})
}

func TestSnackbarError(t *testing.T) {
	b := newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "no-error"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ErrorSnackbar(b, nil)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "error"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ErrorSnackbar(b, errors.New("file not found"))
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "error-label"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ErrorSnackbar(b, errors.New("file not found"), "Error loading page")
	})
}

// TestSnackbarTime tests that a snackbar is shown until its timeout, after
// which it is removed, and that a new snackbar replaces the one shown.
// A snackbar that is shown has no timeout, and the removal is waited for,
// so that the result does not depend on how fast the test runs.
func TestSnackbarTime(t *testing.T) {
	ptimeout := DynamicsSettings.SnackbarTimeout
	defer func() {
		DynamicsSettings.SnackbarTimeout = ptimeout
	}()
	for _, expired := range []bool{false, true} {
		name := "shown"
		DynamicsSettings.SnackbarTimeout = 0
		if expired {
			name = "expired"
			DynamicsSettings.SnackbarTimeout = time.Millisecond
		}
		b := newBodyForSnackbar()
		NewText(b).SetText(name)
		AssertRender(t, b, filepath.Join("snackbar", name), func() {
			b.AsyncLock()
			st := NewBody().AddSnackbarText("Test").RunSnackbar(b)
			b.AsyncUnlock()
			if expired {
				waitStageDeleted(b, st)
			}
		})
	}

	DynamicsSettings.SnackbarTimeout = 0
	b := newBodyForSnackbar()
	NewText(b).SetText("two")
	AssertRender(t, b, filepath.Join("snackbar", "two"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		MessageSnackbar(b, "Test One")
		MessageSnackbar(b, "Test Two")
	})
}

// waitStageDeleted waits until the given popup stage in the window of the
// given body has been deleted, as when its timeout has passed.
func waitStageDeleted(b *Body, st *Stage) {
	for {
		b.AsyncLock()
		deleted := st.Main == nil
		b.AsyncUnlock()
		if deleted {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// TestSnackbarClosedMenu tests that a snackbar whose context is in a menu
// that has been closed is shown in the window, instead of panicking.
func TestSnackbarClosedMenu(t *testing.T) {
	b := newBodyForSnackbar()
	NewText(b).SetText("closed menu")
	AssertRender(t, b, filepath.Join("snackbar", "closed-menu"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		menu := NewMenu(func(m *Scene, pos image.Point) {
			NewButton(m).SetText("Item")
		}, b, image.Point{})
		menu.Run()
		m := menu.Scene
		if !menu.ClosePopup() {
			t.Fatal("menu not closed")
		}
		ErrorSnackbar(m, errors.New("file not found"))
		top := b.Scene.Stage.popups.top()
		if top == nil || top.Type != SnackbarStage {
			t.Fatal("snackbar not shown in the window")
		}
	})
}

// snackbarStages returns the snackbar stages of the window of the given
// body, oldest first. Call with the async lock.
func snackbarStages(b *Body) []*Stage {
	var snacks []*Stage
	for _, st := range b.Scene.Stage.Main.popups.stack.Values {
		if st.Type == SnackbarStage {
			snacks = append(snacks, st)
		}
	}
	return snacks
}

// sourcedSnackbar runs a message snackbar whose source is its text, as
// if each one were made at a different place in the code.
func sourcedSnackbar(b *Body, text string) {
	NewBody().AddSnackbarText(text).newSnackbar(b, text).Run()
}

// TestSnackbarUpdate tests that a snackbar made at the same place in the
// code as one that is shown replaces it, as an update of it, as when
// zooming repeatedly, while one made at another place is stacked.
func TestSnackbarUpdate(t *testing.T) {
	ptimeout := DynamicsSettings.SnackbarTimeout
	defer func() { DynamicsSettings.SnackbarTimeout = ptimeout }()
	DynamicsSettings.SnackbarTimeout = 0
	b := newBodyForSnackbar()
	NewText(b).SetText("update")
	text := func(st *Stage) string { return st.Scene.Body.Child(0).(*Text).Text }
	RenderImage(b, func() {}, Locked(b, func() {
		MessageSnackbar(b, "Other")
		for i := range 5 {
			MessageSnackbar(b, fmt.Sprintf("Zoom %d", i))
		}
	}), Locked(b, func() {
		snacks := snackbarStages(b)
		require.Len(t, snacks, 2)
		assert.Equal(t, "Other", text(snacks[0]))
		assert.Equal(t, "Zoom 4", text(snacks[1]))
		for i := range 3 {
			NewBody().AddSnackbarText(fmt.Sprintf("Run %d", i)).RunSnackbar(b)
		}
		snacks = snackbarStages(b)
		require.Len(t, snacks, 3)
		assert.Equal(t, "Run 2", text(snacks[2]))
	}))
}

// TestSnackbarStack tests that snackbars are shown at the same time,
// stacked with the newest at the bottom, that they move down when one
// goes away, and that the oldest ones go away when they do not fit (#1508).
func TestSnackbarStack(t *testing.T) {
	ptimeout := DynamicsSettings.SnackbarTimeout
	defer func() { DynamicsSettings.SnackbarTimeout = ptimeout }()
	DynamicsSettings.SnackbarTimeout = 0
	b := newBodyForSnackbar()
	NewText(b).SetText("stack")
	RenderImage(b, func() {}, Locked(b, func() {
		for i := range 3 {
			sourcedSnackbar(b, fmt.Sprintf("Message %d", i))
		}
	}), Locked(b, func() {
		snacks := snackbarStages(b)
		require.Len(t, snacks, 3)
		bottom := b.Scene.SceneGeom.Bounds().Max.Y
		for i, st := range snacks {
			g := st.Scene.SceneGeom
			assert.LessOrEqual(t, g.Pos.Y+g.Size.Y, bottom, "in the scene")
			if i > 0 {
				prev := snacks[i-1].Scene.SceneGeom
				assert.LessOrEqual(t, prev.Pos.Y+prev.Size.Y, g.Pos.Y, "older above, not overlapping")
			}
		}
		newest := snacks[2].Scene.SceneGeom.Pos.Y
		middle := snacks[1].Scene.SceneGeom.Pos.Y
		snacks[2].ClosePopup()
		snacks = snackbarStages(b)
		require.Len(t, snacks, 2)
		assert.Equal(t, newest, snacks[1].Scene.SceneGeom.Pos.Y, "moved down")
		assert.Greater(t, snacks[0].Scene.SceneGeom.Pos.Y, middle-1-snacks[0].Scene.SceneGeom.Size.Y, "moved down")

		for i := range 40 {
			sourcedSnackbar(b, fmt.Sprintf("More %d", i))
		}
		snacks = snackbarStages(b)
		assert.Less(t, len(snacks), 40, "the oldest are gone")
		assert.Greater(t, len(snacks), 1)
		top := b.Scene.SceneGeom.Bounds().Min.Y
		for _, st := range snacks {
			assert.GreaterOrEqual(t, st.Scene.SceneGeom.Pos.Y, top, "in the scene")
		}
		assert.Equal(t, "More 39", snacks[len(snacks)-1].Scene.Body.Child(0).(*Text).Text, "the newest is kept")
	}))
}

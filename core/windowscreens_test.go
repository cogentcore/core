// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/system/driver/offscreen"
	"github.com/stretchr/testify/assert"
)

// useWindowGeometry makes the window geometries saved and restored in the
// test, with the given delay for the system to move the windows.
func useWindowGeometry(t *testing.T, settle time.Duration) *windowGeometrySaver {
	t.Helper()
	skipOnWeb(t, "the window is the page, whose geometry is not saved")
	ws := &theWindowGeometrySaver
	set := func(on bool, delay time.Duration) time.Duration {
		ws.mu.Lock()
		defer ws.mu.Unlock()
		old := ws.settleDelay
		ws.offscreen, ws.settleDelay, ws.config = on, delay, ""
		ws.recentDelay, ws.recent = 0, nil
		ws.screensGone, ws.restoring = false, false
		return old
	}
	old := set(true, settle)
	t.Cleanup(func() { set(false, old) })
	return ws
}

// systemGeometry sets the geometry of the window of the given body, as
// the system does, and as when the user moves and resizes it.
func systemGeometry(b *Body, pos, size image.Point) {
	w := b.Scene.RenderWindow().SystemWindow.(*offscreen.Window)
	w.GeomMu.Lock()
	w.Pos, w.PixelSize, w.WnSize = pos, size, size
	w.GeomMu.Unlock()
	w.Event.WindowResize()
	w.Event.Window(events.WinMove)
	time.Sleep(100 * time.Millisecond)
}

// restoredGeometry returns the geometry that was last set for the window.
func restoredGeometry(b *Body) (pos, size image.Point) {
	w := b.Scene.RenderWindow().SystemWindow.(*offscreen.Window)
	return w.Position(nil), w.WinSize()
}

// TestWindowGeometryScreensChanged tests that a window gets the geometry back
// that it last had with the current screens, when a monitor is unplugged
// and plugged in again, although the system moves and resizes it then.
func TestWindowGeometryScreensChanged(t *testing.T) {
	settle := 400 * time.Millisecond
	useWindowGeometry(t, settle)
	id := time.Now().UnixNano()
	both, laptop := fmt.Sprintf("both %d", id), fmt.Sprintf("laptop %d", id)
	setScreenName(t, both)
	b := NewBody(fmt.Sprintf("Screens test %d", id))
	NewButton(b).SetText("Test")
	RenderImage(b, func() {
		bigPos, bigSize := image.Pt(20, 30), image.Pt(700, 500)
		systemGeometry(b, bigPos, bigSize)

		// unplugged: nothing is saved for the laptop screen yet, so it only
		// fits in it, which the system does not do
		setScreenName(t, laptop)
		systemGeometry(b, image.Pt(20, 30), image.Pt(1000, 500))
		sendWindowEvent(b, events.ScreenUpdate)
		pos, size := restoredGeometry(b)
		assert.Equal(t, image.Pt(0, 30), pos)
		assert.Equal(t, image.Pt(800, 500), size)
		time.Sleep(2 * settle)

		// the user arranges it for the laptop
		smallPos, smallSize := image.Pt(5, 8), image.Pt(400, 300)
		systemGeometry(b, smallPos, smallSize)

		// plugged in: the system moves it before the event, and again after
		setScreenName(t, both)
		systemGeometry(b, image.Pt(50, 60), image.Pt(200, 150))
		sendWindowEvent(b, events.ScreenUpdate)
		systemGeometry(b, image.Pt(51, 61), image.Pt(201, 151))
		time.Sleep(2 * settle)
		pos, size = restoredGeometry(b)
		assert.Equal(t, bigPos, pos)
		assert.Equal(t, bigSize, size)

		// unplugged again
		systemGeometry(b, bigPos, bigSize)
		setScreenName(t, laptop)
		sendWindowEvent(b, events.ScreenUpdate)
		time.Sleep(2 * settle)
		pos, size = restoredGeometry(b)
		assert.Equal(t, smallPos, pos)
		assert.Equal(t, smallSize, size)

		// an event with the same screens, as for the color theme, keeps
		// the geometry of the window
		systemGeometry(b, image.Pt(7, 9), image.Pt(410, 310))
		sendWindowEvent(b, events.ScreenUpdate)
		time.Sleep(2 * settle)
		pos, size = restoredGeometry(b)
		assert.Equal(t, image.Pt(7, 9), pos)
		assert.Equal(t, image.Pt(410, 310), size)
	})
}

// TestWindowGeometryScreensGone tests that a window gets its geometry back
// when the only screen is there again after there were none, as when it was
// asleep with the lid of a laptop closed, although it is the same one as
// before: what the system does to the window meanwhile was recorded for it.
func TestWindowGeometryScreensGone(t *testing.T) {
	settle := 200 * time.Millisecond
	ws := useWindowGeometry(t, settle)
	app := offscreen.TheApp
	id := time.Now().UnixNano()
	screen := fmt.Sprintf("only %d", id)
	back := func() { app.SetScreensChanged(app.ScreenList()) }
	t.Cleanup(back)
	setScreenName(t, screen)
	title := fmt.Sprintf("Screens gone %d", id)
	b := NewBody(title)
	NewButton(b).SetText("Test")
	RenderImage(b, func() {
		pos, size := image.Pt(24, 62), image.Pt(700, 500)
		sysPos, sysSize := image.Pt(0, 110), image.Pt(300, 105)
		check := func(msg string) {
			t.Helper()
			gpos, gsize := restoredGeometry(b)
			assert.Equal(t, pos, gpos, msg)
			assert.Equal(t, size, gsize, msg)
			wg, _ := ws.get(title, "")
			if assert.NotNil(t, wg, msg) {
				assert.Equal(t, pos, wg.Pos, msg)
				assert.Equal(t, size, wg.Size, msg)
			}
		}
		systemGeometry(b, pos, size)
		check("arranged")

		// the system moves it while there are none, and late after
		app.SetScreensGone()
		sendWindowEvent(b, events.ScreenUpdate)
		systemGeometry(b, sysPos, sysSize)
		back()
		sendWindowEvent(b, events.ScreenUpdate)
		systemGeometry(b, sysPos, sysSize)
		time.Sleep(settle + settle/2)
		systemGeometry(b, sysPos, sysSize)
		time.Sleep(3 * settle)
		check("back")

		// only known after they are back
		app.SetScreensGone()
		back()
		systemGeometry(b, sysPos, sysSize)
		time.Sleep(4 * settle)
		check("known late")

		// a placeholder without a name instead of none
		setScreenName(t, "")
		systemGeometry(b, sysPos, sysSize)
		time.Sleep(2 * settle)
		setScreenName(t, screen)
		sendWindowEvent(b, events.ScreenUpdate)
		time.Sleep(4 * settle)
		check("placeholder")

		// the system moves it before the screens are known to be gone
		time.Sleep(settle)
		ws.mu.Lock()
		ws.recentDelay, ws.recent = settle, nil
		ws.mu.Unlock()
		systemGeometry(b, sysPos, sysSize)
		app.SetScreensGone()
		sendWindowEvent(b, events.ScreenUpdate)
		time.Sleep(2 * settle)
		back()
		sendWindowEvent(b, events.ScreenUpdate)
		time.Sleep(4 * settle)
		check("moved before")

		// the user can arrange it again
		pos, size = image.Pt(30, 40), image.Pt(600, 400)
		systemGeometry(b, pos, size)
		time.Sleep(2 * settle)
		check("arranged again")
	})
}

// TestWindowGeometryTitle tests that a window gets the geometry saved for
// its new title when that changes, as when a project is opened in it, and that
// otherwise its current one is saved for the new title.
func TestWindowGeometryTitle(t *testing.T) {
	ws := useWindowGeometry(t, 100*time.Millisecond)
	id := time.Now().UnixNano()
	setScreenName(t, fmt.Sprintf("title %d", id))
	blank, project := fmt.Sprintf("Title blank %d", id), fmt.Sprintf("Title project %d", id)
	b := NewBody(blank)
	NewButton(b).SetText("Test")
	RenderImage(b, func() {
		setTitle := func(title string) {
			b.AsyncLock()
			b.SetTitle(title)
			b.AsyncUnlock()
			time.Sleep(100 * time.Millisecond)
		}
		blankPos, blankSize := image.Pt(20, 30), image.Pt(700, 500)
		systemGeometry(b, blankPos, blankSize)

		// nothing is saved for the project yet
		setTitle(project)
		wg, _ := ws.get(project, "")
		if assert.NotNil(t, wg) {
			assert.Equal(t, blankPos, wg.Pos)
			assert.Equal(t, blankSize, wg.Size)
		}
		projectPos, projectSize := image.Pt(5, 8), image.Pt(400, 300)
		systemGeometry(b, projectPos, projectSize)

		setTitle(blank)
		pos, size := restoredGeometry(b)
		assert.Equal(t, blankPos, pos)
		assert.Equal(t, blankSize, size)

		setTitle(project)
		pos, size = restoredGeometry(b)
		assert.Equal(t, projectPos, pos)
		assert.Equal(t, projectSize, size)
	})
}

// TestScreenChangeAllWindows tests that the widgets of all windows get
// [events.ScreenChange] when the screens change, for which only the first
// window gets an event, and also for the first change.
func TestScreenChangeAllWindows(t *testing.T) {
	skipOnWeb(t, "there is one window")
	setScreenName(t, "laptop")
	b := NewBody("Screens first")
	first, second := 0, 0
	NewButton(b).SetText("Test").On(events.ScreenChange, func(e events.Event) { first++ })
	RenderImage(b, func() {
		b.AsyncLock()
		d := NewBody("Screens second")
		NewButton(d).SetText("Test").On(events.ScreenChange, func(e events.Event) { second++ })
		d.NewWindow().SetNewWindow(true).SetContext(b).Run()
		b.AsyncUnlock()
		time.Sleep(300 * time.Millisecond)

		setScreenName(t, "big")
		sendWindowEvent(b, events.ScreenUpdate)
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		assert.Equal(t, 1, first)
		b.AsyncUnlock()
		d.AsyncLock()
		assert.Equal(t, 1, second)
		d.Close()
		d.AsyncUnlock()
	})
}

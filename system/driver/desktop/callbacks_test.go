// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"image"
	"sync"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/gpu"
	"cogentcore.org/core/system"
	"github.com/cogentcore/glfw4/v3.4/glfw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestWindow returns a new window for a test, which is closed after it.
func newTestWindow(t *testing.T) *Window {
	t.Helper()
	requireGUI(t)
	gpu.SkipIfNoGPU(t)
	sw, err := TheApp.NewWindow(&system.NewWindowOptions{Title: "callbacks test", Size: image.Pt(320, 240)})
	require.NoError(t, err)
	w := sw.(*Window)
	t.Cleanup(w.Close)
	return w
}

// drainEvents returns the events of the window that arrive within the
// given time, after any already queued.
func drainEvents(w *Window, wait time.Duration) []events.Event {
	var evs []events.Event
	end := time.Now().Add(wait)
	for time.Now().Before(end) {
		e, ok := w.Events().Deque.PollEvent()
		if !ok {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		evs = append(evs, e)
	}
	return evs
}

// hasEvent returns the first event of the given type, or nil.
func hasEvent(evs []events.Event, typ events.Types) events.Event {
	for _, e := range evs {
		if e.Type() == typ {
			return e
		}
	}
	return nil
}

// TestWindowCallbacks tests the events that the glfw callbacks of a window
// send, called directly (on the main thread, as glfw calls them).
func TestWindowCallbacks(t *testing.T) {
	w := newTestWindow(t)
	drainEvents(w, 100*time.Millisecond)
	gw := w.Glw
	onMain := func(f func()) { TheApp.RunOnMain(f) }

	onMain(func() {
		w.MouseButtonEvent(gw, glfw.MouseButtonLeft, glfw.Press, 0)
		w.MouseButtonEvent(gw, glfw.MouseButtonMiddle, glfw.Release, 0)
		w.MouseButtonEvent(gw, glfw.MouseButtonLeft, glfw.Press, glfw.ModControl)
		w.ScrollEvent(gw, 0, 1)
		w.CursorPosEvent(gw, 10, 20)
		w.CursorEnterEvent(gw, true)
		w.DropEvent(gw, nil)
		w.DropEvent(gw, []string{"/tmp/a.txt", "/tmp/b.txt"})
	})
	evs := drainEvents(w, 100*time.Millisecond)
	var downs, ups []*events.Mouse
	for _, e := range evs {
		if m, ok := e.(*events.Mouse); ok {
			switch e.Type() {
			case events.MouseDown:
				downs = append(downs, m)
			case events.MouseUp:
				ups = append(ups, m)
			}
		}
	}
	require.Len(t, downs, 2)
	assert.Equal(t, events.Left, downs[0].Button)
	assert.Equal(t, events.Right, downs[1].Button, "control-click is a right click")
	require.Len(t, ups, 1)
	assert.Equal(t, events.Middle, ups[0].Button)

	sc := hasEvent(evs, events.Scroll)
	require.NotNil(t, sc, "scroll")
	assert.Negative(t, sc.(*events.MouseScroll).Delta.Y, "scrolling up is negative")
	mv := hasEvent(evs, events.MouseDrag) // (the left button is pressed)
	require.NotNil(t, mv, "move")
	assert.Equal(t, w.MousePosToPoint(10, 20), mv.WindowPos())
	drop := hasEvent(evs, events.Drop)
	require.NotNil(t, drop, "the dropped files")
	assert.Len(t, drop.(*events.DragDrop).Data, 2)

	// the window callbacks
	onMain(func() {
		w.Focused(gw, false)
		w.Focused(gw, true)
		w.Iconify(gw, true)
		w.Iconify(gw, false)
	})
	evs = drainEvents(w, 100*time.Millisecond)
	assert.NotNil(t, hasEvent(evs, events.Window), "window events")
	var acts []events.WinActions
	for _, e := range evs {
		if we, ok := e.(*events.WindowEvent); ok {
			acts = append(acts, we.Action)
		}
	}
	assert.Contains(t, acts, events.WinFocusLost)
	assert.Contains(t, acts, events.WinFocus)
	assert.Contains(t, acts, events.WinMinimize)
	assert.Equal(t, image.Pt(-1, -1), w.Event.Last.MousePos, "reset by losing the focus")
	assert.False(t, w.Is(system.Minimized), "restored")

	onMain(func() {
		x, y := gw.GetPos()
		w.Moved(gw, x, y)
		ww, wh := gw.GetSize()
		w.WinResized(gw, ww, wh)
		fw, fh := gw.GetFramebufferSize()
		w.FbResized(gw, fw+1, fh) // a different size updates the geometry
	})
	evs = drainEvents(w, 300*time.Millisecond)
	assert.NotNil(t, hasEvent(evs, events.WindowResize), "the geometry is updated: %v", evs)

	closeReq := make(chan bool, 1)
	w.SetCloseReqFunc(func(win system.Window) { closeReq <- true })
	onMain(func() { w.OnCloseReq(gw) })
	select {
	case <-closeReq:
	case <-time.After(2 * time.Second):
		t.Error("no close request")
	}
}

// TestWindowGeometry tests the position, geometry, visibility, mouse,
// cursor mode, and icon of a (hidden) window.
func TestWindowGeometry(t *testing.T) {
	w := newTestWindow(t)
	assert.True(t, w.IsVisible())
	sc := w.Screen()
	pos := w.Position(nil)
	assert.Equal(t, pos.Sub(sc.Geometry.Min), w.Position(sc))

	w.SetPos(image.Pt(30, 40), sc)
	w.SetGeometry(false, image.Point{}, image.Point{}, nil) // keeps them
	w.SetGeometry(false, image.Pt(30, 40), w.Size(), sc)
	w.SetIcon([]image.Image{image.NewRGBA(image.Rect(0, 0, 16, 16))})
	w.SetMousePos(5, 5)
	TheApp.RunOnMain(func() {
		w.SetCursorEnabled(false, true)
		assert.False(t, w.CursorEnabled)
		w.CursorPosEvent(w.Glw, 50, 50) // the cursor is put back
		w.SetCursorEnabled(true, false)
		assert.True(t, w.CursorEnabled)
	})
	// (Raise and Minimize are not called, as raising a hidden window shows it)
	drainEvents(w, 100*time.Millisecond)
	assert.False(t, w.IsClosed())
}

// TestAppMisc tests the clipboard of a window, the thread priority, and
// the theme changes, which update the screens of the windows.
func TestAppMisc(t *testing.T) {
	w := newTestWindow(t)
	assert.Same(t, TheClipboard, TheApp.Clipboard(w))
	drainEvents(w, 50*time.Millisecond)
	dark := TheApp.IsDark()
	TheApp.setDark(!dark)
	assert.Equal(t, !dark, TheApp.IsDark())
	evs := drainEvents(w, 200*time.Millisecond)
	var screenUpdate bool
	for _, e := range evs {
		if we, ok := e.(*events.WindowEvent); ok && we.Action == events.ScreenUpdate {
			screenUpdate = true
		}
	}
	assert.True(t, screenUpdate, "a change of the theme updates the windows")
	TheApp.setDark(dark)
	TheApp.setDark(dark) // no change
	assert.Equal(t, dark, TheApp.IsDark())

	TheApp.RunOnMain(func() { TheApp.MonitorChange(nil, glfw.Connected) })
	assert.Positive(t, TheApp.NScreens())
}

// TestPollScreenChanges tests that polling the screens reads them again
// when their number has changed, as when a monitor is unplugged without
// glfw reporting it, and updates the windows: it did not read them, so
// the windows kept the DPI of the unplugged monitor.
func TestPollScreenChanges(t *testing.T) {
	w := newTestWindow(t)
	drainEvents(w, 50*time.Millisecond)
	var nmon int
	TheApp.RunOnMain(func() { nmon = len(glfw.GetMonitors()) })
	if nmon == 0 {
		t.Skip("no monitors")
	}
	TheApp.Mu.Lock()
	TheApp.Screens = append(TheApp.Screens, &system.Screen{Name: "Unplugged", LogicalDPI: 1})
	TheApp.Mu.Unlock()
	TheApp.RunOnMain(func() {
		lastScreenPoll = time.Time{}
		TheApp.PollScreenChanges()
	})
	assert.Equal(t, nmon, TheApp.NScreens(), "the screens are read again")
	evs := drainEvents(w, 200*time.Millisecond)
	var screenUpdate bool
	for _, e := range evs {
		if we, ok := e.(*events.WindowEvent); ok && we.Action == events.ScreenUpdate {
			screenUpdate = true
		}
	}
	assert.True(t, screenUpdate, "the windows are updated")

	TheApp.RunOnMain(func() { // no change: no update
		lastScreenPoll = time.Time{}
		TheApp.PollScreenChanges()
	})
	for _, e := range drainEvents(w, 200*time.Millisecond) {
		if we, ok := e.(*events.WindowEvent); ok {
			assert.NotEqual(t, events.ScreenUpdate, we.Action)
		}
	}
}

// TestKeyChordOnce tests that a key typed with Control makes one key chord,
// with the key and char callbacks called as GLFW calls them on Linux, where
// it sends a char for it too, which made two (#1363); and that a plain key
// and the char of AltGr (Control+Alt on Windows) still make their chords.
func TestKeyChordOnce(t *testing.T) {
	w := newTestWindow(t)
	drainEvents(w, 100*time.Millisecond)
	gw := w.Glw
	chords := func(f func()) []string {
		TheApp.RunOnMain(f)
		var cs []string
		for _, e := range drainEvents(w, 100*time.Millisecond) {
			if e.Type() == events.KeyChord {
				cs = append(cs, string(e.KeyChord()))
			}
		}
		return cs
	}
	assert.Len(t, chords(func() {
		w.KeyEvent(gw, glfw.KeyEqual, 0, glfw.Press, glfw.ModControl)
		w.CharEvent(gw, '=', glfw.ModControl)
	}), 1, "Control+=")
	assert.Len(t, chords(func() {
		w.KeyEvent(gw, glfw.KeyA, 0, glfw.Press, 0)
		w.CharEvent(gw, 'a', 0)
	}), 1, "a")
	assert.Contains(t, chords(func() {
		w.KeyEvent(gw, glfw.KeyQ, 0, glfw.Press, glfw.ModControl|glfw.ModAlt)
		w.CharEvent(gw, '@', glfw.ModControl|glfw.ModAlt)
	}), "Control+Alt+@", "AltGr+q")
}

// TestScreenConcurrent tests that the screen of a window can be gotten
// from several goroutines at once, which run its GLFW calls on the main
// thread: on Wayland, the error of the GetPos of one could be taken by
// another, which panicked with it (#1770).
func TestScreenConcurrent(t *testing.T) {
	w := newTestWindow(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 200 {
					assert.NotNil(t, w.Screen())
				}
			}()
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the screen calls did not finish")
	}
}

// TestLockClosed tests that a window that is closed while something waits
// for its lock, as a frame about to be drawn, is not locked, as its drawer
// is released then.
func TestLockClosed(t *testing.T) {
	w := newTestWindow(t)
	w.Mu.Lock()
	locked := make(chan bool)
	go func() { locked <- w.Lock() }()
	time.Sleep(50 * time.Millisecond) // until it waits
	cp := w.Compose
	w.Compose = nil // as in Close
	w.Mu.Unlock()
	ok := <-locked
	if ok {
		w.Unlock()
	}
	w.Mu.Lock()
	w.Compose = cp
	w.Mu.Unlock()
	assert.False(t, ok)
	require.True(t, w.Lock(), "not closed")
	w.Unlock()
}

// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cmp"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/system"
)

// testInspect is whether the bodies of tests are shown in real windows
// with the inspector, as set by the CORE_TEST_INSPECT environment variable
// (see [RunTests]).
var testInspect = os.Getenv("CORE_TEST_INSPECT") != ""

// testMainLoop is whether [RunTests] runs the main loop, which the windows
// of the inspect mode of tests need.
var testMainLoop bool

// RunTests runs the tests of a package, from its TestMain function:
//
//	func TestMain(m *testing.M) { core.RunTests(m) }
//
// Normally, it just runs them, offscreen. With the CORE_TEST_INSPECT
// environment variable set (to anything), as for debugging the layout of a
// test, it runs them with real windows: the body of each [RenderImage] and
// [AssertRender] is shown in a window, after the functions of the test,
// with the [InspectorWindow] for it, and the test continues when the window
// is closed. The images are not compared then, as those of real windows
// differ from those of the tests. Choose the tests with -run:
//
//	CORE_TEST_INSPECT=1 go test -run TestFrameGradient ./core
//
// The main loop of the windows runs on the main thread, as the windowing
// system requires, and the tests in another goroutine.
func RunTests(m *testing.M) {
	if !testInspect || system.TheApp.Platform() == system.Offscreen {
		os.Exit(m.Run())
	}
	testMainLoop = true
	var code atomic.Int32
	code.Store(1) // if the app is quit before the tests are done
	go func() {
		code.Store(int32(m.Run()))
		system.TheApp.(interface{ StopMain() }).StopMain() // (base.App)
	}()
	system.TheApp.MainLoop()
	os.Exit(int(code.Load()))
}

// inspectTestWindow shows the inspector for the given body of a test, in
// the inspect mode of tests (see [RunTests]), and waits until its window
// is closed, closing the inspector then.
func inspectTestWindow(b *Body, rw *renderWindow) {
	closeOpened := TrackWindows()
	InspectorWindow(b)
	for slices.Contains(AllRenderWindows.windows(), rw) {
		time.Sleep(100 * time.Millisecond)
	}
	closeOpened()
}

// AssertRender makes a new window from the given body, waits until it is shown
// and all events have been handled, does any necessary re-rendering,
// asserts that its rendered image is the same as that stored at the given
// filename, saving the image to that filename if it does not already exist,
// and then closes the window. It does not return until all of those steps
// are completed. Each (optional) function passed is called after the
// window is shown, and all system events are handled before proessing continues.
// A testdata directory and png file extension are automatically added to
// the the filename, and forward slashes are automatically replaced with
// backslashes on Windows. On the web, the images are in testdata/js, as
// the browser renders text and paths differently (see [testImageName]), and
// the image is also compared with that of the other platforms, if there is
// one, in a window of its size (see [assertNativeRender]).
func AssertRender(t imagex.TestingT, b *Body, filename string, fun ...func()) {
	native := nativeTestImage(filename)
	if native != nil {
		defer setTestWindowSize(native.Bounds().Size())()
	}
	img := RenderImage(b, fun...)
	if testInspect {
		return // the image of a real window is not that of the tests
	}
	if img == nil {
		t.Errorf("AssertRender: the window of %s was closed", filename)
		return
	}
	imagex.Assert(t, img, testImageName(filename))
	if native != nil {
		assertNativeRender(t, img, native, filename)
	}
}

// RenderImage makes a new window from the given body, waits until it is shown
// and all events have been handled, does any necessary re-rendering,
// and returns a copy of its rendered image, closing the window after.
// It is the rendering part of [AssertRender], with the same handling
// of the optional functions, which are called after the window is shown,
// and it is only for offscreen rendering (testing). It returns nil if the
// window was closed before its image could be copied.
func RenderImage(b *Body, fun ...func()) *image.RGBA {
	if testInspect && !testMainLoop && system.TheApp.Platform() != system.Offscreen {
		panic("core: CORE_TEST_INSPECT needs the main loop: add func TestMain(m *testing.M) { core.RunTests(m) } to the tests of the package")
	}
	b.runAndShowNewWindow()

	rw := b.Scene.RenderWindow()
	for i := range fun {
		runTestFunc(fun[i])
		b.waitNoEvents(rw)
	}
	if len(fun) == 0 {
		// we didn't get it above
		b.waitNoEvents(rw)
	}

	// Ensure that everything is updated and rendered. If there are no changes,
	// the performance impact is minimal.
	// A render that is still being composed in another goroutine would
	// make renderWindow skip its render, so we wait for it first.
	for range 10 { // note: 10 is essential for textcore tests
		rw.waitRenderDone()
		rw.renderWindow()
		b.AsyncLock()
		rw.mains.runDeferred()
		b.AsyncUnlock()
	}
	rw.waitRenderDone()

	img := windowImage(rw)
	if img == nil {
		return nil
	}
	if testInspect {
		inspectTestWindow(b, rw)
		return img
	}

	// When closing the scene, our access to the render context stops working,
	// so using normal AsyncLock and AsyncUnlock will lead to AsyncLock failing.
	// That leaves the lock on, which prevents the WinClose event from being
	// received. Therefore, we get the rc ahead of time.
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
	return img
}

// runTestFunc runs the given function of [RenderImage]. If it does not
// return normally, as when a failed require ends the test (which ends its
// goroutine without the deferred AsyncUnlock it might not have), it
// unlocks any window locked with AsyncLock (see [unlockAbandoned]), so
// that the windows of other tests (which share one window on the web) are
// not blocked forever.
func runTestFunc(fun func()) {
	returned := false
	defer func() {
		if !returned {
			unlockAbandoned()
		}
	}()
	fun()
	returned = true
}

// unlockAbandoned unlocks the render context of each window that is locked
// with AsyncLock, which is presumed to have been locked by a test function
// that ended without unlocking it.
func unlockAbandoned() {
	for _, w := range AllRenderWindows.windows() {
		rc := w.renderContext()
		if rc == nil {
			continue
		}
		if sc := rc.asyncScene.Load(); sc != nil {
			sc.AsyncUnlock()
		}
	}
}

// runAndShowNewWindow runs a new window and waits for it to be shown,
// in an empty window on the web (see [clearTestWindow]).
func (bd *Body) runAndShowNewWindow() {
	clearTestWindow()
	showed := make(chan struct{})
	bd.OnFinal(events.Show, func(e events.Event) {
		showed <- struct{}{}
	})
	bd.RunWindow()
	<-showed
}

// waitRenderDone waits until any render of the window that is being
// composed in another goroutine (see [renderWindow.renderAsync]) is done.
func (w *renderWindow) waitRenderDone() {
	for w.winRenderCounter.Load() > 0 {
		time.Sleep(time.Millisecond)
	}
}

// waitNoEvents waits until the event loop has handled the events there are,
// and then has painted the window, which includes any rendering of the body
// necessary, as rendering is done in response to the periodic paint events,
// which the window is woken for, as they are paused while it is idle.
func (bd *Body) waitNoEvents(rw *renderWindow) {
	// Window events, such as paint, have priority over the others, so the
	// first paint event can be handled before the events sent just before
	// it (as keys), depending on the timing. The second one is after them.
	bd.waitPaint(rw)
	bd.waitPaint(rw)
}

// waitPaint sends a paint event and waits until the event loop has handled
// an event and there are no events left.
func (bd *Body) waitPaint(rw *renderWindow) {
	ch := make(chan struct{})
	rw.noEventsMu.Lock()
	rw.noEventsChan = ch
	rw.noEventsMu.Unlock()
	rw.wake()
	if sw := rw.SystemWindow; sw != nil {
		// a paint event now, instead of at the next tick of the paint
		// events of the window, which are sent at the refresh rate of its
		// screen while it is not idle: a test of many steps waited for
		// one at each (as the fuzz test of the editor display of textcore,
		// of thousands of keys, which took more than 8 minutes)
		sw.SendPaintEvent()
	}
	<-ch
}

// Locked returns a function that calls the given function with the
// AsyncLock of the given widget (typically the body) held, for use as one
// of the functions passed to [AssertRender] or [RenderImage], which are
// called from outside of the event loop:
//
//	AssertRender(t, b, "name", Locked(b, func() { w.Send(events.Click) }))
//
// A function that uses the widgets of another window (such as one that a
// dialog opened in a new window) needs the lock of that window, so it is
// given a widget in that window.
func Locked(w Widget, fun func()) func() {
	return func() {
		wb := w.AsWidget()
		wb.AsyncLock()
		defer wb.AsyncUnlock()
		fun()
	}
}

// TrackWindows returns a function that closes the windows that have been
// opened since TrackWindows was called (as by dialogs in new windows) and
// waits until they are closed, so that the windows of a test do not render
// while other tests change global state (as the color scheme). It must be
// called without the lock of any window held:
//
//	defer TrackWindows()()
func TrackWindows() func() {
	before := AllRenderWindows.windows()
	return func() {
		var opened []*renderWindow
		for _, w := range AllRenderWindows.windows() {
			if !slices.Contains(before, w) {
				opened = append(opened, w)
				w.SystemWindow.CloseReq()
			}
		}
		for range 500 {
			open := slices.ContainsFunc(AllRenderWindows.windows(), func(w *renderWindow) bool {
				return slices.Contains(opened, w)
			})
			if !open {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// Popups returns the scenes of the popups (such as dialogs, menus, and
// snackbars) that are open in the window of the given body, from the bottom
// to the top, so that a test can use them. It must be called with the
// AsyncLock of the body held (see [Locked]).
func Popups(b *Body) []*Scene {
	st := b.Scene.Stage
	if st == nil || st.Main == nil || st.Main.popups == nil {
		return nil
	}
	var scs []*Scene
	for _, ps := range st.Main.popups.stack.Values {
		if ps.Scene != nil {
			scs = append(scs, ps.Scene)
		}
	}
	return scs
}

// TopScene returns the scene on top in the window of the given body: the
// top popup (such as a menu) if there is one, or else the top main scene,
// which is a dialog in the window (which [Popups] does not include) if one
// is open, or else the scene of the window. It must be called with the
// AsyncLock of the body held (see [Locked]).
func TopScene(b *Body) *Scene {
	rw := b.Scene.RenderWindow()
	if rw == nil {
		return nil
	}
	top := rw.mains.top()
	if top == nil {
		return nil
	}
	if pt := top.popups.top(); pt != nil && pt.Scene != nil {
		return pt.Scene
	}
	return top.Scene
}

// ButtonByText returns the first button (or function button) with the given text in the given
// widget and its descendants (such as a menu or dialog scene from
// [Popups]), or nil if there is none.
func ButtonByText(w Widget, text string) *Button {
	for cw := range w.AsWidget().AllWidgets() {
		var bt *Button
		switch x := cw.(type) {
		case *Button:
			bt = x
		case *FuncButton: // (as in context menus)
			bt = &x.Button
		}
		if bt != nil && bt.Text == text {
			return bt
		}
	}
	return nil
}

// DragMouse drags the mouse with the left button pressed from one point
// to another in the window of the given body, in ten steps, through the
// events of its system window, so that the events are handled as those of
// a real mouse, including drag and drop. It must be called without the
// AsyncLock held, typically in a function passed to [AssertRender] or
// [RenderImage]. It waits for the time it takes for a drag or slide to
// start after the press.
func DragMouse(b *Body, from, to image.Point) {
	ev := b.Scene.RenderWindow().SystemWindow.Events()
	ev.MouseButton(events.MouseDown, events.Left, from, 0)
	// a drag or slide starts after its time ([DynamicsSettings], which the
	// settings of a window set again when it is opened)
	time.Sleep(max(DynamicsSettings.DragStartTime, DynamicsSettings.SlideStartTime) + 20*time.Millisecond)
	for i := 1; i <= 10; i++ {
		ev.MouseMove(from.Add(to.Sub(from).Mul(i).Div(10)))
		time.Sleep(10 * time.Millisecond)
	}
	ev.MouseButton(events.MouseUp, events.Left, to, 0)
}

// SendKey sends a [events.KeyChord] event with the given rune, code, and
// modifier keys (such as [key.Shift], which are flags, not bit masks) to
// the given widget, as if it had been typed while the widget had the focus.
func SendKey(w Widget, rn rune, code key.Codes, mods ...key.Modifiers) {
	var m key.Modifiers
	for _, mod := range mods {
		m.SetFlag(true, mod)
	}
	sendKeyMods(w, rn, code, m)
}

// sendKeyMods sends a [events.KeyChord] event with the given rune, code,
// and modifier bits to the given widget.
func sendKeyMods(w Widget, rn rune, code key.Codes, mods key.Modifiers) {
	w.AsWidget().HandleEvent(events.NewKey(events.KeyChord, rn, code, mods))
}

// TypeText sends a [events.KeyChord] event for each rune of the given
// text to the given widget, as if it had been typed.
func TypeText(w Widget, text string) {
	for _, r := range text {
		SendKey(w, r, 0)
	}
}

// SendKeyFunction sends to the given widget the [events.KeyChord] event
// for the simplest key chord of the given key function in the active
// [keymap.Map] (with the fewest modifiers, as DownArrow rather than
// Control+Meta+N for MoveDown, whose modifiers can change what it does,
// as Meta extending a selection), so that tests do not depend on the
// platform keymap. It panics if the key function has no chord.
func SendKeyFunction(w Widget, kf keymap.Functions) {
	chords := strings.Split(string(kf.Chord()), "\n")
	slices.SortStableFunc(chords, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "+"), strings.Count(b, "+")), cmp.Compare(len(a), len(b)))
	})
	rn, code, mods, err := key.Chord(chords[0]).Decode()
	if err != nil {
		panic(fmt.Errorf("core.SendKeyFunction: %v has no usable key chord: %w", kf, err))
	}
	sendKeyMods(w, rn, code, mods)
}

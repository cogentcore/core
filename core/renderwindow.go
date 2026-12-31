// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"log"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/profile"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors/matcolor"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/tree"
	"golang.org/x/image/draw"
)

// windowWait is a wait group for waiting for all the open window event
// loops to finish. It is incremented by [renderWindow.GoStartEventLoop]
// and decremented when the event loop terminates.
var windowWait sync.WaitGroup

// Wait waits for all windows to close and runs the main app loop.
// This should be put at the end of the main function if
// [Body.RunMainWindow] is not used.
//
// For offscreen testing, Wait is typically never called, as it is
// not necessary (the app will already terminate once all tests are done,
// and nothing needs to run on the main thread).
func Wait() {
	waitCalled = true
	// crashes that are not recovered, as in other goroutines, are saved
	system.SaveCrashOutput()
	defer func() { system.HandleRecover(recover()) }()
	go func() {
		defer func() { system.HandleRecover(recover()) }()
		windowWait.Wait()
		system.TheApp.Quit()
	}()
	system.TheApp.MainLoop()
}

var (
	// currentRenderWindow is the current [renderWindow].
	// On single window platforms (mobile, web, and offscreen),
	// this is the only render window.
	currentRenderWindow *renderWindow

	// renderWindowGlobalMu is a mutex for any global state associated with windows
	renderWindowGlobalMu sync.Mutex
)

func setCurrentRenderWindow(w *renderWindow) {
	renderWindowGlobalMu.Lock()
	currentRenderWindow = w
	renderWindowGlobalMu.Unlock()
}

// getCurrentRenderWindow returns [currentRenderWindow] under its mutex, as
// the event loop of a window that is closed sets it to another window.
func getCurrentRenderWindow() *renderWindow {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	return currentRenderWindow
}

// renderWindow provides an outer "actual" window where everything is rendered,
// and is the point of entry for all events coming in from user actions.
//
// renderWindow contents are all managed by the [stages] stack that
// handles main [Stage] elements such as [WindowStage] and [DialogStage], which in
// turn manage their own stack of popup stage elements such as menus and tooltips.
// The contents of each Stage is provided by a Scene, containing Widgets,
// and the Stage Pixels image is drawn to the renderWindow in the renderWindow method.
//
// Rendering is handled by the [system.Drawer]. It is akin to a window manager overlaying Go image bitmaps
// on top of each other in the proper order, based on the [stages] stacking order.
// Sprites are managed by the main stage, as layered textures of the same size,
// to enable unlimited number packed into a few descriptors for standard sizes.
type renderWindow struct {

	// name is the name of the window.
	name string

	// title is the displayed name of window, for window manager etc.
	// Window object name is the internal handle and is used for tracking property info etc
	title string

	// SystemWindow is the OS-specific window interface, which handles
	// all the os-specific functions, including delivering events etc
	SystemWindow system.Window `json:"-" xml:"-"`

	// textInput is the current text input state set with
	// [WidgetBase.SetTextInput], and textInputWidget the widget that set it.
	textInput       *system.TextInput
	textInputWidget Widget

	// move is the state of a move or resize of the window by the user,
	// with a [abilities.WindowDrag] widget or an edge of a
	// [Stage.Borderless] window.
	move windowMove

	// mains is the stack of main stages in this render window.
	// The [RenderContext] in this manager is the original source for all Stages.
	mains stages

	// noEventsChan is a channel that the event loop closes after it
	// handles an event when there are no events left in the window
	// [events.Deque]. It is used internally for event handling in tests
	// (see [Body.waitNoEvents]). It is protected by noEventsMu.
	noEventsChan chan struct{}

	// noEventsMu protects noEventsChan, which is set by the test
	// goroutine and closed by the event loop.
	noEventsMu sync.Mutex

	// resizeMu serializes the resizes of the window by the goroutines of
	// [Scene.ResizeToContent], so that they are applied in order.
	resizeMu sync.Mutex

	// flags are atomic renderWindow flags.
	flags renderWindowFlags

	// screenName is the name of the screen that the window was last
	// on, for sending [events.ScreenChange] when it moves to another,
	// once screenKnown (as the name can be empty).
	screenName  string
	screenKnown bool

	// lastResize is the time stamp of the last render after a resize event,
	// in Unix nanoseconds, used for efficient updating. It is atomic, as it
	// is read before the render context is locked.
	lastResize atomic.Int64

	lastSpriteDraw time.Time

	// paintWanted is whether the window has been woken (see
	// [renderWindow.wake]) since the start of the last render pass.
	paintWanted atomic.Bool

	// occludedRetrying is whether the window is to render again after
	// [occludedRetry], as it was occluded (see [renderWindow.renderAsync]).
	occludedRetrying atomic.Bool

	// blinkTimer wakes the window for the next blink of its active
	// sprites while it is idle (see [renderWindow.idleUntilBlink]).
	blinkTimer *time.Timer

	// winRenderCounter is maintained under atomic locking to coordinate
	// the launching of renderAsync functions and when those functions
	// actually complete. Each time one is launched, the counter is incremented
	// and each time one completes, it is decremented. This ensures
	// everything is synchronized. Basically a [sync.WaitGroup] but we
	// need to just bail if not done, not wait.
	winRenderCounter atomic.Int32
}

// newRenderWindow creates a new window with given internal name handle,
// display name, and options.  This is called by Stage.newRenderWindow
// which handles setting the opts and other infrastructure.
func newRenderWindow(name, title string, opts *system.NewWindowOptions) *renderWindow {
	w := &renderWindow{}
	w.name = name
	w.title = title
	var err error
	w.SystemWindow, err = system.TheApp.NewWindow(opts)
	if err != nil {
		fmt.Printf("Cogent Core NewRenderWindow error: %v \n", err)
		return nil
	}
	w.SystemWindow.SetName(title)
	w.SystemWindow.SetTitleBarIsDark(matcolor.SchemeIsDark)
	w.SystemWindow.SetCloseReqFunc(func(win system.Window) {
		rc := w.renderContext()
		rc.Lock()
		if w.hidesOnClose() && !system.TheApp.IsQuitting() && !systemCloses(win) {
			rc.Unlock()
			if TheApp.SystemPlatform() == system.MacOS {
				win.Hide()
			} else {
				win.Minimize()
			}
			return
		}
		w.flags.SetFlag(true, winClosing)
		// ensure that everyone is closed first
		for _, st := range w.mains.stack.Values {
			if st == nil || st.Scene == nil || st.Scene.This == nil {
				continue
			}
			if !st.Scene.Close() {
				w.flags.SetFlag(false, winClosing)
				rc.Unlock()
				return
			}
		}
		rc.Unlock()
		win.Close()
	})
	return w
}

// systemCloses returns whether the close request of the given window is one
// from the system that closes it even with [Stage.HideOnClose]: that of a
// borderless window, whose own close button is that of the app, so that it is
// from the taskbar, dock or keys of the system. The Quit of an app in the
// GNOME dock only asks its windows to close, for example. On macOS, the
// system quits the app itself.
func systemCloses(win system.Window) bool {
	return win.IsSystemCloseReq() && win.Is(system.Borderless) && TheApp.SystemPlatform() != system.MacOS
}

// hidesOnClose returns whether the window is hidden instead of closed
// when it is closed, as its first main stage has [Stage.HideOnClose].
// It must be called with the [renderContext] locked.
func (w *renderWindow) hidesOnClose() bool {
	if w.mains.stack.Len() == 0 {
		return false
	}
	st := w.mains.stack.Values[0]
	return st != nil && st.HideOnClose
}

// MainScene returns the current [renderWindow.mains] top Scene,
// which is the current window or full window dialog occupying the RenderWindow.
func (w *renderWindow) MainScene() *Scene {
	top := w.mains.top()
	if top == nil {
		return nil
	}
	return top.Scene
}

// RecycleMainWindow looks for an existing non-dialog window with the given Data.
// If it finds it, it shows it and returns true. Otherwise, it returns false.
// See [RecycleDialog] for a dialog version.
func RecycleMainWindow(data any) bool {
	if data == nil {
		return false
	}
	ew, got := mainRenderWindows.findData(data)
	if !got {
		return false
	}
	if DebugSettings.WindowEventTrace {
		fmt.Printf("Win: %v getting recycled based on data match\n", ew.name)
	}
	ew.Raise()
	return true
}

// setNameTitle sets the name and title of this window, and of its underlying
// SystemWindow. As the geometry of a window is saved for its title, the window
// gets the one saved for the new title, as when another project is opened in it.
// If there is none, its current one is saved for the new title.
func (w *renderWindow) setNameTitle(title string) {
	ws := &theWindowGeometrySaver
	isdif := ws.windowName(w.title) != ws.windowName(title)
	w.name = title
	if w.SystemWindow != nil {
		w.SystemWindow.SetName(title)
	}
	w.setTitle(title)
	if !isdif || w.SystemWindow == nil || w.SystemWindow.Is(system.Fullscreen) {
		return
	}
	wg, sc := ws.get(title, "")
	if wg == nil {
		ws.record(w)
		return
	}
	ws.setGeometry(w, wg, sc)
	system.TheApp.SendEmptyEvent()
}

// setTitle sets title of this window and its underlying SystemWin.
func (w *renderWindow) setTitle(title string) {
	w.title = title
	if w.SystemWindow != nil {
		w.SystemWindow.SetTitle(translateTitle(title))
	}
}

// SetStageTitle sets the title of the underlying [system.Window] to the given stage title
// combined with the [renderWindow] title.
func (w *renderWindow) SetStageTitle(title string) {
	if title == "" {
		title = translateTitle(w.title)
	} else if title != w.title {
		title = translateTitle(title) + " • " + translateTitle(w.title)
	} else {
		title = translateTitle(title)
	}
	if w.SystemWindow != nil {
		w.SystemWindow.SetTitle(title)
	}
}

// logicalDPI returns the current logical dots-per-inch resolution of the
// window, which should be used for most conversion of standard units --
// physical DPI can be found in the Screen
func (w *renderWindow) logicalDPI() float32 {
	if w.SystemWindow == nil {
		sc := system.TheApp.Screen(0)
		if sc == nil {
			return 160 // null default
		}
		return sc.LogicalDPI
	}
	return w.SystemWindow.LogicalDPI()
}

// sendToWidgets sends an event of the given type to all of the widgets
// in the shown scenes of the main stages of the window.
func (w *renderWindow) sendToWidgets(typ events.Types) {
	for _, st := range w.mains.stack.Values {
		sc := st.Scene
		if sc == nil || !sc.hasShown.Load() {
			continue
		}
		sc.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			cwb.Send(typ)
			return tree.Continue
		})
	}
}

// checkScreen sends [events.ScreenChange] to the widgets of the window
// if it is on another screen than it was when this was last called.
func (w *renderWindow) checkScreen() {
	sc := w.SystemWindow.Screen()
	if sc == nil {
		return
	}
	old, known := w.screenName, w.screenKnown
	w.screenName, w.screenKnown = sc.Name, true
	system.ScreenLogf("core: checkScreen: window %q on screen %q (was %q, %v), sends ScreenChange: %v", w.title, sc.Name, old, known, known && old != sc.Name)
	if known && old != sc.Name {
		w.sendToWidgets(events.ScreenChange)
	}
}

// stepZoom calls [SetZoom] with the current zoom plus 10 times the given number of steps.
func (w *renderWindow) stepZoom(steps float32) {
	sc := w.SystemWindow.Screen()
	curZoom := AppearanceSettings.Zoom
	screenName := ""
	sset, ok := AppearanceSettings.Screens[sc.Name]
	if ok {
		screenName = sc.Name
		curZoom = sset.Zoom
	}
	w.setZoom(curZoom+10*steps, screenName)
}

// setZoom sets [AppearanceSettingsData.Zoom] to the given value and then triggers
// necessary updating and makes a snackbar. If screenName is non-empty, then the
// zoom is set on the screen-specific settings, instead of the global.
func (w *renderWindow) setZoom(zoom float32, screenName string) {
	zoom = math32.Clamp(zoom, 10, 500)
	if screenName != "" {
		sset := AppearanceSettings.Screens[screenName]
		sset.Zoom = zoom
		AppearanceSettings.Screens[screenName] = sset
	} else {
		AppearanceSettings.Zoom = zoom
	}
	AppearanceSettings.Apply()
	UpdateAll()
	errors.Log(SaveSettings(AppearanceSettings))

	if ms := w.MainScene(); ms != nil {
		b := NewBody().AddSnackbarText(fmt.Sprintf("%.f%%", zoom))
		NewStretch(b)
		b.AddSnackbarIcon(icons.Remove, func(e events.Event) {
			w.stepZoom(-1)
		})
		b.AddSnackbarIcon(icons.Add, func(e events.Event) {
			w.stepZoom(1)
		})
		b.AddSnackbarButton("Reset", func(e events.Event) {
			w.setZoom(100, screenName)
		})
		b.DeleteChildByName("stretch")
		b.RunSnackbar(ms)
	}
}

// resized updates Scene sizes after a window has been resized.
// It is called on any geometry update, including move and
// DPI changes, so it detects what actually needs to be updated.
func (w *renderWindow) resized() {
	rc := w.renderContext()
	if !w.isVisible() {
		rc.visible = false
		return
	}

	w.SystemWindow.Lock()
	rg := w.SystemWindow.RenderGeom()
	w.SystemWindow.Unlock()

	curRg := rc.geom
	curDPI := w.logicalDPI()
	system.ScreenLogf("core: resized: window %q from %v logical DPI %g to %v logical DPI %g", w.title, curRg, rc.logicalDPI, rg, curDPI)
	if curRg == rg {
		newDPI := false
		if rc.logicalDPI != curDPI {
			rc.logicalDPI = curDPI
			newDPI = true
		}
		if DebugSettings.WindowEventTrace {
			fmt.Printf("Win: %v same-size resized: %v newDPI: %v\n", w.name, curRg, newDPI)
		}
		if w.mains.resize(rg) || newDPI {
			// The scenes are restyled by their next update.
			for _, st := range w.mains.stack.Values {
				st.Scene.lastRender.invalidate()
			}
		}
		return
	}
	rc.logicalDPI = curDPI
	if !w.isVisible() {
		rc.visible = false
		if DebugSettings.WindowEventTrace {
			fmt.Printf("Win: %v Resized already closed\n", w.name)
		}
		return
	}
	if DebugSettings.WindowEventTrace {
		fmt.Printf("Win: %v Resized from: %v to: %v\n", w.name, curRg, rg)
	}
	rc.geom = rg
	rc.visible = true
	w.flags.SetFlag(true, winResize)
	w.mains.resize(rg)
	// On mobile, the focused widget is kept in view, as when the
	// virtual keyboard for typing into it shrinks the window, after it
	// was scrolled into view for getting the focus.
	if TheApp.SystemPlatform().IsMobile() {
		if st := w.mains.top(); st != nil && st.Scene != nil {
			if f := st.Scene.Events.focus; f != nil {
				fw := f.AsWidget()
				fw.Defer(func() { fw.ScrollToThis() })
			}
		}
	}
	windowGeometryLogf("recording from Resize")
	theWindowGeometrySaver.record(w)
}

// Raise requests that the window be at the top of the stack of windows,
// and receive focus. If it is minimized, it will be un-minimized. This
// is the only supported mechanism for un-minimizing. This also sets
// [currentRenderWindow] to the window.
func (w *renderWindow) Raise() {
	w.SystemWindow.Raise()
	setCurrentRenderWindow(w)
}

// minimize requests that the window be minimized, making it no longer
// visible or active; rendering should not occur for minimized windows.
func (w *renderWindow) minimize() {
	w.SystemWindow.Minimize()
}

// closeReq requests that the window be closed, which could be rejected.
// It firsts unlocks and then locks the [renderContext] to prevent deadlocks.
// If this is called asynchronously outside of the main event loop,
// [renderWindow.SystemWin.closeReq] should be called directly instead.
func (w *renderWindow) closeReq() {
	rc := w.renderContext()
	rc.Unlock()
	w.SystemWindow.CloseReq()
	rc.Lock()
}

// closed frees any resources after the window has been closed.
func (w *renderWindow) closed() {
	AllRenderWindows.delete(w)
	mainRenderWindows.delete(w)
	dialogRenderWindows.delete(w)
	if DebugSettings.WindowEventTrace {
		fmt.Printf("Win: %v Closed\n", w.name)
	}
	if pfw := AllRenderWindows.last(); pfw != nil {
		if DebugSettings.WindowEventTrace {
			fmt.Printf("Win: %v getting restored focus after: %v closed\n", pfw.name, w.name)
		}
		pfw.Raise()
	}
}

// isClosed reports if the window has been closed.
// It must be called with the [renderContext] locked.
func (w *renderWindow) isClosed() bool {
	return w.SystemWindow.IsClosed() || w.mains.stack.Len() == 0
}

// isVisible is the main visibility check; don't do any window updates if not visible!
// It must be called with the [renderContext] locked.
func (w *renderWindow) isVisible() bool {
	if w == nil || w.SystemWindow == nil || w.isClosed() || w.flags.HasFlag(winClosing) || !w.SystemWindow.IsVisible() {
		return false
	}
	return true
}

// goStartEventLoop starts the event processing loop for this window in a new
// goroutine, and returns immediately.  Adds to WindowWait wait group so a main
// thread can wait on that for all windows to close.
func (w *renderWindow) goStartEventLoop() {
	windowWait.Add(1)
	go w.eventLoop()
}

// eventLoop runs the event processing loop for the RenderWindow -- grabs system
// events for the window and dispatches them to receiving nodes, and manages
// other state etc (popups, etc).
func (w *renderWindow) eventLoop() {
	defer func() { system.HandleRecover(recover()) }()

	d := &w.SystemWindow.Events().Deque

	for {
		if w.flags.HasFlag(winStopEventLoop) {
			w.flags.SetFlag(false, winStopEventLoop)
			break
		}
		e := d.NextEvent()
		if w.flags.HasFlag(winStopEventLoop) {
			w.flags.SetFlag(false, winStopEventLoop)
			break
		}
		w.handleEvent(e)
		w.signalNoEvents(d)
	}
	if DebugSettings.WindowEventTrace {
		fmt.Printf("Win: %v out of event loop\n", w.name)
	}
	windowWait.Done()
	// our last act must be self destruction!
	w.mains.deleteAll()
}

// signalNoEvents closes [renderWindow.noEventsChan], if a test waits on it,
// when there are no events left in the given deque. It is closed instead of
// sent on, so that the event loop never blocks on it.
func (w *renderWindow) signalNoEvents(d *events.Deque) {
	w.noEventsMu.Lock()
	defer w.noEventsMu.Unlock()
	if w.noEventsChan == nil || d.Len() > 0 {
		return
	}
	close(w.noEventsChan)
	w.noEventsChan = nil
}

// handleEvent processes given events.Event.
// All event processing operates under a RenderContext.Lock
// so that no rendering update can occur during event-driven updates.
// Because rendering itself is event driven, this extra level of safety
// is redundant in this case, but other non-event-driven updates require
// the lock protection.
func (w *renderWindow) handleEvent(e events.Event) {
	rc := w.renderContext()
	rc.Lock()
	// we manually handle Unlock's in this function instead of deferring
	// it to avoid a cryptic "sync: can't unlock an already unlocked Mutex"
	// error when panicking in the rendering goroutine. This is critical for
	// debugging on Android. TODO: maybe figure out a more sustainable approach to this.

	et := e.Type()
	if DebugSettings.EventTrace && et != events.WindowPaint && et != events.MouseMove {
		log.Println("Window got event", e)
	}
	if et != events.WindowPaint {
		w.wake() // events can change anything (see [renderWindow.goIdle])
	}
	if et >= events.Window && et <= events.WindowPaint {
		w.handleWindowEvents(e)
		rc.Unlock()
		return
	}
	if ce, ok := e.(*events.CustomEvent); ok {
		if f, ok := ce.Data.(windowFunc); ok { // from [WidgetBase.runInWindow]
			f()
			rc.Unlock()
			return
		}
	}
	if DebugSettings.EventTrace && (!w.isVisible() || w.SystemWindow.Is(system.Minimized)) {
		log.Println("got event while invisible:", e)
		log.Println("w.isClosed:", w.isClosed(), "winClosing flag:", w.flags.HasFlag(winClosing), "syswin !isvis:", !w.SystemWindow.IsVisible(), "minimized:", w.SystemWindow.Is(system.Minimized))
	}
	// fmt.Printf("got event type: %v: %v\n", et.BitIndexString(), evi)
	w.mains.mainHandleEvent(e)
	rc.Unlock()
}

func (w *renderWindow) handleWindowEvents(e events.Event) {
	et := e.Type()
	switch et {
	case events.WindowPaint:
		e.SetHandled()
		rc := w.renderContext()
		rc.Unlock() // one case where we need to break lock
		w.renderWindow()
		rc.Lock()
		w.mains.runDeferred() // note: must be outside of locks in renderWindow

	case events.WindowResize:
		e.SetHandled()
		w.resized()
		w.redrawAll()
		if !w.screenKnown { // the screen that it opens on
			w.checkScreen()
		}

	case events.Window:
		ev := e.(*events.WindowEvent)
		switch ev.Action {
		case events.WinClose:
			// The system window is already closed (so it cannot be locked)
			// when it was closed by this event loop, as by the OK button of
			// a dialog: its close sends this event and destroys the window
			// before the loop gets the event. It is still removed from the
			// windows, raising the next one, and its event loop stops.
			e.SetHandled()
			w.flags.SetFlag(true, winStopEventLoop)
			if w.SystemWindow.Lock() {
				w.closed()
				w.SystemWindow.Unlock()
			} else {
				w.closed()
			}
		case events.WinMinimize:
			e.SetHandled()
			// On mobile, the app goes into the background, where it is
			// often closed, so the edits in progress, as in a text field,
			// are completed, as when the focus leaves them.
			if TheApp.SystemPlatform().IsMobile() {
				if st := w.mains.top(); st != nil && st.Scene != nil {
					st.Scene.Events.focusClear()
				}
			}
			// on mobile platforms, we need to set the size to 0 so that it detects a size difference
			// and lets the size event go through when we come back later
			// if Platform().IsMobile() {
			// 	w.Scene.Geom.Size = image.Point{}
			// }
		case events.WinShow:
			e.SetHandled()
			// note that this is sent delayed by driver
			if DebugSettings.WindowEventTrace {
				fmt.Printf("Win: %v got show event\n", w.name)
			}
			w.redrawAll()
		case events.WinMove:
			e.SetHandled()
			// fmt.Printf("win move: %v\n", w.SystemWin.Position())
			windowGeometryLogf("recording from Move")
			w.SystemWindow.ConstrainFrame(true) // top only
			theWindowGeometrySaver.record(w)
			w.checkScreen()
		case events.WinFocus:
			// if we are not already the last in AllRenderWins, we go there,
			// as this allows focus to be restored to us in the future
			AllRenderWindows.moveToEnd(w)
			if !w.flags.HasFlag(winGotFocus) {
				w.flags.SetFlag(true, winGotFocus)
				if DebugSettings.WindowEventTrace {
					fmt.Printf("Win: %v got focus\n", w.name)
				}
				w.sendToWidgets(events.WindowFocus)
			} else {
				if DebugSettings.WindowEventTrace {
					fmt.Printf("Win: %v got extra focus\n", w.name)
				}
			}
			setCurrentRenderWindow(w)
		case events.WinFocusLost:
			if DebugSettings.WindowEventTrace {
				fmt.Printf("Win: %v lost focus\n", w.name)
			}
			if w.flags.HasFlag(winGotFocus) {
				w.flags.SetFlag(false, winGotFocus)
				w.sendToWidgets(events.WindowFocusLost)
			}
		case events.ScreenUpdate:
			if DebugSettings.WindowEventTrace {
				log.Println("Win: ScreenUpdate", w.name, screenConfig())
			}
			// the system color theme may have changed
			themeChanged := AppearanceSettings.Theme == ThemeAuto && TheApp.IsDark() != matcolor.SchemeIsDark
			if themeChanged {
				AppearanceSettings.Apply()
			}
			if !TheApp.Platform().IsMobile() { // native desktop
				if TheApp.NScreens() > 0 {
					if TheApp.Platform() == system.Offscreen && !themeChanged {
						// note: this improves testing reliability
						AppearanceSettings.Apply()
					}
					UpdateAll()
				}
				// Only this window gets the event, for all of them (as when
				// the screen that they were on is disconnected).
				theWindowGeometrySaver.screensChanged()
				runInEachWindow(func(w *renderWindow, rc *renderContext) { w.checkScreen() })
				if system.ScreenDebug {
					go func() { // (it locks each of the windows)
						theWindowGeometrySaver.logScreenUpdate("ScreenUpdate")
						// the system can move and resize the windows meanwhile
						time.Sleep(3 * time.Second)
						theWindowGeometrySaver.logScreenUpdate("3 seconds after ScreenUpdate")
					}()
				}
			} else {
				if themeChanged {
					UpdateAll()
				}
				w.resized()
			}
		}
	}
}

////////  Rendering

// renderParams are the key [renderWindow] params that determine if
// a scene needs to be restyled since last render, if these params change.
type renderParams struct {
	// logicalDPI is the current logical dots-per-inch resolution of the
	// window, which should be used for most conversion of standard units.
	logicalDPI float32

	// Geometry of the rendering window, in actual "dot" pixels used for rendering.
	geom math32.Geom2DInt
}

// needsRestyle returns true if the current render context
// params differ from those used in last render.
func (rp *renderParams) needsRestyle(rc *renderContext) bool {
	return rp.logicalDPI != rc.logicalDPI || rp.geom != rc.geom
}

// invalidate makes [renderParams.needsRestyle] return true until the next
// [renderParams.saveRender], so that the scene is restyled by its next update.
func (rp *renderParams) invalidate() {
	rp.logicalDPI = -1 // never a valid DPI
}

// saveRender grabs current render context params
func (rp *renderParams) saveRender(rc *renderContext) {
	rp.logicalDPI = rc.logicalDPI
	rp.geom = rc.geom
}

// renderContext provides rendering context from outer RenderWindow
// window to Stage and Scene elements to inform styling, layout
// and rendering. It also has the main Mutex for any updates
// to the window contents: use Lock for anything updating.
type renderContext struct {

	// logicalDPI is the current logical dots-per-inch resolution of the
	// window, which should be used for most conversion of standard units.
	logicalDPI float32

	// Geometry of the rendering window, in actual "dot" pixels used for rendering.
	geom math32.Geom2DInt

	// visible is whether the window is visible and should be rendered to.
	visible bool

	// rebuild is whether to force a rebuild of all Scene elements.
	rebuild bool

	// restyle is whether to restyle and lay out all Scenes, as when the
	// fonts that texts are measured with have changed.
	restyle bool

	// TextShaper is the text shaping system for the render context,
	// for doing text layout.
	textShaper shaped.Shaper

	// asyncScene is the scene whose [WidgetBase.AsyncLock] (or
	// [WidgetBase.AsyncLockIfShown]) holds the mutex, if any, for a test
	// function that exits while holding it (as on a failed require) to
	// be unlocked by [RenderImage] (see [unlockAbandoned]).
	asyncScene atomic.Pointer[Scene]

	// render mutex for locking out rendering and any destructive updates.
	// It is locked at the [renderWindow] level during rendering and
	// event processing to provide exclusive blocking of external updates.
	// Use [WidgetBase.AsyncLock] from any outside routine to grab the lock before
	// doing modifications. It is a pointer, as the window of an inspector
	// shares the mutex of the window that it inspects (see
	// [Stage.shareLockOf]).
	*sync.Mutex
}

// newRenderContext returns a new [renderContext] initialized according to
// the main Screen size and LogicalDPI as initial defaults.
// The actual window size is set during Resized method, which is typically
// called after the window is created by the OS.
func newRenderContext() *renderContext {
	rc := &renderContext{Mutex: &sync.Mutex{}}
	scr := system.TheApp.Screen(0)
	if scr != nil {
		rc.geom.SetRect(image.Rectangle{Max: scr.PixelSize})
		rc.logicalDPI = scr.LogicalDPI
	} else {
		rc.geom = math32.Geom2DInt{Size: image.Pt(1080, 720)}
		rc.logicalDPI = 160
	}
	rc.visible = true
	rc.textShaper = shaped.NewShaper()
	return rc
}

func (rc *renderContext) String() string {
	str := fmt.Sprintf("Geom: %s  Visible: %v", rc.geom, rc.visible)
	return str
}

func (w *renderWindow) renderContext() *renderContext {
	return w.mains.renderContext
}

////////  renderWindow

// renderWindow performs all rendering based on current Stages config.
// It locks and unlocks the renderContext itself, which is necessary so that
// there is a moment for other goroutines to acquire the lock and get necessary
// updates through (such as in offscreen testing).
func (w *renderWindow) renderWindow() {
	// anything that needs an update from now on wakes the window again,
	// if it goes idle in this pass (see [renderWindow.goIdle])
	w.paintWanted.Store(false)

	// While the last render is still being drawn, this pass is skipped,
	// without marking it to render again: the updates stay pending in the
	// scenes, for the next pass. Rendering again when there are none made
	// a window that takes longer to draw than a frame (a big one, on a
	// slow or software GPU) draw over and over without a change (#1590).
	if w.winRenderCounter.Load() > 0 { // still working
		if DebugSettings.WindowRenderTrace {
			log.Printf("RenderWindow: still rendering, skipped: %v\n", w.name)
		}
		return
	}

	offscreen := TheApp.Platform() == system.Offscreen

	sinceResize := time.Since(time.Unix(0, w.lastResize.Load()))
	if !offscreen && sinceResize < 100*time.Millisecond {
		// get many rapid updates during resizing, so just rerender last one if so.
		// this works best in practice after a lot of experimentation.
		w.flags.SetFlag(true, winRenderSkipped)
		w.SystemWindow.Composer().Redraw()
		return
	}

	// A hidden (closed with HideOnClose) or minimized window is not updated:
	// an update renders the scenes into their painters, whose render lists
	// are only taken (and reset) when the window is drawn, so they would
	// grow with every update until it is shown again, and then be drawn all
	// at once (taking minutes, for an app updated for hours while hidden).
	// The updates stay pending (in the flags of the scenes and widgets)
	// until it is shown again.
	rc := w.renderContext()
	rc.Lock() // (also for isVisible, which reads the stages)
	if !w.isVisible() || w.SystemWindow.Is(system.Minimized) {
		if DebugSettings.WindowRenderTrace {
			log.Printf("RenderWindow: skipping update on inactive / minimized window: %v\n", w.name)
		}
		// it is woken by the events of being shown again
		w.goIdle()
		rc.Unlock() // (keeping its rebuild and restyle until then)
		return
	}

	defer func() {
		rc.rebuild = false
		rc.restyle = false
		rc.Unlock()
	}()
	rebuild := rc.rebuild

	stageMods, sceneMods := w.mains.updateAll() // handles all Scene / Widget updates!
	top := w.mains.top()
	if top == nil || w.mains.stack.Len() == 0 {
		w.goIdle()
		return
	}
	spriteMods := top.Sprites.IsModified()

	spriteUpdateTime := DynamicsSettings.CursorBlinkTime
	if spriteUpdateTime == 0 {
		spriteUpdateTime = 500 * time.Millisecond
	}
	// active sprites, such as the blinking text cursor, are drawn again
	// periodically while the window has focus, but there is nothing to
	// draw again when there are none (an idle window does nothing).
	if w.flags.HasFlag(winGotFocus) && time.Since(w.lastSpriteDraw) > spriteUpdateTime && top.Sprites.hasActive() {
		spriteMods = true
	}

	if !spriteMods && !rebuild && !stageMods && !sceneMods { // nothing to do!
		if w.flags.HasFlag(winRenderSkipped) {
			w.flags.SetFlag(false, winRenderSkipped)
		} else {
			// animations run at every paint event; otherwise, the paint
			// events are paused until something needs an update
			if !w.mains.hasAnimations() {
				w.idleUntilBlink(top, spriteUpdateTime)
			}
			return
		}
	}

	if DebugSettings.WindowRenderTrace {
		log.Println("RenderWindow: doing render:", w.name)
		log.Println("rebuild:", rebuild, "stageMods:", stageMods, "sceneMods:", sceneMods)
	}

	if !w.SystemWindow.Lock() {
		if DebugSettings.WindowRenderTrace {
			log.Printf("RenderWindow: window was closed: %v\n", w.name)
		}
		return
	}

	// now we go in the proper bottom-up order to generate the [render.Scene]
	cp := w.SystemWindow.Composer()
	// On mobile, the system window, with its drawer, is destroyed while
	// the app is in the background, and it can be before the window is
	// made (when the app starts with the screen off), so there is nothing
	// to render to then (the composer is a nil pointer). The window is
	// rendered again when it is shown.
	if reflectx.IsNil(reflect.ValueOf(cp)) {
		w.SystemWindow.Unlock()
		w.goIdle() // (woken by the events of being shown again)
		return
	}
	cp.Start()
	sm := &w.mains
	n := sm.stack.Len()

	w.fillInsets(cp) // only does something on non-js

	// first, find the top-level window:
	winIndex := 0
	var winScene *Scene
	for i := n - 1; i >= 0; i-- {
		st := sm.stack.Values[i]
		if st.Type == WindowStage {
			if DebugSettings.WindowRenderTrace {
				log.Println("GatherScenes: main Window:", st.String())
			}
			winScene = st.Scene
			winIndex = i
			winScene.addRenderSources(cp, draw.Src, true)
			break
		}
	}

	if winScene == nil { // the window was closed, leaving other stages such as a dialog
		w.SystemWindow.Unlock()
		return
	}

	// then add everyone above that
	for i := winIndex + 1; i < n; i++ {
		st := sm.stack.Values[i]
		if st.Scrim && i == n-1 {
			// (in the window, where the scene is drawn at its position)
			cp.Add(ScrimSource(winScene.Geom.TotalBBox.Add(winScene.SceneGeom.Pos)), &st.Scrim)
		}
		st.Scene.addRenderSources(cp, draw.Over, false)
		if DebugSettings.WindowRenderTrace {
			log.Println("GatherScenes: overlay Stage:", st.String())
		}
	}

	// then add the popups for the top main stage
	for _, st := range top.popups.stack.Values {
		st.Scene.addRenderSources(cp, draw.Over, false)
		if DebugSettings.WindowRenderTrace {
			log.Println("GatherScenes: popup:", st.String())
		}
	}
	cp.Add(SpritesSource(top, winScene), &top.Sprites)
	w.lastSpriteDraw = time.Now()

	w.SystemWindow.Unlock()
	if offscreen || w.flags.HasFlag(winResize) || sinceResize < 500*time.Millisecond {
		w.winRenderCounter.Add(1)
		w.renderAsync(cp)
		if w.flags.HasFlag(winResize) {
			w.lastResize.Store(time.Now().UnixNano())
		}
		w.flags.SetFlag(false, winResize)
	} else {
		// note: it is critical to set *before* going into loop
		// because otherwise we can lose an entire pass before the goroutine starts!
		// function will turn flag off when it finishes.
		w.winRenderCounter.Add(1)
		go w.renderAsync(cp)
	}
}

// occludedRetry is how often a window checks whether it is still occluded
// (hidden), so that the GPU does not draw it (see [renderWindow.renderAsync]).
const occludedRetry = 100 * time.Millisecond

// renderAsync is the implementation of the main render pass,
// which is usually called in a goroutine.
// It calls the Compose function on the given composer.
func (w *renderWindow) renderAsync(cp composer.Composer) {
	if !w.SystemWindow.Lock() {
		w.winRenderCounter.Add(-1)
		// fmt.Println("renderAsync SystemWindow lock fail")
		return
	}
	// The window can have been hidden since this render was started, and it
	// must not be drawn then (see Hide of the desktop driver): it is drawn
	// again when it is shown.
	if w.SystemWindow.Is(system.Minimized) {
		w.SystemWindow.Unlock()
		w.flags.SetFlag(true, winRenderSkipped)
		w.winRenderCounter.Add(-1)
		return
	}
	// pr := profile.Start("Compose")
	// fmt.Println("start compose")
	cst := time.Now()
	cp.Compose()
	profile.Add("core window compose", time.Since(cst))
	// pr.End()
	occluded := isOccluded(cp)
	w.SystemWindow.Unlock()
	// Nothing was drawn while the window is occluded (hidden), which can
	// last until it is shown, without an event: so it is idle, and checks
	// every occludedRetry whether it still is, which is much cheaper than
	// rendering, to render again once it is not.
	if occluded {
		w.flags.SetFlag(true, winRenderSkipped)
		w.goIdle()
		if !w.occludedRetrying.Swap(true) { // (one retry at a time)
			time.AfterFunc(occludedRetry, func() { w.retryOccluded(cp) })
		}
	}
	w.winRenderCounter.Add(-1)
}

// isOccluded returns whether the given composer did not draw, as its
// window is occluded (hidden), if it can tell (see [gpu.Surface.Occluded]).
func isOccluded(cp composer.Composer) bool {
	od, ok := cp.(interface{ Occluded() bool })
	return ok && od.Occluded()
}

// retryOccluded wakes the window, to render it again, once the given
// composer of it is no longer occluded, checking again after
// occludedRetry while it is (see [renderWindow.renderAsync]).
func (w *renderWindow) retryOccluded(cp composer.Composer) {
	if !w.SystemWindow.Lock() { // closed
		w.occludedRetrying.Store(false)
		return
	}
	occluded := isOccluded(cp)
	w.SystemWindow.Unlock()
	if occluded {
		time.AfterFunc(occludedRetry, func() { w.retryOccluded(cp) })
		return
	}
	w.occludedRetrying.Store(false)
	w.SystemWindow.PaintWake()
}

// RenderSource returns the [render.Render] state from the [Scene.Painter].
func (sc *Scene) RenderSource(op draw.Op) composer.Source {
	sc.setFlag(false, sceneImageUpdated)
	return SceneSource(sc, op)
}

// renderWindowFlags are atomic bit flags for [renderWindow] state.
// They must be atomic to prevent race conditions.
type renderWindowFlags int32 //enums:bitflag -atomic -trim-prefix win

const (
	// winResize indicates that the window was just resized.
	winResize renderWindowFlags = iota

	// winStopEventLoop indicates that the event loop should be stopped.
	winStopEventLoop

	// winClosing is whether the window is closing.
	winClosing

	// winGotFocus indicates that have we received focus.
	winGotFocus

	// winRenderSkipped indicates that a render update was skipped, so
	// another update will be run to ensure full updating.
	winRenderSkipped
)

// The following is the pausing of the paint events of a window while there is
// nothing to update in it (see [system.Window.PaintIdle]), so that an
// idle app does not use the CPU, as on mobile in the background (#1659).
// The window is woken (see [renderWindow.wake]) by everything that needs
// an update: the flags of its scenes that drive updates, changes to its
// stages and sprites, animations, and all events.

// wake resumes the paint events of the window, if they are paused, as
// something in it needs to be updated. It can be called from any
// goroutine, and is cheap when the window is already awake.
func (w *renderWindow) wake() {
	if w == nil || w.paintWanted.Swap(true) {
		return
	}
	if sw := w.SystemWindow; sw != nil {
		sw.PaintWake()
	}
}

// goIdle pauses the paint events of the window, as there is nothing to
// update in it, until it is woken; it is woken right away if something
// needed an update since this render pass started.
func (w *renderWindow) goIdle() {
	sw := w.SystemWindow
	if sw == nil {
		return
	}
	sw.PaintIdle()
	if w.paintWanted.Load() {
		sw.PaintWake()
	}
}

// redrawAll makes the next render pass draw all of the scenes of the
// window again, even if nothing in them changed, as the window may be
// drawn to a new surface: on mobile, the system window of an app is made
// again when it comes back from the background, with the same size, and
// stayed blank, as the window went idle without drawing to it.
func (w *renderWindow) redrawAll() {
	w.flags.SetFlag(true, winRenderSkipped)
	w.wake()
}

// idleUntilBlink pauses the paint events of the window until the next
// blink of its active sprites, such as the text cursor, if it has focus.
func (w *renderWindow) idleUntilBlink(top *Stage, blink time.Duration) {
	if w.flags.HasFlag(winGotFocus) && top.Sprites.hasActive() {
		d := max(blink-time.Since(w.lastSpriteDraw), time.Millisecond)
		if w.blinkTimer == nil {
			w.blinkTimer = time.AfterFunc(d, w.wake)
		} else {
			w.blinkTimer.Reset(d)
		}
	}
	w.goIdle()
}

// hasAnimations returns whether any scene of the main stages, or of
// their popups, has animations, which run at every paint event.
func (sm *stages) hasAnimations() bool {
	for _, st := range sm.stack.Values {
		if st.Scene != nil && len(st.Scene.Animations) > 0 {
			return true
		}
		if st.Type.isMain() && st.popups != nil && st.popups != sm && st.popups.hasAnimations() {
			return true
		}
	}
	return false
}

// wake wakes the window of the stages (see [renderWindow.wake]).
func (sm *stages) wake() {
	if sm.renderWindow != nil {
		sm.renderWindow.wake()
		return
	}
	if sm.main != nil {
		sm.main.wake()
	}
}

// setModified records that the stages have been modified, waking their
// window to update them.
func (sm *stages) setModified() {
	sm.modified = true
	sm.wake()
}

// wake wakes the window of the stage (see [renderWindow.wake]).
func (st *Stage) wake() {
	if st == nil {
		return
	}
	if sm := st.mains.Load(); sm != nil && sm.renderWindow != nil {
		sm.renderWindow.wake()
	}
}

// wake wakes the window of the scene (see [renderWindow.wake]).
func (sc *Scene) wake() {
	sc.RenderWindow().wake()
}

// wakeFlags returns whether any of the given flags drives an update of
// a scene, for which its window is woken when one is set.
func wakeFlags(f []enums.BitFlag) bool {
	for _, fl := range f {
		switch fl {
		case sceneNeedsRender, sceneNeedsLayout, sceneHasDeferred:
			return true
		}
	}
	return false
}

// setModifiedNoLock records that the sprites have been modified, waking
// the window of their stage to draw them.
func (ss *Sprites) setModifiedNoLock() {
	ss.modified = true
	ss.stage.wake()
}

// renderWindowList is a list of [renderWindow]s.
type renderWindowList []*renderWindow

// add adds a window to the list.
func (wl *renderWindowList) add(w *renderWindow) {
	renderWindowGlobalMu.Lock()
	*wl = append(*wl, w)
	renderWindowGlobalMu.Unlock()
}

// delete removes a window from the list.
func (wl *renderWindowList) delete(w *renderWindow) {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	*wl = slices.DeleteFunc(*wl, func(rw *renderWindow) bool {
		return rw == w
	})
}

// Windows returns a copy of the list, which can be used without
// the lock that protects the list. Use it to go through the windows:
// the list itself changes when a window is opened, closed or gets the
// focus, while which an element of it can be nil.
func (wl *renderWindowList) Windows() []*renderWindow {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	return slices.Clone(*wl)
}

// Len returns the number of windows in the list.
func (wl *renderWindowList) Len() int {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	return len(*wl)
}

// last returns the last window of the list, or nil if it is empty.
func (wl *renderWindowList) last() *renderWindow {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	if len(*wl) == 0 {
		return nil
	}
	return (*wl)[len(*wl)-1]
}

// moveToEnd moves the given window to the end of the list,
// if it is not already the last one.
func (wl *renderWindowList) moveToEnd(w *renderWindow) {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	if len(*wl) == 0 || (*wl)[len(*wl)-1] == w {
		return
	}
	*wl = slices.DeleteFunc(*wl, func(rw *renderWindow) bool {
		return rw == w
	})
	*wl = append(*wl, w)
}

// FindName finds the window with the given name or title
// on the list (case sensitive).
// It returns the window if found and nil otherwise.
func (wl *renderWindowList) FindName(name string) *renderWindow {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	for _, w := range *wl {
		if w.name == name || w.title == name {
			return w
		}
	}
	return nil
}

// findData finds window with given Data on list -- returns
// window and true if found, nil, false otherwise.
// data of type string works fine -- does equality comparison on string contents.
func (wl *renderWindowList) findData(data any) (*renderWindow, bool) {
	if reflectx.IsNil(reflect.ValueOf(data)) {
		return nil, false
	}
	typ := reflect.TypeOf(data)
	if !typ.Comparable() {
		fmt.Printf("programmer error in RenderWinList.FindData: Scene.Data type %s not comparable (value: %v)\n", typ.String(), data)
		return nil, false
	}
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	for _, wi := range *wl {
		msc := wi.MainScene()
		if msc == nil {
			continue
		}
		if msc.Data == data {
			return wi, true
		}
	}
	return nil, false
}

// focused returns the (first) window in this list that has the WinGotFocus flag set
// and the index in the list (nil, -1 if not present)
func (wl *renderWindowList) focused() (*renderWindow, int) {
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()

	for i, fw := range *wl {
		if fw.flags.HasFlag(winGotFocus) {
			return fw, i
		}
	}
	return nil, -1
}

// focusNext focuses on the next window in the list, after the current Focused() one.
// It skips minimized windows.
func (wl *renderWindowList) focusNext() (*renderWindow, int) {
	fw, i := wl.focused()
	if fw == nil {
		return nil, -1
	}
	renderWindowGlobalMu.Lock()
	defer renderWindowGlobalMu.Unlock()
	sz := len(*wl)
	if sz == 1 {
		return nil, -1
	}

	for j := 0; j < sz-1; j++ {
		if i == sz-1 {
			i = 0
		} else {
			i++
		}
		fw = (*wl)[i]
		if !fw.SystemWindow.Is(system.Minimized) {
			fw.SystemWindow.Raise()
			break
		}
	}
	return fw, i
}

// AllRenderWindows is the list of all [renderWindow]s that have been created
// (dialogs, main windows, etc). Use [renderWindowList.Windows] to go through
// them, as the list can change at any time.
var AllRenderWindows renderWindowList

// dialogRenderWindows is the list of only dialog [renderWindow]s that
// have been created.
var dialogRenderWindows renderWindowList

// mainRenderWindows is the list of main [renderWindow]s (non-dialogs) that
// have been created.
var mainRenderWindows renderWindowList

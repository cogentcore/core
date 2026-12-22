// Copyright 2019 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// originally based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"image"
	"log"
	"math"
	"sync/atomic"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/gpu"
	"cogentcore.org/core/gpu/gpudraw"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/system/driver/base"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// Window is the implementation of [system.Window] for the desktop platform.
type Window struct {
	base.WindowMulti[*App, *composer.ComposerDrawer]

	// Glw is the glfw window associated with this window
	Glw *glfw.Window

	// Draw is the [gpudraw.Drawer] used for the Composer.
	Draw *gpudraw.Drawer // TODO: really need this separately?

	// ScreenName is the name of the last known screen this window was on
	ScreenWindow string

	// hidden is whether the window is hidden by [Window.Hide], until
	// [Window.Raise] shows it again. It is only used on the main thread.
	hidden bool

	// borderlessMax is whether a [system.Borderless] window is maximized by
	// [Window.SetMaximized], which the driver does itself for these windows,
	// as macOS reports them as zoomed (maximized) all of the time, and only
	// zooms windows with a title bar. restorePos and restoreSize are its
	// position and size in window manager units before that.
	borderlessMax bool
	restorePos    image.Point
	restoreSize   image.Point

	// shadow is whether the window has the shadow of the system, if it is a
	// [system.Borderless] one (see [Window.updateShadow]).
	shadow atomic.Bool

	// openSize is the size in window manager units that a window that was
	// opened maximized on Wayland gets when it is first restored, or 0
	// (see [Window.restoreOpenSize]). It is only used on the main thread.
	openSize image.Point

	// openLimited is whether the size of the window is fixed while it
	// opens (see [Window.limitOpenSize]). It is only used on the main thread.
	openLimited bool

	// transparent is whether the surface of the window is transparent, for
	// its rounded corners (see [Window.updateCorners]).
	transparent bool

	// contentScale has the bits of a float32 of the scale of the window on
	// Wayland, or 0 if it is not known yet (see [Window.contentScaleChanged]).
	contentScale atomic.Uint32
}

func (w *Window) IsVisible() bool {
	return w.WindowMulti.IsVisible() && w.Glw != nil
}

func (w *Window) SendPaintEvent() {
	w.This.Events().WindowPaint()
}

// borderlessMinSize is the minimum size of a [system.Borderless] window on
// Wayland, in window manager units.
const borderlessMinSize = 100

// newGlfwWindow makes a new glfw window for this window.
// It must be run on main.
func (w *Window) newGlfwWindow(opts *system.NewWindowOptions, sc *system.Screen) error {
	// glfw.DefaultWindowHints()
	if opts.Flags.HasFlag(system.FixedSize) {
		glfw.WindowHint(glfw.Resizable, glfw.False)
	} else {
		glfw.WindowHint(glfw.Resizable, glfw.True)
	}
	glfw.WindowHint(glfw.Visible, glfw.False) // needed to position
	glfw.WindowHint(glfw.Focused, glfw.True)
	// glfw.WindowHint(glfw.ScaleToMonitor, glfw.True)
	glfw.WindowHint(glfw.ClientAPI, glfw.NoAPI)
	// glfw.WindowHint(glfw.Samples, 0) // don't do multisampling for main window -- only in sub-render
	if opts.Flags.HasFlag(system.Maximized) {
		glfw.WindowHint(glfw.Maximized, glfw.True)
	} else {
		glfw.WindowHint(glfw.Maximized, glfw.False) // the hints are kept for the next window
	}
	if opts.Flags.HasFlag(system.Borderless) && !borderlessDecorated {
		glfw.WindowHint(glfw.Decorated, glfw.False)
	} else {
		glfw.WindowHint(glfw.Decorated, glfw.True)
	}
	if opts.Flags.HasFlag(system.Borderless) && glfw.GetPlatform() == glfw.PlatformWayland {
		glfw.WindowHint(glfw.TransparentFramebuffer, glfw.True) // for the corners
	} else {
		glfw.WindowHint(glfw.TransparentFramebuffer, glfw.False)
	}
	glfw.WindowHint(glfw.ScaleFramebuffer, glfw.True) // (GLFW 3.4 name of CocoaRetinaFramebuffer, #1470)
	if system.AppID != "" {
		// the desktop of Linux matches the windows of the app to its desktop
		// entry, as installed by core install, by these (#1841)
		glfw.WindowHintString(glfw.WaylandAppID, system.AppID)
		glfw.WindowHintString(glfw.X11ClassName, system.AppID)
		glfw.WindowHintString(glfw.X11InstanceName, system.AppID)
	}
	// todo: glfw.Floating for always-on-top -- could set for modal
	// the size we pass to glfw must be in window manager units
	sz := sc.WindowSizeFromPixels(opts.Size)
	fullscreen := opts.Flags.HasFlag(system.Fullscreen)
	// on macOS, the window goes into the fullscreen of the system once it
	// is made (see [Window.setNativeFullscreen])
	nativeFullscreen := fullscreen && TheApp.Platform() == system.MacOS
	if nativeFullscreen {
		fullscreen = false
	}
	var mon *glfw.Monitor
	if fullscreen {
		if mon = TheApp.monitor(sc.ScreenNumber); mon != nil {
			sz = sc.PixelSize // use screen size for fullscreen video mode resolution
		}
	}
	glw, err := glfw.CreateWindow(sz.X, sz.Y, opts.GetTitle(), mon, nil)
	if err != nil {
		return err
	}
	if !fullscreen {
		pos := opts.Pos.Add(sc.Geometry.Min) // screen relative
		glw.SetPos(pos.X, pos.Y)
		w.GeomMu.Lock()
		w.Pos = pos
		w.GeomMu.Unlock()
	}
	if opts.Icon != nil {
		glw.SetIcon(opts.Icon)
		setAppIcon(opts.Icon)
	}
	w.Glw = glw
	if isWayland() {
		if opts.Flags.HasFlag(system.Borderless) {
			// the compositor does not draw a shadow; it is fine if it is not supported
			glw.SetShadow(true)
		}
		w.setSizeLimits()
		switch {
		case fullscreen || opts.Flags.HasFlag(system.FixedSize):
		case opts.Flags.HasFlag(system.Maximized):
			w.openSize = sz
		default:
			w.limitOpenSize(sz)
		}
	}
	w.initDrag()
	w.initIME()
	if nativeFullscreen {
		w.setNativeFullscreen(true)
	}
	return nil
}

// setSizeLimits sets the limits of the size of the window on Wayland, on
// the main thread.
func (w *Window) setSizeLimits() {
	if w.Is(system.Borderless) {
		// the compositor resizes the window (see [Window.StartResize])
		w.Glw.SetSizeLimits(borderlessMinSize, borderlessMinSize, glfw.DontCare, glfw.DontCare)
	} else {
		w.Glw.SetSizeLimits(glfw.DontCare, glfw.DontCare, glfw.DontCare, glfw.DontCare)
	}
}

// openLimitDelay is the longest time that the size of a window is fixed
// while it opens (see [Window.limitOpenSize]).
const openLimitDelay = 2 * time.Second

// limitOpenSize fixes the size of a new window on Wayland to the given one,
// on the main thread, until the window has the focus, or for
// [openLimitDelay] if it does not get it. GNOME maximizes a window that
// covers most of the screen when it first appears, but not one of a
// fixed size, so that the window has the size that it was given, as that
// of the last time.
func (w *Window) limitOpenSize(sz image.Point) {
	w.openLimited = true
	w.Glw.SetSizeLimits(sz.X, sz.Y, sz.X, sz.Y)
	time.AfterFunc(openLimitDelay, func() {
		if !w.IsClosed() {
			w.App.RunOnMain(w.endOpenLimit)
		}
	})
}

// endOpenLimit ends [Window.limitOpenSize], on the main thread.
func (w *Window) endOpenLimit() {
	if w.Glw == nil || !w.openLimited {
		return
	}
	w.openLimited = false
	w.setSizeLimits()
}

// restoreOpenSize sets the size of a window that was opened maximized on
// Wayland when it is first restored, on the main thread: the compositor does
// not know the size from before that, and makes one up.
func (w *Window) restoreOpenSize() {
	if w.openSize == (image.Point{}) || w.Glw.GetAttrib(glfw.Maximized) == glfw.True {
		return
	}
	sz := w.openSize
	w.openSize = image.Point{}
	max := w.WinSize() // (still that of the maximized window)
	if sz.X >= max.X && sz.Y >= max.Y {
		return // it would still fill the screen
	}
	w.Glw.SetSize(sz.X, sz.Y)
}

// Screen gets the screen of the window, computing various window parameters.
func (w *Window) Screen() *system.Screen {
	scs := TheApp.ScreenList()
	if len(scs) == 0 {
		// the screens can be gone for a while, as when switching
		// remote desktop sessions on Windows (#1467)
		return w.lastScreen()
	}
	if w == nil || w.Glw == nil {
		return scs[0]
	}
	// GLFW is called on the main thread: its errors are passed to the
	// calls through one channel, so that an error of one call made on
	// another goroutine at the same time, as the "window position
	// unavailable" of each GetPos on Wayland, could be taken by this one,
	// which panicked with it (#1770).
	var sc *system.Screen
	monName := ""
	getScreen := func() {
		if w.Glw == nil { // closed by the time it runs on main
			return
		}
		// this returns nil for windowed windows (most of them); it only
		// works for fullscreen ones
		if mon := w.Glw.GetMonitor(); mon != nil {
			monName = mon.GetName()
			return
		}
		sc = w.GetScreenOverlap()
	}
	if onMainThread() {
		getScreen()
	} else {
		w.App.RunOnMain(getScreen)
	}
	if monName != "" {
		if ScreenDebug {
			log.Printf("ScreenDebug: desktop.Window.Screen: %v: got screen: %v\n", w.Nm, monName)
		}
		sc = TheApp.ScreenByName(monName)
		if sc == nil {
			log.Printf("ScreenDebug: desktop.Window.Screen: could not find screen of name: %v\n", monName)
			sc = scs[0]
		}
		goto setScreen
	}
	if sc == nil {
		return w.lastScreen()
	}
	// if monitorDebug {
	// 	log.Printf("ScreenDebug: desktop.Window.GetScreenOverlap: %v: got screen: %v\n", w.Nm, sc.Name)
	// }
setScreen:
	sc = w.scaledScreen(sc)
	w.Mu.Lock()
	defer w.Mu.Unlock()
	w.ScreenWindow = sc.Name
	w.PhysDPI = sc.PhysicalDPI
	w.GeomMu.Lock() // see [base.WindowMulti.GeomMu]
	w.DevicePixelRatio = sc.DevicePixelRatio
	if w.LogDPI == 0 {
		w.LogDPI = sc.LogicalDPI
	}
	w.GeomMu.Unlock()
	return sc
}

// lastScreen returns a screen with the parameters of the screen that
// the window was last on, for when there are no screens.
func (w *Window) lastScreen() *system.Screen {
	sc := &system.Screen{Name: "none", DevicePixelRatio: 1, LogicalDPI: 160, PhysicalDPI: 160}
	if w == nil {
		return sc
	}
	w.Mu.Lock()
	sc.Name = w.ScreenWindow
	if w.PhysDPI > 0 {
		sc.PhysicalDPI = w.PhysDPI
	}
	w.Mu.Unlock()
	w.GeomMu.Lock()
	if w.DevicePixelRatio > 0 {
		sc.DevicePixelRatio = w.DevicePixelRatio
	}
	sc.WindowScale = windowScale(sc.DevicePixelRatio)
	if w.LogDPI > 0 {
		sc.LogicalDPI = w.LogDPI
	}
	w.GeomMu.Unlock()
	return sc
}

// GetScreenOverlap gets the monitor for given window
// based on overlap of geometry, using limited glfw 3.3 api,
// which does not provide this functionality.
// See: https://github.com/glfw/glfw/issues/1699
// This is adapted from slawrence2302's code posted there.
func (w *Window) GetScreenOverlap() *system.Screen {
	w.App.Mu.Lock()
	defer w.App.Mu.Unlock()

	var wgeom image.Rectangle
	// On Wayland, a window does not know its position: GetPos only gives
	// an error, which could be taken by a call on another thread at the
	// same time, as PostEmptyEvent, which panicked with it (#1770).
	if glfw.GetPlatform() != glfw.PlatformWayland {
		wgeom.Min.X, wgeom.Min.Y = w.Glw.GetPos()
	}
	var sz image.Point
	sz.X, sz.Y = w.Glw.GetSize()
	wgeom.Max = wgeom.Min.Add(sz)

	var csc *system.Screen
	var ovlp int
	for _, sc := range TheApp.ScreenList() {
		isect := sc.Geometry.Intersect(wgeom).Size()
		ov := isect.X * isect.Y
		if ov > ovlp || ovlp == 0 {
			csc = sc
			ovlp = ov
		}
	}
	return csc
}

// Position returns the position of the window, as set by [Window.Moved],
// relative to the given screen if it is not nil. It does not wait on
// [Window.Mu], which is held while the window renders, and opening a new
// window gets the position of the last one.
func (w *Window) Position(screen *system.Screen) image.Point {
	w.GeomMu.Lock()
	ps := w.Pos
	w.GeomMu.Unlock()
	if screen != nil {
		ps = ps.Sub(screen.Geometry.Min)
	}
	return ps
}

func (w *Window) SetTitle(title string) {
	if w.IsClosed() {
		return
	}
	w.WindowMulti.SetTitle(title)
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		w.Glw.SetTitle(title)
	})
}

func (w *Window) SetIcon(images []image.Image) {
	if w.IsClosed() {
		return
	}
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		w.Glw.SetIcon(images)
		setAppIcon(images)
	})
}

func (w *Window) SetWinSize(sz image.Point) {
	if w.IsClosed() || w.Is(system.Fullscreen) {
		return
	}
	// note: anything run on main only doesn't need lock -- implicit lock
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		w.Glw.SetSize(sz.X, sz.Y)
	})
}

func (w *Window) SetSize(sz image.Point) {
	sc := w.Screen()
	sz = sc.WindowSizeFromPixels(sz)
	w.SetWinSize(sz)
}

func (w *Window) SetPos(pos image.Point, screen *system.Screen) {
	if w.IsClosed() || w.Is(system.Fullscreen) {
		return
	}
	if screen != nil {
		pos = pos.Add(screen.Geometry.Min)
	}
	// note: anything run on main only doesn't need lock -- implicit lock
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		w.Glw.SetPos(pos.X, pos.Y)
	})
}

func (w *Window) SetGeometry(fullscreen bool, pos, size image.Point, screen *system.Screen) {
	if w.IsClosed() {
		return
	}
	if pos == (image.Point{}) {
		pos = w.Pos
	}
	if size == (image.Point{}) {
		size = w.Size()
	}
	if screen != nil {
		pos = pos.Add(screen.Geometry.Min)
	}
	sc := w.Screen()
	if screen != nil {
		sc = screen // critical to use this b/c w.Screen() can be wrong on new screen sequence
	}
	size = sc.WindowSizeFromPixels(size)
	// note: anything run on main only doesn't need lock -- implicit lock
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		if w.Is(system.Fullscreen) != fullscreen && w.setNativeFullscreen(fullscreen) {
			return
		}
		switch {
		case w.Is(system.Fullscreen) && !fullscreen:
			w.Flgs.SetFlag(false, system.Fullscreen)
			w.Glw.SetMonitor(nil, pos.X, pos.Y, size.X, size.Y, glfw.DontCare)
		case fullscreen:
			w.Flgs.SetFlag(true, system.Fullscreen)
			if screen != nil {
				sc = screen
			}
			mon := w.App.monitor(sc.ScreenNumber)
			if mon == nil {
				break
			}
			w.Glw.SetMonitor(mon, 0, 0, sc.PixelSize.X, sc.PixelSize.Y, glfw.DontCare)
		default:
			w.Glw.SetSize(size.X, size.Y)
			w.Glw.SetPos(pos.X, pos.Y)
		}
	})
}

func (w *Window) ConstrainFrame(topOnly bool) sides.Sides[int] {
	if w.IsClosed() || w.Is(system.Fullscreen) || w.Is(system.Maximized) {
		return w.FrameSize
	}
	if TheApp.Platform() == system.Windows && (w.Pos.X == -32000 || w.Pos.Y == -32000) {
		return w.FrameSize
	}
	l, t, r, b := w.Glw.GetFrameSize()
	w.FrameSize.Set(t, r, b, l)
	sc := w.Screen()
	if sc == nil {
		return w.FrameSize
	}
	scSize := sc.Geometry.Size()
	// fmt.Println("\tconstrainframe screen:", sc.Name, scSize, w.FrameSize, "geom:", w.Pos, w.WnSize)
	frSize := image.Pt(w.FrameSize.Left+w.FrameSize.Right, w.FrameSize.Top+w.FrameSize.Bottom)
	frOff := image.Pt(w.FrameSize.Left, w.FrameSize.Top)
	sz := w.WinSize().Add(frSize)
	scpos := w.Pos.Sub(sc.Geometry.Min)
	pos := scpos.Sub(frOff)
	cpos, csz := system.ConstrainWindowGeometry(pos, sz, scSize)
	cpos = cpos.Add(frOff)
	csz = csz.Sub(frSize)
	// fmt.Println("\tconstrainframe pos:", scpos, "cpos:", cpos, "size:", w.WnSize, "csz:", csz)
	change := false
	pos = scpos
	if !topOnly && cpos.X > pos.X {
		change = true
		pos.X = cpos.X
	}
	if cpos.Y > pos.Y {
		change = true
		pos.Y = cpos.Y
	}
	sz = w.WinSize()
	if !topOnly && csz.X < sz.X {
		change = true
		sz.X = csz.X
	}
	if !topOnly && csz.Y < sz.Y {
		change = true
		sz.Y = csz.Y
	}
	if change {
		// fmt.Println("\tconstrainframe changed:", pos, sz)
		w.SetGeometry(false, pos, sz, sc)
	}
	return w.FrameSize
}

func (w *Window) Show() {
	if w.IsClosed() {
		return
	}
	// note: anything run on main only doesn't need lock -- implicit lock
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		w.Glw.Show()
	})
}

func (w *Window) Raise() {
	w.raise("")
}

// raise raises the window, with the given activation token if it is not
// empty, which another program gave the app, as when the user clicks one of
// its notifications: Wayland otherwise only lets an app that has the focus
// give it to a window.
func (w *Window) raise(token string) {
	if w.IsClosed() {
		return
	}
	// note: anything run on main only doesn't need lock -- implicit lock
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		focus := func() {
			if token == "" || w.Glw.Activate(token) != nil {
				w.Glw.Focus()
			}
		}
		switch {
		case w.hidden:
			// it is only drawn once it is shown (see [Window.Hide])
			w.hidden = false
			if isWayland() && !w.Is(system.FixedSize) && !w.Is(system.Fullscreen) && w.Glw.GetAttrib(glfw.Maximized) != glfw.True {
				// it is a new window for the compositor
				wd, ht := w.Glw.GetSize()
				w.limitOpenSize(image.Pt(wd, ht))
			}
			w.Glw.Show()
			w.Flgs.SetFlag(false, system.Minimized)
			focus()
			w.Event.Window(events.WinShow)
		case w.Is(system.Minimized) && token == "":
			w.Glw.Restore()
		default:
			focus()
		}
	})
}

func (w *Window) Hide() {
	if w.IsClosed() {
		return
	}
	w.App.RunOnMain(func() {
		if w.Glw == nil || w.hidden {
			return
		}
		w.hidden = true
		// On Wayland, a frame that is drawn to a hidden window makes it an
		// error to show it again, which ends the connection. So this waits
		// for a frame that is being drawn, under the lock, and there are no
		// more of them while it is minimized (which does not need the main
		// thread, so this cannot deadlock).
		w.Mu.Lock()
		w.Flgs.SetFlag(true, system.Minimized)
		w.Glw.Hide()
		w.Mu.Unlock()
		w.Event.Window(events.WinMinimize)
	})
}

func (w *Window) Minimize() {
	if w.IsClosed() {
		return
	}
	// note: anything run on main only doesn't need lock -- implicit lock
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		w.Glw.Iconify()
	})
}

func (w *Window) SetMaximized(maximized bool) {
	if w.IsClosed() || w.Is(system.Fullscreen) {
		return
	}
	w.App.RunOnMain(func() {
		if w.Glw == nil { // by time we got to main, could be diff
			return
		}
		if w.ownMaximize() {
			w.setBorderlessMaximized(maximized)
			return
		}
		if maximized {
			w.Glw.Maximize()
		} else {
			w.Glw.Restore()
		}
	})
}

// setBorderlessMaximized maximizes a [system.Borderless] window to the
// work area of its screen, or restores it, on the main thread.
func (w *Window) setBorderlessMaximized(maximized bool) {
	if maximized == w.borderlessMax {
		return
	}
	if !maximized {
		w.borderlessMax = false
		w.Glw.SetPos(w.restorePos.X, w.restorePos.Y)
		w.Glw.SetSize(w.restoreSize.X, w.restoreSize.Y)
		w.Flgs.SetFlag(false, system.Maximized)
		return
	}
	mon := TheApp.monitor(w.Screen().ScreenNumber)
	if mon == nil {
		return
	}
	w.restorePos.X, w.restorePos.Y = w.Glw.GetPos()
	w.restoreSize.X, w.restoreSize.Y = w.Glw.GetSize()
	w.borderlessMax = true
	x, y, wd, ht := mon.GetWorkarea()
	w.Glw.SetPos(x, y)
	w.Glw.SetSize(wd, ht)
	w.Flgs.SetFlag(true, system.Maximized)
}

func (w *Window) Close() {
	if w == nil || !w.MarkClosing() {
		return
	}
	w.Window.CloseBase()

	w.Mu.Lock()
	defer w.Mu.Unlock()

	w.App.RunOnMain(func() {
		w.Draw.System.WaitDone()
		if w.DestroyGPUFunc != nil {
			w.DestroyGPUFunc()
		}
		var surf *gpu.Surface
		if sf, ok := w.Draw.Renderer().(*gpu.Surface); ok {
			surf = sf
		}
		w.Draw.Release()
		if surf != nil { // note: release surface after draw
			surf.Release()
		}
		w.closeDrag()
		w.Glw.Destroy()
		w.Glw = nil // marks as closed for all other calls
		w.Draw = nil
		w.Compose = nil
	})
}

func (w *Window) SetMousePos(x, y float64) {
	if !w.IsVisible() {
		return
	}
	w.Mu.Lock()
	defer w.Mu.Unlock()
	r := float64(w.windowPixelRatio())
	w.Glw.SetCursorPos(x/r, y/r)
}

func (w *Window) SetCursorEnabled(enabled, raw bool) {
	w.CursorEnabled = enabled
	if enabled {
		w.Glw.SetInputMode(glfw.CursorMode, glfw.CursorNormal)
	} else {
		w.Glw.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
		if raw && glfw.RawMouseMotionSupported() {
			w.Glw.SetInputMode(glfw.RawMouseMotion, glfw.True)
		}
	}
}

////////  Window Callbacks

func (w *Window) Moved(gw *glfw.Window, x, y int) {
	go func() {
		w.GeomMu.Lock() // see [Window.Position]
		w.Pos = image.Pt(x, y)
		w.GeomMu.Unlock()
		w.imeMoved()
		// w.app.GetScreens() // this can crash here on win disconnect..
		// the geometry only changes on another screen: otherwise the window
		// is not resized (and so redrawn) as it moves, as when dragged
		w.Mu.Lock()
		cursc := w.ScreenWindow
		w.Mu.Unlock()
		if sc := w.Screen(); sc.Name != cursc { // (Screen sets ScreenWindow)
			w.updateGeometry() // critical to update size etc here.
		}
		w.Event.Window(events.WinMove)
	}()
}

func (w *Window) WinResized(gw *glfw.Window, width, height int) {
	w.restoreOpenSize()
	go func() {
		// w.app.GetScreens()  // this can crash here on win disconnect..
		if ScreenDebug {
			log.Printf("desktop.Window.WinResized: %v: %v (was: %v)\n", w.Nm, image.Pt(width, height), w.Size())
		}
		w.updateGeometry()
	}()
}

// MoveToCursor moves the window so that the given position in it, in
// window coordinates (as for [Window.Position]), is under the mouse cursor,
// as when dragging the window by that position. The cursor and the window
// position are read together on the main thread, so the window follows
// the cursor exactly, even while the moves are still being made.
func (w *Window) MoveToCursor(grab image.Point) {
	if w.IsClosed() {
		return
	}
	w.App.RunOnMain(func() {
		if w.Glw == nil {
			return
		}
		cx, cy := w.Glw.GetCursorPos()
		x, y := w.Glw.GetPos()
		nx := x + int(math.Round(cx)) - grab.X
		ny := y + int(math.Round(cy)) - grab.Y
		if nx != x || ny != y {
			w.Glw.SetPos(nx, ny)
		}
	})
}

// StartMove starts a move of the window by the compositor on Wayland, where
// apps cannot set the positions of their windows, which goes on until the
// mouse button is released. It must be called with the mouse button down.
// It returns false on other platforms (see [Window.MoveToCursor]).
func (w *Window) StartMove() bool {
	return w.startCompositor(func() error { return w.Glw.StartMove() })
}

// StartResize is like [Window.StartMove], for resizing the window by the
// edges in the given direction: negative for the left or top edge, and
// positive for the right or bottom one.
func (w *Window) StartResize(dir image.Point) bool {
	return w.startCompositor(func() error { return w.Glw.StartResize(dir.X, dir.Y) })
}

// startCompositor runs the given function on the main thread on Wayland,
// returning false on other platforms.
func (w *Window) startCompositor(start func() error) bool {
	if w.IsClosed() || glfw.GetPlatform() != glfw.PlatformWayland {
		return false
	}
	w.App.RunOnMain(func() {
		if w.Glw != nil {
			errors.Log(start())
		}
	})
	return true
}

// ownMaximize returns whether the window is maximized by the driver
// (see [Window.SetMaximized]): an undecorated [system.Borderless] one,
// except on Wayland, where the compositor maximizes it, as apps cannot set
// the positions of their windows.
func (w *Window) ownMaximize() bool {
	return w.Is(system.Borderless) && !borderlessDecorated && glfw.GetPlatform() != glfw.PlatformWayland
}

// borderlessCornerRadius is the radius of the top corners of a
// [system.Borderless] window on Wayland, in window manager units, which is
// that of the windows of Ubuntu.
const borderlessCornerRadius = 12

// useTransparent returns whether the window was made with a transparent
// framebuffer, for its rounded corners: a [system.Borderless] one on
// Wayland, where the compositor does not round the corners of windows
// that draw their own title bar.
func (w *Window) useTransparent() bool {
	return w.Is(system.Borderless) && glfw.GetPlatform() == glfw.PlatformWayland && w.Glw.GetAttrib(glfw.TransparentFramebuffer) == glfw.True
}

// updateCorners sets the top corners of a transparent window to be rounded,
// or square if it fills the screen, for the given size of the window in
// window manager units and in pixels.
func (w *Window) updateCorners(wsz, fbsz image.Point) {
	if !w.transparent {
		return
	}
	radius := float32(0)
	if !w.Is(system.Maximized) && !w.Is(system.Fullscreen) && wsz.X > 0 {
		radius = borderlessCornerRadius * float32(fbsz.X) / float32(wsz.X)
	}
	w.Draw.SetTopCorners(radius)
}

// updateShadow sets whether a [system.Borderless] window has the shadow of
// the system, on platforms where that is set for it (see [Window.setShadow]):
// not if it is maximized or fullscreen.
func (w *Window) updateShadow() {
	on := !w.Is(system.Maximized) && !w.Is(system.Fullscreen)
	if !w.Is(system.Borderless) || w.shadow.Swap(on) == on {
		return
	}
	set := func() {
		if w.Glw != nil { // (closed by the time it runs on main)
			w.setShadow(on)
		}
	}
	if onMainThread() {
		set()
	} else {
		w.App.RunOnMain(set)
	}
}

func (w *Window) updateMaximized() {
	if w.ownMaximize() {
		w.Flgs.SetFlag(w.borderlessMax, system.Maximized)
		return
	}
	w.Flgs.SetFlag(w.Glw.GetAttrib(glfw.Maximized) == glfw.True, system.Maximized)
}

func (w *Window) updateGeometry() {
	w.Mu.Lock()
	cursc := w.ScreenWindow
	w.Mu.Unlock()
	sc := w.Screen() // gets parameters
	w.Mu.Lock()
	if w.Glw == nil { // closed since the resize that this is for
		w.Mu.Unlock()
		return
	}
	w.updateMaximized()
	var wsz image.Point
	wsz.X, wsz.Y = w.Glw.GetSize()
	var fbsz image.Point
	fbsz.X, fbsz.Y = w.Glw.GetFramebufferSize()
	w.GeomMu.Lock()
	w.WnSize = wsz
	w.PixelSize = fbsz
	w.LogDPI = sc.LogicalDPI
	w.GeomMu.Unlock()
	w.PhysDPI = sc.PhysicalDPI
	newsc := w.ScreenWindow // read under Mu: Screen sets it on other goroutines
	w.updateCorners(wsz, fbsz)
	w.Draw.System.Renderer.SetSize(fbsz)
	w.Mu.Unlock()
	w.updateShadow()
	if cursc != newsc {
		if ScreenDebug {
			log.Printf("desktop.Window.updateGeometry: %v: got new screen: %v (was: %v)\n", w.Nm, newsc, cursc)
		}
	}
	w.Event.WindowResize()
}

func (w *Window) FbResized(gw *glfw.Window, width, height int) {
	// the user can go into and out of the fullscreen of macOS themself,
	// which resizes the window (and its framebuffer is then that of the
	// screen less the bar of the camera, not the whole screen)
	w.syncNativeFullscreen()
	native := TheApp.Platform() == system.MacOS
	go func() {
		if w.Is(system.Fullscreen) && !native {
			sc := w.Screen()
			width = sc.PixelSize.X
			height = sc.PixelSize.Y
		}
		fbsz := image.Point{width, height}
		if cur := w.Size(); cur != fbsz {
			if ScreenDebug {
				log.Printf("desktop.Window.FbResized: %v: %v (was: %v)\n", w.Nm, fbsz, cur)
			}
			w.updateGeometry()
		}
	}()
}

func (w *Window) OnCloseReq(gw *glfw.Window) {
	go w.SystemCloseReq()
}

func (w *Window) Focused(gw *glfw.Window, focused bool) {
	w.imeFocus(focused)
	if focused {
		w.endOpenLimit()
	}
	// w.Flgs.SetFlag(focused, system.Focused)
	if focused {
		w.Event.Window(events.WinFocus)
	} else {
		w.Event.Last.MousePos = image.Point{-1, -1} // key for preventing random click to same location
		w.Event.Window(events.WinFocusLost)
	}
}

func (w *Window) Iconify(gw *glfw.Window, iconified bool) {
	w.Flgs.SetFlag(iconified, system.Minimized)
	if iconified {
		w.Event.Window(events.WinMinimize)
	} else {
		w.Screen() // gets parameters
		w.Event.Window(events.WinMinimize)
	}
}

// pixelRatio returns the DevicePixelRatio of the window, which is set
// on other goroutines (see [base.WindowMulti.GeomMu]).
func (w *Window) pixelRatio() float32 {
	_, dpr := w.ScaleDPI()
	return dpr
}

// windowPixelRatio returns the number of pixels in a unit of the window
// manager for the window, in which glfw gives the positions of the mouse
// (see [system.Screen.WindowScale]).
func (w *Window) windowPixelRatio() float32 {
	if r := windowScale(w.pixelRatio()); r > 0 {
		return r
	}
	return 1
}

// Copyright 2019 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

var (
	// ScreenPollInterval is the time between checking if screens have changed.
	// This is primarily for detecting changes after sleep, in which case
	// the interval has likely been much longer than a few seconds.
	ScreenPollInterval = time.Second

	// Note: MacOS monitor situation is significantly buggy.  we try to work around this.
	// https://github.com/glfw/glfw/issues/2160
	MacOsBuiltinMonitor = "Built-in Retina Display"
)

// MonitorChange is called when a monitor is connected to or
// disconnected from the system.
func (a *App) MonitorChange(monitor *glfw.Monitor, event glfw.PeripheralEvent) {
	if system.ScreenDebug {
		var enm string
		if event == glfw.Connected {
			enm = "Connected"
		} else {
			enm = "Disconnected"
		}
		name := ""
		if monitor != nil {
			name = monitor.GetName()
		}
		system.ScreenLogf("monitorChange: %v event: %v", name, enm)
	}
	// glfw is used on the main thread, where this callback runs
	a.GetScreens()
	a.screensChanged("monitorChange")
}

// screensChanged updates the windows for the current screens (after
// [App.GetScreens]): the logical DPI and device pixel ratio of each window
// from the screen it is now on, and then sends
// an [events.ScreenUpdate] event, which updates all of the windows.
// The from argument says what found the change, for [system.ScreenDebug].
func (a *App) screensChanged(from string) {
	// the windows are updated on another goroutine, as they lock App.Mu
	go func() {
		a.Mu.Lock()
		wins := slices.Clone(a.Windows) // (windows can close meanwhile)
		a.Mu.Unlock()
		if len(wins) == 0 {
			system.ScreenLogf("%s: no windows, NOT sending screen update", from)
			return
		}
		for _, w := range wins {
			w.logState(from + ": before")
			w.updatePosition()
			sc := w.Screen() // (also sets its device pixel ratio)
			if sc == nil {
				continue
			}
			w.SetLogicalDPI(sc.LogicalDPI)
			w.logState(from + ": after")
		}
		system.ScreenLogf("%s: sending screen update to window %q only (of %d)", from, wins[0].Titl, len(wins))
		wins[0].Event.Window(events.ScreenUpdate)
		if system.ScreenDebug {
			// the system can move and resize the windows meanwhile
			time.Sleep(3 * time.Second)
			for _, w := range wins {
				w.logState(from + ": 3 seconds later")
			}
		}
	}()
}

// updatePosition gets the position of the window from the system. Positions
// are relative to the main screen, so when that changes, a window can have
// another one without being moved, for which there is no [Window.Moved]:
// on macOS, they are measured from the bottom of the screen.
func (w *Window) updatePosition() {
	if w.IsClosed() {
		return
	}
	w.App.RunOnMain(func() {
		if w.Glw == nil {
			return
		}
		x, y := w.Glw.GetPos()
		w.GeomMu.Lock()
		w.Pos = image.Pt(x, y)
		w.GeomMu.Unlock()
	})
}

// logState logs the geometry of the window, as it is known to the driver
// and as glfw has it now, for [system.ScreenDebug].
func (w *Window) logState(from string) {
	if !system.ScreenDebug || w.IsClosed() {
		return
	}
	var pos, size, fb image.Point
	var scale float32
	get := func() {
		if w.Glw == nil {
			return
		}
		pos.X, pos.Y = w.Glw.GetPos()
		size.X, size.Y = w.Glw.GetSize()
		fb.X, fb.Y = w.Glw.GetFramebufferSize()
		scale, _ = w.Glw.GetContentScale()
	}
	if onMainThread() {
		get()
	} else {
		w.App.RunOnMain(get)
	}
	w.Mu.Lock()
	scn := w.ScreenWindow
	w.Mu.Unlock()
	w.GeomMu.Lock()
	dpos, dsize, dpx, dpr, dpi := w.Pos, w.WnSize, w.PixelSize, w.DevicePixelRatio, w.LogDPI
	w.GeomMu.Unlock()
	system.ScreenLogf("%s: window %q on screen %q, maximized %v, fullscreen %v, minimized %v\n\tdriver: pos %v size %v pixels %v pixel ratio %g logical DPI %g\n\tglfw:   pos %v size %v pixels %v scale %g", from, w.Titl, scn, w.Is(system.Maximized), w.Is(system.Fullscreen), w.Is(system.Minimized), dpos, dsize, dpx, dpr, dpi, pos, size, fb, scale)
}

// screenString returns the main properties of the given screen.
func screenString(sc *system.Screen) string {
	return fmt.Sprintf("%q geometry %v pixels %v pixel ratio %g logical DPI %g physical DPI %g", sc.Name, sc.Geometry, sc.PixelSize, sc.DevicePixelRatio, sc.LogicalDPI, sc.PhysicalDPI)
}

// lastScreensLog is what [App.GetScreens] last logged.
var lastScreensLog string

var lastScreenPoll time.Time

// PollScreenChanges checks whether the screens have changed, every
// [ScreenPollInterval], as glfw does not report every change (as of
// monitors unplugged during sleep), and updates the windows if so,
// as [App.MonitorChange] does. It is called on the main thread.
func (a *App) PollScreenChanges() {
	now := time.Now()
	if now.Sub(lastScreenPoll) < ScreenPollInterval {
		return
	}
	lastScreenPoll = now

	changes, available := a.ScreensState()
	if len(glfw.GetMonitors()) == 0 && !available {
		return // still none
	}
	scs := a.ScreenList()
	old := make([]system.Screen, len(scs))
	for i, sc := range scs {
		old[i] = *sc
	}
	// the screens are always read again, so that they are current after a
	// change of their number (they were not, so the windows kept the DPI
	// of a monitor that was unplugged, with a screen update every second)
	a.GetScreens()
	// (the same screens can be back after there were none)
	nchanges, available := a.ScreensState()
	if nchanges != changes || !a.screensEqual(old) {
		system.ScreenLogf("PollScreenChanges: screens changed: %d screens (was %d), available: %v", a.NScreens(), len(old), available)
		a.screensChanged("PollScreenChanges")
	}
}

// screensEqual returns whether the current screens are the same as the
// given ones.
func (a *App) screensEqual(old []system.Screen) bool {
	scs := a.ScreenList()
	if len(old) != len(scs) {
		return false
	}
	for i, sc := range scs {
		if old[i] != *sc {
			return false
		}
	}
	return true
}

// GetScreens gets the current screens from glfw, on the main thread.
func (a *App) GetScreens() {
	probeWaylandScales()

	a.Mu.Lock()
	defer a.Mu.Unlock()

	// the screens are read every [ScreenPollInterval], so what is logged
	// is only shown when it has changed
	var logs strings.Builder
	logf := func(format string, args ...any) {
		if system.ScreenDebug {
			fmt.Fprintf(&logs, "\n\t"+format, args...)
		}
	}
	defer func() {
		if str := logs.String(); str != lastScreensLog {
			lastScreensLog = str
			system.ScreenLogf("%s", strings.TrimSpace(str))
		}
	}()

	mons := glfw.GetMonitors()
	sz := len(mons)
	if sz == 0 {
		// The screens can be gone for a while, as when switching remote
		// desktop sessions on Windows, so the last ones are kept (#1467).
		logf("getScreens: no screens found, keeping the last ones")
		a.SetScreensGone()
		return
	}
	// The new screens are made in a new list, set at the end, as the
	// list is read from other goroutines.
	monitors := slices.Clone(mons)
	var screens []*system.Screen
	if system.ScreenDebug {
		pm := glfw.GetPrimaryMonitor()
		logf("Primary monitor: %s   first monitor: %s", pm.GetName(), mons[0].GetName())
	}
	screens = make([]*system.Screen, 0, sz)
	scNo := 0
	for i := range sz {
		mon := mons[i]
		logf("getScreens: mon number: %v name: %v", i, mon.GetName())
		for len(screens) <= scNo {
			screens = append(screens, &system.Screen{})
		}
		sc := screens[scNo]
		vm := mon.GetVideoMode()
		if vm == nil || vm.Width == 0 || vm.Height == 0 {
			logf("getScreens: screen %v has no size!", sc.Name)
			if a.Platform() == system.MacOS {
				si, has := a.FindScreenInfo(MacOsBuiltinMonitor)
				if has {
					*sc = *si
					sc.ScreenNumber = scNo
					sc.UpdateLogicalDPI()
					logf("getScreens: MacOS recovered screen info from %v", sc.Name)
					scNo++
					continue
				}
				// use plausible defaults.. sheesh
				sc.ScreenNumber = scNo
				sc.Name = MacOsBuiltinMonitor
				sc.Geometry.Max = image.Point{2056, 1329}
				sc.DevicePixelRatio = 2
				sc.PixelSize = sc.Geometry.Max.Mul(2)
				sc.PhysicalSize = image.Point{344, 222}
				sc.Depth = 24
				sc.RefreshRate = 60
				sc.UpdatePhysicalDPI()
				sc.UpdateLogicalDPI()
				logf("getScreens: MacOS unknown display set to Built-in Retina Display %d: %s", i, screenString(sc))
				scNo++
				continue
			}
			screens = slices.Delete(screens, scNo, scNo+1)
			monitors = slices.Delete(monitors, scNo, scNo+1)
			continue
		}
		pw, ph := mon.GetPhysicalSize()
		if pw == 0 {
			logf("physical size %s returned 0 -- bailing", mon.GetName())
			screens = slices.Delete(screens, scNo, scNo+1)
			monitors = slices.Delete(monitors, scNo, scNo+1)
			continue
		}
		x, y := mon.GetPos()
		cscx, _ := mon.GetContentScale() // note: requires glfw 3.3
		if math32.IsNaN(cscx) {
			logf("GetContentScale on %s returned NaN -- trying saved info..", mon.GetName())
			si, has := a.FindScreenInfo(mon.GetName())
			if has {
				cscx = si.DevicePixelRatio
				logf("recovered value of: %g for screen: %s", cscx, si.Name)
			} else {
				cscx = 1
				logf("using default of 1 -- may not be correct!")
			}
		}
		if cscx < 1 {
			cscx = 1
		}
		sc.Name = mon.GetName()
		sc.ScreenNumber = scNo
		sc.Geometry = image.Rectangle{Min: image.Point{x, y}, Max: image.Point{x + vm.Width, y + vm.Height}}
		sc.DevicePixelRatio = cscx
		sc.WindowScale = windowScale(cscx)
		sc.PixelSize = sc.WindowSizeToPixels(image.Point{vm.Width, vm.Height})
		if isWayland() { // the video mode is in pixels
			sc.PixelSize = image.Point{vm.Width, vm.Height}
			if s, ok := waylandScales[cscx]; ok {
				cscx = s
			}
			setScreenScale(sc, cscx)
		}
		depth := vm.RedBits + vm.GreenBits + vm.BlueBits
		sc.Depth = depth
		sc.PhysicalSize = image.Point{pw, ph}
		sc.UpdatePhysicalDPI()
		sc.UpdateLogicalDPI()
		sc.RefreshRate = float32(vm.RefreshRate)
		logf("screen %d: %s", scNo, screenString(sc))
		a.SaveScreenInfo(sc)
		scNo++
	}

	// if originally a non-builtin monitor was primary, and now builtin is primary,
	// then switch builtin and non-builtin.  see https://github.com/glfw/glfw/issues/2160
	if len(screens) > 1 && a.Platform() == system.MacOS && screens[0].Name == MacOsBuiltinMonitor {
		fss := a.AllScreens[0]
		if fss.Name != MacOsBuiltinMonitor {
			logf("getScreens: MacOs, builtin is currently primary, but was not originally -- restoring primary monitor as: %s", screens[1].Name)
			// assume 2nd one is good..
			screens[0], screens[1] = screens[1], screens[0] // swap
			screens[0].ScreenNumber = 0
			screens[1].ScreenNumber = 1
		}
	}
	if len(screens) == 0 { // (no monitor had a size: kept, as above)
		logf("getScreens: no screens with a size, keeping the last ones")
		a.SetScreensGone()
		return
	}
	a.SetScreensChanged(screens)
	a.ScreensMu.Lock()
	a.Monitors = monitors
	a.ScreensMu.Unlock()
	if system.UpdateLogicalDPIScaleFunc != nil {
		system.UpdateLogicalDPIScaleFunc()
	}
}

// windowScale returns the [system.Screen.WindowScale] for the given
// content scale of a monitor: glfw sizes and positions are in points on
// macOS and Wayland, and in pixels on Windows and X11 (#1458).
func windowScale(contentScale float32) float32 {
	if TheApp.Platform() == system.MacOS || isWayland() {
		return contentScale
	}
	return 1
}

// monitor returns the glfw monitor of the given screen number, or nil.
func (a *App) monitor(n int) *glfw.Monitor {
	a.ScreensMu.Lock()
	defer a.ScreensMu.Unlock()
	if n >= 0 && n < len(a.Monitors) {
		return a.Monitors[n]
	}
	return nil
}

// SaveScreenInfo saves a copy of given screen info to screensAll list if unique
// based on name. Returns true if added a new screen.
func (a *App) SaveScreenInfo(sc *system.Screen) bool {
	_, has := a.FindScreenInfo(sc.Name)
	if has {
		return false
	}
	nsc := &system.Screen{}
	*nsc = *sc
	a.AllScreens = append(a.AllScreens, nsc)
	return true
}

// FindScreenInfo finds saved screen info based on name
func (a *App) FindScreenInfo(name string) (*system.Screen, bool) {
	for _, sc := range a.AllScreens {
		if sc.Name == name {
			return sc, true
		}
	}
	return nil, false
}

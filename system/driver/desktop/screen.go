// Copyright 2019 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"image"
	"log"
	"os"
	"slices"
	"time"

	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

var (
	// ScreenDebug turns on various debugging statements about monitor changes
	// and updates from glfw. It is on when the COGENT_SCREEN_DEBUG
	// environment variable is set.
	ScreenDebug = os.Getenv("COGENT_SCREEN_DEBUG") != ""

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
	if ScreenDebug {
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
		log.Printf("ScreenDebug: monitorChange: %v event: %v\n", name, enm)
	}
	// glfw is used on the main thread, where this callback runs
	a.GetScreens()
	a.screensChanged("monitorChange")
}

// screensChanged updates the windows for the current screens (after
// [App.GetScreens]): the logical DPI and device pixel ratio of each window
// from the screen it is now on, and then sends
// an [events.ScreenUpdate] event, which updates all of the windows.
// The from argument says what found the change, for [ScreenDebug].
func (a *App) screensChanged(from string) {
	// the windows are updated on another goroutine, as they lock App.Mu
	go func() {
		a.Mu.Lock()
		wins := slices.Clone(a.Windows) // (windows can close meanwhile)
		a.Mu.Unlock()
		if len(wins) == 0 {
			if ScreenDebug {
				log.Printf("ScreenDebug: %s: no windows, NOT sending screen update\n", from)
			}
			return
		}
		for _, w := range wins {
			sc := w.Screen() // (also sets its device pixel ratio)
			if sc == nil {
				continue
			}
			w.SetLogicalDPI(sc.LogicalDPI)
			if ScreenDebug {
				w.Mu.Lock()
				scn := w.ScreenWindow
				w.Mu.Unlock()
				w.GeomMu.Lock()
				dpr := w.DevicePixelRatio
				w.GeomMu.Unlock()
				log.Printf("ScreenDebug: %s: window %q is on screen %q: logical DPI %g, device pixel ratio %g, pixel size %v\n", from, w.Nm, scn, w.LogicalDPI(), dpr, w.Size())
			}
		}
		if ScreenDebug {
			log.Printf("ScreenDebug: %s: sending screen update\n", from)
		}
		wins[0].Event.Window(events.ScreenUpdate)
	}()
}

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

	if len(glfw.GetMonitors()) == 0 {
		return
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
	if !a.screensEqual(old) {
		if ScreenDebug {
			log.Printf("ScreenDebug: PollScreenChanges: screens changed: %d screens (was %d)\n", a.NScreens(), len(old))
		}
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

	mons := glfw.GetMonitors()
	sz := len(mons)
	if sz == 0 {
		// The screens can be gone for a while, as when switching remote
		// desktop sessions on Windows, so the last ones are kept (#1467).
		if ScreenDebug {
			log.Printf("ScreenDebug: getScreens: no screens found, keeping the last ones\n")
		}
		return
	}
	// The new screens are made in a new list, set at the end, as the
	// list is read from other goroutines.
	monitors := slices.Clone(mons)
	var screens []*system.Screen
	if ScreenDebug {
		pm := glfw.GetPrimaryMonitor()
		log.Printf("ScreenDebug: Primary monitor: %s   first monitor: %s\n", pm.GetName(), mons[0].GetName())
	}
	screens = make([]*system.Screen, 0, sz)
	scNo := 0
	for i := range sz {
		mon := mons[i]
		if ScreenDebug {
			log.Printf("ScreenDebug: getScreens: mon number: %v name: %v\n", i, mon.GetName())
		}
		for len(screens) <= scNo {
			screens = append(screens, &system.Screen{})
		}
		sc := screens[scNo]
		vm := mon.GetVideoMode()
		if vm == nil || vm.Width == 0 || vm.Height == 0 {
			if ScreenDebug {
				log.Printf("ScreenDebug: getScreens: screen %v has no size!\n", sc.Name)
			}
			if a.Platform() == system.MacOS {
				si, has := a.FindScreenInfo(MacOsBuiltinMonitor)
				if has {
					*sc = *si
					sc.ScreenNumber = scNo
					sc.UpdateLogicalDPI()
					if ScreenDebug {
						log.Printf("ScreenDebug: getScreens: MacOS recovered screen info from %v\n", sc.Name)
					}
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
				if ScreenDebug {
					log.Printf("ScreenDebug: getScreens: MacOS unknown display set to Built-in Retina Display %d:\n%s\n", i, reflectx.StringJSON(sc))
				}
				scNo++
				continue
			}
			screens = slices.Delete(screens, scNo, scNo+1)
			monitors = slices.Delete(monitors, scNo, scNo+1)
			continue
		}
		pw, ph := mon.GetPhysicalSize()
		if pw == 0 {
			if ScreenDebug {
				log.Printf("ScreenDebug: physical size %s returned 0 -- bailing\n", mon.GetName())
			}
			screens = slices.Delete(screens, scNo, scNo+1)
			monitors = slices.Delete(monitors, scNo, scNo+1)
			continue
		}
		x, y := mon.GetPos()
		cscx, _ := mon.GetContentScale() // note: requires glfw 3.3
		if math32.IsNaN(cscx) {
			if ScreenDebug {
				log.Printf("ScreenDebug: GetContentScale on %s returned NaN -- trying saved info..\n", mon.GetName())
			}
			si, has := a.FindScreenInfo(mon.GetName())
			if has {
				cscx = si.DevicePixelRatio
				if ScreenDebug {
					log.Printf("ScreenDebug: recovered value of: %g for screen: %s\n", cscx, si.Name)
				}
			} else {
				cscx = 1
				if ScreenDebug {
					log.Printf("ScreenDebug: using default of 1 -- may not be correct!\n")
				}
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
		if ScreenDebug {
			log.Printf("ScreenDebug: screen %d:\n%s\n", scNo, reflectx.StringJSON(sc))
		}
		a.SaveScreenInfo(sc)
		scNo++
	}

	// if originally a non-builtin monitor was primary, and now builtin is primary,
	// then switch builtin and non-builtin.  see https://github.com/glfw/glfw/issues/2160
	if len(screens) > 1 && a.Platform() == system.MacOS && screens[0].Name == MacOsBuiltinMonitor {
		fss := a.AllScreens[0]
		if fss.Name != MacOsBuiltinMonitor {
			if ScreenDebug {
				log.Printf("ScreenDebug: getScreens: MacOs, builtin is currently primary, but was not originally -- restoring primary monitor as: %s\n", screens[1].Name)
			}
			// assume 2nd one is good..
			screens[0], screens[1] = screens[1], screens[0] // swap
			screens[0].ScreenNumber = 0
			screens[1].ScreenNumber = 1
		}
	}
	if len(screens) == 0 { // (no monitor had a size: kept, as above)
		if ScreenDebug {
			log.Printf("ScreenDebug: getScreens: no screens with a size, keeping the last ones\n")
		}
		return
	}
	a.ScreensMu.Lock()
	a.Screens = screens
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

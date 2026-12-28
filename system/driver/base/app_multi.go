// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package base

import (
	"slices"
	"sync"

	"cogentcore.org/core/system"
)

// AppMulti contains the data and logic common to all implementations of [system.App]
// on multi-window platforms (desktop and offscreen), as opposed to single-window
// platforms (mobile and web), for which you should use [AppSingle]. An AppMulti is associated
// with a corresponding type of [system.Window]. The [system.Window]
// type should embed [WindowMulti].
type AppMulti[W system.Window] struct {
	App

	// Windows are the windows associated with the app
	Windows []W

	// Screens are the screens associated with the app. They are replaced
	// (not changed) on the main thread when the screens change, under
	// ScreensMu: read them from other goroutines with [AppMulti.ScreenList].
	Screens []*system.Screen

	// ScreensMu protects the Screens slice (not the screens).
	ScreensMu sync.Mutex `display:"-"`

	// ScreenChanges is the number of times that the screens have changed
	// (see [system.App.ScreensState]). It is protected by ScreensMu.
	ScreenChanges int `display:"-"`

	// ScreensGone is whether there are no screens now, when the last ones
	// are kept in Screens. It is protected by ScreensMu.
	ScreensGone bool `display:"-"`

	// AllScreens is a unique list of all screens ever seen, from which
	// information can be got if something is missing in [AppMulti.Screens]
	AllScreens []*system.Screen

	// CtxWindow is a dynamically set context window used for some operations
	CtxWindow W `label:"Context window"`
}

// NewAppMulti makes a new [AppMulti].
func NewAppMulti[W system.Window]() AppMulti[W] {
	return AppMulti[W]{}
}

// ScreenList returns the current screens, which are safe to read from
// any goroutine, as the list is replaced, not changed, when the screens
// change.
func (a *AppMulti[W]) ScreenList() []*system.Screen {
	a.ScreensMu.Lock()
	defer a.ScreensMu.Unlock()
	return a.Screens
}

// SetScreens sets the current screens to the given new list.
func (a *AppMulti[W]) SetScreens(screens []*system.Screen) {
	a.ScreensMu.Lock()
	defer a.ScreensMu.Unlock()
	a.Screens = screens
}

// ScreensState returns the number of changes of the screens, and whether
// there are any now (see [system.App.ScreensState]).
func (a *AppMulti[W]) ScreensState() (changes int, available bool) {
	a.ScreensMu.Lock()
	defer a.ScreensMu.Unlock()
	return a.ScreenChanges, !a.ScreensGone
}

// SetScreensGone records that there are no screens now, keeping the last
// ones. The next [AppMulti.SetScreensChanged] ends this.
func (a *AppMulti[W]) SetScreensGone() {
	a.ScreensMu.Lock()
	defer a.ScreensMu.Unlock()
	if !a.ScreensGone {
		a.ScreensGone = true
		a.ScreenChanges++
	}
}

// SetScreensChanged sets the current screens to the given new list, and
// counts it as a change if any screen has another name, place, or size
// than before, or if there were none.
func (a *AppMulti[W]) SetScreensChanged(screens []*system.Screen) {
	a.ScreensMu.Lock()
	defer a.ScreensMu.Unlock()
	same := slices.EqualFunc(a.Screens, screens, func(o, n *system.Screen) bool {
		return o.Name == n.Name && o.Geometry == n.Geometry && o.DevicePixelRatio == n.DevicePixelRatio
	})
	if a.ScreensGone || !same {
		a.ScreenChanges++
	}
	a.ScreensGone = false
	a.Screens = screens
}

func (a *AppMulti[W]) NScreens() int {
	return len(a.ScreenList())
}

// Screen returns the given screen, or the first one if there is no such
// screen, or nil if there are no screens.
func (a *AppMulti[W]) Screen(n int) *system.Screen {
	scs := a.ScreenList()
	if n >= 0 && n < len(scs) {
		return scs[n]
	}
	if len(scs) == 0 {
		return nil
	}
	return scs[0]
}

func (a *AppMulti[W]) ScreenByName(name string) *system.Screen {
	for _, sc := range a.ScreenList() {
		if sc.Name == name {
			return sc
		}
	}
	return nil
}

func (a *AppMulti[W]) NWindows() int {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return len(a.Windows)
}

func (a *AppMulti[W]) Window(win int) system.Window {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if win >= 0 && win < len(a.Windows) {
		return a.Windows[win]
	}
	return nil
}

func (a *AppMulti[W]) WindowByName(name string) system.Window {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	for _, win := range a.Windows {
		if win.Name() == name {
			return win
		}
	}
	return nil
}

func (a *AppMulti[W]) WindowInFocus() system.Window {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	for _, win := range a.Windows {
		if win.Is(system.Focused) {
			return win
		}
	}
	return nil
}

func (a *AppMulti[W]) ContextWindow() system.Window {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return a.CtxWindow
}

// RemoveWindow removes the given Window from the app's list of windows.
// It does not actually close it; see [Window.Close] for that.
func (a *AppMulti[W]) RemoveWindow(w system.Window) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Windows = slices.DeleteFunc(a.Windows, func(ew W) bool {
		return system.Window(ew) == w
	})
}

func (a *AppMulti[W]) QuitClean() bool {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	for _, qf := range a.QuitCleanFuncs {
		qf()
	}
	nwin := len(a.Windows)
	for i := nwin - 1; i >= 0; i-- {
		win := a.Windows[i]
		// CloseReq calls RemoveWindow, which also Locks, so we must Unlock
		a.Mu.Unlock()
		win.CloseReq()
		a.Mu.Lock()
	}
	return len(a.Windows) == 0
}

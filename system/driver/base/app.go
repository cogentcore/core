// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package base provides base driver types that platform-specific drivers can extend
// to implement interfaces defined in package system.
package base

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/system"
	"github.com/jeandeaual/go-locale"
)

// App contains the data and logic common to all implementations of [system.App].
type App struct {
	// This is the App as a [system.App] interface, which preserves the actual identity
	// of the app when calling interface methods in the base App.
	This system.App `display:"-"`

	// Mu is the main mutex protecting access to app operations, including [App.RunOnMain] functions.
	Mu sync.Mutex `display:"-"`

	// MainQueue is the queue of functions to call on the main loop.
	// To add to it, use [App.RunOnMain]. It is made once, by
	// [App.InitMainQueue], before it is first used, as the windows can
	// run functions on the main thread before the main loop starts.
	MainQueue chan FuncRun `display:"-"`

	// mainQueueOnce makes MainQueue once (see [App.InitMainQueue]).
	mainQueueOnce sync.Once

	// MainRunning is whether the main loop is running.
	MainRunning atomic.Bool `display:"-"`

	// OnMainThread, if set, returns whether the calling goroutine is on
	// the main thread, on which [App.RunOnMain] runs a function directly.
	// Otherwise, it runs a function directly only before the main loop runs.
	OnMainThread func() bool `display:"-"`

	// MainDone is a channel on which is a signal is sent when the main
	// loop of the app should be terminated.
	MainDone chan struct{} `display:"-"`

	// mainDoneOnce makes MainDone once (see [App.InitMainDone]).
	mainDoneOnce sync.Once

	// Nm is the name of the app.
	Nm string `label:"Name"`

	// OpenFls are files that have been set by the operating system to open at startup.
	OpenFls []string `label:"Open files"`

	// Quitting is whether the app is quitting and thus closing all of the windows
	Quitting bool

	// QuitReqFunc is a function to call when a quit is requested
	QuitReqFunc func()

	// QuitCleanFuncs are functions to call when the app is about to quit
	QuitCleanFuncs []func()

	// Dark is whether the system color theme is dark (as opposed to light)
	Dark bool
}

// Init does basic initialization steps of the given App. It should be called by
// platform-specific implementations of Init with their platform-specific app
// instance and its base App field. Other platform-specific initial configuration
// steps can be called before this. Platform-specific implementations of Init are
// always called by a lowercase init function in system/driver/driver_{platform}.go.
func Init(a system.App, ab *App) {
	ab.This = a
	system.TheApp = a
	key.SystemPlatform = a.SystemPlatform().String()
	// sl := a.SystemLocale()
	// fmt.Println("locale:", sl, sl.Language(), sl.Region())
}

// InitMainDone makes [App.MainDone] if it has not been made yet. Both the
// main loop and [App.StopMain] call it, as StopMain can be called before
// the main loop starts (from another goroutine), when a send on a nil
// channel would block forever.
func (a *App) InitMainDone() {
	a.mainDoneOnce.Do(func() {
		a.MainDone = make(chan struct{})
	})
}

// InitMainQueue makes [App.MainQueue] if it has not been made yet.
func (a *App) InitMainQueue() {
	a.mainQueueOnce.Do(func() {
		a.MainQueue = make(chan FuncRun)
	})
}

func (a *App) MainLoop() {
	a.InitMainQueue()
	a.MainRunning.Store(true)
	a.InitMainDone()
	for {
		select {
		case <-a.MainDone:
			return
		case f := <-a.MainQueue:
			f.F()
			if f.Done != nil {
				f.Done <- struct{}{}
			}
		}
	}
}

// RunOnMain runs the given function on the main thread
// A function called from another goroutine before the main loop runs
// waits for it, so that it never runs off the main thread, if
// [App.OnMainThread] is set (#1467).
func (a *App) RunOnMain(f func()) {
	a.InitMainQueue()
	if a.OnMainThread != nil {
		if a.OnMainThread() {
			f()
			return
		}
	} else if !a.MainRunning.Load() {
		f()
		return
	}
	a.This.SendEmptyEvent()
	done := make(chan struct{})
	a.MainQueue <- FuncRun{F: f, Done: done}
	<-done
	a.This.SendEmptyEvent()
}

// SendEmptyEvent sends an empty, blank event to global event processing
// system, which has the effect of pushing the system along during cases when
// the event loop needs to be "pinged" to get things moving along..
func (a *App) SendEmptyEvent() {
	// no-op by default
}

// StopMain stops the main loop and thus terminates the app
func (a *App) StopMain() {
	a.InitMainDone()
	a.MainDone <- struct{}{}
}

func (a *App) SystemPlatform() system.Platforms {
	// same as Platform by default
	return a.This.Platform()
}

func (a *App) SystemInfo() string {
	return "" // no-op by default
}

func (a *App) SystemLocale() system.Locale {
	return system.Locale(errors.Log1(locale.GetLocale()))
}

// LocaleFormats returns the default formats for the region of the
// [App.SystemLocale], by default (see [system.DefaultLocaleFormats]).
func (a *App) LocaleFormats() system.LocaleFormats {
	return system.DefaultLocaleFormats(a.This.SystemLocale())
}

func (a *App) Name() string {
	return a.Nm
}

func (a *App) SetName(name string) {
	a.Nm = name
}

func (a *App) OpenFiles() []string {
	return a.OpenFls
}

func (a *App) AppDataDir() string {
	pdir := filepath.Join(system.TheApp.DataDir(), a.Name())
	errors.Log(os.MkdirAll(pdir, 0755))
	return pdir
}

func (a *App) CogentCoreDataDir() string {
	pdir := filepath.Join(a.This.DataDir(), "Cogent Core")
	errors.Log(os.MkdirAll(pdir, 0755))
	return pdir
}

func (a *App) SetQuitReqFunc(fun func()) {
	a.QuitReqFunc = fun
}

func (a *App) AddQuitCleanFunc(fun func()) {
	a.QuitCleanFuncs = append(a.QuitCleanFuncs, fun)
}

func (a *App) QuitReq() {
	if a.Quitting {
		return
	}
	if a.QuitReqFunc != nil {
		a.QuitReqFunc()
	} else {
		a.Quit()
	}
}

func (a *App) IsQuitting() bool {
	return a.Quitting
}

func (a *App) Quit() {
	if a.Quitting {
		return
	}
	a.Quitting = true
	if a.This.QuitClean() {
		a.StopMain()
	} else {
		a.Quitting = false
	}
}

func (a *App) IsDark() bool {
	return a.Dark
}

func (a *App) GetScreens() {
	// no-op by default
}

func (a *App) SetBadge(label string) {
	// no-op by default
}

func (a *App) SetShowInTaskbar(show bool) {
	// no-op by default
}

func (a *App) OpenURL(url string) {
	// no-op by default
}

func (a *App) Clipboard(win system.Window) system.Clipboard {
	// no-op by default
	return &system.ClipboardBase{}
}

func (a *App) Cursor(win system.Window) system.Cursor {
	// no-op by default
	return &system.CursorBase{}
}

func (a *App) Notifier() system.Notifier {
	// not supported by default
	return &system.NotifierBase{}
}

func (a *App) ShowVirtualKeyboard(typ styles.VirtualKeyboards) {
	// no-op by default
}

func (a *App) BeginBackgroundTask(name string) (end func()) {
	return func() {} // (not needed)
}

func (a *App) HideVirtualKeyboard() {
	// no-op by default
}

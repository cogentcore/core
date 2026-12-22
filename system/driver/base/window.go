// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package base

import (
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
)

// Window contains the data and logic common to all implementations of [system.Window].
// A Window is associated with a corresponding [system.App] type.
type Window[A system.App] struct {

	// This is the Window as a [system.Window] interface, which preserves the actual identity
	// of the window when calling interface methods in the base Window.
	This system.Window `display:"-"`

	// App is the [system.App] associated with the window.
	App A

	// Mu is the main mutex protecting access to window operations, including [Window.RunOnWin] functions.
	Mu sync.Mutex `display:"-"`

	// WinClose is a channel on which a single is sent to indicate that the
	// window should close.
	WinClose chan struct{} `display:"-"`

	// closing is set when the window starts closing (see [Window.MarkClosing]).
	closing atomic.Bool

	// closed is set when the window is closed (see [Window.MarkClosed]),
	// for platforms whose [system.Window.IsClosed] uses it.
	closed atomic.Bool

	// systemCloseReq is whether the close request that is being handled is
	// from the system (see [Window.SystemCloseReq]).
	systemCloseReq atomic.Bool

	// CloseReqFunc is the function to call on a close request
	CloseReqFunc func(win system.Window)

	// CloseCleanFunc is the function to call to close the window
	CloseCleanFunc func(win system.Window)

	// Nm is the name of the window
	Nm string `label:"Name"`

	// Titl is the title of the window
	Titl string `label:"Title"`

	// titleMu protects [Window.Titl], which is set by the event loops
	// of the stages of windows (see [Window.SetTitle]).
	titleMu sync.Mutex

	// Flgs contains the flags associated with the window
	Flgs system.WindowFlags `label:"Flags" table:"-"`

	// DestroyGPUFunc should be set to a function that will destroy GPU resources
	// in the main thread prior to destroying the drawer
	// and the surface; otherwise it is difficult to
	// ensure that the proper ordering of destruction applies.
	DestroyGPUFunc func()

	// CursorEnabled is whether the cursor is currently enabled
	CursorEnabled bool

	// Paint is the state of the paint events of the window: whether
	// they are paused while it is idle (see [system.Window.PaintIdle]).
	Paint *PaintState `display:"-"`
}

// PaintState is the state of the paint events of a window, which are
// paused while it is idle (see [system.Window.PaintIdle]), until it is
// woken (see [system.Window.PaintWake]).
type PaintState struct {

	// idle is whether the paint events are paused.
	idle atomic.Bool

	// wake receives a value when the window is woken while idle.
	wake chan struct{}
}

// NewPaintState returns a new [PaintState].
func NewPaintState() *PaintState {
	return &PaintState{wake: make(chan struct{}, 1)}
}

// SetIdle pauses the paint events.
func (ps *PaintState) SetIdle() {
	ps.idle.Store(true)
}

// Wake resumes the paint events, if paused. It can be called from any
// goroutine, and does not block.
func (ps *PaintState) Wake() {
	if ps.idle.Swap(false) {
		select {
		case ps.wake <- struct{}{}:
		default:
		}
	}
}

// IsIdle returns whether the paint events are paused.
func (ps *PaintState) IsIdle() bool {
	return ps.idle.Load()
}

// Woken returns the channel that receives a value when the window is
// woken while idle.
func (ps *PaintState) Woken() <-chan struct{} {
	return ps.wake
}

// NewWindow makes a new [Window] for the given app with the given options.
func NewWindow[A system.App](a A, opts *system.NewWindowOptions) Window[A] {
	return Window[A]{
		WinClose:      make(chan struct{}),
		App:           a,
		Titl:          opts.GetTitle(),
		Flgs:          opts.Flags,
		CursorEnabled: true,
		Paint:         NewPaintState(),
	}
}

// WinLoop runs the window's own locked processing loop, which sends it
// paint events at the refresh rate of its screen, except while it is idle
// (see [system.Window.PaintIdle]).
func (w *Window[A]) WinLoop() {
	defer func() { system.HandleRecover(recover()) }()

	fps := w.This.Screen().RefreshRate
	if fps <= 0 {
		fps = 60
	}
	dur := time.Second / time.Duration(fps)
	winPaint := time.NewTicker(dur)
	defer winPaint.Stop()
	for {
		// While idle, the ticker is stopped, so that an idle app does not
		// use the CPU (as on mobile, in the background), until woken.
		if w.Paint.IsIdle() {
			winPaint.Stop()
			select {
			case <-w.WinClose:
				return
			case <-w.Paint.Woken():
			}
			winPaint.Reset(dur)
			w.This.SendPaintEvent() // right away
			continue
		}
		select {
		case <-w.WinClose:
			return
		case <-w.Paint.Woken(): // (woken before it was idle)
		case <-winPaint.C:
			if w.This.IsClosed() {
				fmt.Println("win IsClosed in paint:", w.Name())
				return
			}
			w.This.SendPaintEvent()
		}
	}
}

// PaintIdle pauses the paint events of the window until [Window.PaintWake].
func (w *Window[A]) PaintIdle() {
	w.Paint.SetIdle()
}

// PaintWake resumes the paint events of the window, if paused.
func (w *Window[A]) PaintWake() {
	w.Paint.Wake()
}

// PaintIsIdle returns whether the paint events of the window are paused
// (see [Window.PaintIdle]).
func (w *Window[A]) PaintIsIdle() bool {
	return w.Paint.IsIdle()
}

func (w *Window[A]) SendPaintEvent() {
	w.This.Events().WindowPaint()
}

func (w *Window[A]) Lock() bool {
	if w.This.IsClosed() {
		return false
	}
	w.Mu.Lock()
	if w.This.IsClosed() { // closed while waiting for the lock
		w.Mu.Unlock()
		return false
	}
	return true
}

func (w *Window[A]) Unlock() {
	w.Mu.Unlock()
}

func (w *Window[A]) Name() string {
	return w.Nm
}

func (w *Window[A]) SetName(name string) {
	w.Nm = name
}

func (w *Window[A]) Title() string {
	w.titleMu.Lock()
	defer w.titleMu.Unlock()
	return w.Titl
}

func (w *Window[A]) SetTitle(title string) {
	if w.This.IsClosed() {
		return
	}
	w.titleMu.Lock()
	w.Titl = title
	w.titleMu.Unlock()
}

func (w *Window[A]) SetIcon(images []image.Image) {
	// no-op by default
}

func (w *Window[A]) Raise() {
	// no-op by default
}

func (w *Window[A]) Minimize() {
	// no-op by default
}

func (w *Window[A]) SetMaximized(maximized bool) {
	// no-op by default
}

func (w *Window[A]) Hide() {
	// no-op by default
}

func (w *Window[A]) Flags() system.WindowFlags {
	return w.Flgs
}

func (w *Window[A]) Is(flag system.WindowFlags) bool {
	return w.Flgs.HasFlag(flag)
}

func (w *Window[A]) IsClosed() bool {
	return w == nil || w.This == nil || w.This.Composer() == nil
}

func (w *Window[A]) IsVisible() bool {
	return !w.This.IsClosed() && !w.Is(system.Minimized)
}

func (w *Window[A]) SetDestroyGPUResourcesFunc(f func()) {
	w.DestroyGPUFunc = f
}

func (w *Window[A]) RenderGeom() math32.Geom2DInt {
	// {0, Size} by default
	return math32.Geom2DInt{Size: w.This.Size()}
}

func (w *Window[A]) SetCloseReqFunc(fun func(win system.Window)) {
	w.Mu.Lock()
	defer w.Mu.Unlock()
	w.CloseReqFunc = fun
}

func (w *Window[A]) SetCloseCleanFunc(fun func(win system.Window)) {
	w.Mu.Lock()
	defer w.Mu.Unlock()
	w.CloseCleanFunc = fun
}

func (w *Window[A]) CloseReq() {
	if w.CloseReqFunc != nil {
		w.CloseReqFunc(w.This)
	} else {
		w.This.Close()
	}
}

// SystemCloseReq handles a close request from the system, for which
// [Window.IsSystemCloseReq] returns true.
func (w *Window[A]) SystemCloseReq() {
	w.systemCloseReq.Store(true)
	defer w.systemCloseReq.Store(false)
	w.This.CloseReq()
}

func (w *Window[A]) IsSystemCloseReq() bool {
	return w.systemCloseReq.Load()
}

func (w *Window[A]) CloseClean() {
	if w.CloseCleanFunc != nil {
		w.CloseCleanFunc(w.This)
	}
}

// Close closes the window, once: it does nothing if the window is already
// closing, as it can be asked to close again then (as by
// [Window.CloseReq] from another goroutine).
func (w *Window[A]) Close() {
	if !w.MarkClosing() {
		return
	}
	w.CloseBase()
}

// MarkClosing marks the window as closing, returning false if it was
// already closing, so that a Close method of a platform does its closing
// only once, and then calls [Window.CloseBase].
func (w *Window[A]) MarkClosing() bool {
	return w.closing.CompareAndSwap(false, true)
}

// MarkClosed marks the window as closed, for platforms whose
// [system.Window.IsClosed] uses [Window.IsMarkedClosed], which, unlike
// [Window.IsClosed] (based on the composer), can be called from any
// goroutine while the window is being closed, without holding [Window.Mu].
func (w *Window[A]) MarkClosed() {
	w.closed.Store(true)
}

// IsMarkedClosed returns whether the window has been marked as closed
// by [Window.MarkClosed].
func (w *Window[A]) IsMarkedClosed() bool {
	return w.closed.Load()
}

// CloseBase does the closing of the window by the base implementation,
// for [Window.Close] after [Window.MarkClosing].
func (w *Window[A]) CloseBase() {
	// base implementation doesn't actually close any system windows,
	// but platform-specific implementations can.
	// The window is removed from the app before its WinClose event is sent:
	// the event stops the event loop of the window (in core), and the app
	// quits once the loops of all of its windows stop, which fails while a
	// closing window is still in the app (see [AppMulti.QuitClean]).
	w.Mu.Lock()
	w.CloseClean()
	w.App.RemoveWindow(w.This)
	w.Mu.Unlock()

	w.This.Events().Window(events.WinClose)
	w.WinClose <- struct{}{}
}

func (w *Window[A]) SetCursorEnabled(enabled, raw bool) {
	w.CursorEnabled = enabled
}

func (w *Window[A]) IsCursorEnabled() bool {
	return w.CursorEnabled
}

func (w *Window[A]) SetMousePos(x, y float64) {
	// no-op by default
}

func (w *Window[A]) SetTitleBarIsDark(isDark bool) {
	// no-op by default
}

func (w *Window[A]) StartDrag(data mimedata.Mimes, files []string, img image.Image) bool {
	return false // not supported by default
}

func (w *Window[A]) DragAccepted() bool {
	return true // not known by default
}

func (w *Window[A]) SetTextInput(ti *system.TextInput) {
	// no-op by default
}

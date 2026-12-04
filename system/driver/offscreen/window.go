// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package offscreen

import (
	"cogentcore.org/core/events"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/system/driver/base"
)

// Window is the implementation of [system.Window] for the offscreen platform.
type Window struct {
	base.WindowMulti[*App, *composer.ComposerDrawer]
}

func (w *Window) Screen() *system.Screen {
	return TheApp.Screen(0)
}

// Close closes the window, once, as on desktop platforms: it is closed
// (see [base.Window.IsClosed]) right after the close event is sent, so
// that an event loop that closes its own window gets the close event
// once the window is closed, and can no longer lock it.
func (w *Window) Close() {
	if !w.MarkClosing() {
		return
	}
	w.CloseBase()
	w.MarkClosed()
	w.Mu.Lock()
	w.Compose = nil
	w.Mu.Unlock()
}

// IsClosed returns whether the window is closed, using an atomic flag
// set by [Window.Close] instead of reading the composer, which Close sets
// to nil under [base.Window.Mu], as IsClosed is called without that lock
// (as by [base.Window.Lock], before acquiring it).
func (w *Window) IsClosed() bool {
	return w == nil || w.IsMarkedClosed()
}

// Hide hides the window, as on desktop platforms, which only makes it
// [system.Minimized], as there is nothing to show, for testing.
func (w *Window) Hide() {
	w.Flgs.SetFlag(true, system.Minimized)
	w.Events().Window(events.WinMinimize)
}

// Minimize minimizes the window, as [Window.Hide].
func (w *Window) Minimize() {
	w.Hide()
}

// Raise shows the window again, after [Window.Hide] or [Window.Minimize].
func (w *Window) Raise() {
	w.Flgs.SetFlag(false, system.Minimized)
	w.Events().Window(events.WinShow) // (wakes it, to render what is pending)
}

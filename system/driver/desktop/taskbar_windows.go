// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"syscall"
	"unsafe"

	"github.com/cogentcore/glfw4/v3.4/glfw"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")

	// the Ptr versions are only in 64-bit Windows, where the others are
	// 32-bit, and in 32-bit Windows the others are what they are
	procGetWindowLong = longProc("GetWindowLongPtrW", "GetWindowLongW")
	procSetWindowLong = longProc("SetWindowLongPtrW", "SetWindowLongW")
)

// longProc returns the first procedure of user32 that exists.
func longProc(names ...string) *syscall.LazyProc {
	for _, nm := range names {
		p := user32.NewProc(nm)
		if p.Find() == nil {
			return p
		}
	}
	return nil
}

const (
	gwlExStyle     = ^uintptr(20 - 1) // -20
	wsExToolWindow = 0x00000080
	wsExAppWindow  = 0x00040000
)

// setAppTaskbar does nothing on Windows, where each window has its own
// button in the taskbar (see [Window.setTaskbar]).
func setAppTaskbar(show bool) {}

// setTaskbar sets whether the window has a button in the taskbar, with its
// extended style: a tool window has none. The taskbar only updates as the
// window is shown, so a visible window is hidden and shown again. It must
// be called on the main thread.
func (w *Window) setTaskbar(show bool) {
	if procGetWindowLong == nil || procSetWindowLong == nil {
		return
	}
	hwnd := uintptr(unsafe.Pointer(w.Glw.GetWin32Window()))
	ex, _, _ := procGetWindowLong.Call(hwnd, gwlExStyle)
	if show {
		ex = ex&^wsExToolWindow | wsExAppWindow
	} else {
		ex = ex&^wsExAppWindow | wsExToolWindow
	}
	visible := w.Glw.GetAttrib(glfw.Visible) == glfw.True
	if visible {
		w.Glw.Hide()
	}
	procSetWindowLong.Call(hwnd, gwlExStyle, ex)
	if visible {
		w.Glw.Show()
	}
}

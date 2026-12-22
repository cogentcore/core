// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"log/slog"
	"syscall"
	"unsafe"
)

// borderlessDecorated is whether [system.Borderless] windows are made as
// decorated windows with a hidden title bar, as on macOS: here they are
// undecorated, and maximized by the driver.
const borderlessDecorated = false

var (
	dwmapi                   = syscall.NewLazyDLL("dwmapi.dll")
	dwmSetWindowAttribute    = dwmapi.NewProc("DwmSetWindowAttribute")
	dwmExtendFrameIntoClient = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
)

// setBorderlessStyle gives the window the shadow of the system, which an
// undecorated window does not have by default (see [Window.updateShadow]).
func (w *Window) setBorderlessStyle() { w.updateShadow() }

// setShadow sets whether the window has the shadow of the system, which
// also draws a thin border with it. The system draws them for a window that
// has a frame, which is one pixel here, under the content of the window.
// It must be called on the main thread.
func (w *Window) setShadow(on bool) {
	hwnd := uintptr(unsafe.Pointer(w.Glw.GetWin32Window()))
	policy := int32(1)    // DWMNCRP_DISABLED
	margins := [4]int32{} // left, right, top, bottom
	if on {
		policy = 2 // DWMNCRP_ENABLED
		margins[2] = 1
	}
	ret, _, _ := dwmSetWindowAttribute.Call(hwnd,
		2, // DWMWA_NCRENDERING_POLICY
		uintptr(unsafe.Pointer(&policy)), unsafe.Sizeof(policy))
	if ret == 0 {
		ret, _, _ = dwmExtendFrameIntoClient.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
	}
	if ret != 0 { // (an HRESULT)
		slog.Error("failed to set the shadow of a borderless window", "hresult", ret)
	}
}

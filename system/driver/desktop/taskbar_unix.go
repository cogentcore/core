// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux || freebsd || netbsd || openbsd) && (x11 || !wayland)

package desktop

/*
#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <string.h>

// setSkipTaskbar adds or removes the skip taskbar and skip pager states of
// the window, in its _NET_WM_STATE property if it is not mapped, which the
// window manager reads as it is mapped, and otherwise with a message to the
// window manager, as in the EWMH spec.
static void setSkipTaskbar(Display* d, Window w, int skip, int mapped) {
	Atom state = XInternAtom(d, "_NET_WM_STATE", False);
	Atom atoms[2];
	atoms[0] = XInternAtom(d, "_NET_WM_STATE_SKIP_TASKBAR", False);
	atoms[1] = XInternAtom(d, "_NET_WM_STATE_SKIP_PAGER", False);
	if (!mapped) {
		if (skip) {
			XChangeProperty(d, w, state, XA_ATOM, 32, PropModeAppend, (unsigned char*)atoms, 2);
		}
		XFlush(d);
		return;
	}
	XEvent ev;
	memset(&ev, 0, sizeof(ev));
	ev.xclient.type = ClientMessage;
	ev.xclient.window = w;
	ev.xclient.message_type = state;
	ev.xclient.format = 32;
	ev.xclient.data.l[0] = skip ? 1 : 0; // _NET_WM_STATE_ADD or _REMOVE
	ev.xclient.data.l[1] = atoms[0];
	ev.xclient.data.l[2] = atoms[1];
	ev.xclient.data.l[3] = 1; // from an application
	XSendEvent(d, DefaultRootWindow(d), False, SubstructureNotifyMask | SubstructureRedirectMask, &ev);
	XFlush(d);
}
*/
import "C"

import (
	"unsafe"

	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// setAppTaskbar does nothing on Linux, where each window has its own
// entry in the taskbar (see [Window.setTaskbar]).
func setAppTaskbar(show bool) {}

// setTaskbar sets whether the window is in the taskbar and the pager, on
// X11 (Wayland has no way to set it). It must be called on the main thread.
func (w *Window) setTaskbar(show bool) {
	if !isX11() {
		return
	}
	d := (*C.Display)(unsafe.Pointer(glfw.GetX11Display()))
	skip, mapped := 1, 0
	if show {
		skip = 0
	}
	if w.Glw.GetAttrib(glfw.Visible) == glfw.True {
		mapped = 1
	}
	C.setSkipTaskbar(d, C.Window(w.Glw.GetX11Window()), C.int(skip), C.int(mapped))
}

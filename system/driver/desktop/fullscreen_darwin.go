// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

package desktop

/*
int isFullscreen(void* nswin);
void setFullscreen(void* nswin, int on);
*/
import "C"

import "cogentcore.org/core/system"

// setNativeFullscreen makes the window go into or out of the fullscreen
// of the system, and returns true, if the system has one that is used
// instead of a fullscreen monitor of GLFW: that of macOS, as with the
// green button of the window, in its own space, which keeps the scale of
// a Retina screen and leaves a bar for the camera, while GLFW changes the
// video mode of the screen to that of its size in pixels, which is not a
// Retina mode, making everything small (#1374). It must be called on the
// main thread.
func (w *Window) setNativeFullscreen(on bool) bool {
	w.Flgs.SetFlag(on, system.Fullscreen)
	o := 0
	if on {
		o = 1
	}
	C.setFullscreen(w.Glw.GetCocoaWindow(), C.int(o))
	return true
}

// syncNativeFullscreen sets the Fullscreen flag of the window from the
// fullscreen of the system, which the user can also go into and out of
// (with the green button of the window, or the Escape key on macOS).
// It must be called on the main thread.
func (w *Window) syncNativeFullscreen() {
	if w.Glw == nil {
		return
	}
	w.Flgs.SetFlag(C.isFullscreen(w.Glw.GetCocoaWindow()) != 0, system.Fullscreen)
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

/*
void setActivationPolicy(int regular);
*/
import "C"

// setAppTaskbar sets whether the app has an icon in the dock, and a menu
// bar, with its activation policy. It must be called on the main thread.
func setAppTaskbar(show bool) {
	r := 0
	if show {
		r = 1
	}
	C.setActivationPolicy(C.int(r))
}

// setTaskbar does nothing on macOS, where the dock icon is for the app
// (see [setAppTaskbar]).
func (w *Window) setTaskbar(show bool) {}

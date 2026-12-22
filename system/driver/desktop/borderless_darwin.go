// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
void setFullSizeContent(void *nswin);
*/
import "C"

// borderlessDecorated is whether [system.Borderless] windows are made as
// decorated windows whose content fills all of them, under a hidden title
// bar (see [Window.setBorderlessStyle]), so that they keep rounded corners,
// shadows, and the native resizing and maximizing of the platform.
const borderlessDecorated = true

// setBorderlessStyle makes the window a [system.Borderless] one, with its
// content filling all of it, under a hidden title bar.
// It must be called on the main thread.
func (w *Window) setBorderlessStyle() {
	C.setFullSizeContent(w.Glw.GetCocoaWindow())
}

// setShadow does nothing here, where the system has the shadow.
func (w *Window) setShadow(on bool) {}

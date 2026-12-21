// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

/*
void watchLiveResize(void);
*/
import "C"

// watchLiveResize makes the functions run on the main thread run while a
// window is resized by the user, so that its content is laid out and
// drawn at each size, instead of stretched until the mouse is released.
// It must be called on the main thread.
func watchLiveResize() {
	C.watchLiveResize()
}

//export serveMainQueue
func serveMainQueue() {
	TheApp.serveMainQueue()
}

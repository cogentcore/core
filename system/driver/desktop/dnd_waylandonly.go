// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux || freebsd || netbsd || openbsd) && wayland && !x11

package desktop

import (
	"image"

	"cogentcore.org/core/base/fileinfo/mimedata"
)

// initDrag sets up drag-and-drop for the window.
// It must be called on the main thread.
func (w *Window) initDrag() { w.initDragWayland() }

// closeDrag removes the window from drag-and-drop.
func (w *Window) closeDrag() {}

func (w *Window) DragAccepted() bool {
	return w.dragAcceptedWayland()
}

func (w *Window) StartDrag(data mimedata.Mimes, files []string, img image.Image) bool {
	return w.Glw != nil && w.startDragWayland(data, files, img)
}

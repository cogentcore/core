// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux || freebsd || netbsd || openbsd

package desktop

import (
	"image"
	"net/url"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// Drag-and-drop on Wayland is done by our fork of GLFW, as it needs its
// connection to the compositor, and the serial number of the press of the
// mouse button. The compositor has the mouse and the keyboard during a drag,
// so the modifier keys are not known, and drags are always to copy.

// dragMimeType is the type of the mime data of a drag from [dragData].
const dragMimeType = "application/x-cogentcore-mimedata"

// dragFilesType is the type of the files of a drag.
const dragFilesType = "text/uri-list"

// initDragWayland sets up drag-and-drop for the window on Wayland.
// It must be called on the main thread.
func (w *Window) initDragWayland() {
	errors.Log(w.Glw.SetDragCallback([]string{dragFilesType, dragMimeType}, w.dragEventWayland))
}

// dragEventWayland handles a drag over the window, or its drop.
func (w *Window) dragEventWayland(gw *glfw.Window, event glfw.DragEvent, x, y float64, own bool, data glfw.DragData) {
	where := w.MousePosToPoint(x, y)
	if event != glfw.DragDrop {
		w.dragMove(event == glfw.DragLeave, where, 0, own)
		return
	}
	if data.Type == dragFilesType {
		w.dragDrop(where, 0, own, filesFromURIs(string(data.Data)), nil)
	} else {
		w.dragDrop(where, 0, own, nil, data.Data)
	}
}

// startDragWayland is [Window.StartDrag] on Wayland.
func (w *Window) startDragWayland(data mimedata.Mimes, files []string, img image.Image) bool {
	items := dragItems(data, files)
	started := false
	w.App.RunOnMain(func() {
		if w.Glw == nil {
			return
		}
		var err error
		started, err = w.Glw.StartDrag(items, img)
		errors.Log(err)
	})
	return started
}

// dragAcceptedWayland is [Window.DragAccepted] on Wayland, where a drag
// that was canceled is not known from one that was dropped on nothing.
func (w *Window) dragAcceptedWayland() bool {
	accepted := true
	w.App.RunOnMain(func() {
		accepted = glfw.DragAccepted()
	})
	return accepted
}

// dragItems returns the data of a drag in each of its types, for other apps:
// the files, or otherwise the mime data and its text, from [dragData].
func dragItems(data mimedata.Mimes, files []string) []glfw.DragData {
	if len(files) > 0 {
		return []glfw.DragData{{Type: dragFilesType, Data: fileURIs(files)}}
	}
	mime, text := dragData(data, files)
	var items []glfw.DragData
	if len(mime) > 0 {
		items = append(items, glfw.DragData{Type: dragMimeType, Data: mime})
	}
	if len(text) > 0 {
		for _, typ := range []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"} {
			items = append(items, glfw.DragData{Type: typ, Data: text})
		}
	}
	return items
}

// fileURIs returns the given files as a text/uri-list.
func fileURIs(files []string) []byte {
	var b strings.Builder
	for _, f := range files {
		u := url.URL{Scheme: "file", Path: f}
		b.WriteString(u.String() + "\r\n")
	}
	return []byte(b.String())
}

// filesFromURIs returns the local files in the given text/uri-list.
func filesFromURIs(uris string) []string {
	var files []string
	for _, line := range strings.Split(uris, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" || u.Path == "" {
			continue
		}
		files = append(files, u.Path)
	}
	return files
}

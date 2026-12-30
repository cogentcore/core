// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux || freebsd || netbsd || openbsd

package desktop

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/events"
	"github.com/cogentcore/glfw4/v3.4/glfw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDragItems tests the types of the data that is dragged to other apps.
func TestDragItems(t *testing.T) {
	md := mimedata.NewTextPlus("hello", mimedata.DataJson, []byte(`{"a":1}`))
	var types []string
	for _, it := range dragItems(md, nil) {
		types = append(types, it.Type)
		assert.NotEmpty(t, it.Data)
	}
	assert.Equal(t, []string{dragMimeType, "text/plain;charset=utf-8", "UTF8_STRING", "text/plain"}, types)

	files := []string{"/tmp/a b.txt", "/tmp/ü#.txt"}
	items := dragItems(md, files)
	require.Len(t, items, 1, "files are dragged as files")
	assert.Equal(t, dragFilesType, items[0].Type)
	assert.Equal(t, files, filesFromURIs(string(items[0].Data)))
}

// TestDragEventWayland tests the drag events that GLFW sends on Wayland.
func TestDragEventWayland(t *testing.T) {
	w := newTestWindow(t)
	drainEvents(w, 50*time.Millisecond)
	md := mimedata.NewText("hello")
	mime, _ := dragData(md, nil)
	w.dragEventWayland(w.Glw, glfw.DragMove, 5, 6, true, glfw.DragData{Type: dragMimeType})
	w.dragEventWayland(w.Glw, glfw.DragLeave, 5, 6, true, glfw.DragData{Type: dragMimeType})
	w.dragEventWayland(w.Glw, glfw.DragDrop, 5, 6, true, glfw.DragData{Type: dragMimeType, Data: mime})
	w.dragEventWayland(w.Glw, glfw.DragDrop, 7, 8, false, glfw.DragData{Type: dragFilesType, Data: fileURIs([]string{"/tmp/a"})})

	var types []events.Types
	var drops []*events.DragDrop
	for _, e := range drainEvents(w, 100*time.Millisecond) {
		if d, ok := e.(*events.DragDrop); ok {
			types = append(types, e.Type())
			if e.Type() == events.Drop {
				drops = append(drops, d)
			}
		}
	}
	assert.Equal(t, []events.Types{events.DragMove, events.DragLeave, events.Drop, events.Drop}, types)
	require.Len(t, drops, 2)
	assert.True(t, drops[0].FromApp)
	assert.Equal(t, "hello", string(drops[0].Data.(mimedata.Mimes)[0].Data))
	assert.False(t, drops[1].FromApp)
	assert.Equal(t, "/tmp/a", string(drops[1].Data.(mimedata.Mimes)[0].Data))
	assert.Equal(t, w.MousePosToPoint(7, 8), image.Point(drops[1].Where))
}

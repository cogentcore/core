// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"sync"
	"time"

	"cogentcore.org/core/cursors/cursorimg"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// TheCursor is the single [system.Cursor] for the desktop platform
var TheCursor = &Cursor{Vis: true, Size: units.Dp(32), cursors: map[enums.Enum]map[int][]*glfw.Cursor{}}

// Cursor is the [cursor.Cursor] implementation for the desktop platform
type Cursor struct {
	system.CursorBase

	// cursors are the cached glfw cursors, by cursor and size, with the
	// frames of an animated cursor (see [cursorimg.Animations]).
	cursors map[enums.Enum]map[int][]*glfw.Cursor

	// animation is incremented for each cursor that is set, which stops
	// the animation of the previous one.
	animation int

	// mu is a mutex protecting access to the cursors
	mu sync.Mutex

	// prevSize is the cached previous size
	prevSize int

	// unitContext is the unit context used for converting the cursor size to dots.
	unitContext *units.Context
}

// SetSize sets the size that cursors are rendered at, which is used
// by the next [Cursor.Set].
func (cu *Cursor) SetSize(size units.Value) {
	cu.mu.Lock()
	defer cu.mu.Unlock()
	cu.Size = size
}

// Set sets the cursor of the current window. The glfw cursors are made and
// set on the main thread: on Windows, a cursor that is set on another
// thread only shows when the system next asks the window for its cursor,
// which it does not while the mouse is captured, as when a slider is
// dragged (#699).
func (cu *Cursor) Set(cursor enums.Enum) error {
	cu.mu.Lock()
	if cu.unitContext == nil {
		cu.unitContext = &units.Context{}
		cu.unitContext.Defaults()
	}
	dpi, dpr := TheApp.CtxWindow.ScaleDPI()
	cu.unitContext.DPI = dpi
	// On macOS, cursors are in points, so the image is rendered at the
	// pixels of the screen and given to glfw with that scale, which is
	// sharp on Retina displays (#1373).
	scale := float32(1)
	if TheApp.Platform() == system.MacOS {
		scale = dpr
	} else if isWayland() && dpr > 0 {
		// cursors are in the units of the window manager there as well, but
		// glfw has no scale for them, so the image is at that size
		cu.unitContext.DPI = dpi / dpr
	}

	// If the cursorimg cache got cleared (probably due to a theme change),
	// we have to clear our cache as well.
	if cursorimg.NumCached() == 0 {
		clear(cu.cursors)
		cu.prevSize = 0
	}

	size := int(math32.Round(cu.Size.ToDots(cu.unitContext)))
	if cursor == cu.Cur && size == cu.prevSize { // we already have, so we don't need to set again
		cu.mu.Unlock()
		return nil
	}
	sm := cu.cursors[cursor]
	if sm == nil {
		sm = map[int][]*glfw.Cursor{}
		cu.cursors[cursor] = sm
	}
	gcs, ok := sm[size]
	var ci *cursorimg.Cursor
	if !ok {
		var err error
		ci, err = cursorimg.Get(cursor, size)
		if err != nil {
			cu.mu.Unlock()
			return err
		}
	}
	w := TheApp.CtxWindow
	cu.prevSize = size
	cu.Cur = cursor
	cu.animation++
	animation := cu.animation
	// RunOnMain waits for the function, which locks the mutex
	cu.mu.Unlock()

	TheApp.RunOnMain(func() {
		cu.mu.Lock()
		defer cu.mu.Unlock()
		if ci != nil {
			h := ci.Hotspot
			gcs = nil
			if ci.Frames == nil {
				gcs = []*glfw.Cursor{glfw.CreateCursorScaled(ci.Image, h.X, h.Y, scale)}
			} else {
				for _, f := range ci.Frames {
					gcs = append(gcs, glfw.CreateCursorScaled(f, h.X, h.Y, scale))
				}
			}
			sm[size] = gcs
		}
		if cu.animation == animation && !w.IsClosed() {
			w.Glw.SetCursor(gcs[0])
		}
	})
	if len(gcs) > 1 {
		go cu.animate(w, gcs, animation)
	}
	return nil
}

// animate shows the frames of an animated cursor in the given window in
// turn, until another cursor is set or the window is closed.
func (cu *Cursor) animate(w *Window, gcs []*glfw.Cursor, animation int) {
	tick := time.NewTicker(cursorimg.FrameDuration)
	defer tick.Stop()
	for i := 1; ; i++ {
		<-tick.C
		cu.mu.Lock()
		done := cu.animation != animation
		cu.mu.Unlock()
		if done || w.IsClosed() {
			return
		}
		gc := gcs[i%len(gcs)]
		TheApp.RunOnMain(func() {
			cu.mu.Lock()
			defer cu.mu.Unlock()
			if cu.animation == animation && !w.IsClosed() {
				w.Glw.SetCursor(gc)
			}
		})
	}
}

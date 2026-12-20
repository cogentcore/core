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

func (cu *Cursor) Set(cursor enums.Enum) error {
	cu.mu.Lock()
	defer cu.mu.Unlock()
	if cu.unitContext == nil {
		cu.unitContext = &units.Context{}
		cu.unitContext.Defaults()
	}
	dpi, dpr := TheApp.CtxWindow.ScaleDPI()
	cu.unitContext.DPI = dpi
	if TheApp.Platform() == system.MacOS {
		// The DPR is automatically applied to cursors on macOS already, so we cannot apply it here.
		cu.unitContext.DPI /= dpr
	}

	// If the cursorimg cache got cleared (probably due to a theme change),
	// we have to clear our cache as well.
	if cursorimg.NumCached() == 0 {
		clear(cu.cursors)
		cu.prevSize = 0
	}

	sizef := cu.Size.ToDots(cu.unitContext)
	// Multiples of 2 are less blurry on macOS Retina displays
	// (TODO: make cursors less blurry on macOS Retina displays:
	// https://github.com/cogentcore/core/issues/1373).
	size := int(math32.Round(sizef/2) * 2)
	if cursor == cu.Cur && size == cu.prevSize { // we already have, so we don't need to set again
		return nil
	}
	sm := cu.cursors[cursor]
	if sm == nil {
		sm = map[int][]*glfw.Cursor{}
		cu.cursors[cursor] = sm
	}
	gcs, ok := sm[size]
	if !ok {
		ci, err := cursorimg.Get(cursor, size)
		if err != nil {
			return err
		}
		h := ci.Hotspot
		if ci.Frames == nil {
			gcs = []*glfw.Cursor{glfw.CreateCursor(ci.Image, h.X, h.Y)}
		} else {
			for _, f := range ci.Frames {
				gcs = append(gcs, glfw.CreateCursor(f, h.X, h.Y))
			}
		}
		sm[size] = gcs
	}
	w := TheApp.CtxWindow
	w.Glw.SetCursor(gcs[0])
	cu.prevSize = size
	cu.Cur = cursor
	cu.animation++
	if len(gcs) > 1 {
		go cu.animate(w, gcs, cu.animation)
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

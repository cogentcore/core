// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"

	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/system"
)

// windowMove is the state of a move or resize of a [renderWindow] by the
// user, with a [abilities.WindowDrag] widget, or an edge of a
// [Stage.Borderless] window.
type windowMove struct {

	// edges are the edges being resized, or 0 for a move.
	edges windowEdges

	// active is whether a resize is in progress.
	active bool

	// system is whether the window manager does the move or resize
	// (see [systemMover]), so that the mouse events do not.
	system bool

	// start is the position of the mouse, in the window, where it started.
	start image.Point

	// startSize is the size of the window, in pixels, when it started.
	startSize image.Point

	// pos and size are the position of the window, in window manager units,
	// and its size, in pixels, as last set by the move or resize. They are
	// used instead of those of the window, which are updated later, after
	// the window manager tells us. The positions of the mouse events are
	// relative to the window as it is set.
	pos, size image.Point
}

// windowEdges are the edges of a window that are resized, as bit flags.
type windowEdges int

const (
	edgeLeft windowEdges = 1 << iota
	edgeTop
	edgeRight
	edgeBottom
)

// borderlessResizeMargin is the width of the area along the edges of a
// [Stage.Borderless] window that resizes it, in dp.
const borderlessResizeMargin = 5

// borderlessMinSize is the minimum size of a [Stage.Borderless] window
// that the user resizes, in dp.
const borderlessMinSize = 100

// movablePlatforms are the platforms whose windows can be moved and
// resized by the user (tests add [system.Offscreen]).
var movablePlatforms = map[system.Platforms]bool{system.MacOS: true, system.Linux: true, system.Windows: true}

// movable returns whether the window can be moved or resized by the
// user with [abilities.WindowDrag] widgets or its edges: only on desktop
// platforms, when it is not fullscreen.
func (w *renderWindow) movable() bool {
	if w == nil || w.SystemWindow == nil {
		return false
	}
	if !movablePlatforms[TheApp.Platform()] {
		return false
	}
	return !w.SystemWindow.Is(system.Fullscreen)
}

// handleWindowDrag adds the handlers of a widget with
// [abilities.WindowDrag], which moves its window when it is dragged, and
// maximizes or restores it when it is double clicked.
func (wb *WidgetBase) handleWindowDrag() {
	dragging := func() *renderWindow {
		if !wb.AbilityIs(abilities.WindowDrag) {
			return nil
		}
		w := wb.Events().RenderWindow()
		if !w.movable() {
			return nil
		}
		return w
	}
	wb.On(events.SlideStart, func(e events.Event) {
		// a maximized window is not moved, as on macOS; a double click
		// restores it
		if w := dragging(); w != nil && !w.SystemWindow.Is(system.Maximized) {
			sw := w.SystemWindow
			w.move = windowMove{start: e.WindowStartPos(), pos: sw.Position(nil)}
			if m, ok := sw.(systemMover); ok {
				w.move.system = m.StartMove()
			}
			e.SetHandled()
		}
	})
	wb.On(events.SlideMove, func(e events.Event) {
		if w := dragging(); w != nil && !w.SystemWindow.Is(system.Maximized) {
			if w.move.system {
				// the window manager moves it
			} else if m, ok := w.SystemWindow.(cursorMover); ok {
				m.MoveToCursor(pixelsToWindow(w.SystemWindow, w.move.start))
			} else {
				w.moveBy(e.WindowPos().Sub(w.move.start))
			}
			e.SetHandled()
		}
	})
	wb.On(events.DoubleClick, func(e events.Event) {
		if w := dragging(); w != nil {
			w.toggleMaximized()
			e.SetHandled()
		}
	})
}

// systemMover is a [system.Window] that can have the window manager move and
// resize it with the mouse until the mouse button is released, for when apps
// cannot set the position of their windows (desktop on Linux with Wayland).
// The window then gets the release of the mouse button as that starts.
type systemMover interface {
	// StartMove starts a move of the window, with the mouse button down,
	// returning false if the window is moved by its position instead.
	StartMove() bool

	// StartResize starts a resize of the window by the edges in the given
	// direction (negative = left or top, positive = right or bottom), with
	// the mouse button down, returning false if the window is resized by
	// its geometry instead.
	StartResize(dir image.Point) bool
}

// cursorMover is a [system.Window] that can move itself to follow the mouse
// cursor on its own (desktop), which is smoother than moving it by the
// mouse positions in it, which are relative to where it was when they
// were made.
type cursorMover interface {
	// MoveToCursor moves the window so that the given position in it,
	// in window coordinates, is under the mouse cursor.
	MoveToCursor(grab image.Point)
}

// moveBy moves the window by the given number of pixels. The mouse
// position of the drag is in the window, which is moved by the last move,
// so the window is moved from where it is now.
func (w *renderWindow) moveBy(delta image.Point) {
	if delta == (image.Point{}) {
		return
	}
	sw := w.SystemWindow
	w.move.pos = w.move.pos.Add(pixelsToWindow(sw, delta))
	sw.SetPos(w.move.pos, nil)
}

// toggleMaximized maximizes the window, or restores it if it is maximized.
func (w *renderWindow) toggleMaximized() {
	sw := w.SystemWindow
	sw.SetMaximized(!sw.Is(system.Maximized))
}

// pixelsToWindow converts the given offset in pixels to the units of the
// window manager, for the position of the window.
func pixelsToWindow(sw system.Window, p image.Point) image.Point {
	r := sw.Screen().WindowPixelRatio()
	return image.Pt(int(float32(p.X)/r), int(float32(p.Y)/r))
}

// borderlessEdges returns the edges of the window at the given position
// in it, if it is a resizable [Stage.Borderless] window.
func (w *renderWindow) borderlessEdges(pos image.Point) windowEdges {
	if !w.movable() {
		return 0
	}
	sw := w.SystemWindow
	if !sw.Is(system.Borderless) || sw.Is(system.FixedSize) || sw.Is(system.Maximized) {
		return 0
	}
	if TheApp.Platform() == system.MacOS {
		return 0 // the window keeps the native resizing of macOS
	}
	m := int(borderlessResizeMargin * sw.Screen().DevicePixelRatio)
	sz := sw.Size()
	var ed windowEdges
	switch {
	case pos.X < m:
		ed |= edgeLeft
	case pos.X >= sz.X-m:
		ed |= edgeRight
	}
	switch {
	case pos.Y < m:
		ed |= edgeTop
	case pos.Y >= sz.Y-m:
		ed |= edgeBottom
	}
	return ed
}

// direction returns the direction of the edges from the center of the
// window: -1 for left and top, and 1 for right and bottom.
func (ed windowEdges) direction() image.Point {
	var dir image.Point
	switch {
	case ed&edgeLeft != 0:
		dir.X = -1
	case ed&edgeRight != 0:
		dir.X = 1
	}
	switch {
	case ed&edgeTop != 0:
		dir.Y = -1
	case ed&edgeBottom != 0:
		dir.Y = 1
	}
	return dir
}

// edgesCursor returns the cursor for resizing the given edges.
func edgesCursor(ed windowEdges) cursors.Cursor {
	switch ed {
	case edgeLeft, edgeRight:
		return cursors.ResizeEW
	case edgeTop, edgeBottom:
		return cursors.ResizeNS
	case edgeLeft | edgeTop, edgeRight | edgeBottom:
		return cursors.ResizeNWSE
	default:
		return cursors.ResizeNESW
	}
}

// handleBorderlessResize handles the given mouse event for resizing a
// [Stage.Borderless] window with its edges, returning whether it did.
func (em *Events) handleBorderlessResize(e events.Event) bool {
	w := em.RenderWindow()
	if w == nil {
		return false
	}
	mv := &w.move
	pos := e.WindowPos()
	switch e.Type() {
	case events.MouseMove:
		if ed := w.borderlessEdges(pos); ed != 0 {
			em.setCursor(edgesCursor(ed))
			e.SetHandled()
			return true
		}
	case events.MouseDown:
		if ed := w.borderlessEdges(pos); ed != 0 && e.MouseButton() == events.Left {
			sw := w.SystemWindow
			sz := sw.Size()
			*mv = windowMove{edges: ed, active: true, start: pos, startSize: sz, pos: sw.Position(nil), size: sz}
			if m, ok := sw.(systemMover); ok {
				mv.system = m.StartResize(ed.direction())
			}
			e.SetHandled()
			return true
		}
	case events.MouseDrag:
		if mv.active {
			if !mv.system {
				w.resizeEdges(pos)
			}
			e.SetHandled()
			return true
		}
	case events.MouseUp:
		if mv.active {
			mv.active = false
			e.SetHandled()
			return true
		}
	}
	return false
}

// resizeEdges resizes the window for the mouse at the given position in
// it, as it is dragged from [windowMove.start]. Moving the right or bottom
// edge only changes the size, so it is relative to the start. Moving the
// left or top edge also moves the window, so the mouse stays at the same
// place in it, and that is relative to where it is now.
func (w *renderWindow) resizeEdges(pos image.Point) {
	mv := &w.move
	sw := w.SystemWindow
	sz := mv.size
	d := pos.Sub(mv.start)
	minSize := int(borderlessMinSize * sw.Screen().DevicePixelRatio)
	moved := image.Point{}
	if mv.edges&edgeRight != 0 {
		sz.X = max(mv.startSize.X+d.X, minSize)
	} else if mv.edges&edgeLeft != 0 {
		dx := min(d.X, sz.X-minSize)
		sz.X -= dx
		moved.X = dx
	}
	if mv.edges&edgeBottom != 0 {
		sz.Y = max(mv.startSize.Y+d.Y, minSize)
	} else if mv.edges&edgeTop != 0 {
		dy := min(d.Y, sz.Y-minSize)
		sz.Y -= dy
		moved.Y = dy
	}
	if sz == mv.size && moved == (image.Point{}) {
		return
	}
	mv.size = sz
	mv.pos = mv.pos.Add(pixelsToWindow(sw, moved))
	sw.SetGeometry(false, mv.pos, sz, nil)
}

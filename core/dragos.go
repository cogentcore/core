// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"sync"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
	"github.com/anthonynsimon/bild/clone"
)

// osDrag is the drag that this app most recently handed off to the
// operating system (see [Events.dragToOS]), so that a drop of it back
// into any window of the app can restore the original source widget
// and data, as for a drag within one window.
var osDrag struct {
	sync.Mutex

	// source is the widget that started the drag.
	source Widget

	// data is the drag data given to [Events.DragStart].
	data any

	// files are the files of the drag, from [Events.SetDragFiles].
	files []string
}

// FileDragger is an optional interface for a widget that starts a drag
// with [Events.DragStart] and represents files, which are then provided
// as files to other apps if the drag leaves the window
// (see [Events.SetDragFiles]).
type FileDragger interface {
	// DragFiles returns the absolute paths of the files being dragged.
	DragFiles() []string
}

// SetDragFiles sets the files for the current drag, as absolute paths.
// If the drag leaves the window, they are provided as files to other
// apps, which can then copy or open them. Otherwise, the drag data from
// [Events.DragStart] is provided, if it is [mimedata.Mimes].
// It must be called after [Events.DragStart].
func (em *Events) SetDragFiles(files ...string) {
	em.dragFiles = files
}

// SetDragImage sets the image shown under the mouse for the current drag,
// instead of the image of the widget given to [Events.DragStart], with its
// top-left corner at the mouse. It must be called after [Events.DragStart].
func (em *Events) SetDragImage(img image.Image) {
	ms := em.scene.Stage.Main
	if ms == nil || img == nil {
		return
	}
	em.dragImage = clone.AsRGBA(img)
	sp, ok := ms.Sprites.SpriteByName(dragSpriteName)
	if !ok {
		return
	}
	em.addDragSprites(sp.EventBBox.Min)
}

// InWindow returns whether the given position, in window coordinates
// (see [events.Event.WindowPos]), is within the window. A drag that
// leaves the window can be handed off to the operating system, so
// widgets that handle their own mouse dragging can start a drag with
// [Events.DragStart] when the mouse leaves the window, to drag their
// data to other windows and apps.
func (em *Events) InWindow(pos image.Point) bool {
	rw := em.RenderWindow()
	if rw == nil || rw.SystemWindow == nil {
		return true
	}
	return pos.In(image.Rectangle{Max: rw.SystemWindow.Size()})
}

// handleDragOS handles a mouse event during a drag that may need to be
// handed off to the operating system, when it leaves the window, and
// mouse events while the operating system has the drag.
// It returns true if the event has been handled.
func (em *Events) handleDragOS(e events.Event) bool {
	et := e.Type()
	if em.dragOS {
		switch et {
		case events.MouseDrag:
			e.SetHandled()
			return true
		case events.MouseUp: // the OS drag has ended
			em.dragOSDroppedNowhere(e)
			em.dragOSEnd()
			e.SetHandled()
			return true
		case events.MouseMove: // missed the end of the OS drag
			em.dragOSEnd()
		}
		return false
	}
	if et != events.MouseDrag || tree.IsNil(em.drag) {
		return false
	}
	return em.dragToOS(e)
}

// dragToOS hands the current drag off to the operating system, if the
// mouse is outside of the window and the platform supports it, so that
// the data can be dropped in other windows and apps.
func (em *Events) dragToOS(e events.Event) bool {
	if em.InWindow(e.WindowPos()) {
		return false
	}
	rw := em.RenderWindow()
	md, _ := em.dragData.(mimedata.Mimes)
	if od, ok := em.drag.(osDragger); ok && md == nil {
		md = od.osDragData()
	}
	if len(md) == 0 && len(em.dragFiles) == 0 {
		return false
	}
	if !rw.SystemWindow.StartDrag(md, em.dragFiles, em.dragImage) {
		return false
	}
	if DebugSettings.EventTrace {
		fmt.Println(em.drag, "drag handed off to the operating system")
	}
	osDrag.Lock()
	osDrag.source = em.drag
	osDrag.data = em.dragData
	osDrag.files = em.dragFiles
	osDrag.Unlock()
	em.dragOS = true
	em.dragClearSprite()
	em.dragHoversClear(e)
	e.SetHandled()
	return true
}

// dragOSEnd is called when a drag handed off to the operating system ends,
// with the release of the mouse button. Any drop has already been sent
// by then, as an external drop event to the window where it happened.
func (em *Events) dragOSEnd() {
	em.drag = nil
	em.dragData = nil
	em.dragImage = nil
	em.dragFiles = nil
	em.dragOS = false
	em.press = nil
	em.dragPress = nil
	for _, cwb := range em.scene.AllWidgets() {
		cwb.dragStateReset()
	}
	em.scene.Restyle()
}

// dragHoversClear clears the current drag hovers, sending DragLeave to
// each, and resets the drag state of all widgets.
func (em *Events) dragHoversClear(e events.Event) {
	em.dragHovers = em.updateHovers(nil, em.dragHovers, e, events.DragEnter, events.DragLeave)
	for _, cwb := range em.scene.AllWidgets() {
		cwb.dragStateReset()
	}
	em.scene.Restyle()
}

// handleExternalDrag handles a drag-and-drop event from the operating
// system (see [events.Source.DragExternal]), for a drag from another
// window or app, or from this window after it left the window.
// DragMove updates the drag hovers as for a drag within the window,
// so that the targets show it, and Drop is sent to the deepest
// droppable widget under the mouse. If there is none, it is sent to all
// of the widgets under the mouse, deepest first, until it is handled.
func (em *Events) handleExternalDrag(de *events.DragDrop) {
	if de.Typ == events.DragLeave {
		em.dragHoversClear(de)
		return
	}
	em.mouseInBBox = nil
	em.getMouseInBBox(em.scene, de.Pos(), false)
	var hovs []Widget
	for _, w := range em.mouseInBBox {
		if w.AsWidget().AbilityIs(abilities.Droppable) {
			hovs = append(hovs, w)
		}
	}
	if de.Typ == events.DragMove {
		em.dragHovers = em.updateHovers(hovs, em.dragHovers, de, events.DragEnter, events.DragLeave)
		de.SetHandled()
		return
	}
	if de.Typ != events.Drop {
		return
	}
	em.dragHoversClear(de)
	var targ Widget
	if len(hovs) > 0 {
		targ = hovs[len(hovs)-1]
	}
	if de.FromApp {
		osDrag.Lock()
		src, data, files := osDrag.source, osDrag.data, osDrag.files
		osDrag.source, osDrag.data, osDrag.files = nil, nil, nil
		osDrag.Unlock()
		if !tree.IsNil(src) && (targ != nil || len(files) == 0) {
			de.Source = src
			de.Data = data
		}
		de.DefaultMod()
	} else {
		de.DropMod = events.DropCopy
	}
	if DebugSettings.EventTrace {
		fmt.Println(targ, "external Drop with mod:", de.DropMod, "source:", de.Source)
	}
	if targ != nil {
		de.Target = targ
		targ.AsWidget().HandleEvent(de)
	} else {
		for i := len(em.mouseInBBox) - 1; i >= 0 && !de.IsHandled(); i-- {
			em.mouseInBBox[i].AsWidget().HandleEvent(de)
		}
	}
	if !de.IsHandled() {
		// a tab dropped anywhere in the window goes into its tabs
		if td, ok := de.Data.(*tabDrag); ok {
			td.dropInScene(em.scene)
		}
	}
}

// DroppedFiles returns the absolute paths of the existing files
// (and directories) in the given drop: those of the source if it is a [FileDragger],
// and otherwise the text items of the data that are such paths
// (including file:// URLs), as for files dropped from other apps.
func DroppedFiles(de *events.DragDrop) []string {
	if fd, ok := de.Source.(FileDragger); ok {
		return fd.DragFiles()
	}
	md, _ := de.Data.(mimedata.Mimes)
	var paths []string
	for _, d := range md {
		if d.Type != fileinfo.TextPlain {
			continue
		}
		p := strings.TrimPrefix(string(d.Data), "file://")
		if filepath.IsAbs(p) && fsx.Exists(p) {
			paths = append(paths, p)
		}
	}
	return paths
}

// osDragger is implemented by a widget whose drags have data that is not
// [mimedata.Mimes], to give the data for the operating system to drag
// when a drag of it leaves its window (see [Events.dragToOS]), or nil.
type osDragger interface {
	osDragData() mimedata.Mimes
}

// osDropper is implemented by a widget whose drags, handed to the operating
// system (see [Events.dragToOS]), do something when they are dropped where
// nothing accepts them, as onto the desktop: a tab of [Tabs] with
// [Tabs.DragToWindow] then moves into a new window there.
type osDropper interface {
	// droppedNowhere is called with the event of the end of the drag, and
	// the position of the drop on the screen, in the units of the window
	// manager (see [system.Window.Position]).
	droppedNowhere(e events.Event, screen image.Point)
}

// dragOSDroppedNowhere calls [osDropper.droppedNowhere] for a drag that
// the operating system has dragged, if it was dropped where nothing
// accepted it, at the position of the given event of its end.
func (em *Events) dragOSDroppedNowhere(e events.Event) {
	od, ok := em.drag.(osDropper)
	rw := em.RenderWindow()
	if !ok || rw == nil || rw.SystemWindow == nil || rw.SystemWindow.DragAccepted() {
		return
	}
	od.droppedNowhere(e, screenPos(rw.SystemWindow, e.WindowPos()))
}

// screenPos returns the position on the screen, in the units of the window
// manager, of the given position in the given window, in its pixels.
func screenPos(w system.Window, pos image.Point) image.Point {
	return w.Position(nil).Add(scalePoint(pos, 1/screenPixelRatio(w)))
}

// screenPixelRatio returns the device pixel ratio of the screen of the given
// window: the number of its pixels in a unit of the window manager.
func screenPixelRatio(w system.Window) float32 {
	if sc := w.Screen(); sc != nil && sc.DevicePixelRatio > 0 {
		return sc.DevicePixelRatio
	}
	return 1
}

// scalePoint returns the given point scaled by the given factor.
func scalePoint(p image.Point, f float32) image.Point {
	return image.Pt(int(math32.Round(float32(p.X)*f)), int(math32.Round(float32(p.Y)*f)))
}

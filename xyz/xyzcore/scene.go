// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package xyzcore provides a core-based GUI view for a 3D xyz scene.
package xyzcore

//go:generate core generate

import (
	"image"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/xyz"
)

// Scene is a core.Widget that manages a xyz.Scene,
// providing the basic rendering logic for the 3D scene
// in the 2D core GUI context.
type Scene struct {
	core.WidgetBase

	// XYZ is the 3D xyz.Scene
	XYZ *xyz.Scene `set:"-"`

	// how to deal with selection / manipulation events
	SelectionMode SelectionModes

	// currently selected node
	CurrentSelected xyz.Node `copier:"-" json:"-" xml:"-" display:"-"`

	// currently selected manipulation control point
	CurrentManipPoint *ManipPoint `copier:"-" json:"-" xml:"-" display:"-"`

	// parameters for selection / manipulation box
	SelectionParams SelectionParams `display:"inline"`
}

// NewSceneForScene returns a new [Scene] for existing [xyz.Scene],
// in given parent (optional).
func NewSceneForScene(sc *xyz.Scene, parent ...tree.Node) *Scene {
	sc.Destroy() // reset any existing GPU stuff, so it gets properly rebuilt
	n := &Scene{XYZ: sc}
	ni := any(n).(tree.Node)
	var p tree.Node
	if len(parent) > 0 {
		p = parent[0]
		n.Scene = p.(core.Widget).AsWidget().Scene
	}
	tree.InitNode(ni)
	if p == nil {
		n.SetName(n.NodeType().IDName)
		return n
	}
	p.AsTree().Children = append(p.AsTree().Children, ni)
	tree.SetParent(ni, p)
	return n
}

func (sw *Scene) Init() {
	sw.WidgetBase.Init()
	if sw.XYZ == nil {
		sw.XYZ = xyz.NewScene()
	}
	sw.SelectionParams.Defaults()
	sw.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Clickable, abilities.Focusable, abilities.Activatable, abilities.Slideable, abilities.LongHoverable, abilities.DoubleClickable)
		s.Grow.Set(1, 1)
		s.Min.Set(units.Em(2))
	})

	sw.On(events.Scroll, func(e events.Event) {
		pos := sw.frameBBox().Min
		e.SetLocalOff(e.LocalOff().Add(pos))
		sw.XYZ.MouseScrollEvent(e.(*events.MouseScroll))
		sw.NeedsRender()
	})
	sw.On(events.KeyChord, func(e events.Event) {
		sw.XYZ.KeyChordEvent(e)
		sw.NeedsRender()
	})
	sw.handleSlideEvents()
	sw.handleSelectEvents()

	sw.Updater(func() {
		sw.XYZ.Update()
		sw.ConfigXYZ()
	})
}

// OnAdd registers [tree.NodeBase.This] for direct rendering, which is the
// outer widget when a type embeds Scene, so that the context of its render
// source is that of the canvas made by configFrame on the web.
func (sw *Scene) OnAdd() {
	sw.WidgetBase.OnAdd()
	sw.Scene.AddDirectRender(sw.This.(core.Widget))
}

func (sw *Scene) Destroy() {
	sw.Scene.DeleteDirectRender(sw.This.(core.Widget))
	sw.LeaveWindow()
	sw.WidgetBase.Destroy()
}

// LeaveWindow releases the GPU resources of the scene, which are those of the
// device of its window, for [core.WindowLeaver]. They are made again when it
// is next rendered, as in another window that it has moved into.
func (sw *Scene) LeaveWindow() {
	// A composite of the window that is being drawn in another goroutine
	// can use the frame texture of the scene after its source is drawn
	// (see [xyzSource.Draw]), so the scene is destroyed under the lock of
	// the window, which the composite holds.
	if win := sw.Scene.Events.RenderWindow(); win != nil && win.SystemWindow.Lock() {
		sw.XYZ.Destroy()
		win.SystemWindow.Unlock()
	} else {
		sw.XYZ.Destroy()
	}
	sw.destroyFrame()
}

// SceneXYZ returns the xyz.Scene
func (sw *Scene) SceneXYZ() *xyz.Scene {
	return sw.XYZ
}

func (sw *Scene) SizeFinal() {
	sw.WidgetBase.SizeFinal()
	if sw.XYZ.NumChildren() == 0 {
		sw.XYZ.Update()
	}
}

func (sw *Scene) Render() {
	sw.ConfigXYZ() // ensure configured: no cost if not
	if sw.XYZ.Frame == nil {
		return
	}
	sw.XYZ.Render()
}

// frameBBox returns the bounding box of the whole render frame of the
// scene, in the coordinates of the core Scene. Unlike Geom.ContentBBox, it
// is not clipped by the parents of the widget, so that the size of the frame
// stays the same while the widget is partly scrolled out of its parent, and
// only the visible part of it, Geom.ContentBBox, is shown.
func (sw *Scene) frameBBox() image.Rectangle {
	return math32.RectFromPosSizeMax(sw.Geom.Pos.Content, sw.Geom.Size.Actual.Content)
}

func (sw *Scene) ConfigXYZ() {
	if !sw.IsVisible() {
		return
	}
	// The visible part of the scene is within its frame once the layout is
	// done. This only differs if the scene is rendered in the middle of a
	// layout, where its size is its minimum size until it is allocated its
	// space (which Toolbar used to do): the frame then keeps its size.
	fb := sw.frameBBox()
	if !sw.Geom.ContentBBox.In(fb) {
		return
	}
	sz := fb.Size()
	if sz.X <= 0 || sz.Y <= 0 {
		sz = image.Point{10, 10}
	}
	sw.XYZ.Geom.Size = sz

	doRebuild := sw.NeedsRebuild() // settings-driven full rebuild
	if sw.XYZ.Frame != nil {
		cursz := sw.XYZ.Frame.Render().Format.Size
		if cursz == sz && !doRebuild {
			return
		}
	} else {
		doRebuild = false // will be done automatically b/c Frame == nil
	}
	sw.configFrame(sz)
	if doRebuild {
		sw.XYZ.Rebuild()
	}
	sw.NeedsRender()
}

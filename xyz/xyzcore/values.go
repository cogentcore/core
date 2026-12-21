// Copyright (c) 2019, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xyzcore

import (
	"slices"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/xyz"
)

func init() {
	core.AddValueType[xyz.MeshName, MeshButton]()
	core.AddValueType[xyz.TextureName, TextureButton]()
}

// MeshButton represents an [xyz.MeshName] value with a button
// that opens a dialog for selecting a mesh of the scene.
type MeshButton struct {
	core.Button
	MeshName string
}

func (mb *MeshButton) WidgetValue() any { return &mb.MeshName }

func (mb *MeshButton) Init() {
	mb.Button.Init()
	mb.SetType(core.ButtonTonal).SetIcon(icons.DeployedCode)
	mb.Updater(func() {
		if mb.MeshName == "" {
			mb.SetText("Select mesh")
		} else {
			mb.SetText(mb.MeshName)
		}
	})
	core.InitValueButton(mb, false, func(d *core.Body) {
		d.SetTitle("Select a mesh")
		sc := sceneOf(mb)
		if sc == nil {
			noSceneText(d)
			return
		}
		names := sc.MeshList()
		slices.Sort(names)
		selectName(d, names, &mb.MeshName)
	})
}

// TextureButton represents an [xyz.TextureName] value with a button
// that opens a dialog for selecting a texture of the scene, or none.
type TextureButton struct {
	core.Button
	TextureName string
}

func (tb *TextureButton) WidgetValue() any { return &tb.TextureName }

func (tb *TextureButton) Init() {
	tb.Button.Init()
	tb.SetType(core.ButtonTonal).SetIcon(icons.Image)
	tb.Updater(func() {
		if tb.TextureName == "" {
			tb.SetText("Select texture")
		} else {
			tb.SetText(tb.TextureName)
		}
	})
	core.InitValueButton(tb, false, func(d *core.Body) {
		d.SetTitle("Select a texture")
		sc := sceneOf(tb)
		if sc == nil {
			noSceneText(d)
			return
		}
		names := sc.TextureList()
		slices.Sort(names)
		// the first item is no texture
		selectName(d, append([]string{""}, names...), &tb.TextureName)
	})
}

// sceneOf returns the [xyz.Scene] of the node that is edited in the
// nearest [core.Form] that contains the given widget, which is a value of
// a field of the node (as in the [SceneEditor] and the inspector), or nil
// if there is none. Values do not know the struct that has their field, so
// the scene is found through the form, instead of a global scene, as there
// can be several scenes (#1023).
func sceneOf(w core.Widget) *xyz.Scene {
	for p := w.AsTree().Parent; p != nil; p = p.AsTree().Parent {
		fm, ok := p.(*core.Form)
		if !ok {
			continue
		}
		switch st := fm.Struct.(type) {
		case *xyz.Scene:
			return st
		case xyz.Node:
			if sc := st.AsNodeBase().Scene; sc != nil {
				return sc
			}
		}
	}
	return nil
}

// noSceneText adds a text to the given dialog saying that there is no scene
// to select the value from.
func noSceneText(d *core.Body) {
	core.NewText(d).SetText("There is no scene to select from: this is only available when editing a node of a scene.")
}

// selectName adds a list to the given dialog for selecting one of the given
// names, which sets the given name, and shows the empty name as None.
func selectName(d *core.Body, names []string, name *string) {
	items := make([]string, len(names))
	for i, nm := range names {
		if nm == "" {
			nm = "None"
		}
		items[i] = nm
	}
	si := slices.Index(names, *name) // (-1: none selected)
	ls := core.NewList(d)
	ls.SetSlice(&items).SetInitSelectedIndex(si).BindSelect(&si)
	ls.OnChange(func(e events.Event) {
		if si >= 0 && si < len(names) {
			*name = names[si]
		}
	})
}

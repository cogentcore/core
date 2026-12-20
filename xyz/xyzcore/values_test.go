// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xyzcore

import (
	"slices"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/xyz"
	"cogentcore.org/core/xyz/examples/assets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// selectInDialog makes the selection list of the given names for the given
// name in a body of its own, as in the dialog of a value button, and
// selects the given item in it, as the user does.
func selectInDialog(t *testing.T, names []string, name *string, item string) {
	d := core.NewBody()
	selectName(d, names, name)
	core.RenderImage(d, core.Locked(d, func() {
		var ls *core.List
		d.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
			if l, ok := cw.(*core.List); ok {
				ls = l
			}
			return ls == nil
		})
		require.NotNil(t, ls)
		idx := slices.Index(names, item)
		require.GreaterOrEqual(t, idx, 0, item)
		// as a click on the row does in a read-only (selection) list
		ls.SelectIndexEvent(idx, events.SelectOne)
		ls.Send(events.Select)
	}))
}

// TestMeshTextureButtons tests selecting the mesh and the texture of a
// solid edited in a form, from those of its scene, which the value buttons
// of its fields find through the form (#1023).
func TestMeshTextureButtons(t *testing.T) {
	sc := xyz.NewScene()
	xyz.NewAmbient(sc, "ambient", 1, xyz.DirectSun)
	box := xyz.NewBox(sc, "box", 1, 1, 1)
	xyz.NewSphere(sc, "sphere", 0.5, 16)
	xyz.NewTextureFileFS(assets.Content, sc, "wood", "wood.png")
	sld := xyz.NewSolid(sc).SetMesh(box).SetColor(colors.Red)
	sc.Update()
	require.Equal(t, sc, sld.Scene)

	// the selections in the dialogs, as the user makes them
	meshes := sc.MeshList()
	slices.Sort(meshes)
	textures := append([]string{""}, sc.TextureList()...)
	mesh, texture, noTexture := "box", "", "wood"
	selectInDialog(t, meshes, &mesh, "sphere")
	selectInDialog(t, textures, &texture, "wood")
	selectInDialog(t, textures, &noTexture, "") // None
	assert.Equal(t, "sphere", mesh)
	assert.Equal(t, "wood", texture)
	assert.Equal(t, "", noTexture)

	b := core.NewBody()
	core.NewForm(b).SetStruct(sld)
	core.RenderImage(b, core.Locked(b, func() {
		var mb *MeshButton
		var tb *TextureButton
		b.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
			switch w := cw.(type) {
			case *MeshButton:
				mb = w
			case *TextureButton:
				tb = w
			}
			return true
		})
		require.NotNil(t, mb)
		require.NotNil(t, tb)
		assert.Equal(t, sc, sceneOf(mb))
		assert.Equal(t, sc, sceneOf(tb))
		assert.Equal(t, "box", mb.MeshName)
		assert.Equal(t, "", tb.TextureName)

		// the value of a button is set by its dialog, which sends a
		// change when it is closed, which sets the field of the solid
		mb.MeshName = mesh
		mb.SendChange()
		assert.Equal(t, xyz.MeshName("sphere"), sld.MeshName)
		require.NoError(t, sld.Validate())
		assert.Equal(t, "sphere", sld.Mesh.AsMeshBase().Name)

		tb.TextureName = texture
		tb.SendChange()
		assert.Equal(t, xyz.TextureName("wood"), sld.Material.TextureName)
		require.NoError(t, sld.Validate())
		require.NotNil(t, sld.Material.Texture)
		assert.Equal(t, "wood", sld.Material.Texture.AsTextureBase().Name)

		tb.TextureName = noTexture
		tb.SendChange()
		assert.Equal(t, xyz.TextureName(""), sld.Material.TextureName)
		require.NoError(t, sld.Validate())
		assert.Nil(t, sld.Material.Texture)
	}))
}

// TestMeshButtonNoScene tests that a mesh button that is not in the form
// of a node of a scene has no scene.
func TestMeshButtonNoScene(t *testing.T) {
	b := core.NewBody()
	var name xyz.MeshName
	mb := core.Bind(&name, &MeshButton{})
	b.AddChild(mb)
	assert.Nil(t, sceneOf(mb))
}

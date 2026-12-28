// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// TestSizeClassMaker tests that a Maker that makes children based on the
// size class of the scene makes them for its size class when it is first
// shown and when the window is resized to another size class (#1037).
func TestSizeClassMaker(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "for-"+fr.SizeClass().String(), func(w *Text) {
			w.SetText(fr.SizeClass().String())
		})
	})
	childName := func() string {
		if !fr.HasChildren() {
			return ""
		}
		return fr.Child(0).AsTree().Name
	}
	RenderImage(b, func() {
		b.AsyncLock()
		assert.Equal(t, "for-"+fr.SizeClass().String(), childName(), "when shown")
		b.AsyncUnlock()
		rw := b.Scene.RenderWindow()
		ht := b.Scene.SceneGeom.Size.Y
		dpd := b.Scene.Styles.UnitContext.Dp(1)
		for _, dp := range []float32{1000, 400, 700, 1000, 300} {
			wd := int(dp * dpd)
			b.AsyncLock()
			b.Scene.Resize(math32.Geom2DInt{Size: image.Pt(wd, ht)})
			b.AsyncUnlock()
			for range 6 {
				rw.waitRenderDone() // or the render is skipped
				rw.renderWindow()
			}
			b.AsyncLock()
			sc := fr.SizeClass()
			assert.Equal(t, sizeClassOf(dp), sc, dp)
			assert.Equal(t, "for-"+sc.String(), childName(), dp)
			b.AsyncUnlock()
		}
	})
}

// TestSizeClassMakerShown tests that a Maker that makes children based on
// the size class of the scene makes them for the size class of the scene
// when it is first shown, which is not known when its widgets are first
// made (#1037).
func TestSizeClassMakerShown(t *testing.T) {
	skipOnWeb(t, "the window is the page, whose size does not depend on its contents")
	for _, dp := range []float32{1000, 700, 400} {
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Min.X.Dp(dp)
		})
		fr := NewFrame(b)
		fr.Maker(func(p *tree.Plan) {
			tree.AddAt(p, "for-"+fr.SizeClass().String(), func(w *Text) {
				w.SetText(fr.SizeClass().String())
			})
		})
		RenderImage(b, func() {
			sc := fr.SizeClass()
			assert.Equal(t, sizeClassOf(dp), sc, dp)
			assert.Equal(t, "for-"+sc.String(), fr.Child(0).AsTree().Name, dp)
		})
	}
}

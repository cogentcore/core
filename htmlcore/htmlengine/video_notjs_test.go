// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js

package htmlengine

import (
	"image"
	"image/color"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestVideoBoxFrameMoved tests that the frame of a video box is drawn in
// the window after the box is moved into another scene (as the content of
// a page read again by its scripts, in another scene): its frames were
// drawn by the GPU for the scene that it was first in, and it was black.
func TestVideoBoxFrameMoved(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := range frame.Pix {
		frame.Pix[i] = 0xff
		if i%4 == 1 {
			frame.Pix[i] = 0x80 // (orange)
		}
		if i%4 == 2 {
			frame.Pix[i] = 0
		}
	}
	orange := color.RGBA{0xff, 0x80, 0, 0xff}
	newBox := func(b *core.Body) *VideoBox {
		vb := tree.New[VideoBox](b)
		vb.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200), units.Dp(150)) })
		return vb
	}

	b1 := core.NewBody()
	vb := newBox(b1)
	core.RenderImage(b1, func() {
		b1.AsyncLock()
		vb.SetFrame(frame)
		b1.AsyncUnlock()
	})

	b2 := core.NewBody()
	b2.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300), units.Dp(200)) })
	var box image.Rectangle
	img := core.RenderImage(b2, func() {
		b2.AsyncLock()
		tree.MoveToParent(vb, b2)
		vb.Update()
		b2.AsyncUnlock()
	}, func() {
		b2.AsyncLock()
		box = vb.Geom.ContentBBox
		b2.AsyncUnlock()
	})
	require.NotNil(t, img)
	require.False(t, box.Empty())
	// (near its corner, as the offscreen drawer does not scale)
	c := img.At(box.Min.X+5, box.Min.Y+5)
	assert.Equal(t, orange, color.RGBAModel.Convert(c), "the frame in the window of the other scene")
}

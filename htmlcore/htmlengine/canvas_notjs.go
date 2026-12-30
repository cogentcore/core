// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js

package htmlengine

import "image"

func (cb *CanvasBox) Init() {
	cb.VideoBox.Init()
	cb.canvas = true
}

// Render renders the box, with its image in the scene, or leaving the
// content transparent for the GPU to draw it (see [CanvasBox]).
func (cb *CanvasBox) Render() {
	cb.under = nil
	frame := cb.VideoFrame()
	if frame != nil && cb.Geom.Size.Actual.Content.ToPoint() != frame.Rect.Size() { // (else there is nothing to scale)
		cb.under = cb.SolidBackground()
	}
	if cb.under != nil {
		cb.setImage(nil)
		cb.VideoBox.Render()
		return
	}
	cb.setImage(frame)
	cb.Frame.Render()
}

// setImage sets the image drawn in the scene (nil for none).
func (cb *CanvasBox) setImage(frame *image.RGBA) {
	if cb.Image == nil {
		return
	}
	if frame == nil {
		cb.Image.Image = nil
	} else if cb.Image.Image != image.Image(frame) {
		cb.Image.Image = frame
	}
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package htmlengine

import (
	"image"

	"cogentcore.org/core/styles"
)

func (cb *CanvasBox) Init() {
	cb.VideoBox.Init()
	cb.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative // (the containing block of its image)
		s.Padding.Zero()
		s.Gap.Zero()
	})
}

// SetFrame sets the image to show in the box (see [CanvasBox]).
func (cb *CanvasBox) SetFrame(frame *image.RGBA) {
	if cb.Image != nil {
		cb.Image.SetImage(frame)
	}
}

// NeedsFrame specifies that the frame set by [CanvasBox.SetFrame] needs to
// be shown.
func (cb *CanvasBox) NeedsFrame() {
	if cb.Image != nil {
		cb.Image.NeedsRender()
	}
}

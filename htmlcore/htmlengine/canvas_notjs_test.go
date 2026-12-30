// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js

package htmlengine

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCanvasBox tests the sizes of canvas elements, by their attributes and
// CSS, and that their images are drawn in the scene, or by the GPU when
// they are scaled on a single color.
func TestCanvasBox(t *testing.T) {
	src := `<canvas id="a">not shown</canvas>
<div style="width:400px"><canvas id="b" width="200" height="100" style="width:100%"></canvas></div>
<canvas id="c" width="80" height="40"></canvas>
<div style="position:relative;height:50px;background:linear-gradient(red, blue)"><canvas id="d" width="10" height="10" style="position:absolute;width:20px;height:20px"></canvas></div>`
	frame := image.NewRGBA(image.Rect(0, 0, 10, 10))
	draw.Draw(frame, frame.Rect, colors.Uniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		for id, size := range map[string][2]float32{"a": {300, 150}, "b": {400, 200}, "c": {80, 40}, "d": {20, 20}} {
			require.NotNil(t, ws[id], id)
			cb, ok := ws[id].This.(*CanvasBox)
			require.True(t, ok, id)
			sz := cb.Geom.Size.Actual.Content
			assert.InDelta(t, size[0]*dp, sz.X, 1, id)
			assert.InDelta(t, size[1]*dp, sz.Y, 1, id)
			cb.SetFrame(frame)
			cb.RenderWidget()
			gpu := id != "d" // which is over the background of its parent
			assert.Equal(t, gpu, cb.under != nil, id)
			assert.Equal(t, gpu, cb.Image.Image == nil, id)
			assert.Equal(t, gpu, cb.RenderSource(draw.Over) != nil, id)
		}
	})
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"image"
	"math"
	"testing"

	"cogentcore.org/core/system"
	"github.com/stretchr/testify/assert"
)

func TestIsScaleOf(t *testing.T) {
	assert.True(t, isScaleOf(1.25, 2))
	assert.True(t, isScaleOf(2, 2))
	assert.True(t, isScaleOf(2.5, 3))
	assert.False(t, isScaleOf(1, 2), "not known yet")
	assert.False(t, isScaleOf(0, 2), "no window")
	assert.False(t, isScaleOf(2.5, 2))
}

func TestScaledScreen(t *testing.T) {
	sc := &system.Screen{Name: "mon", PixelSize: image.Pt(1600, 1000), PhysicalSize: image.Pt(400, 250)}
	sc.Geometry.Min = image.Pt(100, 0)
	setScreenScale(sc, 2)
	assert.Equal(t, image.Rect(100, 0, 900, 500), sc.Geometry)

	w := &Window{}
	assert.Same(t, sc, w.scaledScreen(sc), "the scale of the window is not known")
	w.contentScale.Store(math.Float32bits(1.25))
	wsc := w.scaledScreen(sc)
	assert.Equal(t, float32(1.25), wsc.DevicePixelRatio)
	assert.Equal(t, float32(1.25), wsc.WindowPixelRatio())
	assert.Equal(t, image.Rect(100, 0, 1380, 800), wsc.Geometry)
	assert.Equal(t, image.Pt(1600, 1000), wsc.PixelSize)
	assert.Equal(t, float32(2), sc.DevicePixelRatio, "the screen does not change")
	assert.Equal(t, image.Pt(1000, 500), wsc.WindowSizeToPixels(image.Pt(800, 400)))

	w.contentScale.Store(math.Float32bits(2))
	assert.Same(t, sc, w.scaledScreen(sc), "the same scale")
}

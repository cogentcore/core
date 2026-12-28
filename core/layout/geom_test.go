// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

func TestGeomSize(t *testing.T) {
	sz := &GeomSize{}
	sz.Space.Set(6, 4)
	sz.Max.X = 50
	assert.Equal(t, math32.Vec2(56, 0), sz.MaxTotal(), "no max for the height")
	size := math32.Vec2(10, 10)
	sz.FitTotalMax(&size, math32.Vec2(80, 90))
	assert.Equal(t, math32.Vec2(56, 90), size)
	size = math32.Vec2(10, 10)
	sz.FitSizeMax(&size, math32.Vec2(80, 5))
	assert.Equal(t, math32.Vec2(50, 10), size)

	sz.Actual.Total.Set(20, 3)
	sz.SetContentFromTotal(&sz.Actual)
	assert.Equal(t, float32(14), sz.Actual.Content.X)

	sz.Min.X = 10
	sz.SetIntrinsicWidths(5, 80)
	assert.Equal(t, float32(16), sz.MinWidth, "at least the min")
	assert.Equal(t, float32(56), sz.PrefWidth, "at most the max")
}

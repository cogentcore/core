// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package drawmatrix

import (
	"image"
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

// TestResize tests that a matrix resized for another destination size
// draws at the same pixels, as the matrix configured for that size does,
// so that a redraw after a window is resized does not stretch it (#1319).
func TestResize(t *testing.T) {
	sr := image.Rect(0, 0, 300, 200)
	dr := image.Rect(40, 30, 340, 230)
	xform := Transform(dr, sr, 0)
	from := image.Pt(800, 600)
	for _, to := range []image.Point{{1000, 700}, {500, 400}, {800, 600}} {
		want := Config(to, xform, sr.Max, sr, math32.NoFlipY)
		got := Resize(Config(from, xform, sr.Max, sr, math32.NoFlipY), from, to)
		for i := range got.MVP {
			assert.InDelta(t, want.MVP[i], got.MVP[i], 1e-5, "MVP %d to %v", i, to)
		}
		assert.Equal(t, want.UVP, got.UVP)
	}
}

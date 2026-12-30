// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"image/color"
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGradient tests the colors of CSS gradients in a box of 100x50 px.
func TestGradient(t *testing.T) {
	red, blue, none := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}, color.RGBA{}
	mid := color.RGBA{128, 0, 128, 255}
	type at struct {
		x, y float32
		c    color.RGBA
	}
	for _, tt := range []struct {
		grad string
		at   []at
	}{
		{"linear-gradient(red, blue)", []at{{50, 0, red}, {50, 25, mid}, {0, 50, blue}}},
		{"linear-gradient(to right,red 1px,transparent 1px)", []at{{0.5, 9, red}, {1.5, 9, none}, {99, 9, none}}},
		{"linear-gradient(90deg, red, blue)", []at{{0, 9, red}, {50, 0, mid}, {100, 0, blue}}},
		{"linear-gradient(0.25turn, red 0 50%, blue 50%)", []at{{49, 9, red}, {51, 9, blue}}},
		{"linear-gradient(to top left, red, blue)", []at{{0, 0, blue}, {100, 50, red}, {100, 0, mid}, {0, 50, mid}}},
		{"linear-gradient(to left, red, red, blue, blue)", []at{{100, 0, red}, {50, 0, mid}, {0, 0, blue}}},
		{"linear-gradient(in oklab, red, blue)", []at{{0, 0, red}}},
		{"repeating-linear-gradient(90deg, red 0 10px, blue 10px 20px)", []at{{5, 0, red}, {15, 0, blue}, {25, 0, red}, {95, 0, blue}}},
		{"radial-gradient(circle 10px at 20px 20px, red 100%, transparent 100%)", []at{{20, 20, red}, {29, 20, red}, {20, 31, none}}},
		{"radial-gradient(closest-side, red, blue)", []at{{50, 25, red}, {75, 25, mid}, {50, 50, blue}, {99.9999, 25, blue}}},
		{"radial-gradient(red, blue)", []at{{50, 25, red}, {100, 50, blue}, {0, 0, blue}}},
		{"conic-gradient(red, blue)", []at{{51, 0, red}, {50, 50, mid}, {49.99, 0, blue}}},
		{"conic-gradient(red 90deg, blue 90deg 0.5turn, transparent 0)", []at{{60, 5, red}, {60, 45, blue}, {40, 45, none}, {40, 5, none}}},
		{"conic-gradient(from 90deg at 0 0, red 0 25%, blue 0)", []at{{10, 10, red}, {90, 40, red}}},
		{"repeating-conic-gradient(red 0 25%, blue 0 50%)", []at{{60, 5, red}, {60, 45, blue}, {40, 45, red}, {40, 5, blue}}},
	} {
		g := ParseGradient(DefaultLengthEnv(), tt.grad)
		require.NotNil(t, g, tt.grad)
		pg := g.Place(math32.Vec2(100, 50), 1)
		for _, a := range tt.at {
			c := pg.At(a.x, a.y)
			for i, v := range [4][2]uint8{{a.c.R, c.R}, {a.c.G, c.G}, {a.c.B, c.B}, {a.c.A, c.A}} {
				assert.InDelta(t, v[0], v[1], 2, "%s at %v,%v: %v (%d)", tt.grad, a.x, a.y, c, i)
			}
		}
	}
	for _, bad := range []string{"", "red", "url(a.png)", "conic-gradient(from 10px, red, blue)", "linear-gradient()", "linear-gradient(red, nocolor)", "-webkit-linear-gradient(top, red, blue)"} {
		assert.Nil(t, ParseGradient(DefaultLengthEnv(), bad), bad)
	}
}

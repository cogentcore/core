// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"image"
	"testing"

	"cogentcore.org/core/text/rich"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseFont tests the fonts of canvases.
func TestParseFont(t *testing.T) {
	for _, tt := range []struct {
		font   string
		size   float32
		family rich.Family
		weight rich.Weights
		slant  rich.Slants
	}{
		{"10px sans-serif", 10, rich.SansSerif, rich.Normal, rich.SlantNormal},
		{"italic bold 14.5px/20px Georgia, serif", 14.5, rich.Serif, rich.Bold, rich.Italic},
		{"600 12pt monospace", 16, rich.Monospace, rich.Semibold, rich.SlantNormal},
		{"2em sans-serif", 20, rich.SansSerif, rich.Normal, rich.SlantNormal},
		{"150% sans-serif", 15, rich.SansSerif, rich.Normal, rich.SlantNormal},
		{"small sans-serif", 13, rich.SansSerif, rich.Normal, rich.SlantNormal},
	} {
		sty, _, size, ok := ParseFont(tt.font, 10, false)
		require.True(t, ok, tt.font)
		assert.InDelta(t, tt.size, size, 0.1, tt.font)
		assert.Equal(t, tt.family, sty.Family, tt.font)
		assert.Equal(t, tt.weight, sty.Weight, tt.font)
		assert.Equal(t, tt.slant, sty.Slant, tt.font)
	}
	for _, f := range []string{"", "bad", "10px", "inherit"} {
		_, _, _, ok := ParseFont(f, 10, false)
		assert.False(t, ok, f)
	}
}

// TestDecodeImageSVG tests that an SVG document is decoded as an image of
// its size.
func TestDecodeImageSVG(t *testing.T) {
	im, err := DecodeImage([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><rect width="10" height="10" fill="#ff0000"/></svg>`))
	require.NoError(t, err)
	assert.Equal(t, image.Pt(20, 10), im.Bounds().Size())
	r, _, b, a := im.At(5, 5).RGBA()
	assert.Equal(t, []uint32{0xffff, 0, 0xffff}, []uint32{r, b, a})
	_, _, _, a = im.At(15, 5).RGBA()
	assert.Zero(t, a)
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package imagex

import (
	"bytes"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/png"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testGIF returns an animated GIF of 10x10 pixels with the given loop
// count, of three frames: red all over, green on its top left 5x5
// (disposed to the background, transparent), and blue on its bottom right
// 5x5.
func testGIF(t *testing.T, loop int) []byte {
	frame := func(r image.Rectangle, c color.Color) *image.Paletted {
		m := image.NewPaletted(r, color.Palette{color.Transparent, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}})
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				m.Set(x, y, c)
			}
		}
		return m
	}
	g := &gif.GIF{
		Image: []*image.Paletted{
			frame(image.Rect(0, 0, 10, 10), color.RGBA{255, 0, 0, 255}),
			frame(image.Rect(0, 0, 5, 5), color.RGBA{0, 255, 0, 255}),
			frame(image.Rect(5, 5, 10, 10), color.RGBA{0, 0, 255, 255}),
		},
		Delay:     []int{0, 20, 5},
		Disposal:  []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalNone},
		LoopCount: loop,
		Config:    image.Config{Width: 10, Height: 10},
	}
	var b bytes.Buffer
	require.NoError(t, gif.EncodeAll(&b, g))
	return b.Bytes()
}

// TestAnimated tests decoding an animated GIF, and its frames, as drawn
// on those before them, as their disposal says, played as many times as
// it says.
func TestAnimated(t *testing.T) {
	a := DecodeAnimated(testGIF(t, -1))
	require.NotNil(t, a)
	assert.Equal(t, 3, a.NumFrames())
	assert.Equal(t, image.Rect(0, 0, 10, 10), a.Bounds())
	red, green, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}
	assert.Equal(t, red, a.RGBAAt(2, 2), "the image is its first frame")

	p := a.NewPlayer()
	assert.Equal(t, 0, p.Index)
	assert.Equal(t, 100*time.Millisecond, p.Delay(), "0 is 100ms")
	require.True(t, p.Next())
	assert.Equal(t, 200*time.Millisecond, p.Delay())
	assert.Equal(t, green, p.Frame.RGBAAt(2, 2))
	assert.Equal(t, red, p.Frame.RGBAAt(7, 7), "on the frame before it")
	require.True(t, p.Next())
	assert.Equal(t, color.RGBA{}, p.Frame.RGBAAt(2, 2), "disposed to the background")
	assert.Equal(t, blue, p.Frame.RGBAAt(7, 7))
	assert.Equal(t, red, p.Frame.RGBAAt(7, 2))
	assert.Equal(t, 2, p.Count)
	assert.False(t, p.Next(), "played once")
	assert.True(t, p.Ended)
	assert.Equal(t, 2, p.Index, "at its last frame")

	p = DecodeAnimated(testGIF(t, 1)).NewPlayer()
	n := 0
	for p.Next() {
		n++
	}
	assert.Equal(t, 5, n, "played twice")

	p = DecodeAnimated(testGIF(t, 0)).NewPlayer()
	for range 99 { // (33 times)
		require.True(t, p.Next(), "forever")
	}
	assert.Equal(t, red, p.Frame.RGBAAt(2, 2), "again from its start")
}

// TestNotAnimated tests that a GIF of one frame, and another format, are
// not animated images.
func TestNotAnimated(t *testing.T) {
	m := image.NewPaletted(image.Rect(0, 0, 4, 4), palette.Plan9)
	var b bytes.Buffer
	require.NoError(t, gif.Encode(&b, m, nil))
	assert.Nil(t, DecodeAnimated(b.Bytes()))
	b.Reset()
	require.NoError(t, png.Encode(&b, m))
	assert.Nil(t, DecodeAnimated(b.Bytes()))
	assert.Nil(t, DecodeAnimated([]byte("GIF89a")), "broken")
}

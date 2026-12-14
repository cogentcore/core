// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testAnimated returns an animated image of 100x100 pixels, of two
// frames, red and blue, which plays forever.
func testAnimated(t *testing.T) *imagex.Animated {
	pal := color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}}
	g := &gif.GIF{Delay: []int{2, 2}, Config: image.Config{Width: 100, Height: 100}}
	for i := range 2 {
		m := image.NewPaletted(image.Rect(0, 0, 100, 100), pal)
		for j := range m.Pix {
			m.Pix[j] = uint8(i)
		}
		g.Image = append(g.Image, m)
	}
	var b bytes.Buffer
	require.NoError(t, gif.EncodeAll(&b, g))
	a := imagex.DecodeAnimated(b.Bytes())
	require.NotNil(t, a)
	return a
}

// TestImageOpenAnimated tests that an animated GIF file opened by an
// image is an animated image.
func TestImageOpenAnimated(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, gif.EncodeAll(&b, testAnimated(t).GIF))
	fn := filepath.Join(t.TempDir(), "anim.gif")
	require.NoError(t, os.WriteFile(fn, b.Bytes(), 0666))
	im := NewImage(NewBody())
	require.NoError(t, im.Open(Filename(fn)))
	require.IsType(t, &imagex.Animated{}, im.Image)
	assert.Equal(t, 2, im.Image.(*imagex.Animated).NumFrames())
	require.NoError(t, im.OpenFS(os.DirFS(filepath.Dir(fn)), "anim.gif"))
	assert.IsType(t, &imagex.Animated{}, im.Image)
}

// TestImageAnimated tests that an animated image does not play until its
// play wedge is clicked, which plays it, and pauses it when clicked again,
// and that the clicks outside of its wedge go to the widget that it is in,
// as a link.
func TestImageAnimated(t *testing.T) {
	b := NewBody()
	link := NewFrame(b)
	linkClicks := 0
	link.Styler(func(s *styles.Style) { s.SetAbilities(true, abilities.Clickable) })
	im := NewImage(link).SetImage(testAnimated(t))
	im.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(100)) })
	im.OnClick(func(e events.Event) { // as htmlcore does in a link
		if e.IsHandled() {
			return
		}
		linkClicks++
	})
	click := func(pt image.Point) {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		src.MouseButton(events.MouseUp, events.Left, pt, 0)
		time.Sleep(100 * time.Millisecond)
	}
	var center image.Point
	RenderImage(b, func() {
		b.AsyncLock()
		assert.False(t, im.IsPlaying(), "not by itself")
		require.Greater(t, im.wedge.Z, float32(0), "a play wedge")
		center = image.Pt(int(im.wedge.X), int(im.wedge.Y))
		b.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		assert.Nil(t, im.player, "still not playing")
		b.AsyncUnlock()

		click(center)
		b.AsyncLock()
		assert.True(t, im.IsPlaying(), "playing once clicked")
		assert.Zero(t, linkClicks)
		b.AsyncUnlock()
		require.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return im.player.Count >= 2
		}, 5*time.Second, 10*time.Millisecond, "frames shown")

		click(center)
		b.AsyncLock()
		assert.False(t, im.IsPlaying(), "paused")
		n := im.player.Count
		b.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		assert.Equal(t, n, im.player.Count, "no more frames")
		b.AsyncUnlock()

		click(im.Geom.ContentBBox.Min.Add(image.Pt(3, 3)))
		b.AsyncLock()
		assert.Equal(t, 1, linkClicks, "outside of the wedge")
		assert.False(t, im.IsPlaying())
		b.AsyncUnlock()
	})
}

// Copyright (c) 2023, Cogent Core. All rights reserved.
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
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

var testImagePath = Filename(filepath.Join("..", "docs", "image.png"))

func TestImage(t *testing.T) {
	b := NewBody()
	img := NewImage(b)
	assert.NoError(t, img.Open(testImagePath))
	AssertRender(t, b, "image/basic")
}

func TestImageSize(t *testing.T) {
	b := NewBody()
	img := NewImage(b)
	assert.NoError(t, img.Open(testImagePath))
	img.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(256))
	})
	AssertRender(t, b, "image/size")
}

func TestImageDirect(t *testing.T) {
	b := NewBody()
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	draw.Draw(img, image.Rect(10, 5, 100, 90), colors.Scheme.Warn.Container, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(20, 20, 60, 50), colors.Scheme.Success.Base, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(60, 70, 80, 100), colors.Scheme.Error.Base, image.Point{}, draw.Src)
	NewImage(b).SetImage(img)
	AssertRender(t, b, "image/direct")
}

func TestImageCropped(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Max.Set(units.Dp(75))
		s.Overflow.Set(styles.OverflowAuto)
	})
	img := NewImage(b)
	assert.NoError(t, img.Open(testImagePath))
	AssertRender(t, b, "image/cropped")
}

func TestImageScrolled(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Max.Set(units.Dp(75))
		s.Overflow.Set(styles.OverflowAuto)
	})
	img := NewImage(b)
	assert.NoError(t, img.Open(testImagePath))
	AssertRender(t, b, "image/scrolled", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		b.SystemEvents().Scroll(image.Pt(10, 10), math32.Vec2(2, 3), 0)
	})
}

// TestImageAspectRatio tests that the box of an image has the aspect ratio
// of its style, if set, instead of that of the image, which fits in it.
func TestImageAspectRatio(t *testing.T) {
	b := NewBody()
	img := NewImage(b)
	img.SetImage(image.NewRGBA(image.Rect(0, 0, 100, 100)))
	img.Styler(func(s *styles.Style) {
		s.Min.X = units.Dot(200)
		s.AspectRatio = 2
	})
	RenderImage(b, func() {}, Locked(b, func() {
		assert.Equal(t, math32.Vec2(200, 100), img.Geom.Size.Actual.Content)
	}))
}

// TestImageContainCentered tests that an image that ObjectFit contain
// makes smaller than its box is centered in it, as in CSS.
func TestImageContainCentered(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Padding.Zero()
	})
	src := image.NewRGBA(image.Rect(0, 0, 100, 50))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dot(100), units.Dot(100))
		s.Max.Set(units.Dot(100), units.Dot(100))
		s.Padding.Zero()
	})
	im := NewImage(fr).SetImage(src)
	im.Styler(func(s *styles.Style) { // filling the frame
		s.Grow.Set(1, 1)
		s.Min.Zero()
		s.ObjectFit = styles.FitContain
	})
	img := RenderImage(b)
	require.NotNil(t, img)
	bb := im.Geom.ContentBBox
	red := func(x, y int) bool {
		c := img.RGBAAt(bb.Min.X+x, bb.Min.Y+y)
		return c.R > 200 && c.G < 50 && c.B < 50
	}
	require.Equal(t, 100, bb.Dy(), "the image fills the frame")
	assert.False(t, red(50, 10), "above the image")
	assert.True(t, red(50, 50), "the middle")
	assert.False(t, red(50, 90), "below the image")
}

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
	skipOnWeb(t, "uses temporary directories of the operating system")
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

func TestIcon(t *testing.T) {
	b := NewBody()
	NewIcon(b).SetIcon(icons.Home)
	AssertRender(t, b, "icon/basic")
}

func TestIconFilled(t *testing.T) {
	b := NewBody()
	NewIcon(b).SetIcon(icons.HomeFill)
	AssertRender(t, b, "icon/filled")
}

func TestCanvas(t *testing.T) {
	b := NewBody()
	NewCanvas(b).SetDraw(func(pc *paint.Painter) {
		pc.Stroke.Color = colors.Uniform(colors.Blue)
		pc.MoveTo(0.15, 0.3)
		pc.LineTo(0.3, 0.15)
		pc.Draw()
		pc.Stroke.Color = nil

		pc.FillBox(math32.Vec2(0.7, 0.3), math32.Vec2(0.2, 0.5), colors.Scheme.Success.Container)
		pc.Fill.Color = colors.Uniform(colors.Orange)
		pc.Circle(0.4, 0.5, 0.15)
		pc.Draw()
	})
	AssertRender(t, b, "canvas/basic")
}

// TestCanvasClear tests that Clear in a canvas only clears the canvas,
// not the other widgets of the scene (#1601).
func TestCanvasClear(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Red)
		s.Min.Set(units.Dp(50))
	})
	cv := NewCanvas(b).SetDraw(func(pc *paint.Painter) {
		pc.Fill.Color = colors.Uniform(colors.Blue)
		pc.Clear()
	})
	img := RenderImage(b)
	cb := cv.Geom.ContentBBox
	fb := fr.Geom.ContentBBox
	assert.Equal(t, colors.Blue, colors.AsRGBA(img.At(cb.Min.X+5, cb.Min.Y+5)), "the canvas")
	assert.Equal(t, colors.Red, colors.AsRGBA(img.At(fb.Min.X+5, fb.Min.Y+5)), "the frame")
}

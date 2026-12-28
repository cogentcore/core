// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package imagex

// The tests are run compiled to JavaScript by core test js in bun, and
// the tests of decoding, cropping and resizing images with the browser
// (crop_js_test.go) in Chrome, which has createImageBitmap.
//
//core:js-test
//core:js-test browser run=^(TestDecodeBrowser|TestCropResizeBrowser)$

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type testObj struct {
	Name    string
	Image   *JSON
	Another string
}

func testImage() *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			im.Set(x, y, color.RGBA{uint8(x * 16), uint8(y * 16), 128, 255})
		}
	}
	return im
}

func TestSave(t *testing.T) {
	im := testImage()
	// this tests Save and Open etc for all formats
	Assert(t, im, "test.png", 1)  // should be exact
	Assert(t, im, "test.jpg", 20) // quite bad
	Assert(t, im, "test.gif", 50) // even worse
	Assert(t, im, "test.tif", 1)
	Assert(t, im, "test.bmp", 1)
	// Assert(t, im, "test.webp") // only for reading, not writing
}

func TestBase64(t *testing.T) {
	im := testImage()
	b, mime := ToBase64(im, PNG)
	assert.Equal(t, "image/png", mime)
	bim, f, err := FromBase64(b)
	assert.NoError(t, err)
	assert.Equal(t, PNG, f)
	bounds, content, _, _, _, _ := ImagesEqual(im, bim, 1)
	assert.True(t, bounds)
	assert.True(t, content)

	b, mime = ToBase64(im, JPEG)
	assert.Equal(t, "image/jpeg", mime)
	bim, f, err = FromBase64(b)
	assert.NoError(t, err)
	assert.Equal(t, JPEG, f)
	bounds, content, _, _, _, _ = ImagesEqual(im, bim, 20)
	assert.True(t, bounds)
	assert.True(t, content)
}

func TestJSON(t *testing.T) {
	im := testImage()
	jsi := &JSON{Image: im}

	b, err := json.Marshal(jsi)
	assert.NoError(t, err)

	nsi := &JSON{}
	err = json.Unmarshal(b, nsi)
	assert.NoError(t, err)

	ri := nsi.Image.(*image.RGBA)

	assert.Equal(t, im, ri)

	bounds, content, _, _, _, _ := ImagesEqual(im, ri, 1)
	assert.True(t, bounds)
	assert.True(t, content)

	jo := &testObj{Name: "testy", Another: "guy"}
	jo.Image = NewJSON(im)

	b, err = json.Marshal(jo)
	assert.NoError(t, err)

	no := &testObj{}
	err = json.Unmarshal(b, no)
	assert.NoError(t, err)

	assert.Equal(t, jo, no)
	bounds, content, _, _, _, _ = ImagesEqual(jo.Image.Image, no.Image.Image, 1)
	assert.True(t, bounds)
	assert.True(t, content)
}

// TestReadOtherFormat tests reading an image of a format registered by
// another package, as HEIC: it was an error, so that it was not shown.
func TestReadOtherFormat(t *testing.T) {
	image.RegisterFormat("testother", "TESTOTHER", func(r io.Reader) (image.Image, error) {
		return image.NewRGBA(image.Rect(0, 0, 3, 2)), nil
	}, func(r io.Reader) (image.Config, error) {
		return image.Config{Width: 3, Height: 2}, nil
	})
	im, f, err := Read(strings.NewReader("TESTOTHER"))
	assert.NoError(t, err)
	assert.Equal(t, None, f)
	assert.Equal(t, image.Pt(3, 2), im.Bounds().Size())
}

// TestDifferentPixels tests that the shift of a shape by up to the distance
// does not count, and that a larger one, a different color, and a missing
// shape do, in either order of the images.
func TestDifferentPixels(t *testing.T) {
	box := func(x int, c color.Color) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 40, 40))
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(x, 10, x+10, 20), image.NewUniform(c), image.Point{}, draw.Src)
		return img
	}
	ref, none := box(10, color.Black), box(10, color.White)
	assert.Zero(t, DifferentPixels(ref, ref, 0, 0))
	assert.Zero(t, DifferentPixels(ref, box(12, color.Black), 2, 10), "shifted within the distance")
	assert.Equal(t, 32, DifferentPixels(ref, box(13, color.Black), 2, 10), "the last column of each box, and the inside of the first one next to it")
	assert.Zero(t, DifferentPixels(ref, box(10, color.Gray{8}), 2, 10), "within the tolerance")
	assert.Equal(t, 100, DifferentPixels(ref, box(10, color.Gray{100}), 2, 10), "another color")
	assert.Equal(t, 100, DifferentPixels(ref, none, 2, 10), "missing")
	assert.Equal(t, 100, DifferentPixels(none, ref, 2, 10), "added")
}

// TestDifferentBlocks tests that a small difference in the color of an area
// counts, which [DifferentPixels] with a larger tolerance ignores, and that
// one within the tolerance, or of a thin line, does not.
func TestDifferentBlocks(t *testing.T) {
	fill := func(r image.Rectangle, c color.Color) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 40, 40))
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
		return img
	}
	ref, area := fill(image.Rectangle{}, color.White), image.Rect(0, 0, 40, 20)
	shadow := fill(area, color.Gray{235})
	assert.Zero(t, DifferentPixels(ref, shadow, 3, 40))
	assert.Equal(t, 8, DifferentBlocks(ref, shadow, 16, 8), "two rows of four blocks")
	assert.Zero(t, DifferentBlocks(ref, fill(area, color.Gray{250}), 16, 8), "within the tolerance")
	assert.Zero(t, DifferentBlocks(ref, fill(image.Rect(0, 10, 40, 11), color.Gray{150}), 16, 8), "a thin line")
}

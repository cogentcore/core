// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package heic

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"cogentcore.org/core/base/imagex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDecode decodes a HEIC image made by sips with image.Decode.
func TestDecode(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs sips to make the HEIC image")
	}
	dir := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			src.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 5), 128, 255})
		}
	}
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, src))
	in, out := filepath.Join(dir, "a.png"), filepath.Join(dir, "a.heic")
	require.NoError(t, os.WriteFile(in, b.Bytes(), 0666))
	o, err := exec.Command("sips", "-s", "format", "heic", in, "--out", out).CombinedOutput()
	require.NoError(t, err, string(o))
	data, err := os.ReadFile(out)
	require.NoError(t, err)

	im, format, err := image.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, "heic", format)
	assert.Equal(t, image.Pt(64, 48), im.Bounds().Size())
	r, g, _, _ := im.At(60, 40).RGBA()
	assert.InDelta(t, 240, r>>8, 20)
	assert.InDelta(t, 200, g>>8, 20)

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, "heic", format)
	assert.Equal(t, 64, cfg.Width)

	sz, err := Size(out)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(64, 48), sz)
	im, err = Open(out, 0)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(64, 48), im.Bounds().Size())
	im, err = Open(out, 32)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(32, 24), im.Bounds().Size(), "scaled down")
	assert.True(t, IsFile("a.HEIC"))
	assert.False(t, IsFile("a.jpg"))
}

// TestColorProfile reads a HEIC image in Display P3, as of the photos of
// phones, whose colors are converted to sRGB once.
func TestColorProfile(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs sips to make the HEIC image")
	}
	dir := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 64, 48))
	draw.Draw(src, src.Rect, image.NewUniform(color.RGBA{40, 180, 60, 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, src))
	in, out := filepath.Join(dir, "a.png"), filepath.Join(dir, "a.heic")
	require.NoError(t, os.WriteFile(in, b.Bytes(), 0666))
	o, err := exec.Command("sips", "-m", "/System/Library/ColorSync/Profiles/Display P3.icc", "-s", "format", "heic", in, "--out", out).CombinedOutput()
	require.NoError(t, err, string(o))
	read, _, err := imagex.Open(out)
	require.NoError(t, err)
	opened, err := Open(out, 0)
	require.NoError(t, err)
	for _, im := range []image.Image{read, opened} {
		r, g, b, _ := im.At(30, 20).RGBA()
		assert.InDelta(t, 40, r>>8, 6)
		assert.InDelta(t, 180, g>>8, 6)
		assert.InDelta(t, 60, b>>8, 6)
	}
}

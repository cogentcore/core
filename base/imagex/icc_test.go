// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package imagex

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// p3Colorants are the red, green and blue of Display P3, in columns.
var p3Colorants = [3][3]float64{
	{0.515102, 0.291965, 0.157153},
	{0.241182, 0.692236, 0.0665819},
	{-0.00104941, 0.0418818, 0.784378},
}

// srgbCurve is the curve of sRGB in a profile, and gammaCurve a gamma of 2.
var (
	srgbCurve  = fixedTag("para\x00\x00\x00\x00\x00\x03\x00\x00", 2.4, 1/1.055, 0.055/1.055, 1/12.92, 0.04045)
	gammaCurve = []byte("curv\x00\x00\x00\x00\x00\x00\x00\x01\x02\x00\x00\x00")
)

// fixedTag returns the data of a tag of a profile: the given header, and
// then the given fixed point numbers.
func fixedTag(header string, vals ...float64) []byte {
	b := []byte(header)
	for _, v := range vals {
		b = binary.BigEndian.AppendUint32(b, uint32(int32(v*65536)))
	}
	return b
}

// testProfile returns an ICC profile of the given colorants and curve.
func testProfile(colorants [3][3]float64, curve []byte) []byte {
	p := make([]byte, 128)
	copy(p[16:], "RGB XYZ ")
	copy(p[36:], "acsp")
	p = binary.BigEndian.AppendUint32(p, 6)
	off := len(p) + 6*12
	var data []byte
	add := func(name string, tag []byte) {
		p = append(p, name...)
		p = binary.BigEndian.AppendUint32(p, uint32(off+len(data)))
		p = binary.BigEndian.AppendUint32(p, uint32(len(tag)))
		data = append(data, tag...)
	}
	for i, c := range []string{"r", "g", "b"} {
		add(c+"XYZ", fixedTag("XYZ \x00\x00\x00\x00", colorants[0][i], colorants[1][i], colorants[2][i]))
		add(c+"TRC", curve)
	}
	return append(p, data...)
}

// pngWithProfile returns the given image as a PNG with the given profile.
func pngWithProfile(t *testing.T, im image.Image, p []byte) []byte {
	var b, z bytes.Buffer
	require.NoError(t, png.Encode(&b, im))
	zw := zlib.NewWriter(&z)
	zw.Write(p)
	zw.Close()
	chunk := append([]byte("iCCPtest\x00\x00"), z.Bytes()...)
	out := bytes.Clone(b.Bytes()[:33]) // after the signature and the IHDR
	out = binary.BigEndian.AppendUint32(out, uint32(len(chunk)-4))
	out = append(out, chunk...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
	return append(out, b.Bytes()[33:]...)
}

// jpegWithProfile returns the given image as a JPEG with the given
// profile, in two segments.
func jpegWithProfile(t *testing.T, im image.Image, p []byte) []byte {
	var b bytes.Buffer
	require.NoError(t, jpeg.Encode(&b, im, &jpeg.Options{Quality: 100}))
	out := bytes.Clone(b.Bytes()[:2])
	for i, part := range [][]byte{p[:200], p[200:]} {
		out = append(out, 0xFF, 0xE2)
		out = binary.BigEndian.AppendUint16(out, uint16(2+14+len(part)))
		out = append(out, "ICC_PROFILE\x00"...)
		out = append(out, uint8(i+1), 2)
		out = append(out, part...)
	}
	return append(out, b.Bytes()[2:]...)
}

func testFill(im interface {
	image.Image
	Set(x, y int, c color.Color)
}, c color.Color) image.Image {
	for y := range im.Bounds().Dy() {
		for x := range im.Bounds().Dx() {
			im.Set(x, y, c)
		}
	}
	return im
}

func TestToSRGB(t *testing.T) {
	bounds := image.Rect(0, 0, 16, 200) // (converted in parallel)
	p3 := testProfile(p3Colorants, srgbCurve)

	// sRGB (0, 192, 0) in Display P3, as sips converts it
	green := color.NRGBA{86, 189, 55, 255}
	trans := color.NRGBA{86, 189, 55, 128}
	pal := image.NewPaletted(bounds, color.Palette{color.Black, green, trans})
	images := map[string]image.Image{
		"rgba":     testFill(image.NewRGBA(bounds), green),
		"nrgba":    testFill(image.NewNRGBA(bounds), trans),
		"nrgba64":  testFill(image.NewNRGBA64(bounds), trans),
		"paletted": testFill(pal, trans),
	}
	for name, im := range images {
		got, f, err := Read(bytes.NewReader(pngWithProfile(t, im, p3)))
		require.NoError(t, err, name)
		assert.Equal(t, PNG, f)
		for _, y := range []int{0, 101, 199} {
			c := color.NRGBAModel.Convert(got.At(9, y)).(color.NRGBA)
			assert.InDelta(t, 0, c.R, 2, name)
			assert.InDelta(t, 192, c.G, 2, name)
			assert.InDelta(t, 0, c.B, 2, name)
			assert.Equal(t, color.NRGBAModel.Convert(im.At(9, y)).(color.NRGBA).A, c.A, name)
		}
	}
	got, _, err := Read(bytes.NewReader(jpegWithProfile(t, images["rgba"], p3)))
	require.NoError(t, err)
	c := color.NRGBAModel.Convert(got.At(9, 100)).(color.NRGBA)
	assert.InDelta(t, 192, c.G, 3, "jpeg")
	assert.InDelta(t, 0, c.B, 6, "jpeg")

	// white, gray and black have the same primary colors
	tr := newICCTransform(p3)
	for _, v := range []float64{0, 0.5, 1} {
		for _, x := range tr.rgb([3]float64{v, v, v}) {
			assert.InDelta(t, v, x, 0.002)
		}
	}

	// a gamma of 2: 0.5 is 0.25 in linear values
	tr = newICCTransform(testProfile(srgbColorants, gammaCurve))
	require.NotNil(t, tr)
	assert.False(t, tr.isSRGB())
	assert.InDelta(t, srgbGamma(0.25), tr.rgb([3]float64{0.5, 0.5, 0.5})[1], 0.001)
}

func TestToSRGBUnchanged(t *testing.T) {
	im := testFill(image.NewNRGBA(image.Rect(0, 0, 4, 4)), color.NRGBA{86, 189, 55, 255})
	srgb := testProfile(srgbColorants, srgbCurve)
	assert.True(t, newICCTransform(srgb).isSRGB())
	p3 := testProfile(p3Colorants, srgbCurve)
	cmyk := bytes.Clone(p3)
	copy(cmyk[16:], "CMYK")
	for name, p := range map[string][]byte{"srgb": srgb, "cmyk": cmyk, "empty": {}, "cut": p3[:len(p3)-30]} {
		got, _, err := Read(bytes.NewReader(pngWithProfile(t, im, p)))
		require.NoError(t, err, name)
		assert.Equal(t, color.NRGBA{86, 189, 55, 255}, color.NRGBAModel.Convert(got.At(1, 1)), name)
	}
	gray := testFill(image.NewGray(image.Rect(0, 0, 4, 4)), color.Gray{100})
	assert.Equal(t, gray, ToSRGB(gray, pngWithProfile(t, gray, p3)))
}

// TestProfiles tests finding the profile in each kind of file, and that
// data that is cut short at any point does not panic.
func TestProfiles(t *testing.T) {
	p := testProfile(p3Colorants, srgbCurve)
	im := testFill(image.NewRGBA(image.Rect(0, 0, 4, 4)), color.White)
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0A\x00\x00\x00"), make([]byte, 10)...)
	webp = append(webp, "ICCP"...)
	webp = binary.LittleEndian.AppendUint32(webp, uint32(len(p)))
	webp = append(webp, p...)
	tiff := []byte("II*\x00\x08\x00\x00\x00\x01\x00\x73\x87\x07\x00")
	tiff = binary.LittleEndian.AppendUint32(tiff, uint32(len(p)))
	tiff = binary.LittleEndian.AppendUint32(tiff, 22)
	tiff = append(tiff, p...)
	heic := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")
	heic = binary.BigEndian.AppendUint32(heic, uint32(len(p)+12))
	heic = append(append(heic, "colrprof"...), p...)
	files := map[string][]byte{
		"png": pngWithProfile(t, im, p), "jpeg": jpegWithProfile(t, im, p),
		"webp": webp, "tiff": tiff, "heic": heic,
	}
	for name, b := range files {
		assert.Equal(t, [][]byte{p}, profiles(b), name)
		for n := range b {
			ToSRGB(im, b[:n])
		}
	}
	for n := range p {
		newICCTransform(p[:n])
	}
}

func BenchmarkToSRGB(b *testing.B) {
	tr := newICCTransform(testProfile(p3Colorants, srgbCurve))
	im := image.NewYCbCr(image.Rect(0, 0, 4032, 3024), image.YCbCrSubsampleRatio420)
	for b.Loop() {
		tr.convert(im)
	}
}

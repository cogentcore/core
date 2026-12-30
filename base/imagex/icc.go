// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package imagex

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"runtime"
	"sync"
)

// maxProfileSize is the largest size of an ICC profile that is read, in
// bytes: those of RGB images are much smaller.
const maxProfileSize = 4 << 20

// ToSRGB returns the given image, decoded from the given data (as of a PNG,
// JPEG, WebP, TIFF or HEIC file), with its colors converted to sRGB from
// those of the ICC color profile in the data, such as Display P3 for the
// photos of phones, as browsers and image viewers show them. Colors that
// sRGB does not have are clipped. The pixels of the given image can be
// changed. The image is returned as it is if it has no profile, or one that
// is that of sRGB, not of RGB colors, or not of the usual kind, made of the
// primary colors and a curve for each.
//
// [Read] and [Open] do this already.
func ToSRGB(im image.Image, data []byte) image.Image {
	var tr *iccTransform
	for _, p := range profiles(data) {
		if tr = newICCTransform(p); tr != nil {
			break
		}
	}
	if tr == nil || tr.isSRGB() {
		return im
	}
	return tr.convert(im)
}

// profiles returns the ICC profiles in the given data of an image file. Only
// a HEIC file can have more than one, for its other images.
func profiles(b []byte) [][]byte {
	var p []byte
	switch {
	case bytes.HasPrefix(b, []byte("\xFF\xD8")):
		p = jpegProfile(b)
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		p = pngProfile(b)
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		p = webpProfile(b)
	case bytes.HasPrefix(b, []byte("II*\x00")) || bytes.HasPrefix(b, []byte("MM\x00*")):
		p = tiffProfile(b)
	case len(b) > 12 && string(b[4:8]) == "ftyp":
		return heicProfiles(b)
	}
	if p == nil {
		return nil
	}
	return [][]byte{p}
}

// jpegProfile returns the ICC profile of the given JPEG data, which is in
// one or more APP2 segments, or nil.
func jpegProfile(b []byte) []byte {
	header := []byte("ICC_PROFILE\x00")
	parts := map[int][]byte{}
	i := 2
	for i+4 <= len(b) && b[i] == 0xFF {
		marker := b[i+1]
		if marker == 0xFF { // padding
			i++
			continue
		}
		if marker >= 0xD0 && marker <= 0xD8 || marker == 0x01 { // without data
			i += 2
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan, end: no more metadata
			break
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		end := i + 2 + n
		if n < 2 || end > len(b) {
			break
		}
		if seg := b[i+4 : end]; marker == 0xE2 && len(seg) > 14 && bytes.HasPrefix(seg, header) {
			parts[int(seg[12])] = seg[14:] // after its number, from 1, and their count
		}
		i = end
	}
	var p []byte
	for k := 1; parts[k] != nil; k++ {
		p = append(p, parts[k]...)
	}
	return p
}

// pngProfile returns the ICC profile of the given PNG data, or nil.
func pngProfile(b []byte) []byte {
	i := 8
	for i+12 <= len(b) {
		n := int(binary.BigEndian.Uint32(b[i:]))
		if n > len(b)-i-12 {
			return nil
		}
		data := b[i+8 : i+8+n]
		switch string(b[i+4 : i+8]) {
		case "iCCP": // a name, the compression method (0), and the compressed profile
			_, z, ok := bytes.Cut(data, []byte{0})
			if !ok || len(z) < 1 || z[0] != 0 {
				return nil
			}
			zr, err := zlib.NewReader(bytes.NewReader(z[1:]))
			if err != nil {
				return nil
			}
			defer zr.Close()
			p, err := io.ReadAll(io.LimitReader(zr, maxProfileSize))
			if err != nil {
				return nil
			}
			return p
		case "IDAT", "IEND": // it is before the pixels
			return nil
		}
		i += 12 + n
	}
	return nil
}

// webpProfile returns the ICC profile of the given WebP data, or nil.
func webpProfile(b []byte) []byte {
	i := 12
	for i+8 <= len(b) {
		n := int(binary.LittleEndian.Uint32(b[i+4:]))
		if n > len(b)-i-8 {
			return nil
		}
		switch string(b[i : i+4]) {
		case "ICCP":
			return b[i+8 : i+8+n]
		case "VP8 ", "VP8L": // it is before the pixels
			return nil
		}
		i += 8 + n + n%2
	}
	return nil
}

// tiffProfile returns the ICC profile of the first image of the given TIFF
// data, or nil.
func tiffProfile(b []byte) []byte {
	if len(b) < 8 {
		return nil
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if b[0] == 'M' {
		bo = binary.BigEndian
	}
	off := int(bo.Uint32(b[4:]))
	if off < 8 || off+2 > len(b) {
		return nil
	}
	for k := range int(bo.Uint16(b[off:])) {
		e := off + 2 + 12*k
		if e+12 > len(b) {
			return nil
		}
		if bo.Uint16(b[e:]) == 34675 { // InterColorProfile, of bytes
			n, p := int(bo.Uint32(b[e+4:])), int(bo.Uint32(b[e+8:]))
			if p > len(b) || n > len(b)-p {
				return nil
			}
			return b[p : p+n]
		}
	}
	return nil
}

// heicProfiles returns the ICC profiles of the given HEIC data, which are
// properties of its images, found by searching for them.
func heicProfiles(b []byte) [][]byte {
	var ps [][]byte
	name := []byte("colrprof")
	for i := 0; ; {
		j := bytes.Index(b[i:], name)
		if j < 0 {
			return ps
		}
		i += j
		if i >= 4 { // the size of the box is before its name
			n := int(binary.BigEndian.Uint32(b[i-4:]))
			if n > 12 && n <= len(b)-i+4 {
				ps = append(ps, b[i+8:i-4+n])
			}
		}
		i += len(name)
	}
}

// iccTransform converts the colors of an ICC profile to sRGB.
type iccTransform struct {

	// curves are the curves of the red, green and blue components, from
	// their values to linear ones, all from 0 to 1.
	curves [3]func(x float64) float64

	// matrix converts the linear components to the linear ones of sRGB,
	// by row.
	matrix [3][3]float64
}

// srgbColorants are the red, green and blue of sRGB in the color space of
// profiles, CIE XYZ for the white of D50, in columns.
var srgbColorants = [3][3]float64{
	{0.4360747, 0.3850649, 0.1430804},
	{0.2225045, 0.7168786, 0.0606169},
	{0.0139322, 0.0971045, 0.7141733},
}

// newICCTransform returns the transform for the given profile, or nil if
// it is not of RGB colors made of the primary colors and their curves, or
// not valid.
func newICCTransform(p []byte) *iccTransform {
	if len(p) < 132 || string(p[16:20]) != "RGB " || string(p[20:24]) != "XYZ " || string(p[36:40]) != "acsp" {
		return nil
	}
	tag := func(name string) []byte {
		for k := range int(min(binary.BigEndian.Uint32(p[128:]), 1000)) {
			e := 132 + 12*k
			if e+12 > len(p) {
				return nil
			}
			if string(p[e:e+4]) == name {
				off, n := int(binary.BigEndian.Uint32(p[e+4:])), int(binary.BigEndian.Uint32(p[e+8:]))
				if off > len(p) || n > len(p)-off {
					return nil
				}
				return p[off : off+n]
			}
		}
		return nil
	}
	tr := &iccTransform{}
	var colorants [3][3]float64
	for i, c := range []string{"r", "g", "b"} {
		xyz := tag(c + "XYZ")
		if len(xyz) < 20 || string(xyz[:4]) != "XYZ " {
			return nil
		}
		for j := range 3 {
			colorants[j][i] = s15Fixed16(xyz[8+4*j:])
		}
		tr.curves[i] = iccCurve(tag(c + "TRC"))
		if tr.curves[i] == nil {
			return nil
		}
	}
	inv := invert(srgbColorants)
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				tr.matrix[i][j] += inv[i][k] * colorants[k][j]
			}
		}
	}
	return tr
}

// s15Fixed16 returns the fixed point number at the start of the given bytes.
func s15Fixed16(b []byte) float64 {
	return float64(int32(binary.BigEndian.Uint32(b))) / 65536
}

// invert returns the inverse of the given matrix, which must have one.
func invert(m [3][3]float64) [3][3]float64 {
	var r [3][3]float64
	det := 0.0
	for i := range 3 {
		for j := range 3 { // the cofactors, transposed
			a, b := (j+1)%3, (j+2)%3
			c, d := (i+1)%3, (i+2)%3
			r[i][j] = m[a][c]*m[b][d] - m[a][d]*m[b][c]
		}
		det += m[0][i] * r[i][0]
	}
	for i := range 3 {
		for j := range 3 {
			r[i][j] /= det
		}
	}
	return r
}

// iccCurve returns the function of the given curve of an ICC profile, or
// nil if it is not valid.
func iccCurve(b []byte) func(x float64) float64 {
	if len(b) < 12 {
		return nil
	}
	switch string(b[:4]) {
	case "curv": // a table, or a gamma, or nothing for a linear one
		n := int(binary.BigEndian.Uint32(b[8:]))
		if n > (len(b)-12)/2 {
			return nil
		}
		at := func(i int) float64 { return float64(binary.BigEndian.Uint16(b[12+2*i:])) }
		switch n {
		case 0:
			return func(x float64) float64 { return x }
		case 1:
			g := at(0) / 256
			return func(x float64) float64 { return math.Pow(x, g) }
		}
		return func(x float64) float64 {
			x *= float64(n - 1)
			i := min(int(x), n-2)
			f := x - float64(i)
			return (at(i)*(1-f) + at(i+1)*f) / 65535
		}
	case "para": // a function with its parameters
		kind := int(binary.BigEndian.Uint16(b[8:]))
		counts := []int{1, 3, 4, 5, 7}
		if kind >= len(counts) || len(b) < 12+4*counts[kind] {
			return nil
		}
		var v [7]float64
		for i := range counts[kind] {
			v[i] = s15Fixed16(b[12+4*i:])
		}
		// y = (ax + b)^g + e for x >= d, and cx + f below it
		g, a, bb, c, d, e, f := v[0], v[1], v[2], v[3], v[4], v[5], v[6]
		switch kind {
		case 0:
			a, bb, c, d = 1, 0, 0, 0
		case 1, 2: // (the last parameter of 2 is added to both parts)
			e, f = c, c
			c = 0
			if a == 0 {
				return nil
			}
			d = -bb / a
		}
		return func(x float64) float64 {
			if x >= d {
				return math.Pow(max(0, a*x+bb), g) + e
			}
			return c*x + f
		}
	}
	return nil
}

// srgbGamma returns the sRGB component of the given linear value, from 0
// to 1.
func srgbGamma(x float64) float64 {
	if x <= 0.0031308 {
		return x * 12.92
	}
	return 1.055*math.Pow(x, 1/2.4) - 0.055
}

// rgb returns the sRGB components of the given ones, from 0 to 1.
func (tr *iccTransform) rgb(in [3]float64) [3]float64 {
	var lin, out [3]float64
	for i, x := range in {
		lin[i] = tr.curves[i](x)
	}
	for i, m := range tr.matrix {
		out[i] = srgbGamma(max(0, min(1, m[0]*lin[0]+m[1]*lin[1]+m[2]*lin[2])))
	}
	return out
}

// isSRGB returns whether the colors are those of sRGB, within the rounding
// of 8 bit components, so that they do not need to be converted.
func (tr *iccTransform) isSRGB() bool {
	const n = 4
	for i := range (n + 1) * (n + 1) * (n + 1) {
		in := [3]float64{float64(i%(n+1)) / n, float64(i/(n+1)%(n+1)) / n, float64(i/(n+1)/(n+1)) / n}
		for k, x := range tr.rgb(in) {
			if !(math.Abs(x-in[k]) < 1.5/255) { // (or NaN)
				return false
			}
		}
	}
	return true
}

// gammaSteps is the number of steps of the linear values in [gammaTable].
const gammaSteps = 1 << 14

// gammaTable has the 8 bit sRGB components of the linear values.
var gammaTable = sync.OnceValue(func() *[gammaSteps + 1]uint8 {
	t := &[gammaSteps + 1]uint8{}
	for i := range t {
		t[i] = uint8(math.Round(255 * srgbGamma(float64(i)/gammaSteps)))
	}
	return t
})

// convert returns the given image with its colors converted, changing its
// pixels if it can.
func (tr *iccTransform) convert(im image.Image) image.Image {
	b := im.Bounds()
	switch x := im.(type) {
	case *image.Paletted:
		for i, c := range x.Palette {
			x.Palette[i] = tr.color(c)
		}
		return x
	case *image.NRGBA64, *image.RGBA64:
		dst := image.NewNRGBA64(b)
		parallelRows(b, func(y int) {
			for px := b.Min.X; px < b.Max.X; px++ {
				dst.SetNRGBA64(px, y, tr.color(im.At(px, y)))
			}
		})
		return dst
	case *image.NRGBA:
		tr.convertPixels(x.Pix, x.Stride, b)
		return x
	case *image.RGBA:
		if x.Opaque() {
			tr.convertPixels(x.Pix, x.Stride, b)
			return x
		}
		dst := image.NewNRGBA(b)
		draw.Draw(dst, b, im, b.Min, draw.Src)
		tr.convertPixels(dst.Pix, dst.Stride, b)
		return dst
	case *image.YCbCr:
		dst := image.NewRGBA(b)
		draw.Draw(dst, b, im, b.Min, draw.Src)
		tr.convertPixels(dst.Pix, dst.Stride, b)
		return dst
	case *image.NYCbCrA:
		dst := image.NewNRGBA(b)
		draw.Draw(dst, b, im, b.Min, draw.Src)
		tr.convertPixels(dst.Pix, dst.Stride, b)
		return dst
	}
	return im // not of RGB colors, such as gray and CMYK
}

// color returns the given color converted.
func (tr *iccTransform) color(c color.Color) color.NRGBA64 {
	n := color.NRGBA64Model.Convert(c).(color.NRGBA64)
	out := tr.rgb([3]float64{float64(n.R) / 65535, float64(n.G) / 65535, float64(n.B) / 65535})
	c16 := func(x float64) uint16 { return uint16(math.Round(65535 * x)) }
	return color.NRGBA64{c16(out[0]), c16(out[1]), c16(out[2]), n.A}
}

// convertPixels converts the given pixels, of 4 bytes with an alpha that the
// others are not multiplied by, of an image of the given bounds.
func (tr *iccTransform) convertPixels(pix []uint8, stride int, b image.Rectangle) {
	// the linear values, multiplied by each column of the matrix
	var table [3][256][3]float32
	for c := range 3 {
		for v := range 256 {
			lin := tr.curves[c](float64(v) / 255)
			for i := range 3 {
				table[c][v][i] = float32(gammaSteps * tr.matrix[i][c] * lin)
			}
		}
	}
	gamma := gammaTable()
	parallelRows(b, func(y int) {
		start := (y - b.Min.Y) * stride
		row := pix[start : start+4*b.Dx()]
		for i := 0; i+4 <= len(row); i += 4 {
			px := row[i : i+4 : i+4]
			r, g, bl := &table[0][px[0]], &table[1][px[1]], &table[2][px[2]]
			for k := range 3 {
				px[k] = gamma[int(max(0, min(gammaSteps, r[k]+g[k]+bl[k]+0.5)))]
			}
		}
	})
}

// parallelRows calls the given function for each row of the given bounds,
// in parallel.
func parallelRows(b image.Rectangle, fun func(y int)) {
	n := min(runtime.GOMAXPROCS(0), max(1, b.Dy()/64))
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			for y := b.Min.Y + i*b.Dy()/n; y < b.Min.Y+(i+1)*b.Dy()/n; y++ {
				fun(y)
			}
		})
	}
	wg.Wait()
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"

	"cogentcore.org/core/base/imagex/jpeg2000"
)

// decodeJPEG decodes JPEG data in the given color space, inverting its
// components for a Decode of [1 0 ...].
func decodeJPEG(data []byte, cs colorSpace, decode []float64) *image.NRGBA {
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	// the samples of other color spaces, such as the ink tints of a
	// Separation, are converted by the color space, not shown as gray
	// or RGB colors
	switch cs.(type) {
	case nil, deviceGray, deviceRGB, deviceCMYK:
	default:
		if samples := jpegSamples(src, cs.ncomp()); samples != nil {
			b := src.Bounds()
			return samplesImage(samples, b.Dx(), b.Dy(), 8, cs, decode)
		}
	}
	invert := len(decode) >= 2 && decode[0] > decode[1]
	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	switch s := src.(type) {
	case *image.CMYK:
		for y := range b.Dy() {
			for x := range b.Dx() {
				c := s.CMYKAt(b.Min.X+x, b.Min.Y+y)
				if invert {
					c.C, c.M, c.Y, c.K = 255-c.C, 255-c.M, 255-c.Y, 255-c.K
				}
				cmyk := []float64{float64(c.C) / 255, float64(c.M) / 255, float64(c.Y) / 255, float64(c.K) / 255}
				img.SetNRGBA(x, y, nrgba(deviceCMYK{}.rgba(cmyk)))
			}
		}
	default:
		for y := range b.Dy() {
			for x := range b.Dx() {
				rr, gg, bb, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				c := color.NRGBA{uint8(rr >> 8), uint8(gg >> 8), uint8(bb >> 8), 255}
				if invert {
					c.R, c.G, c.B = 255-c.R, 255-c.G, 255-c.B
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

// jpegSamples returns the 8 bit samples of a decoded JPEG image with the
// given number of components, or nil if it has another number of them.
func jpegSamples(src image.Image, n int) []byte {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]byte, 0, w*h*n)
	switch s := src.(type) {
	case *image.Gray:
		if n != 1 {
			return nil
		}
		for y := range h {
			i := s.PixOffset(b.Min.X, b.Min.Y+y)
			out = append(out, s.Pix[i:i+w]...)
		}
	case *image.CMYK:
		if n != 4 {
			return nil
		}
		for y := range h {
			i := s.PixOffset(b.Min.X, b.Min.Y+y)
			out = append(out, s.Pix[i:i+4*w]...)
		}
	default:
		if n != 3 {
			return nil
		}
		for y := range h {
			for x := range w {
				r, g, bb, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				out = append(out, uint8(r>>8), uint8(g>>8), uint8(bb>>8))
			}
		}
	}
	return out
}

func nrgba(c color.RGBA) color.NRGBA {
	return color.NRGBA{c.R, c.G, c.B, 255}
}

// sampleReader reads samples of a number of bits from rows of bytes.
type sampleReader struct {
	data []byte
	bpc  int
	pos  int // bit position
}

func (s *sampleReader) read() uint32 {
	if s.bpc == 8 {
		p := s.pos / 8
		s.pos += 8
		if p < len(s.data) {
			return uint32(s.data[p])
		}
		return 0
	}
	var v uint32
	for range s.bpc {
		p := s.pos / 8
		bit := uint32(0)
		if p < len(s.data) {
			bit = uint32(s.data[p]>>(7-s.pos%8)) & 1
		}
		v = v<<1 | bit
		s.pos++
	}
	return v
}

// nextRow moves to the next byte boundary.
func (s *sampleReader) nextRow() {
	s.pos = (s.pos + 7) / 8 * 8
}

// samplesImage converts image samples to an image.
func samplesImage(data []byte, w, h, bpc int, cs colorSpace, decode []float64) *image.NRGBA {
	if cs == nil {
		cs = deviceGray{}
	}
	n := cs.ncomp()
	if _, ok := cs.(*patternSpace); ok {
		return nil
	}
	maxv := float64(uint32(1)<<bpc - 1)
	if bpc == 16 {
		maxv = 65535
	}
	_, indexed := cs.(*indexedSpace)
	dmin := make([]float64, n)
	dmax := make([]float64, n)
	for i := range n {
		if indexed {
			dmin[i], dmax[i] = 0, maxv
		} else {
			dmin[i], dmax[i] = 0, 1
		}
		if 2*i+1 < len(decode) {
			dmin[i], dmax[i] = decode[2*i], decode[2*i+1]
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// fast path: 8 bit RGB or gray, no decode
	if bpc == 8 && decode == nil && len(data) >= w*h*n {
		switch cs.(type) {
		case deviceRGB:
			for i := range w * h {
				img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = data[3*i], data[3*i+1], data[3*i+2], 255
			}
			return img
		case deviceGray:
			for i := range w * h {
				g := data[i]
				img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = g, g, g, 255
			}
			return img
		}
	}
	// a lookup table for one component of at most 8 bits
	var lut []color.NRGBA
	if n == 1 && bpc <= 8 {
		lut = make([]color.NRGBA, 1<<bpc)
		for v := range lut {
			lut[v] = nrgba(cs.rgba([]float64{dmin[0] + float64(v)*(dmax[0]-dmin[0])/maxv}))
		}
	}
	sr := &sampleReader{data: data, bpc: bpc}
	comps := make([]float64, n)
	cache := map[[4]float64]color.NRGBA{}
	for y := range h {
		for x := range w {
			if lut != nil {
				img.SetNRGBA(x, y, lut[sr.read()])
				continue
			}
			var key [4]float64
			for i := range n {
				v := float64(sr.read())
				if bpc == 16 && sr.bpc == 8 {
					v = v*256 + float64(sr.read())
				}
				comps[i] = dmin[i] + v*(dmax[i]-dmin[i])/maxv
				if i < 4 {
					key[i] = comps[i]
				}
			}
			c, ok := cache[key]
			if !ok {
				c = nrgba(cs.rgba(comps))
				if len(cache) < 4096 {
					cache[key] = c
				}
			}
			img.SetNRGBA(x, y, c)
		}
		sr.nextRow()
	}
	return img
}

// stencilImage returns the image of a stencil mask, painted with the
// fill color where its samples are 0 (or 1 for a Decode of [1 0]).
func (r *renderer) stencilImage(data []byte, w, h int, decode []float64) image.Image {
	c := nrgba(r.gs.fillSpace.rgba(r.gs.fill))
	if r.gs.fillPattern != nil {
		cr, cg, cb, _ := r.gs.fillPattern.At(0, 0).RGBA()
		c = color.NRGBA{uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8), 255}
	}
	paint := uint32(0)
	if len(decode) >= 2 && decode[0] > decode[1] {
		paint = 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sr := &sampleReader{data: data, bpc: 1}
	for y := range h {
		for x := range w {
			if sr.read() == paint {
				img.SetNRGBA(x, y, c)
			}
		}
		sr.nextRow()
	}
	return img
}

// decodeAlpha decodes a soft mask (or an explicit stencil mask) to
// alpha values.
func (r *renderer) decodeAlpha(st *Stream, stencil bool) *image.Gray {
	f := r.doc.File
	d := st.Dict
	w, _ := Int(f.Resolve(d["Width"]))
	h, _ := Int(f.Resolve(d["Height"]))
	if w <= 0 || h <= 0 || w*h > 1<<28 {
		return nil
	}
	data, filter, parms, _ := f.decodeStream(st)
	decode := f.floats(d["Decode"])
	bpc, _ := Int(f.Resolve(d["BitsPerComponent"]))
	if stencil {
		bpc = 1
	}
	alpha := image.NewGray(image.Rect(0, 0, w, h))
	switch filter {
	case "DCTDecode", "DCT":
		img := decodeJPEG(data, deviceGray{}, decode) // soft masks are gray
		if img == nil {
			return nil
		}
		for i := range w * h {
			if 4*i < len(img.Pix) {
				alpha.Pix[i] = img.Pix[4*i]
			}
		}
		return alpha
	case "CCITTFaxDecode", "CCF":
		data = decodeCCITT(data, parms, w, h)
		bpc = 1
	case "JBIG2Decode":
		data = r.decodeJBIG2(data, parms, w, h)
		bpc = 1
	case "JPXDecode":
		jx, err := jpeg2000.DecodeImage(data)
		if err != nil || len(jx.Channels) == 0 {
			return nil
		}
		alpha = image.NewGray(image.Rect(0, 0, jx.Width, jx.Height))
		for i := range alpha.Pix {
			alpha.Pix[i] = jx.Sample8(0, i)
		}
		return alpha
	}
	if bpc == 0 {
		bpc = 8
	}
	maxv := float64(uint32(1)<<bpc - 1)
	d0, d1 := 0.0, 1.0
	if len(decode) >= 2 {
		d0, d1 = decode[0], decode[1]
	}
	sr := &sampleReader{data: data, bpc: min(bpc, 8)}
	for y := range h {
		for x := range w {
			v := float64(sr.read())
			if bpc == 16 {
				v = v*256 + float64(sr.read())
			}
			a := d0 + v*(d1-d0)/maxv
			if stencil { // 1 is masked out
				a = 1 - a
			}
			alpha.Pix[y*w+x] = clamp8(a)
		}
		sr.nextRow()
	}
	return alpha
}

// applyAlpha sets the alpha of an image from a mask, scaled to it,
// returning the image, which is scaled up to the size of a larger mask.
func applyAlpha(img *image.NRGBA, alpha *image.Gray) *image.NRGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if aw, ah := alpha.Bounds().Dx(), alpha.Bounds().Dy(); aw > w || ah > h {
		nw, nh := max(w, aw), max(h, ah)
		big := image.NewNRGBA(image.Rect(0, 0, nw, nh))
		for y := range nh {
			for x := range nw {
				big.SetNRGBA(x, y, img.NRGBAAt(x*w/nw, y*h/nh))
			}
		}
		img, w, h = big, nw, nh
	}
	aw, ah := alpha.Bounds().Dx(), alpha.Bounds().Dy()
	for y := range h {
		ay := y * ah / h
		for x := range w {
			ax := x * aw / w
			img.Pix[img.PixOffset(x, y)+3] = alpha.Pix[ay*aw+ax]
		}
	}
	return img
}

// applyColorKey makes the pixels whose samples are in the color key
// ranges transparent.
func applyColorKey(img *image.NRGBA, data []byte, w, h, bpc, n int, ck []float64) {
	if len(ck) < 2*n {
		return
	}
	sr := &sampleReader{data: data, bpc: bpc}
	for y := range h {
		for x := range w {
			in := true
			for i := range n {
				v := float64(sr.read())
				if v < ck[2*i] || v > ck[2*i+1] {
					in = false
				}
			}
			if in {
				img.Pix[img.PixOffset(x, y)+3] = 0
			}
		}
		sr.nextRow()
	}
}

// decodeJPXImage decodes the JPEG 2000 data of an image, with the
// color space of the image dictionary, if any, or else that of the
// data. The Decode array is not used, as for all JPEG 2000 images.
func (r *renderer) decodeJPXImage(data []byte, d Dict) (*image.NRGBA, *jpeg2000.Image) {
	jx, err := jpeg2000.DecodeImage(data)
	if err != nil {
		return nil, nil
	}
	nc := jx.NumColors()
	var cs colorSpace
	if d["ColorSpace"] != nil {
		cs = r.colorSpace(d["ColorSpace"])
	} else {
		switch {
		case nc >= 4 || jx.ColorSpace == jpeg2000.CMYK:
			cs = deviceCMYK{}
		case nc == 3:
			cs = deviceRGB{}
		default:
			cs = deviceGray{}
		}
	}
	if cs == nil || nc == 0 {
		return nil, nil
	}
	n := cs.ncomp()
	_, indexed := cs.(*indexedSpace)
	samples := make([]byte, jx.Width*jx.Height*n)
	for c := range min(n, nc) {
		for i := range jx.Width * jx.Height {
			var v byte
			if indexed { // palette indexes are not scaled
				v = byte(max(0, min(255, jx.Channels[c][i])))
			} else {
				v = jx.Sample8(c, i)
			}
			samples[i*n+c] = v
		}
	}
	return samplesImage(samples, jx.Width, jx.Height, 8, cs, nil), jx
}

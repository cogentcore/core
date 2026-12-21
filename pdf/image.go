// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"image"
	"image/draw"
	"io"

	"cogentcore.org/core/base/imagex/jbig2"
	"cogentcore.org/core/base/imagex/jpeg2000"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/pimage"
	"golang.org/x/image/ccitt"
)

// xobject renders an XObject: an image or a form.
func (r *renderer) xobject(o Object) {
	st, ok := r.doc.File.Resolve(o).(*Stream)
	if !ok {
		return
	}
	switch st.Dict["Subtype"] {
	case Name("Image"):
		r.drawImage(st, false)
	case Name("Form"):
		r.form(st)
	}
}

// form renders a form XObject.
func (r *renderer) form(st *Stream) {
	if r.depth >= maxDepth {
		return
	}
	f := r.doc.File
	data, err := f.Decode(st)
	if err != nil {
		return
	}
	r.depth++
	defer func() { r.depth-- }()
	r.do(&op{name: "q"})
	if m := f.floats(st.Dict["Matrix"]); len(m) == 6 {
		r.gs.ctm = r.gs.ctm.Mul(matrixArgs(m))
	}
	if bb := f.floats(st.Dict["BBox"]); len(bb) == 4 {
		r.endPath()
		// the arguments are float64, as numbers parsed from content are
		x0, y0, x1, y1 := bb[0], bb[1], bb[2], bb[3]
		r.do(&op{name: "re", args: Array{x0, y0, x1 - x0, y1 - y0}})
		r.clipRule = 1
		r.paintPath(false, false, false)
	}
	res, _ := f.Resolve(st.Dict["Resources"]).(Dict)
	if res != nil {
		r.resources = append(r.resources, res)
	}
	depth := len(r.stack)
	savedTm, savedTlm, inText := r.tm, r.tlm, r.inText
	r.run(data)
	r.tm, r.tlm, r.inText = savedTm, savedTlm, inText
	for len(r.stack) > depth {
		r.restore()
	}
	if res != nil {
		r.resources = r.resources[:len(r.resources)-1]
	}
	r.restore()
}

// drawImage draws an image XObject or inline image, in the unit
// square of user space.
func (r *renderer) drawImage(st *Stream, inline bool) {
	img := r.decodeImage(st, inline)
	if img == nil {
		return
	}
	sz := img.Bounds().Size()
	if sz.X == 0 || sz.Y == 0 {
		return
	}
	if r.gs.fillAlpha < 1 {
		img = gradient.ApplyOpacity(img, r.gs.fillAlpha)
	}
	// the image space (pixels, y down) to the unit square
	im := math32.Matrix2{XX: 1 / float32(sz.X), YY: -1 / float32(sz.Y), Y0: 1}
	pc := r.pc
	m := r.transform().Mul(im)
	cm := pc.Context().Cumulative.Mul(m)
	pim := pimage.NewTransform(m, cm, img.Bounds(), img, nil, draw.Over)
	if pim == nil {
		return
	}
	pim.Clip = pc.Context().Bounds.Rect.ToRect()
	pc.Render.Add(pim)
}

// decodeImage decodes an image XObject or inline image to an image,
// applying its masks.
func (r *renderer) decodeImage(st *Stream, inline bool) image.Image {
	f := r.doc.File
	d := st.Dict
	get := func(k Name) Object { return f.Resolve(d[k]) }
	w, _ := Int(get("Width"))
	h, _ := Int(get("Height"))
	if w <= 0 || h <= 0 || w*h > 1<<28 {
		return nil
	}
	isMask, _ := get("ImageMask").(bool)
	bpc, _ := Int(get("BitsPerComponent"))
	if isMask {
		bpc = 1
	}
	var data []byte
	var filter Name
	var parms Dict
	if inline {
		data, filter, parms, _ = f.decodeStream(&Stream{Dict: d, Raw: st.Raw})
	} else {
		data, filter, parms, _ = f.decodeStream(st)
	}
	decode := f.floats(get("Decode"))
	var cs colorSpace
	if !isMask {
		cs = r.colorSpace(d["ColorSpace"])
		if d["ColorSpace"] == nil {
			cs = deviceGray{}
		}
	}
	var img *image.NRGBA
	switch filter {
	case "DCTDecode", "DCT":
		img = decodeJPEG(data, cs, decode)
	case "CCITTFaxDecode", "CCF":
		data = decodeCCITT(data, parms, w, h)
		bpc = 1
		if data == nil {
			return nil
		}
	case "JBIG2Decode":
		data = r.decodeJBIG2(data, parms, w, h)
		bpc = 1
		if data == nil {
			return nil
		}
	case "JPXDecode":
		var jx *jpeg2000.Image
		img, jx = r.decodeJPXImage(data, d)
		if img == nil {
			return nil
		}
		// the opacity channel is the soft mask, for SMaskInData
		if sm, _ := Int(get("SMaskInData")); sm != 0 && jx.Alpha >= 0 && get("SMask") == nil {
			alpha := image.NewGray(image.Rect(0, 0, jx.Width, jx.Height))
			for i := range alpha.Pix {
				alpha.Pix[i] = jx.Sample8(jx.Alpha, i)
			}
			img = applyAlpha(img, alpha)
		}
	}
	if img == nil {
		if bpc == 0 {
			bpc = 8
		}
		if isMask {
			return r.stencilImage(data, w, h, decode)
		}
		img = samplesImage(data, w, h, bpc, cs, decode)
	}
	if img == nil {
		return nil
	}
	// masks
	if sm, ok := get("SMask").(*Stream); ok {
		if alpha := r.decodeAlpha(sm, false); alpha != nil {
			img = applyAlpha(img, alpha)
		}
	} else if mk, ok := get("Mask").(*Stream); ok {
		if alpha := r.decodeAlpha(mk, true); alpha != nil {
			img = applyAlpha(img, alpha)
		}
	} else if ck := f.floats(get("Mask")); len(ck) > 0 && cs != nil && bpc <= 8 {
		applyColorKey(img, data, w, h, bpc, cs.ncomp(), ck)
	}
	return img
}

// decodeJBIG2 decodes JBIG2 data, with the global segments of its
// parameters, if any, to 1 bit samples of the given size, with 1 for
// white, as for the DeviceGray color space.
func (r *renderer) decodeJBIG2(data []byte, parms Dict, w, h int) []byte {
	f := r.doc.File
	var globals []byte
	if st, ok := f.Resolve(parms["JBIG2Globals"]).(*Stream); ok {
		globals, _ = f.Decode(st)
	}
	pg, err := jbig2.DecodeEmbedded(data, globals)
	if err != nil {
		return nil
	}
	pw, ph := pg.Bounds().Dx(), pg.Bounds().Dy()
	stride := (w + 7) / 8
	out := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			white := x >= pw || y >= ph || pg.Pix[y*pg.Stride+x] != 0
			if white {
				out[y*stride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return out
}

// decodeCCITT decodes CCITT fax data to 1 bit samples, where 0 is
// black (as for BlackIs1 false).
func decodeCCITT(data []byte, parms Dict, w, h int) []byte {
	k, _ := Int(parms["K"])
	cols := 1728
	if v, ok := Int(parms["Columns"]); ok && v > 0 {
		cols = v
	}
	rows := h
	if v, ok := Int(parms["Rows"]); ok && v > 0 {
		rows = v
	}
	sf := ccitt.Group3
	if k < 0 {
		sf = ccitt.Group4
	}
	opts := &ccitt.Options{}
	if v, ok := parms["EncodedByteAlign"].(bool); ok && v {
		opts.Align = true
	}
	blackIs1, _ := parms["BlackIs1"].(bool)
	opts.Invert = blackIs1
	rd := ccitt.NewReader(bytes.NewReader(data), ccitt.MSB, sf, cols, rows, opts)
	out, err := io.ReadAll(rd)
	if err != nil && len(out) == 0 {
		return nil
	}
	_ = w
	return out
}

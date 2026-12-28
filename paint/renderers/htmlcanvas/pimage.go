// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This is adapted from https://github.com/tdewolff/canvas
// Copyright (c) 2015 Taco de Wolff, under an MIT License.

//go:build js

package htmlcanvas

import (
	"image"
	"image/draw"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/paint/pimage"
)

func (rs *Renderer) RenderImage(pr *pimage.Params) {
	usrc := unwrapLocal(pr.Source)
	umask := unwrapLocal(pr.Mask)

	nilSrc := usrc == nil
	if pr.Rect == (image.Rectangle{}) {
		pr.Rect = image.Rectangle{Max: rs.size.ToPoint()}
	}
	if pr.Cmd == pimage.Transform {
		rs.renderTransform(pr)
		return
	}
	rs.setIdentity() // pr.Rect is in device coordinates

	// todo: handle masks!

	// Fast path for [image.Uniform]
	// (draw.Src replaces what is there, so it is cleared first, other than
	// for an opaque color, and draw.Over draws over it, which is nothing for
	// a transparent color, rather than clearing it, which erased what was
	// under a widget with a transparent background)
	if u, ok := usrc.(*image.Uniform); nilSrc || ok && umask == nil {
		var a uint8
		if u != nil {
			a = colors.AsRGBA(u.C).A
		}
		if pr.Op == draw.Src && a < 255 {
			rs.ctx.Call("clearRect", pr.Rect.Min.X, pr.Rect.Min.Y, pr.Rect.Dx(), pr.Rect.Dy())
		}
		if a > 0 {
			rs.setFillStyle(rs.imageToStyle(u))
			rs.ctx.Call("fillRect", pr.Rect.Min.X, pr.Rect.Min.Y, pr.Rect.Dx(), pr.Rect.Dy())
		}
		return
	}

	if gr, ok := usrc.(gradient.Gradient); ok {
		rs.curRect = pr.Rect
		rs.setFillStyle(rs.imageToStyle(gr))
		rs.ctx.Call("fillRect", pr.Rect.Min.X, pr.Rect.Min.Y, pr.Rect.Dx(), pr.Rect.Dy())
		return
	}

	ji := pr.Source.(*imagex.JSRGBA)
	if ji.JS.Bitmap.IsNull() || ji.JS.Bitmap.IsUndefined() {
		errors.Log(errors.New("htmlcanvas.pimage: nil JS bitmap in image"))
		return
	}

	// The part of the rectangle that the source covers is drawn: SourcePos,
	// in the coordinates of the source, is drawn at the start of the
	// rectangle, and the bitmap and the data start at the start of the bounds
	// of the source.
	sbb := pr.Source.Bounds()
	r := pr.Rect.Intersect(sbb.Add(pr.Rect.Min.Sub(pr.SourcePos)))
	if r.Empty() {
		return
	}
	sp := pr.SourcePos.Add(r.Min.Sub(pr.Rect.Min)).Sub(sbb.Min)
	if pr.Op == draw.Over || (ji.JS.Data.IsUndefined() || ji.JS.Data.IsNull()) {
		rs.ctx.Call("drawImage", ji.JS.Bitmap, sp.X, sp.Y, r.Dx(), r.Dy(), r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	} else {
		// (the position is that of the start of all of the data)
		rs.ctx.Call("putImageData", ji.JS.Data, r.Min.X-sp.X, r.Min.Y-sp.Y, sp.X, sp.Y, r.Dx(), r.Dy())
	}
}

// renderTransform draws a [pimage.Transform]: its source, within its Rect,
// transformed by its Cumulative, within its Clip, if any.
func (rs *Renderer) renderTransform(pr *pimage.Params) {
	ji, ok := pr.Source.(*imagex.JSRGBA)
	if !ok || ji.JS.Bitmap.IsNull() || ji.JS.Bitmap.IsUndefined() {
		errors.Log(errors.New("htmlcanvas.pimage: transformed image without a JS bitmap"))
		return
	}
	rs.ctx.Call("save")
	saved := rs.state
	if !pr.Clip.Empty() {
		rs.clipRect(pr.Clip)
	}
	rs.setMatrix(pr.Cumulative)
	r := pr.Rect
	sbb := pr.Source.Bounds()
	rs.ctx.Call("drawImage", ji.JS.Bitmap, r.Min.X-sbb.Min.X, r.Min.Y-sbb.Min.Y, r.Dx(), r.Dy(), r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	rs.ctx.Call("restore")
	rs.state = saved
}

// unwrapLocal returns the local image of a wrapped image, except for a
// [imagex.JSRGBA], which is drawn from its ImageBitmap: unwrapping it would
// read its pixels back from the bitmap of an image that the browser decoded,
// on every render.
func unwrapLocal(im image.Image) image.Image {
	if _, ok := im.(*imagex.JSRGBA); ok {
		return im
	}
	return imagex.Unwrap(im)
}

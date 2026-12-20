// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/shaping"
	scale "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

var bitmapGlyphCache map[glyphKey]*image.RGBA

// GlyphBitmap draws a bitmap glyph (sbix, CBDT and others), scaled to the
// glyph size, and to the scale of the transform, with which it is drawn.
func (rs *Renderer) GlyphBitmap(ctx *render.Context, run *shapedgt.Run, g *shaping.Glyph, bitmap font.GlyphBitmap, fill, stroke image.Image, bb math32.Box2, pos math32.Vector2, identity bool) error {
	if bitmapGlyphCache == nil {
		bitmapGlyphCache = make(map[glyphKey]*image.RGBA)
	}
	m := ctx.Cumulative
	translate := isTranslation(m)
	// the glyph box, before the transform
	x := pos.X
	top := pos.Y - math32.FromFixed(g.YBearing)
	w := math32.FromFixed(g.Width)
	h := -math32.FromFixed(g.Height)
	var size image.Point
	if translate {
		p := m.MulPoint(math32.Vec2(x, top))
		dbb := image.Rect(int(p.X), int(p.Y), int(p.X+w), int(p.Y+h))
		if dbb.Intersect(ctx.Bounds.Rect.ToRect()).Empty() {
			return nil
		}
		size = dbb.Size()
	} else {
		sc := MeanScale(m)
		size = image.Pt(int(math32.Round(w*sc)), int(math32.Round(h*sc)))
	}
	if size.X <= 0 || size.Y <= 0 {
		return nil
	}

	fam := run.Font.Style(&ctx.Style.Text).Family
	gk := glyphKey{gid: g.GlyphID, sx: uint8(size.Y / 256), sy: uint8(size.Y % 256), ox: uint8(fam)}
	img, ok := bitmapGlyphCache[gk]
	if !ok || img.Bounds().Size() != size {
		img = image.NewRGBA(image.Rectangle{Max: size})
		switch bitmap.Format {
		case font.BlackAndWhite:
			rec := image.Rect(0, 0, bitmap.Width, bitmap.Height)
			sub := image.NewPaletted(rec, color.Palette{color.Transparent, colors.ToUniform(fill)})

			for i := range sub.Pix {
				sub.Pix[i] = bitAt(bitmap.Data, i)
			}
			// note: NearestNeighbor is better than bilinear
			scale.NearestNeighbor.Scale(img, img.Bounds(), sub, sub.Bounds(), draw.Src, nil)
		case font.JPG, font.PNG, font.TIFF:
			pix, _, err := image.Decode(bytes.NewReader(bitmap.Data))
			if err != nil {
				return err
			}
			scale.NearestNeighbor.Scale(img, img.Bounds(), pix, pix.Bounds(), draw.Src, nil)
		}
		bitmapGlyphCache[gk] = img
	}

	if translate {
		p := m.MulPoint(math32.Vec2(x, top))
		dbb := img.Bounds().Add(image.Pt(int(p.X), int(p.Y)))
		ibb := dbb.Intersect(ctx.Bounds.Rect.ToRect())
		draw.Draw(rs.image, ibb, img, ibb.Min.Sub(dbb.Min), draw.Over)
	} else {
		// the image fills the glyph box
		a := m.Mul(math32.Translate2D(x, top)).Mul(math32.Scale2D(w/float32(size.X), h/float32(size.Y)))
		rs.drawGlyphImage(ctx, img, a)
	}

	if bitmap.Outline != nil {
		rs.GlyphOutline(ctx, run, g, *bitmap.Outline, fill, stroke, bb, pos, identity)
	}
	return nil
}

// isTranslation returns whether m is only a translation.
func isTranslation(m math32.Matrix2) bool {
	return m.XX == 1 && m.YY == 1 && m.XY == 0 && m.YX == 0
}

// drawGlyphImage draws the image of a glyph over the image of the renderer,
// within the bounds of the context, with the transform a from the pixels
// of the image to those of the renderer, sampled bilinearly.
func (rs *Renderer) drawGlyphImage(ctx *render.Context, img image.Image, a math32.Matrix2) {
	clip := ctx.Bounds.Rect.ToRect().Intersect(rs.image.Bounds())
	if clip.Empty() {
		return
	}
	dst := rs.image.SubImage(clip).(*image.RGBA)
	aff := f64.Aff3{float64(a.XX), float64(a.XY), float64(a.X0), float64(a.YX), float64(a.YY), float64(a.Y0)}
	scale.BiLinear.Transform(dst, aff, img, img.Bounds(), draw.Over, nil)
}

// bitAt returns the bit at the given index in the byte slice.
func bitAt(b []byte, i int) byte {
	return (b[i/8] >> (7 - i%8)) & 1
}

// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"github.com/cogentcore/typesetting/shaping"
)

var svgGlyphCache map[glyphKey]image.Image

// GlyphSVG draws an SVG glyph, rendered as an image of the font size,
// scaled by the transform, with which it is drawn.
func (rs *Renderer) GlyphSVG(ctx *render.Context, run *shapedgt.Run, g *shaping.Glyph, svgCmds []byte, bb math32.Box2, pos math32.Vector2, identity bool) {
	m := ctx.Cumulative
	size := float32(run.Size.Floor())
	fam := run.Font.Style(&ctx.Style.Text).Family
	desc := math32.FromFixed(run.Output.LineBounds.Descent)
	// the top left of the glyph image, before the transform
	left := pos.X + math32.FromFixed(g.XBearing)
	top := pos.Y - math32.FromFixed(g.YBearing) - desc - size
	if isTranslation(m) {
		img := svgGlyphImage(run, g, fam, svgCmds, size, desc)
		p := m.MulPoint(math32.Vec2(left, top))
		dbb := img.Bounds().Add(image.Pt(int(math32.Round(p.X)), int(math32.Round(p.Y))))
		ibb := dbb.Intersect(ctx.Bounds.Rect.ToRect())
		if ibb.Empty() {
			return
		}
		draw.Draw(rs.image, ibb, img, ibb.Min.Sub(dbb.Min), draw.Over)
		return
	}
	ssize := math32.Round(size * MeanScale(m))
	if ssize <= 0 {
		return
	}
	img := svgGlyphImage(run, g, fam, svgCmds, ssize, desc*ssize/size)
	a := m.Mul(math32.Translate2D(left, top)).Mul(math32.Scale2D(size/ssize, size/ssize))
	rs.drawGlyphImage(ctx, img, a)
}

// svgGlyphImage returns the cached image of the given SVG glyph,
// rendered at the given size (in pixels) and descent.
func svgGlyphImage(run *shapedgt.Run, g *shaping.Glyph, fam rich.Family, svgCmds []byte, size, desc float32) image.Image {
	if svgGlyphCache == nil {
		svgGlyphCache = make(map[glyphKey]image.Image)
	}
	gk := glyphKey{gid: g.GlyphID, sx: uint8(int(size) / 256), sy: uint8(int(size) % 256), ox: uint8(fam)}
	img, ok := svgGlyphCache[gk]
	if ok {
		return img
	}
	fsize := math32.Vec2(size, size)
	hadv := run.Face.HorizontalAdvance(g.GlyphID)
	scale := size / hadv
	if fam == rich.Monospace {
		scale *= 0.8
	}
	sv := svg.NewSVG(fsize)
	sv.GroupFilter = fmt.Sprintf("glyph%d", g.GlyphID) // critical: for filtering items with many glyphs
	b := bytes.NewBuffer(svgCmds)
	err := sv.ReadXML(b)
	errors.Log(err)
	sv.Translate.Y = size + desc
	sv.Scale = scale
	sv.Root.ViewBox.Size.SetScalar(size)
	img = sv.RenderImage()
	svgGlyphCache[gk] = img
	return img
}

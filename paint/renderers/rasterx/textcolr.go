// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"image"
	"image/color"
	"image/draw"
	"sync"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/opentype/tables"
	"golang.org/x/image/math/fixed"
)

// colrCacheMaxBytes is the most memory used by cached color glyph images,
// after which the cache is cleared.
const colrCacheMaxBytes = 32 << 20

// noColrGlyphs turns off drawing COLR glyphs, for tests
// to compare with other glyph data (SVG).
var noColrGlyphs = false

// colrGlyphKey is the key for a cached color glyph image.
type colrGlyphKey struct {
	face *font.Face
	gid  font.GID
	size fixed.Int26_6
}

// colrGlyph is a cached color glyph image.
type colrGlyph struct {
	img *image.RGBA

	// off is the offset of the image from the glyph origin, in pixels.
	off image.Point

	// usedFG is whether the glyph uses the text color, fg.
	usedFG bool
	fg     color.RGBA
}

var colrCache = struct {
	glyphs map[colrGlyphKey]*colrGlyph
	bytes  int
	sync.Mutex
}{glyphs: map[colrGlyphKey]*colrGlyph{}}

// GlyphColor draws a color glyph from a COLR table (version 0 or 1),
// with the given paint, as a vector image. The image is cached when
// the transform is only a translation; then the glyph is drawn at
// a whole pixel position, as bitmap glyphs are.
func (rs *Renderer) GlyphColor(ctx *render.Context, run *shapedgt.Run, gid font.GID, paint tables.PaintTable, fill image.Image, pos math32.Vector2) {
	m := ctx.Cumulative
	fg := colors.AsRGBA(colors.ToUniform(fill))
	scale := math32.FromFixed(run.Size) / float32(run.Face.Upem())
	clip := ctx.Bounds.Rect.ToRect()
	if m.XX == 1 && m.YY == 1 && m.XY == 0 && m.YX == 0 {
		p := m.MulPoint(pos)
		pi := image.Pt(int(math32.Round(p.X)), int(math32.Round(p.Y)))
		cg := colrGlyphImage(run.Face, gid, paint, run.Size, scale, fg)
		if cg == nil {
			return
		}
		r := cg.img.Bounds().Add(pi.Add(cg.off))
		ibb := r.Intersect(clip)
		if ibb.Empty() {
			return
		}
		draw.Draw(rs.image, ibb, cg.img, ibb.Min.Sub(r.Min), draw.Over)
		return
	}
	gm := m.Mul(math32.Translate2D(pos.X, pos.Y)).Mul(math32.Scale2D(scale, -scale))
	r := colrGlyphBounds(run.Face, gid, gm)
	ibb := r.Intersect(clip)
	if ibb.Empty() {
		return
	}
	// draw only the visible part
	gm = math32.Translate2D(-float32(ibb.Min.X), -float32(ibb.Min.Y)).Mul(gm)
	cp := newColrPainter(run.Face, fg, ibb.Dx(), ibb.Dy())
	img := cp.render(paint, tables.GlyphID(gid), gm)
	draw.Draw(rs.image, ibb, img, image.Point{}, draw.Over)
}

// colrGlyphImage returns the cached image of the given color glyph,
// rendering it if needed.
func colrGlyphImage(face *font.Face, gid font.GID, paint tables.PaintTable, size fixed.Int26_6, scale float32, fg color.RGBA) *colrGlyph {
	key := colrGlyphKey{face: face, gid: gid, size: size}
	colrCache.Lock()
	defer colrCache.Unlock()
	cg := colrCache.glyphs[key]
	if cg != nil && (!cg.usedFG || cg.fg == fg) {
		return cg
	}
	gm := math32.Scale2D(scale, -scale)
	r := colrGlyphBounds(face, gid, gm)
	if r.Empty() {
		return nil
	}
	gm = math32.Translate2D(-float32(r.Min.X), -float32(r.Min.Y)).Mul(gm)
	cp := newColrPainter(face, fg, r.Dx(), r.Dy())
	img := cp.render(paint, tables.GlyphID(gid), gm)
	nb := len(img.Pix)
	if colrCache.bytes+nb > colrCacheMaxBytes {
		clear(colrCache.glyphs)
		colrCache.bytes = 0
	}
	if cg != nil {
		colrCache.bytes -= len(cg.img.Pix)
	}
	cg = &colrGlyph{img: img, off: r.Min, usedFG: cp.usedFG, fg: fg}
	colrCache.glyphs[key] = cg
	colrCache.bytes += nb
	return cg
}

// colrGlyphBounds returns the pixel bounds of the given color glyph,
// with the transform m from font units to pixels: those of its clip box
// if it has one, and otherwise of its advance and the font's line extents.
func colrGlyphBounds(face *font.Face, gid font.GID, m math32.Matrix2) image.Rectangle {
	var x0, y0, x1, y1 float32
	if cb, ok := face.COLR.ClipList.Search(tables.GlyphID(gid)); ok {
		x0, y0, x1, y1 = clipBoxXY(cb)
	} else {
		x1 = face.HorizontalAdvance(gid)
		if ext, ok := face.FontHExtents(); ok {
			y0, y1 = ext.Descender, ext.Ascender
		} else {
			y0, y1 = -0.25*float32(face.Upem()), float32(face.Upem())
		}
		// glyphs may extend past these: add a margin
		mx, my := 0.1*(x1-x0), 0.1*(y1-y0)
		x0, y0, x1, y1 = x0-mx, y0-my, x1+mx, y1+my
	}
	bb := math32.B2Empty()
	for _, p := range []math32.Vector2{math32.Vec2(x0, y0), math32.Vec2(x1, y0), math32.Vec2(x1, y1), math32.Vec2(x0, y1)} {
		bb.ExpandByPoint(m.MulPoint(p))
	}
	return image.Rect(int(math32.Floor(bb.Min.X)), int(math32.Floor(bb.Min.Y)), int(math32.Ceil(bb.Max.X)), int(math32.Ceil(bb.Max.Y)))
}

// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // load image formats for users of the API
	_ "image/png"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"cogentcore.org/core/text/textpos"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/opentype"
	"github.com/cogentcore/typesetting/shaping"
	_ "golang.org/x/image/tiff" // load image formats for users of the API
)

// TextRenderer, if set, renders the given text onto the given image,
// returning false if it cannot, in which case the text is rasterized here.
// It is set on the web, where the browser has the fonts of the text.
var TextRenderer func(img *image.RGBA, txt *render.Text) bool

// RenderText rasterizes the given Text
func (rs *Renderer) RenderText(txt *render.Text) {
	if TextRenderer != nil && TextRenderer(rs.image, txt) {
		return
	}
	// pr := profile.Start("RenderText")
	rs.TextLines(&txt.Context, txt.Text, txt.Position)
	// pr.End()
}

// TextLines rasterizes the given shaped.Lines.
// The text will be drawn starting at the start pixel position, which specifies the
// left baseline location of the first text item..
func (rs *Renderer) TextLines(ctx *render.Context, lns *shaped.Lines, pos math32.Vector2) {
	m := ctx.Cumulative
	identity := m == math32.Identity2()
	off := pos.Add(lns.Offset)
	clip := ctx.Bounds.Rect.ToRect()
	if clip.Empty() { // all clipped (the scanner does not clip with an empty clip)
		return
	}
	rs.Scanner.SetClip(clip)
	// tbb := lns.Bounds.Translate(off)
	// rs.StrokeBounds(ctx, tbb, colors.Red)
	clr := rs.uniform(lns.Color)
	for li := range lns.Lines {
		ln := &lns.Lines[li]
		rs.TextLine(ctx, ln, lns, clr, off, identity)
	}
}

// uniform returns a uniform image of the given color, using the last one if it
// is the same, as it is for most of the texts of a scene.
func (rs *Renderer) uniform(clr color.Color) image.Image {
	c, ok := clr.(color.RGBA)
	if !ok {
		return colors.Uniform(clr)
	}
	if rs.textColor == nil || rs.textRGBA != c {
		rs.textColor, rs.textRGBA = colors.Uniform(clr), c
	}
	return rs.textColor
}

// TextLine rasterizes the given shaped.Line.
func (rs *Renderer) TextLine(ctx *render.Context, ln *shaped.Line, lns *shaped.Lines, clr image.Image, off math32.Vector2, identity bool) {
	start := off.Add(ln.Offset)
	off = start
	// tbb := ln.Bounds.Translate(off)
	// rs.StrokeBounds(ctx, tbb, colors.Blue)
	for ri := range ln.Runs {
		run := ln.Runs[ri].(*shapedgt.Run)
		rs.TextRunRegions(ctx, run, ln, lns, off)
		if run.Direction.IsVertical() {
			off.Y += run.Advance()
		} else {
			off.X += run.Advance()
		}
	}
	off = start
	for ri := range ln.Runs {
		run := ln.Runs[ri].(*shapedgt.Run)
		rs.TextRun(ctx, run, ln, lns, clr, off, identity)
		if run.Direction.IsVertical() {
			off.Y += run.Advance()
		} else {
			off.X += run.Advance()
		}
	}
}

// TextRegionFill fills given regions within run with given fill color.
func (rs *Renderer) TextRegionFill(ctx *render.Context, run *shapedgt.Run, off math32.Vector2, fill image.Image, ranges []textpos.Range) {
	if fill == nil {
		return
	}
	for _, sel := range ranges {
		rsel := sel.Intersect(run.Runes())
		if rsel.Len() == 0 {
			continue
		}
		fi := run.FirstGlyphAt(rsel.Start)
		li := run.LastGlyphAt(rsel.End - 1)
		if fi >= 0 && li >= fi {
			sbb := run.GlyphRegionBounds(fi, li).Canon()
			rs.FillBounds(ctx, sbb.Translate(off), fill)
		}
	}
}

// TextRunRegions draws region fills for given run.
func (rs *Renderer) TextRunRegions(ctx *render.Context, run *shapedgt.Run, ln *shaped.Line, lns *shaped.Lines, off math32.Vector2) {
	// dir := run.Direction
	rbb := run.MaxBounds.Translate(off)
	if run.Background != nil {
		rs.FillBounds(ctx, rbb, run.Background)
	}
	rs.TextRegionFill(ctx, run, off, lns.HighlightColor, ln.Highlights)
	rs.TextRegionFill(ctx, run, off, lns.SelectionColor, ln.Selections)
}

// TextRun rasterizes the given text run into the output image using the
// font face set in the shaping.
// The text will be drawn starting at the start pixel position.
func (rs *Renderer) TextRun(ctx *render.Context, run *shapedgt.Run, ln *shaped.Line, lns *shaped.Lines, clr image.Image, off math32.Vector2, identity bool) {
	// dir := run.Direction
	rbb := run.MaxBounds.Translate(off)
	fill := clr
	if run.FillColor != nil {
		fill = run.FillColor
	}
	stroke := run.StrokeColor
	fsz := math32.FromFixed(run.Size)
	lineW := max(fsz/16, 1) // 1 at 16, bigger if biggerr
	if run.Math.Path != nil {
		rs.Path.Clear()
		PathToRasterx(&rs.Path, run.Math.Path, ctx.Cumulative, off)
		rf := &rs.Raster.Filler
		rf.SetWinding(true)
		rf.SetColor(fill)
		rs.Path.AddTo(rf)
		rf.Draw()
		rf.Clear()
		rs.Path.Clear() // else it is part of the next path, and stroked with it
		return
	}

	// https://en.wikipedia.org/wiki/Subscript_and_superscript: latex does -.14 sub, .25 super
	// others often use -.33 and .33
	switch rich.RuneToSpecial(run.Font.StyleRune) {
	case rich.Super:
		off.Y -= 0.25 * fsz
	case rich.Sub:
		off.Y += 0.14 * fsz
	}

	if run.Decoration.HasFlag(rich.Underline) || run.Decoration.HasFlag(rich.DottedUnderline) {
		dash := []float32{2, 2}
		if run.Decoration.HasFlag(rich.Underline) {
			dash = nil
		}
		if run.Direction.IsVertical() {

		} else {
			dec := off.Y + 3
			rs.StrokeTextLine(ctx, math32.Vec2(rbb.Min.X, dec), math32.Vec2(rbb.Max.X, dec), lineW, fill, dash)
		}
	}
	if run.Decoration.HasFlag(rich.Overline) {
		if run.Direction.IsVertical() {
		} else {
			dec := off.Y - 0.7*rbb.Size().Y
			rs.StrokeTextLine(ctx, math32.Vec2(rbb.Min.X, dec), math32.Vec2(rbb.Max.X, dec), lineW, fill, nil)
		}
	}

	for gi := range run.Glyphs {
		g := &run.Glyphs[gi]
		pos := off.Add(math32.Vec2(math32.FromFixed(g.XOffset), -math32.FromFixed(g.YOffset)))
		bb := run.GlyphBoundsBox(g).Translate(off)
		// rs.StrokeBounds(ctx, bb, colors.Yellow)
		// color glyphs first: COLR is vector data (like SVG) that is
		// faster to draw, and fonts like Noto Color Emoji have both
		if data, ok := run.Face.GlyphDataColor(g.GlyphID); ok && len(run.Face.CPAL) > 0 && !noColrGlyphs {
			rs.GlyphColor(ctx, run, g.GlyphID, data.Paint, fill, pos)
		} else if data, ok := run.Face.GlyphDataSVG(g.GlyphID); ok {
			rs.GlyphSVG(ctx, run, g, data.Source, bb, pos, identity)
		} else if data, ok := run.Face.GlyphDataBitmap(g.GlyphID); ok {
			rs.GlyphBitmap(ctx, run, g, data, fill, stroke, bb, pos, identity)
		} else if rs.cachedGlyphOutline(ctx, run, g, fill, stroke, bb, pos, identity) {
			// drawn from the cache, without its outline, which is decoded from
			// the font each time (as most of the work of drawing a text)
		} else if data, ok := run.Face.GlyphDataOutline(g.GlyphID); ok {
			rs.GlyphOutline(ctx, run, g, data, fill, stroke, bb, pos, identity)
		} else {
			fmt.Printf("unrecognized glyph data for glyphID: %v, face: %v\n", g.GlyphID, run.Face.Describe().Family)
		}
		if run.Direction.IsVertical() {
			off.Y -= math32.FromFixed(g.Advance)
		} else {
			off.X += math32.FromFixed(g.Advance)
		}
	}

	if run.Decoration.HasFlag(rich.LineThrough) {
		if run.Direction.IsVertical() {
		} else {
			dec := off.Y - 0.2*rbb.Size().Y
			rs.StrokeTextLine(ctx, math32.Vec2(rbb.Min.X, dec), math32.Vec2(rbb.Max.X, dec), lineW, fill, nil)
		}
	}
}

// cachedGlyphOutline draws the given glyph from the glyph cache, if it is
// used for it and has it, returning whether it did.
func (rs *Renderer) cachedGlyphOutline(ctx *render.Context, run *shapedgt.Run, g *shaping.Glyph, fill, stroke image.Image, bb math32.Box2, pos math32.Vector2, identity bool) bool {
	if !UseGlyphCache || !identity || stroke != nil {
		return false
	}
	mask, pi := theGlyphCache.cached(run.Face, g, run.Size, pos)
	if mask == nil {
		return false
	}
	rs.GlyphMask(ctx, run, g, fill, stroke, bb, pi, mask)
	return true
}

func (rs *Renderer) GlyphOutline(ctx *render.Context, run *shapedgt.Run, g *shaping.Glyph, outline font.GlyphOutline, fill, stroke image.Image, bb math32.Box2, pos math32.Vector2, identity bool) {
	scale := math32.FromFixed(run.Size) / float32(run.Face.Upem())
	x := pos.X // note: has offsets already added
	y := pos.Y
	if len(outline.Segments) == 0 {
		// fmt.Println("nil path:", g.GlyphID)
		return
	}

	wd := math32.FromFixed(g.Width)
	// todo: should be conditional on run.Direction
	xadv := math32.Abs(math32.FromFixed(g.Advance))
	if wd > xadv {
		if rich.RuneToFamily(run.Font.StyleRune) == rich.Monospace {
			scale *= 0.95 * xadv / wd
		}
	}

	if UseGlyphCache && identity && stroke == nil {
		mask, pi := theGlyphCache.Glyph(run.Face, g, run.Size, outline, scale, pos)
		if mask != nil {
			rs.GlyphMask(ctx, run, g, fill, stroke, bb, pi, mask)
			return
		}
	}

	rs.Path.Clear()
	m := ctx.Cumulative
	for _, s := range outline.Segments {
		p0 := m.MulPoint(math32.Vec2(s.Args[0].X*scale+x, -s.Args[0].Y*scale+y))
		switch s.Op {
		case opentype.SegmentOpMoveTo:
			rs.Path.Start(p0.ToFixed())
		case opentype.SegmentOpLineTo:
			rs.Path.Line(p0.ToFixed())
		case opentype.SegmentOpQuadTo:
			p1 := m.MulPoint(math32.Vec2(s.Args[1].X*scale+x, -s.Args[1].Y*scale+y))
			rs.Path.QuadBezier(p0.ToFixed(), p1.ToFixed())
		case opentype.SegmentOpCubeTo:
			p1 := m.MulPoint(math32.Vec2(s.Args[1].X*scale+x, -s.Args[1].Y*scale+y))
			p2 := m.MulPoint(math32.Vec2(s.Args[2].X*scale+x, -s.Args[2].Y*scale+y))
			rs.Path.CubeBezier(p0.ToFixed(), p1.ToFixed(), p2.ToFixed())
		}
	}
	rs.Path.Stop(true)
	if fill != nil {
		rf := &rs.Raster.Filler
		rf.SetWinding(true)
		rf.SetColor(fill)
		rs.Path.AddTo(rf)
		rf.Draw()
		rf.Clear()
	}

	if stroke != nil {
		sw := math32.FromFixed(run.Size) / 32.0 // scale with font size
		rs.Raster.SetStroke(
			math32.ToFixed(sw),
			math32.ToFixed(10),
			ButtCap, nil, nil, Miter, nil, 0)
		rs.Path.AddTo(rs.Raster)
		rs.Raster.SetColor(stroke)
		rs.Raster.Draw()
		rs.Raster.Clear()
	}
	rs.Path.Clear()
}

func (rs *Renderer) GlyphMask(ctx *render.Context, run *shapedgt.Run, g *shaping.Glyph, fill, stroke image.Image, bb math32.Box2, pos image.Point, mask *image.Alpha) error {
	mbb := mask.Bounds()
	dbb := mbb.Add(pos)
	ibb := dbb.Intersect(ctx.Bounds.Rect.ToRect())
	if ibb == (image.Rectangle{}) {
		return nil
	}
	mp := ibb.Min.Sub(dbb.Min)
	draw.DrawMask(rs.image, ibb, fill, image.Point{}, mask, mp, draw.Over)
	return nil
}

// StrokeBounds strokes a bounding box in the given color. Useful for debugging.
func (rs *Renderer) StrokeBounds(ctx *render.Context, bb math32.Box2, clr color.Color) {
	rs.Raster.SetStroke(
		math32.ToFixed(1),
		math32.ToFixed(10),
		ButtCap, nil, nil, Miter,
		nil, 0)
	rs.Raster.SetColor(colors.Uniform(clr))
	m := ctx.Cumulative
	rs.Raster.Start(m.MulPoint(math32.Vec2(bb.Min.X, bb.Min.Y)).ToFixed())
	rs.Raster.Line(m.MulPoint(math32.Vec2(bb.Max.X, bb.Min.Y)).ToFixed())
	rs.Raster.Line(m.MulPoint(math32.Vec2(bb.Max.X, bb.Max.Y)).ToFixed())
	rs.Raster.Line(m.MulPoint(math32.Vec2(bb.Min.X, bb.Max.Y)).ToFixed())
	rs.Raster.Stop(true)
	rs.Raster.Draw()
	rs.Raster.Clear()
}

// StrokeTextLine strokes a line for text decoration.
func (rs *Renderer) StrokeTextLine(ctx *render.Context, sp, ep math32.Vector2, width float32, clr image.Image, dash []float32) {
	m := ctx.Cumulative
	sp = m.MulPoint(sp)
	ep = m.MulPoint(ep)
	width *= MeanScale(m)
	rs.Raster.SetStroke(
		math32.ToFixed(width),
		math32.ToFixed(10),
		ButtCap, nil, nil, Miter,
		dash, 0)
	rs.Raster.SetColor(clr)
	rs.Raster.Start(sp.ToFixed())
	rs.Raster.Line(ep.ToFixed())
	rs.Raster.Stop(false)
	rs.Raster.Draw()
	rs.Raster.Clear()
}

// FillBounds fills a bounding box in the given color.
func (rs *Renderer) FillBounds(ctx *render.Context, bb math32.Box2, clr image.Image) {
	rf := &rs.Raster.Filler
	rf.SetColor(clr)
	m := ctx.Cumulative
	rf.Start(m.MulPoint(math32.Vec2(bb.Min.X, bb.Min.Y)).ToFixed())
	rf.Line(m.MulPoint(math32.Vec2(bb.Max.X, bb.Min.Y)).ToFixed())
	rf.Line(m.MulPoint(math32.Vec2(bb.Max.X, bb.Max.Y)).ToFixed())
	rf.Line(m.MulPoint(math32.Vec2(bb.Min.X, bb.Max.Y)).ToFixed())
	rf.Stop(true)
	rf.Draw()
	rf.Clear()
}

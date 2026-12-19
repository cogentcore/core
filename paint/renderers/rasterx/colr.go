// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx

import (
	"image"
	"image/color"
	"math"
	"slices"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/renderers/rasterx/scan"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/opentype"
	"github.com/cogentcore/typesetting/font/opentype/tables"
)

// colrMaxDepth is the maximum nesting of paint tables drawn,
// which stops cycles (that fonts must not have, but might).
const colrMaxDepth = 64

// foregroundPaletteIndex is the palette index that means the text color.
const foregroundPaletteIndex = 0xFFFF

// colrPainter draws the paint graph of a color glyph from
// a COLR table (version 0 or 1) into a premultiplied RGBA image.
// All of its images have their origin at (0,0) and the same size;
// the transform given to paint maps font units to their pixels.
// Masks (clips) are alpha slices of the same size, nil for none.
type colrPainter struct {
	face    *font.Face
	palette []tables.ColorRecord

	// fg is the foreground (text) color, for palette index 0xFFFF.
	fg color.RGBA

	// usedFG records whether fg was used, so a cached image
	// depends on the text color.
	usedFG bool

	w, h int

	// for rasterizing outlines into masks
	scratch *image.RGBA
	spanner *scan.ImgSpanner
	filler  *Filler

	layers []*image.RGBA // free layers
	masks  [][]uint8     // free masks
	depth  int
}

// newColrPainter returns a painter for images of the given size.
func newColrPainter(face *font.Face, fg color.RGBA, w, h int) *colrPainter {
	cp := &colrPainter{face: face, fg: fg, w: w, h: h}
	if len(face.CPAL) > 0 {
		cp.palette = face.CPAL[0]
	}
	cp.scratch = image.NewRGBA(image.Rect(0, 0, w, h))
	cp.spanner = scan.NewImgSpanner(cp.scratch)
	cp.spanner.SetColor(colors.Uniform(color.Black))
	sc := scan.NewScanner(cp.spanner, w, h)
	sc.SetClip(cp.scratch.Bounds())
	cp.filler = NewFiller(w, h, sc)
	cp.filler.SetWinding(true)
	return cp
}

// render draws the given color glyph paint, with the transform m from
// font units (y up) to pixels of a new image, which it returns.
func (cp *colrPainter) render(paint tables.PaintTable, gid tables.GlyphID, m math32.Matrix2) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, cp.w, cp.h))
	var mask []uint8
	if cb, ok := cp.face.COLR.ClipList.Search(gid); ok {
		mask = cp.clipBoxMask(cb, m, nil)
	}
	cp.paint(paint, dst, m, mask)
	return dst
}

// layer returns a cleared layer image.
func (cp *colrPainter) layer() *image.RGBA {
	if n := len(cp.layers); n > 0 {
		l := cp.layers[n-1]
		cp.layers = cp.layers[:n-1]
		clear(l.Pix)
		return l
	}
	return image.NewRGBA(image.Rect(0, 0, cp.w, cp.h))
}

func (cp *colrPainter) freeLayer(l *image.RGBA) {
	cp.layers = append(cp.layers, l)
}

func (cp *colrPainter) freeMask(m []uint8) {
	if m != nil {
		cp.masks = append(cp.masks, m)
	}
}

// color returns the premultiplied color of the given palette index
// with the given alpha multiplier.
func (cp *colrPainter) color(index uint16, alpha float32) [4]float32 {
	var c color.RGBA
	if index == foregroundPaletteIndex {
		cp.usedFG = true
		c = cp.fg
		// fg is premultiplied: unpremultiply
		if c.A > 0 && c.A < 255 {
			c = color.RGBA{uint8(int(c.R) * 255 / int(c.A)), uint8(int(c.G) * 255 / int(c.A)), uint8(int(c.B) * 255 / int(c.A)), c.A}
		}
	} else if int(index) < len(cp.palette) {
		r := cp.palette[index]
		c = color.RGBA{r.Red, r.Green, r.Blue, r.Alpha}
	}
	a := float32(c.A) / 255 * math32.Clamp(alpha, 0, 1)
	return [4]float32{float32(c.R) / 255 * a, float32(c.G) / 255 * a, float32(c.B) / 255 * a, a}
}

// f214 converts a 2.14 fixed point value to float.
func f214(v tables.Fixed214) float32 {
	return float32(v) / (1 << 14)
}

// paint draws p onto dst with source-over, within the mask if non-nil.
func (cp *colrPainter) paint(p tables.PaintTable, dst *image.RGBA, m math32.Matrix2, mask []uint8) {
	if cp.depth >= colrMaxDepth {
		return
	}
	cp.depth++
	defer func() { cp.depth-- }()

	switch p := p.(type) {
	case tables.PaintColrLayersResolved: // COLR version 0
		for _, l := range p {
			gm := cp.glyphMask(l.GlyphID, m, mask)
			if gm != nil {
				cp.fillSolid(dst, cp.color(l.PaletteIndex, 1), gm)
				cp.freeMask(gm)
			}
		}
	case tables.PaintColrLayers:
		layers, err := cp.face.COLR.LayerList.Resolve(p)
		if err != nil {
			return
		}
		cp.group(dst, mask, func(d *image.RGBA) {
			for _, l := range layers {
				cp.paint(l, d, m, nil)
			}
		})
	case tables.PaintSolid:
		cp.fillSolid(dst, cp.color(p.PaletteIndex, f214(p.Alpha)), mask)
	case tables.PaintVarSolid:
		cp.fillSolid(dst, cp.color(p.PaletteIndex, f214(p.Alpha)), mask)
	case tables.PaintLinearGradient:
		cp.linear(dst, m, mask, cp.colorLine(p.ColorLine.Extend, p.ColorLine.ColorStops, nil), p.X0, p.Y0, p.X1, p.Y1, p.X2, p.Y2)
	case tables.PaintVarLinearGradient:
		cp.linear(dst, m, mask, cp.colorLine(p.ColorLine.Extend, nil, p.ColorLine.ColorStops), p.X0, p.Y0, p.X1, p.Y1, p.X2, p.Y2)
	case tables.PaintRadialGradient:
		cp.radial(dst, m, mask, cp.colorLine(p.ColorLine.Extend, p.ColorLine.ColorStops, nil), p.X0, p.Y0, int16(p.Radius0), p.X1, p.Y1, int16(p.Radius1))
	case tables.PaintVarRadialGradient:
		cp.radial(dst, m, mask, cp.colorLine(p.ColorLine.Extend, nil, p.ColorLine.ColorStops), p.X0, p.Y0, int16(p.Radius0), p.X1, p.Y1, int16(p.Radius1))
	case tables.PaintSweepGradient:
		cp.sweep(dst, m, mask, cp.colorLine(p.ColorLine.Extend, p.ColorLine.ColorStops, nil), p.CenterX, p.CenterY, p.StartAngle, p.EndAngle)
	case tables.PaintVarSweepGradient:
		cp.sweep(dst, m, mask, cp.colorLine(p.ColorLine.Extend, nil, p.ColorLine.ColorStops), p.CenterX, p.CenterY, p.StartAngle, p.EndAngle)
	case tables.PaintGlyph:
		gm := cp.glyphMask(tables.GlyphID(p.GlyphID), m, mask)
		if gm != nil {
			cp.paint(p.Paint, dst, m, gm)
			cp.freeMask(gm)
		}
	case tables.PaintColrGlyph:
		gid := tables.GlyphID(p.GlyphID)
		child, ok := cp.face.COLR.Search(gid)
		if !ok {
			return
		}
		if cb, ok := cp.face.COLR.ClipList.Search(gid); ok {
			cm := cp.clipBoxMask(cb, m, mask)
			cp.paint(child, dst, m, cm)
			cp.freeMask(cm)
			return
		}
		cp.paint(child, dst, m, mask)
	case tables.PaintComposite:
		bd := cp.layer()
		cp.paint(p.BackdropPaint, bd, m, nil)
		src := cp.layer()
		cp.paint(p.SourcePaint, src, m, nil)
		compositeLayers(bd, src, p.CompositeMode)
		cp.freeLayer(src)
		drawOverMask(dst, bd, mask)
		cp.freeLayer(bd)
	default:
		if t, child, ok := paintTransform(p); ok {
			cp.paint(child, dst, m.Mul(t), mask)
		}
	}
}

// paintTransform returns the transform and child paint of
// a transform paint, and false for other paints.
func paintTransform(p tables.PaintTable) (math32.Matrix2, tables.PaintTable, bool) {
	affine := func(xx, yx, xy, yy, dx, dy float32) math32.Matrix2 {
		return math32.Matrix2{XX: xx, YX: yx, XY: xy, YY: yy, X0: dx, Y0: dy}
	}
	scale := func(sx, sy float32, cx, cy int16) math32.Matrix2 {
		return math32.Matrix2{XX: sx, YY: sy, X0: float32(cx) * (1 - sx), Y0: float32(cy) * (1 - sy)}
	}
	around := func(t math32.Matrix2, cx, cy int16) math32.Matrix2 {
		return math32.Translate2D(float32(cx), float32(cy)).Mul(t).Mul(math32.Translate2D(-float32(cx), -float32(cy)))
	}
	rotate := func(a tables.Fixed214) math32.Matrix2 {
		s, c := math.Sincos(float64(f214(a)) * math.Pi)
		return affine(float32(c), float32(s), -float32(s), float32(c), 0, 0)
	}
	skew := func(xa, ya tables.Fixed214) math32.Matrix2 {
		tx := float32(math.Tan(float64(-f214(xa)) * math.Pi))
		ty := float32(math.Tan(float64(f214(ya)) * math.Pi))
		return affine(1, ty, tx, 1, 0, 0)
	}
	switch p := p.(type) {
	case tables.PaintTransform:
		t := p.Transform
		return affine(t.Xx, t.Yx, t.Xy, t.Yy, t.Dx, t.Dy), p.Paint, true
	case tables.PaintVarTransform:
		t := p.Transform
		return affine(t.Xx, t.Yx, t.Xy, t.Yy, t.Dx, t.Dy), p.Paint, true
	case tables.PaintTranslate:
		return math32.Translate2D(float32(p.Dx), float32(p.Dy)), p.Paint, true
	case tables.PaintVarTranslate:
		return math32.Translate2D(float32(p.Dx), float32(p.Dy)), p.Paint, true
	case tables.PaintScale:
		return scale(f214(p.ScaleX), f214(p.ScaleY), 0, 0), p.Paint, true
	case tables.PaintVarScale:
		return scale(f214(p.ScaleX), f214(p.ScaleY), 0, 0), p.Paint, true
	case tables.PaintScaleAroundCenter:
		return scale(f214(p.ScaleX), f214(p.ScaleY), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintVarScaleAroundCenter:
		return scale(f214(p.ScaleX), f214(p.ScaleY), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintScaleUniform:
		return scale(f214(p.Scale), f214(p.Scale), 0, 0), p.Paint, true
	case tables.PaintVarScaleUniform:
		return scale(f214(p.Scale), f214(p.Scale), 0, 0), p.Paint, true
	case tables.PaintScaleUniformAroundCenter:
		return scale(f214(p.Scale), f214(p.Scale), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintVarScaleUniformAroundCenter:
		return scale(f214(p.Scale), f214(p.Scale), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintRotate:
		return rotate(p.Angle), p.Paint, true
	case tables.PaintVarRotate:
		return rotate(p.Angle), p.Paint, true
	case tables.PaintRotateAroundCenter:
		return around(rotate(p.Angle), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintVarRotateAroundCenter:
		return around(rotate(p.Angle), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintSkew:
		return skew(p.XSkewAngle, p.YSkewAngle), p.Paint, true
	case tables.PaintVarSkew:
		return skew(p.XSkewAngle, p.YSkewAngle), p.Paint, true
	case tables.PaintSkewAroundCenter:
		return around(skew(p.XSkewAngle, p.YSkewAngle), p.CenterX, p.CenterY), p.Paint, true
	case tables.PaintVarSkewAroundCenter:
		return around(skew(p.XSkewAngle, p.YSkewAngle), p.CenterX, p.CenterY), p.Paint, true
	}
	return math32.Matrix2{}, nil, false
}

// group runs fn to draw onto dst directly if there is no mask,
// and otherwise onto a new layer drawn onto dst within the mask.
func (cp *colrPainter) group(dst *image.RGBA, mask []uint8, fn func(d *image.RGBA)) {
	if mask == nil {
		fn(dst)
		return
	}
	l := cp.layer()
	fn(l)
	drawOverMask(dst, l, mask)
	cp.freeLayer(l)
}

// rasterMask returns the mask of the path that addPath adds to
// the filler, multiplied by the given mask if it is non-nil.
// It returns nil if the mask is empty.
func (cp *colrPainter) rasterMask(mask []uint8, addPath func(f *Filler)) []uint8 {
	clear(cp.scratch.Pix)
	f := cp.filler
	f.Clear()
	addPath(f)
	f.Draw()
	f.Clear()
	var out []uint8
	if n := len(cp.masks); n > 0 {
		out = cp.masks[n-1]
		cp.masks = cp.masks[:n-1]
	} else {
		out = make([]uint8, cp.w*cp.h)
	}
	pix := cp.scratch.Pix
	any := false
	for i := range out {
		a := pix[4*i+3]
		if mask != nil && a != 0 {
			a = uint8((uint32(a)*uint32(mask[i]) + 127) / 255)
		}
		out[i] = a
		any = any || a != 0
	}
	if !any {
		cp.freeMask(out)
		return nil
	}
	return out
}

// glyphMask returns the mask of the outline of the given glyph,
// multiplied by the given mask if non-nil, or nil if it is empty.
func (cp *colrPainter) glyphMask(gid tables.GlyphID, m math32.Matrix2, mask []uint8) []uint8 {
	outline, ok := cp.face.GlyphDataOutline(font.GID(gid))
	if !ok || len(outline.Segments) == 0 {
		return nil
	}
	return cp.rasterMask(mask, func(f *Filler) {
		pt := func(p opentype.SegmentPoint) math32.Vector2 {
			return m.MulPoint(math32.Vec2(p.X, p.Y))
		}
		started := false
		for _, s := range outline.Segments {
			p0 := pt(s.Args[0])
			switch s.Op {
			case opentype.SegmentOpMoveTo:
				if started {
					f.Stop(true)
				}
				f.Start(p0.ToFixed())
				started = true
			case opentype.SegmentOpLineTo:
				f.Line(p0.ToFixed())
			case opentype.SegmentOpQuadTo:
				f.QuadBezier(p0.ToFixed(), pt(s.Args[1]).ToFixed())
			case opentype.SegmentOpCubeTo:
				f.CubeBezier(p0.ToFixed(), pt(s.Args[1]).ToFixed(), pt(s.Args[2]).ToFixed())
			}
		}
		f.Stop(true)
	})
}

// clipBoxXY returns the corners of a clip box in font units.
func clipBoxXY(cb tables.ClipBox) (x0, y0, x1, y1 float32) {
	switch c := cb.(type) {
	case tables.ClipBoxFormat1:
		return float32(c.XMin), float32(c.YMin), float32(c.XMax), float32(c.YMax)
	case tables.ClipBoxFormat2:
		return float32(c.XMin), float32(c.YMin), float32(c.XMax), float32(c.YMax)
	}
	return
}

// clipBoxMask returns the mask of the given clip box.
func (cp *colrPainter) clipBoxMask(cb tables.ClipBox, m math32.Matrix2, mask []uint8) []uint8 {
	x0, y0, x1, y1 := clipBoxXY(cb)
	return cp.rasterMask(mask, func(f *Filler) {
		f.Start(m.MulPoint(math32.Vec2(x0, y0)).ToFixed())
		f.Line(m.MulPoint(math32.Vec2(x1, y0)).ToFixed())
		f.Line(m.MulPoint(math32.Vec2(x1, y1)).ToFixed())
		f.Line(m.MulPoint(math32.Vec2(x0, y1)).ToFixed())
		f.Stop(true)
	})
}

// fillSolid draws the premultiplied color c over dst within the mask.
func (cp *colrPainter) fillSolid(dst *image.RGBA, c [4]float32, mask []uint8) {
	if c[3] <= 0 {
		return
	}
	pix := dst.Pix
	for i := 0; i < cp.w*cp.h; i++ {
		ma := float32(1)
		if mask != nil {
			if mask[i] == 0 {
				continue
			}
			ma = float32(mask[i]) / 255
		}
		blendOver(pix[4*i:4*i+4], c, ma)
	}
}

// blendOver draws the premultiplied color c with coverage ma
// over the premultiplied RGBA pixel p.
func blendOver(p []uint8, c [4]float32, ma float32) {
	a := c[3] * ma
	ia := 1 - a
	p[0] = uint8(math32.Min(c[0]*ma*255+float32(p[0])*ia+0.5, 255))
	p[1] = uint8(math32.Min(c[1]*ma*255+float32(p[1])*ia+0.5, 255))
	p[2] = uint8(math32.Min(c[2]*ma*255+float32(p[2])*ia+0.5, 255))
	p[3] = uint8(math32.Min(a*255+float32(p[3])*ia+0.5, 255))
}

// drawOverMask draws src over dst within the mask, if non-nil.
func drawOverMask(dst, src *image.RGBA, mask []uint8) {
	sp, dp := src.Pix, dst.Pix
	for i := 0; i < len(sp); i += 4 {
		sa := sp[i+3]
		if sa == 0 {
			continue
		}
		ma := uint32(255)
		if mask != nil {
			ma = uint32(mask[i/4])
			if ma == 0 {
				continue
			}
		}
		if ma == 255 && sa == 255 {
			copy(dp[i:i+4], sp[i:i+4])
			continue
		}
		ia := 255*255 - uint32(sa)*ma
		for k := range 4 {
			dp[i+k] = uint8((uint32(sp[i+k])*ma*255 + uint32(dp[i+k])*ia + 255*255/2) / (255 * 255))
		}
	}
}

////////  Gradients

// colrStop is a color stop with a premultiplied color.
type colrStop struct {
	pos   float32
	color [4]float32
}

// colrColorLine is a color line of a gradient.
type colrColorLine struct {
	extend tables.Extend
	stops  []colrStop
}

// colorLine returns the color line for the given stops (one of which is nil).
func (cp *colrPainter) colorLine(extend tables.Extend, stops []tables.ColorStop, vstops []tables.VarColorStop) *colrColorLine {
	cl := &colrColorLine{extend: extend}
	for _, s := range stops {
		cl.stops = append(cl.stops, colrStop{f214(s.StopOffset), cp.color(s.PaletteIndex, f214(s.Alpha))})
	}
	for _, s := range vstops {
		cl.stops = append(cl.stops, colrStop{f214(s.StopOffset), cp.color(s.PaletteIndex, f214(s.Alpha))})
	}
	slices.SortStableFunc(cl.stops, func(a, b colrStop) int {
		switch {
		case a.pos < b.pos:
			return -1
		case a.pos > b.pos:
			return 1
		}
		return 0
	})
	return cl
}

// at returns the premultiplied color at position t,
// applying the extend mode outside of the stops.
func (cl *colrColorLine) at(t float32) [4]float32 {
	n := len(cl.stops)
	if n == 0 {
		return [4]float32{}
	}
	first, last := cl.stops[0].pos, cl.stops[n-1].pos
	if n == 1 {
		return cl.stops[0].color
	}
	span := last - first
	if span > 0 && cl.extend != tables.ExtendPad {
		u := (t - first) / span
		switch cl.extend {
		case tables.ExtendRepeat:
			u -= math32.Floor(u)
		case tables.ExtendReflect:
			u = math32.Mod(u, 2)
			if u < 0 {
				u += 2
			}
			if u > 1 {
				u = 2 - u
			}
		}
		t = first + u*span
	}
	if t <= first {
		return cl.stops[0].color
	}
	if t >= last {
		return cl.stops[n-1].color
	}
	for i := 1; i < n; i++ {
		s1 := cl.stops[i]
		if t > s1.pos {
			continue
		}
		s0 := cl.stops[i-1]
		d := s1.pos - s0.pos
		if d <= 0 {
			return s1.color
		}
		f := (t - s0.pos) / d
		var c [4]float32
		for k := range 4 {
			c[k] = s0.color[k] + f*(s1.color[k]-s0.color[k])
		}
		return c
	}
	return cl.stops[n-1].color
}

// fillGradient draws a gradient over dst within the mask, where
// tAt returns the color line position of a point in font units,
// and false where nothing is drawn.
func (cp *colrPainter) fillGradient(dst *image.RGBA, m math32.Matrix2, mask []uint8, cl *colrColorLine, tAt func(p math32.Vector2) (float32, bool)) {
	if len(cl.stops) == 0 {
		return
	}
	inv := m.Inverse()
	pix := dst.Pix
	for y := 0; y < cp.h; y++ {
		for x := 0; x < cp.w; x++ {
			i := y*cp.w + x
			ma := float32(1)
			if mask != nil {
				if mask[i] == 0 {
					continue
				}
				ma = float32(mask[i]) / 255
			}
			t, ok := tAt(inv.MulPoint(math32.Vec2(float32(x)+0.5, float32(y)+0.5)))
			if !ok {
				continue
			}
			c := cl.at(t)
			if c[3] <= 0 {
				continue
			}
			blendOver(pix[4*i:4*i+4], c, ma)
		}
	}
}

// linear draws a linear gradient: the color line runs from p0 to p1,
// with lines of constant color parallel to p0-p2.
func (cp *colrPainter) linear(dst *image.RGBA, m math32.Matrix2, mask []uint8, cl *colrColorLine, x0, y0, x1, y1, x2, y2 int16) {
	p0 := math32.Vec2(float32(x0), float32(y0))
	p1 := math32.Vec2(float32(x1), float32(y1))
	p2 := math32.Vec2(float32(x2), float32(y2))
	// p3 is p1 projected onto the line through p0 perpendicular to p0-p2
	d := p2.Sub(p0)
	perp := math32.Vec2(d.Y, -d.X)
	v := p1.Sub(p0)
	if pl := perp.LengthSquared(); pl > 0 {
		v = perp.MulScalar(v.Dot(perp) / pl)
	}
	vl := v.LengthSquared()
	if vl == 0 {
		return
	}
	cp.fillGradient(dst, m, mask, cl, func(p math32.Vector2) (float32, bool) {
		return p.Sub(p0).Dot(v) / vl, true
	})
}

// radial draws a two point conical gradient: the color line runs
// from the circle at c0 with radius r0 to the circle at c1 with radius r1.
func (cp *colrPainter) radial(dst *image.RGBA, m math32.Matrix2, mask []uint8, cl *colrColorLine, x0, y0, r0i, x1, y1, r1i int16) {
	c0 := math32.Vec2(float32(x0), float32(y0))
	c1 := math32.Vec2(float32(x1), float32(y1))
	r0, r1 := float32(r0i), float32(r1i)
	cd := c1.Sub(c0)
	dr := r1 - r0
	a := cd.Dot(cd) - dr*dr
	if cd.LengthSquared() == 0 && dr == 0 {
		return
	}
	// The circle at t has center c0 + t*cd and radius r0 + t*dr;
	// the color at p is that of the largest t with p on the circle and radius >= 0.
	cp.fillGradient(dst, m, mask, cl, func(p math32.Vector2) (float32, bool) {
		pd := p.Sub(c0)
		b := pd.Dot(cd) + r0*dr
		c := pd.Dot(pd) - r0*r0
		if math32.Abs(a) < 1e-6 {
			if b == 0 {
				return 0, false
			}
			t := c / (2 * b)
			return t, r0+t*dr >= 0
		}
		disc := b*b - a*c
		if disc < 0 {
			return 0, false
		}
		sq := math32.Sqrt(disc)
		t1, t2 := (b+sq)/a, (b-sq)/a
		if t1 < t2 {
			t1, t2 = t2, t1
		}
		if r0+t1*dr >= 0 {
			return t1, true
		}
		if r0+t2*dr >= 0 {
			return t2, true
		}
		return 0, false
	})
}

// sweep draws a sweep (conic) gradient around the given center, with the
// color line running counter-clockwise from the start to the end angle.
// The angles are in half turns, offset by -1 (as stored in the font).
func (cp *colrPainter) sweep(dst *image.RGBA, m math32.Matrix2, mask []uint8, cl *colrColorLine, cx, cy int16, start, end tables.Fixed214) {
	c := math32.Vec2(float32(cx), float32(cy))
	sa := (f214(start) + 1) * 180
	ea := (f214(end) + 1) * 180
	if sa == ea && cl.extend != tables.ExtendPad {
		return
	}
	cp.fillGradient(dst, m, mask, cl, func(p math32.Vector2) (float32, bool) {
		d := p.Sub(c)
		ang := math32.Atan2(d.Y, d.X) * 180 / math32.Pi
		if ang < 0 {
			ang += 360
		}
		if sa == ea { // pad: before start is the first color, after it the last
			if ang < sa {
				return -1, true
			}
			return 2, true
		}
		return (ang - sa) / (ea - sa), true
	})
}

////////  Composite

// compositeLayers composites src onto dst (the backdrop) with the given mode.
func compositeLayers(dst, src *image.RGBA, mode tables.CompositeMode) {
	dp, sp := dst.Pix, src.Pix
	for i := 0; i < len(dp); i += 4 {
		var s, d [4]float32
		for k := range 4 {
			s[k] = float32(sp[i+k]) / 255
			d[k] = float32(dp[i+k]) / 255
		}
		o := compositePixel(s, d, mode)
		for k := range 4 {
			dp[i+k] = uint8(math32.Clamp(o[k], 0, 1)*255 + 0.5)
		}
	}
}

// compositePixel composites premultiplied source s onto backdrop d.
func compositePixel(s, d [4]float32, mode tables.CompositeMode) [4]float32 {
	as, ad := s[3], d[3]
	pd := func(fs, fd float32) (o [4]float32) { // Porter-Duff with factors
		for k := range 4 {
			o[k] = s[k]*fs + d[k]*fd
		}
		return
	}
	switch mode {
	case tables.CompositeClear:
		return [4]float32{}
	case tables.CompositeSrc:
		return s
	case tables.CompositeDest:
		return d
	case tables.CompositeSrcOver:
		return pd(1, 1-as)
	case tables.CompositeDestOver:
		return pd(1-ad, 1)
	case tables.CompositeSrcIn:
		return pd(ad, 0)
	case tables.CompositeDestIn:
		return pd(0, as)
	case tables.CompositeSrcOut:
		return pd(1-ad, 0)
	case tables.CompositeDestOut:
		return pd(0, 1-as)
	case tables.CompositeSrcAtop:
		return pd(ad, 1-as)
	case tables.CompositeDestAtop:
		return pd(1-ad, as)
	case tables.CompositeXor:
		return pd(1-ad, 1-as)
	case tables.CompositePlus:
		return pd(1, 1)
	}
	// blend modes: unpremultiply, blend, then source-over
	var cs, cb [3]float32
	for k := range 3 {
		if as > 0 {
			cs[k] = s[k] / as
		}
		if ad > 0 {
			cb[k] = d[k] / ad
		}
	}
	b := blendColors(cs, cb, mode)
	var o [4]float32
	for k := range 3 {
		o[k] = s[k]*(1-ad) + d[k]*(1-as) + as*ad*b[k]
	}
	o[3] = as + ad - as*ad
	return o
}

// blendColors returns the blend of unpremultiplied source cs and backdrop cb,
// as in the W3C Compositing and Blending spec.
func blendColors(cs, cb [3]float32, mode tables.CompositeMode) [3]float32 {
	sep := func(f func(s, b float32) float32) (o [3]float32) {
		for k := range 3 {
			o[k] = f(cs[k], cb[k])
		}
		return
	}
	multiply := func(s, b float32) float32 { return s * b }
	screen := func(s, b float32) float32 { return s + b - s*b }
	hardLight := func(s, b float32) float32 {
		if s <= 0.5 {
			return multiply(2*s, b)
		}
		return screen(2*s-1, b)
	}
	switch mode {
	case tables.CompositeScreen:
		return sep(screen)
	case tables.CompositeOverlay:
		return sep(func(s, b float32) float32 { return hardLight(b, s) })
	case tables.CompositeDarken:
		return sep(math32.Min)
	case tables.CompositeLighten:
		return sep(math32.Max)
	case tables.CompositeColorDodge:
		return sep(func(s, b float32) float32 {
			if b == 0 {
				return 0
			}
			if s >= 1 {
				return 1
			}
			return math32.Min(1, b/(1-s))
		})
	case tables.CompositeColorBurn:
		return sep(func(s, b float32) float32 {
			if b >= 1 {
				return 1
			}
			if s <= 0 {
				return 0
			}
			return 1 - math32.Min(1, (1-b)/s)
		})
	case tables.CompositeHardLight:
		return sep(hardLight)
	case tables.CompositeSoftLight:
		return sep(func(s, b float32) float32 {
			if s <= 0.5 {
				return b - (1-2*s)*b*(1-b)
			}
			var d float32
			if b <= 0.25 {
				d = ((16*b-12)*b + 4) * b
			} else {
				d = math32.Sqrt(b)
			}
			return b + (2*s-1)*(d-b)
		})
	case tables.CompositeDifference:
		return sep(func(s, b float32) float32 { return math32.Abs(b - s) })
	case tables.CompositeExclusion:
		return sep(func(s, b float32) float32 { return b + s - 2*b*s })
	case tables.CompositeMultiply:
		return sep(multiply)
	case tables.CompositeHslHue:
		return setLum(setSat(cs, sat(cb)), lum(cb))
	case tables.CompositeHslSaturation:
		return setLum(setSat(cb, sat(cs)), lum(cb))
	case tables.CompositeHslColor:
		return setLum(cs, lum(cb))
	case tables.CompositeHslLuminosity:
		return setLum(cb, lum(cs))
	}
	return cs // unknown mode: normal
}

func lum(c [3]float32) float32 {
	return 0.3*c[0] + 0.59*c[1] + 0.11*c[2]
}

func clipColor(c [3]float32) [3]float32 {
	l := lum(c)
	n := min(c[0], c[1], c[2])
	x := max(c[0], c[1], c[2])
	for k := range 3 {
		if n < 0 && l != n {
			c[k] = l + (c[k]-l)*l/(l-n)
		}
		if x > 1 && x != l {
			c[k] = l + (c[k]-l)*(1-l)/(x-l)
		}
	}
	return c
}

func setLum(c [3]float32, l float32) [3]float32 {
	d := l - lum(c)
	return clipColor([3]float32{c[0] + d, c[1] + d, c[2] + d})
}

func sat(c [3]float32) float32 {
	return max(c[0], c[1], c[2]) - min(c[0], c[1], c[2])
}

func setSat(c [3]float32, s float32) [3]float32 {
	n := min(c[0], c[1], c[2])
	x := max(c[0], c[1], c[2])
	var o [3]float32
	if x > n {
		for k := range 3 {
			o[k] = (c[k] - n) * s / (x - n)
		}
	}
	return o
}

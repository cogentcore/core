// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package rasterx renders to images by rasterizing paths and text.
package rasterx

import (
	"image"
	"image/color"
	"slices"

	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/pimage"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/paint/renderers/rasterx/scan"
	"cogentcore.org/core/styles/units"
)

// Renderer is the rasterx renderer.
type Renderer struct {
	size  math32.Vector2
	image *image.RGBA

	// Path is the current path.
	Path Path

	// rasterizer -- stroke / fill rendering engine from raster
	Raster *Dasher

	// scan scanner
	Scanner *scan.Scanner

	// scan spanner
	ImgSpanner *scan.ImgSpanner

	// layers are the layers of the contexts that are pushed (see layer.go).
	layers []layer

	// freeLayers are the images of layers that can be used again.
	freeLayers []*image.RGBA

	// textColor is the last uniform text color, of textRGBA (see uniform).
	textColor image.Image
	textRGBA  color.RGBA
}

func New(size math32.Vector2) render.Renderer {
	rs := &Renderer{}
	rs.SetSize(units.UnitDot, size)
	return rs
}

func (rs *Renderer) Image() image.Image { return rs.image }
func (rs *Renderer) Source() []byte     { return nil }

func (rs *Renderer) Size() (units.Units, math32.Vector2) {
	return units.UnitDot, rs.size
}

func (rs *Renderer) SetSize(un units.Units, size math32.Vector2) {
	if rs.size == size {
		return
	}
	rs.size = size
	psz := size.ToPointCeil()
	rs.image = image.NewRGBA(image.Rectangle{Max: psz})
	rs.ImgSpanner = scan.NewImgSpanner(rs.image)
	rs.Scanner = scan.NewScanner(rs.ImgSpanner, psz.X, psz.Y)
	rs.Raster = NewDasher(psz.X, psz.Y, rs.Scanner)
	rs.layers = nil
	rs.freeLayers = nil
}

// Render is the main rendering function.
func (rs *Renderer) Render(r render.Render) render.Renderer {
	rs.renderItems(r)
	for len(rs.layers) > 0 { // contexts that are not popped
		rs.popContext()
	}
	return rs
}

// renderItems renders the given items.
func (rs *Renderer) renderItems(r render.Render) {
	for _, ri := range r {
		switch x := ri.(type) {
		case *render.Path:
			rs.RenderPath(x)
		case *pimage.Params:
			x.Render(rs.image)
		case *render.Text:
			rs.RenderText(x)
		case *render.ContextPush:
			rs.pushContext(&x.Context)
		case *render.ContextPop:
			rs.popContext()
		}
	}
}

func (rs *Renderer) RenderPath(pt *render.Path) {
	p := pt.Path
	if !ppath.ArcToCubeImmediate {
		p = p.ReplaceArcs()
	}
	pc := &pt.Context
	clip := pc.Bounds.Rect.ToRect()
	if clip.Empty() { // all clipped (the scanner does not clip with an empty clip)
		return
	}
	rs.Scanner.SetClip(clip)
	PathToRasterx(&rs.Path, p, pt.Context.Cumulative, math32.Vector2{})
	rs.Fill(pt)
	rs.Stroke(pt)
	rs.Path.Clear()
	rs.Raster.Clear()
}

// PathToRasterx adds the given path to the given [Adder], translated by the
// given offset, which is in the coordinates of the path, and then
// transformed by the given matrix.
func PathToRasterx(rs Adder, p ppath.Path, m math32.Matrix2, off math32.Vector2) {
	m = m.Mul(math32.Translate2D(off.X, off.Y))
	for s := p.Scanner(); s.Scan(); {
		cmd := s.Cmd()
		end := m.MulPoint(s.End())
		switch cmd {
		case ppath.MoveTo:
			rs.Start(end.ToFixed())
		case ppath.LineTo:
			rs.Line(end.ToFixed())
		case ppath.QuadTo:
			cp1 := m.MulPoint(s.CP1())
			rs.QuadBezier(cp1.ToFixed(), end.ToFixed())
		case ppath.CubeTo:
			cp1 := m.MulPoint(s.CP1())
			cp2 := m.MulPoint(s.CP2())
			rs.CubeBezier(cp1.ToFixed(), cp2.ToFixed(), end.ToFixed())
		case ppath.Close:
			rs.Stop(true)
		}
	}
}

func (rs *Renderer) Stroke(pt *render.Path) {
	pc := &pt.Context
	sty := &pc.Style
	if !sty.HasStroke() {
		return
	}

	dash := slices.Clone(sty.Stroke.Dashes)
	if dash != nil {
		scx, scy := pc.Cumulative.ExtractScale()
		sc := 0.5 * (math32.Abs(scx) + math32.Abs(scy))
		for i := range dash {
			dash[i] *= sc
		}
	}

	sw := rs.StrokeWidth(pt)
	// A stroke is always filled by the nonzero rule: its outline overlaps
	// itself at sharp joins, where an evenodd fill (as of the path, which
	// the filler shared with the stroker keeps) would leave holes.
	rs.Raster.SetWinding(true)
	rs.Raster.SetStroke(
		math32.ToFixed(sw),
		math32.ToFixed(sty.Stroke.MiterLimit),
		capfunc(sty.Stroke.Cap), nil, nil, joinmode(sty.Stroke.Join),
		dash, 0)
	rs.Path.AddTo(rs.Raster)
	rs.SetColor(rs.Raster, pc, sty.Stroke.Color, sty.Stroke.Opacity)
	rs.Raster.Draw()
}

func (rs *Renderer) SetColor(sc Scanner, pc *render.Context, clr image.Image, opacity float32) {
	if g, ok := clr.(gradient.Gradient); ok {
		fbox := sc.GetPathExtent()
		lastRenderBBox := image.Rectangle{Min: image.Point{fbox.Min.X.Floor(), fbox.Min.Y.Floor()},
			Max: image.Point{fbox.Max.X.Ceil(), fbox.Max.Y.Ceil()}}
		g.Update(opacity, math32.B2FromRect(lastRenderBBox), pc.Cumulative)
		sc.SetColor(clr)
	} else {
		if opacity < 1 {
			sc.SetColor(gradient.ApplyOpacity(clr, opacity))
		} else {
			sc.SetColor(clr)
		}
	}
}

// Fill fills the current path with the current color. Open subpaths
// are implicitly closed. The path is preserved after this operation.
func (rs *Renderer) Fill(pt *render.Path) {
	pc := &pt.Context
	sty := &pc.Style
	if !sty.HasFill() {
		return
	}
	rf := &rs.Raster.Filler
	rf.SetWinding(sty.Fill.Rule == ppath.NonZero)
	rs.Path.AddTo(rf)
	rs.SetColor(rf, pc, sty.Fill.Color, sty.Fill.Opacity)
	rf.Draw()
	rf.Clear()
}

func MeanScale(m math32.Matrix2) float32 {
	scx, scy := m.ExtractScale()
	return 0.5 * (math32.Abs(scx) + math32.Abs(scy))
}

// StrokeWidth obtains the current stoke width subject to transform (or not
// depending on VecEffNonScalingStroke)
func (rs *Renderer) StrokeWidth(pt *render.Path) float32 {
	pc := &pt.Context
	sty := &pc.Style
	dw := sty.Stroke.Width.Dots
	if dw == 0 {
		return dw
	}
	if sty.VectorEffect == ppath.VectorEffectNonScalingStroke {
		return dw
	}
	sc := MeanScale(pt.Context.Cumulative)
	return sc * dw
}

func capfunc(st ppath.Caps) CapFunc {
	switch st {
	case ppath.CapButt:
		return ButtCap
	case ppath.CapRound:
		return RoundCap
	case ppath.CapSquare:
		return SquareCap
	}
	return nil
}

func joinmode(st ppath.Joins) JoinMode {
	switch st {
	case ppath.JoinMiter:
		return Miter
	case ppath.JoinMiterClip:
		return MiterClip
	case ppath.JoinRound:
		return Round
	case ppath.JoinBevel:
		return Bevel
	case ppath.JoinArcs:
		return Arc
	case ppath.JoinArcsClip:
		return ArcClip
	}
	return Arc
}

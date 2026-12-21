// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"image"
	"image/color"
	"math"

	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/renderers/rasterx"
)

// patternColor is the color of the Pattern color space: a pattern,
// which is made at painting time, with the current transform.
type patternColor struct {
	obj   Object
	space colorSpace
	comps []float64
}

// shadingStops is the number of stops sampled from shading functions.
const shadingStops = 64

// shading returns the gradient of a shading (axial or radial), with
// its coordinates in shading space, or nil for an unsupported type.
func (r *renderer) shading(o Object) (gradient.Gradient, Dict) {
	f := r.doc.File
	var d Dict
	switch x := f.Resolve(o).(type) {
	case Dict:
		d = x
	case *Stream:
		d = x.Dict
	default:
		return nil, nil
	}
	typ, _ := Int(f.Resolve(d["ShadingType"]))
	if typ != 2 && typ != 3 {
		return nil, d
	}
	cs := r.colorSpace(d["ColorSpace"])
	fn := f.function(d["Function"])
	coords := f.floats(d["Coords"])
	dom := f.floats(d["Domain"])
	if len(dom) < 2 {
		dom = []float64{0, 1}
	}
	colorAt := func(t float64) color.RGBA {
		if fn == nil {
			return cs.rgba(cs.initial())
		}
		return cs.rgba(fn.eval([]float64{t}))
	}
	var g gradient.Gradient
	var base *gradient.Base
	if typ == 2 {
		if len(coords) < 4 {
			return nil, d
		}
		l := gradient.NewLinear()
		l.Start = math32.Vec2(float32(coords[0]), float32(coords[1]))
		l.End = math32.Vec2(float32(coords[2]), float32(coords[3]))
		g, base = l, &l.Base
	} else {
		if len(coords) < 6 {
			return nil, d
		}
		rg := gradient.NewRadial()
		rg.Center = math32.Vec2(float32(coords[3]), float32(coords[4]))
		rg.Focal = math32.Vec2(float32(coords[0]), float32(coords[1]))
		rg.Radius = math32.Vec2(float32(coords[5]), float32(coords[5]))
		g, base = rg, &rg.Base
	}
	base.Units = gradient.UserSpaceOnUse
	base.Stops = nil
	r0 := 0.0
	if typ == 3 && coords[5] > 0 {
		r0 = coords[2] / coords[5]
	}
	for i := range shadingStops {
		t := float64(i) / (shadingStops - 1)
		pos := r0 + t*(1-r0)
		base.Stops = append(base.Stops, gradient.Stop{Color: colorAt(dom[0] + t*(dom[1]-dom[0])), Pos: float32(pos), Opacity: 1})
	}
	return g, d
}

// shade paints a shading (sh) over the current clip.
func (r *renderer) shade(o Object) {
	g, d := r.shading(o)
	if g == nil {
		return
	}
	g.AsBase().Transform = math32.Identity2()
	p := r.pageBoxUser()
	if bb := r.doc.File.floats(d["BBox"]); len(bb) == 4 {
		p = nil
		x0, y0, x1, y1 := float32(bb[0]), float32(bb[1]), float32(bb[2]), float32(bb[3])
		p.MoveTo(x0, y0)
		p.LineTo(x1, y0)
		p.LineTo(x1, y1)
		p.LineTo(x0, y1)
		p.Close()
	}
	r.fillPathImage(p, g)
}

// pattern returns the color of a pattern of the Pattern color space,
// which is made when it is painted.
func (r *renderer) pattern(o Object, cs colorSpace, comps []float64) image.Image {
	if o == nil {
		return nil
	}
	ps, _ := cs.(*patternSpace)
	pc := &patternColor{obj: o, comps: comps}
	if ps != nil {
		pc.space = ps.under
	}
	return pc
}

// patternImage returns the image of a pattern color for painting with
// the current transform.
func (r *renderer) patternImage(pcol *patternColor) image.Image {
	f := r.doc.File
	var d Dict
	var st *Stream
	switch x := f.Resolve(pcol.obj).(type) {
	case Dict:
		d = x
	case *Stream:
		d, st = x.Dict, x
	default:
		return nil
	}
	pm := math32.Identity2()
	if m := f.floats(d["Matrix"]); len(m) == 6 {
		pm = matrixArgs(m)
	}
	typ, _ := Int(f.Resolve(d["PatternType"]))
	if typ == 2 {
		g, _ := r.shading(d["Shading"])
		if g == nil {
			return nil
		}
		// the pattern space is relative to the default user space
		// of the page, and the gradient to the current user space.
		g.AsBase().Transform = r.gs.ctm.Inverse().Mul(pm)
		return g
	}
	if st == nil {
		return nil
	}
	return r.tilingPattern(st, d, pm, pcol)
}

// tileImage is an image that tiles a pattern cell over the device.
type tileImage struct {
	tile         *image.RGBA
	inv          math32.Matrix2 // device to pattern space
	bbox         math32.Box2
	xstep, ystep float32
	sx, sy       float32 // pattern space to tile pixels
}

func (t *tileImage) ColorModel() color.Model { return color.RGBAModel }
func (t *tileImage) Bounds() image.Rectangle {
	return image.Rect(-1e9, -1e9, 1e9, 1e9)
}
func (t *tileImage) At(x, y int) color.Color {
	p := t.inv.MulPoint(math32.Vec2(float32(x)+0.5, float32(y)+0.5))
	u := p.X - t.bbox.Min.X
	v := p.Y - t.bbox.Min.Y
	if t.xstep != 0 {
		u -= t.xstep * math32.Floor(u/t.xstep)
	}
	if t.ystep != 0 {
		v -= t.ystep * math32.Floor(v/t.ystep)
	}
	sz := t.bbox.Size()
	if u < 0 || v < 0 || u >= sz.X || v >= sz.Y {
		return color.RGBA{}
	}
	px := int(u * t.sx)
	py := int((sz.Y - v) * t.sy)
	return t.tile.RGBAAt(px, py)
}

// tilingPattern returns the image of a tiling pattern.
func (r *renderer) tilingPattern(st *Stream, d Dict, pm math32.Matrix2, pcol *patternColor) image.Image {
	f := r.doc.File
	bb := f.floats(d["BBox"])
	if len(bb) < 4 || r.depth >= maxDepth {
		return nil
	}
	bbox := math32.B2(float32(math.Min(bb[0], bb[2])), float32(math.Min(bb[1], bb[3])), float32(math.Max(bb[0], bb[2])), float32(math.Max(bb[1], bb[3])))
	xs, _ := Float(f.Resolve(d["XStep"]))
	ys, _ := Float(f.Resolve(d["YStep"]))
	full := r.pc.Context().Cumulative.Mul(r.base).Mul(pm)
	sc := meanScale(full)
	sz := bbox.Size()
	if sz.X <= 0 || sz.Y <= 0 || sc <= 0 {
		return nil
	}
	// the tile, at the device resolution, of at most 1024 pixels
	sc = min(sc, 1024/max(sz.X, sz.Y))
	tw, th := max(1, int(math32.Ceil(sz.X*sc))), max(1, int(math32.Ceil(sz.Y*sc)))
	tpc := paint.NewPainter(math32.Vec2(float32(tw), float32(th)))
	sub := &renderer{doc: r.doc, page: r.page, pc: tpc, depth: r.depth + 1}
	sub.base = math32.Matrix2{XX: sc, YY: -sc, X0: -bbox.Min.X * sc, Y0: bbox.Max.Y * sc}
	sub.initState()
	if pt, _ := Int(f.Resolve(d["PaintType"])); pt == 2 && pcol.space != nil { // uncolored
		sub.gs.fillSpace, sub.gs.strokeSpace = pcol.space, pcol.space
		sub.gs.fill, sub.gs.stroke = pcol.comps, pcol.comps
	}
	res, _ := f.Resolve(d["Resources"]).(Dict)
	sub.resources = append(append([]Dict{}, r.resources...), res)
	data, err := f.Decode(st)
	if err != nil {
		return nil
	}
	sub.run(data)
	rd := rasterx.New(math32.Vec2(float32(tw), float32(th)))
	img, ok := rd.Render(tpc.RenderDone()).Image().(*image.RGBA)
	if !ok {
		return nil
	}
	return &tileImage{tile: img, inv: full.Inverse(), bbox: bbox, xstep: float32(math.Abs(xs)), ystep: float32(math.Abs(ys)), sx: sc, sy: sc}
}

// patternColor is an image only to be stored as a color: it is
// replaced by its pattern image when painting.
func (p *patternColor) ColorModel() color.Model { return color.RGBAModel }
func (p *patternColor) Bounds() image.Rectangle {
	return image.Rect(-1e9, -1e9, 1e9, 1e9)
}
func (p *patternColor) At(x, y int) color.Color { return color.RGBA{128, 128, 128, 255} }

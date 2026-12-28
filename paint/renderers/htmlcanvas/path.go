// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This is adapted from https://github.com/tdewolff/canvas
// Copyright (c) 2015 Taco de Wolff, under an MIT License.

//go:build js

package htmlcanvas

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/render"
)

func (rs *Renderer) writePath(pt ppath.Path) {
	rs.ctx.Call("beginPath")
	for scanner := pt.Scanner(); scanner.Scan(); {
		end := scanner.End()
		switch scanner.Cmd() {
		case ppath.MoveTo:
			rs.ctx.Call("moveTo", end.X, end.Y)
		case ppath.LineTo:
			rs.ctx.Call("lineTo", end.X, end.Y)
		case ppath.QuadTo:
			cp := scanner.CP1()
			rs.ctx.Call("quadraticCurveTo", cp.X, cp.Y, end.X, end.Y)
		case ppath.CubeTo:
			cp1, cp2 := scanner.CP1(), scanner.CP2()
			rs.ctx.Call("bezierCurveTo", cp1.X, cp1.Y, cp2.X, cp2.Y, end.X, end.Y)
		case ppath.Close:
			rs.ctx.Call("closePath")
		}
	}
}

func (rs *Renderer) RenderPath(pt *render.Path) {
	if pt.Path.Empty() {
		return
	}
	style := &pt.Context.Style
	p := pt.Path
	if !ppath.ArcToCubeImmediate {
		p = p.ReplaceArcs() // writePath has no arcs
	}
	rs.setTransform(&pt.Context)

	if style.HasFill() || style.HasStroke() {
		rs.writePath(p)
	}

	rs.curRect = p.FastBounds().ToRect() // TODO: more performance optimized approach (such as only computing for gradients)?
	cum := pt.Context.Cumulative
	if style.HasFill() {
		fill, xf := rs.imageToStyleXf(style.Fill.Color, style.Fill.Opacity)
		rs.setFillStyle(fill)
		rs.withMatrix(cum, xf, func() { rs.ctx.Call("fill", style.Fill.Rule.String()) })
	}
	if style.HasStroke() {
		_, xf := rs.imageToStyleXf(style.Stroke.Color, style.Stroke.Opacity)
		stk := style.Stroke
		scale := math32.Sqrt(math32.Abs(cum.Det()))
		if scale != 1 {
			// note: this is a hack to get the effect of [ppath.VectorEffectNonScalingStroke]
			stk.Width.Dots /= scale
		}
		rs.setStrokeXf(&stk, xf)
		rs.withMatrix(cum, xf, func() { rs.ctx.Call("stroke") })
	}
}

// withMatrix calls fn with the canvas transform set to cum times xf,
// which is the transform of the coordinates of a gradient (the path
// drawn is not affected: it is transformed as it is written).
func (rs *Renderer) withMatrix(cum, xf math32.Matrix2, fn func()) {
	if xf.IsIdentity() {
		fn()
		return
	}
	rs.setMatrix(cum.Mul(xf))
	fn()
	rs.setMatrix(cum)
}

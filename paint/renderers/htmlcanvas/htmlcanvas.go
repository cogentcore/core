// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This is adapted from https://github.com/tdewolff/canvas
// Copyright (c) 2015 Taco de Wolff, under an MIT License.

//go:build js

// Package htmlcanvas renders to an HTML canvas element, on the web.
package htmlcanvas

import (
	"image"
	"image/draw"
	"syscall/js"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/pimage"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// Renderer is an HTML canvas renderer.
type Renderer struct {
	Canvas      js.Value
	ctx         js.Value
	size        math32.Vector2
	unitContext units.Context

	// curRect is the rectangle of the current object.
	curRect image.Rectangle

	// state is the part of the canvas context state that the renderer has
	// set, so that unchanged values are not set again, which is costly
	// for the font in particular.
	state canvasState

	// stateStack holds the states saved by [Renderer.PushContext].
	stateStack []canvasState

	// hexes holds the CSS color strings of colors, keyed by their RGBA values.
	hexes map[uint32]string

	// offscreen is whether the canvas was made by [NewImage],
	// in which case [Renderer.Image] returns its contents.
	offscreen bool
}

// canvasState is the part of the canvas context state that the renderer
// sets. Empty strings and a false hasTransform are unknown values.
type canvasState struct {
	fillStyle, strokeStyle, font string
	transform                    math32.Matrix2
	hasTransform                 bool
}

// New returns an HTMLCanvas renderer.
func New(size math32.Vector2) render.Renderer {
	rs := &Renderer{}
	rs.SetSize(units.UnitDot, size)
	return rs
}

func (rs *Renderer) Size() (units.Units, math32.Vector2) {
	return units.UnitDot, rs.size
}

func (rs *Renderer) SetSize(un units.Units, size math32.Vector2) {
	if rs.size == size {
		return
	}
	// TODO: truncate/round here? (HTML doesn't support fractional width/height)
	rs.size = size

	// TODO(newpaint):
	// rs.ctx.Call("clearRect", 0, 0, size.X, size.Y)
	// rs.ctx.Set("imageSmoothingQuality", "high")
}

// NewImage returns an HTMLCanvas renderer that renders to a new canvas
// element of the given size that is not in the document, so that the
// rendered image can be obtained with [Renderer.Image]. Text is shaped
// and drawn by the browser, unlike with the rasterx image renderer.
func NewImage(size math32.Vector2) *Renderer {
	rs := New(size).(*Renderer)
	sz := size.ToPointCeil()
	c := js.Global().Get("document").Call("createElement", "canvas")
	c.Set("width", sz.X)
	c.Set("height", sz.Y)
	rs.SetCanvas(c)
	rs.offscreen = true
	return rs
}

// Image returns the contents of the canvas as an [image.RGBA] for a
// renderer made by [NewImage], and nil otherwise, as the canvases of other
// renderers are drawn directly in the document.
func (rs *Renderer) Image() image.Image {
	if !rs.offscreen {
		return nil
	}
	w, h := rs.Canvas.Get("width").Int(), rs.Canvas.Get("height").Int()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == 0 || h == 0 {
		return img
	}
	data := rs.ctx.Call("getImageData", 0, 0, w, h).Get("data")
	js.CopyBytesToGo(img.Pix, js.Global().Get("Uint8Array").New(data.Get("buffer")))
	rgba := image.NewRGBA(img.Rect)
	draw.Draw(rgba, rgba.Rect, img, image.Point{}, draw.Src)
	return rgba
}

func (rs *Renderer) Source() []byte { return nil }

func (rs *Renderer) SetCanvas(c js.Value) {
	// A change of the canvas size resets its state, so the cached state is
	// reset for each render.
	rs.state = canvasState{}
	rs.stateStack = rs.stateStack[:0]
	if !rs.ctx.IsUndefined() && rs.Canvas.Equal(c) {
		return
	}
	rs.Canvas = c
	rs.ctx = rs.Canvas.Call("getContext", "2d", "alpha", "true")
	// todo: make this a font options.
	// rs.ctx.Set("imageSmoothingEnabled", false)
	rs.ctx.Set("textRendering", "geometricPrecision")
	// rs.ctx.Set("willReadFrequently", "false")
	// rs.ctx.Set("desynchronized", "false")
}

// Render is the main rendering function.
func (rs *Renderer) Render(r render.Render) render.Renderer {
	for _, ri := range r {
		switch x := ri.(type) {
		case *render.Path:
			rs.RenderPath(x)
		case *pimage.Params:
			rs.RenderImage(x)
		case *render.Text:
			rs.RenderText(x)
		case *render.ContextPush:
			rs.PushContext(x)
		case *render.ContextPop:
			rs.PopContext(x)
		}
	}
	return rs
}

func (rs *Renderer) PushContext(pt *render.ContextPush) {
	pc := &pt.Context
	rs.stateStack = append(rs.stateStack, rs.state)
	rs.ctx.Call("save") // save clip region prior to using
	rs.clipRect(pc.Bounds.Rect.ToRect())
}

// clipRect intersects the clip region with the given rectangle, in device
// coordinates: in a new path (not added to the last one drawn), without
// the transform of what was drawn last.
func (rs *Renderer) clipRect(r image.Rectangle) {
	rs.setIdentity()
	rs.ctx.Call("beginPath")
	rs.ctx.Call("rect", r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	rs.ctx.Call("clip")
}

// setIdentity sets the identity transform, for drawing in device coordinates.
func (rs *Renderer) setIdentity() {
	rs.setMatrix(math32.Identity2())
}

func (rs *Renderer) PopContext(pt *render.ContextPop) {
	rs.ctx.Call("restore") // restore clip region
	if n := len(rs.stateStack); n > 0 {
		rs.state = rs.stateStack[n-1]
		rs.stateStack = rs.stateStack[:n-1]
	} else {
		rs.state = canvasState{}
	}
}

func (rs *Renderer) setTransform(ctx *render.Context) {
	rs.setMatrix(ctx.Cumulative)
}

// setMatrix sets the transform of the canvas, unless it is already set.
func (rs *Renderer) setMatrix(m math32.Matrix2) {
	if rs.state.hasTransform && rs.state.transform == m {
		return
	}
	rs.state.transform, rs.state.hasTransform = m, true
	rs.ctx.Call("setTransform", m.XX, m.YX, m.XY, m.YY, m.X0, m.Y0)
}

func (rs *Renderer) setFill(clr image.Image) {
	rs.setFillStyle(rs.imageToStyle(clr))
}

// setFillStyle sets the fillStyle of the canvas to the given color string
// or gradient, unless it is already that color.
func (rs *Renderer) setFillStyle(style any) {
	if str, ok := style.(string); ok {
		if str == rs.state.fillStyle {
			return
		}
		rs.state.fillStyle = str
	} else {
		rs.state.fillStyle = ""
	}
	rs.ctx.Set("fillStyle", style)
}

// setStrokeStyle sets the strokeStyle of the canvas to the given color
// string or gradient, unless it is already that color.
func (rs *Renderer) setStrokeStyle(style any) {
	if str, ok := style.(string); ok {
		if str == rs.state.strokeStyle {
			return
		}
		rs.state.strokeStyle = str
	} else {
		rs.state.strokeStyle = ""
	}
	rs.ctx.Set("strokeStyle", style)
}

// setFont sets the font of the canvas to the given CSS font
// specification, unless it is already that font.
func (rs *Renderer) setFont(spec string) {
	if spec == rs.state.font {
		return
	}
	rs.state.font = spec
	rs.ctx.Set("font", spec)
}

func (rs *Renderer) setStroke(stroke *styles.Stroke) {
	rs.setStrokeXf(stroke, math32.Identity2())
}

// setStrokeXf sets the stroke for drawing with the canvas transform
// multiplied by xf, by which its width and dashes are divided.
func (rs *Renderer) setStrokeXf(stroke *styles.Stroke, xf math32.Matrix2) {
	scale := float32(1)
	if !xf.IsIdentity() {
		scale = math32.Sqrt(math32.Abs(xf.Det()))
		if scale == 0 {
			scale = 1
		}
	}
	rs.ctx.Set("lineCap", stroke.Cap.String())
	rs.ctx.Set("lineJoin", stroke.Join.String())
	if stroke.Join == ppath.JoinMiter && !math32.IsNaN(stroke.MiterLimit) {
		rs.ctx.Set("miterLimit", stroke.MiterLimit)
	}
	dashes := []any{}
	for _, dash := range stroke.Dashes {
		dashes = append(dashes, dash/scale)
	}
	jsDashes := js.Global().Get("Array").New(dashes...)
	rs.ctx.Call("setLineDash", jsDashes)
	rs.ctx.Set("lineDashOffset", stroke.DashOffset/scale)
	rs.ctx.Set("lineWidth", stroke.Width.Dots/scale)
	style, _ := rs.imageToStyleXf(stroke.Color, stroke.Opacity)
	rs.setStrokeStyle(style)
}

// toJSer is satisfied by [gradient.Gradient] on JS.
type toJSer interface {
	ToJS(ctx js.Value) (js.Value, math32.Matrix2)
}

// imageToStyle returns the canvas fill or stroke style for the given
// image, for a gradient in the coordinates of the drawing.
func (rs *Renderer) imageToStyle(clr image.Image) any {
	style, _ := rs.imageToStyleXf(clr, 1)
	return style
}

// imageToStyleXf returns the canvas fill or stroke style for the given
// image with the given opacity (of the fill or stroke), and the transform
// from its coordinates to those of the drawing,
// which is the identity except for elliptical radial gradients: the
// canvas transform must include it to fill or stroke with them.
func (rs *Renderer) imageToStyleXf(clr image.Image, opacity float32) (any, math32.Matrix2) {
	if g, ok := clr.(gradient.Gradient); ok {
		if tj, ok := g.(toJSer); ok {
			g.Update(opacity, math32.B2FromRect(rs.curRect), math32.Identity2())
			return tj.ToJS(rs.ctx)
		}
		// others (as SVG patterns) are not supported yet: their uniform color
	}
	// TODO: handle more cases for things like pattern functions and [image.RGBA] images?
	// The strings of the colors are kept, as there are only a few of them.
	u := colors.ToUniform(clr)
	if opacity < 1 {
		u = colors.ApplyOpacity(u, opacity)
	}
	key := uint32(u.R)<<24 | uint32(u.G)<<16 | uint32(u.B)<<8 | uint32(u.A)
	if hex, ok := rs.hexes[key]; ok {
		return hex, math32.Identity2()
	}
	if rs.hexes == nil || len(rs.hexes) >= 4096 {
		rs.hexes = map[uint32]string{}
	}
	hex := colors.AsHex(u)
	rs.hexes[key] = hex
	return hex, math32.Identity2()
}

// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package svgrender renders to SVG documents.
package svgrender

import (
	"bytes"
	"image"
	"reflect"
	"strings"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/base/stack"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/pimage"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"cogentcore.org/core/text/text"
)

// Renderer is the SVG renderer.
type Renderer struct {
	size math32.Vector2

	SVG *svg.SVG

	// gpStack is a stack of groups used while building the svg
	gpStack stack.Stack[*svg.Group]
}

func New(size math32.Vector2) render.Renderer {
	rs := &Renderer{}
	rs.SetSize(units.UnitDot, size)
	return rs
}

func (rs *Renderer) Image() image.Image {
	if rs.SVG == nil {
		return nil
	}
	pc := rs.SVG.Render(nil)
	ir := paint.NewImageRenderer(rs.size)
	ir.Render(pc.RenderDone())
	return ir.Image()
}

func (rs *Renderer) Source() []byte {
	if rs.SVG == nil {
		return nil
	}
	var b bytes.Buffer
	rs.SVG.WriteXML(&b, svg.IndentXML)
	return b.Bytes()
}

func (rs *Renderer) Size() (units.Units, math32.Vector2) {
	return units.UnitDot, rs.size
}

func (rs *Renderer) SetSize(un units.Units, size math32.Vector2) {
	if rs.size == size {
		return
	}
	rs.size = size
}

// Render is the main rendering function.
func (rs *Renderer) Render(r render.Render) render.Renderer {
	rs.SVG = svg.NewSVG(rs.size)
	rs.SVG.Root.ViewBox.Size = rs.size // so that the document is in dots
	rs.gpStack = nil
	bg := svg.NewGroup(rs.SVG.Root)
	rs.gpStack.Push(bg)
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
	// pc := paint.NewPainter(rs.size)
	// rs.SVG.Render(pc)
	// rs.rend = pc.RenderDone()
	return rs
}

func (rs *Renderer) PushGroup() *svg.Group {
	cg := rs.gpStack.Peek()
	g := svg.NewGroup(cg)
	rs.gpStack.Push(g)
	return g
}

func (rs *Renderer) RenderPath(pt *render.Path) {
	p := pt.Path
	pc := &pt.Context
	cg := rs.gpStack.Peek()
	sp := svg.NewPath(cg)
	sp.Data = p.Clone()
	props := map[string]any{}
	pc.Style.GetProperties(props)
	if pc.Style.Stroke.Color != nil {
		// the document is in dots, for which px is the unit, and not at
		// the DPI of the painter, as for a width in pt
		props["stroke-width"] = units.Px(pc.Style.Stroke.Width.Dots).StringCSS()
		if len(pc.Style.Stroke.Dashes) > 0 { // also in dots
			ds := make([]string, len(pc.Style.Stroke.Dashes))
			for i, d := range pc.Style.Stroke.Dashes {
				ds[i] = reflectx.ToString(d)
			}
			props["stroke-dasharray"] = strings.Join(ds, ",")
		}
	}
	if !pc.Transform.IsIdentity() {
		props["transform"] = pc.Transform.String()
	}
	sp.Properties = props
	// rs.Scanner.SetClip(pc.Bounds.Rect.ToRect())
}

func (rs *Renderer) PushContext(pt *render.ContextPush) {
	pc := &pt.Context
	g := rs.PushGroup()
	g.Paint.Transform = pc.Transform
}

func (rs *Renderer) PopContext(pt *render.ContextPop) {
	rs.gpStack.Pop()
}

func (rs *Renderer) RenderText(pt *render.Text) {
	pc := &pt.Context
	cg := rs.gpStack.Peek()
	tg := svg.NewGroup(cg)
	pos := pt.Position
	lns := pt.Text
	tx := lns.Source
	txt := tx.Join()
	for li := range lns.Lines {
		ln := &lns.Lines[li]
		lpos := pos.Add(ln.Offset)
		rpos := lpos
		for ri := range ln.Runs {
			run := ln.Runs[ri].(*shapedgt.Run)
			rs := run.Runes().Start
			re := run.Runes().End
			si, _, _ := tx.Index(rs)
			sty, _ := tx.Span(si)
			rtxt := txt[rs:re]

			if run.Math.Path != nil {
				m := pc.Transform.Mul(math32.Translate2D(rpos.X, rpos.Y))
				mp := svg.NewPath(tg)
				mp.Data = run.Math.Path.Clone()
				mp.Properties = map[string]any{
					"fill":      textProperties(run, sty, lns, &pc.Style.Text)["fill"],
					"stroke":    "none",
					"transform": m.String(),
				}
				rpos.X += run.Advance()
				continue
			}

			st := svg.NewText(tg)
			st.Text = string(rtxt)
			props := textProperties(run, sty, lns, &pc.Style.Text)
			if !pc.Style.Display {
				props["display"] = "none"
			}
			if !pc.Transform.IsIdentity() {
				props["transform"] = pc.Transform.String()
			}
			props["x"] = reflectx.ToString(rpos.X)
			spos := rpos
			switch sty.Special { // as in the other renderers
			case rich.Super:
				spos.Y -= 0.25 * run.Font.Size
			case rich.Sub:
				spos.Y += 0.14 * run.Font.Size
			}
			props["y"] = reflectx.ToString(spos.Y)
			st.Pos = spos
			st.Properties = props

			rpos.X += run.Advance()
		}
	}
}

// textProperties returns the style properties of the given run of text,
// which has the given style in its source. They are those that the text was
// shaped with: the style of the painter (of which ctsty is the text style)
// has the stroke and fill of the last path, and not the font of the text.
func textProperties(run *shapedgt.Run, sty *rich.Style, lns *shaped.Lines, ctsty *text.Style) map[string]any {
	tsty := text.NewStyle()
	tsty.SelectColor, tsty.HighlightColor = nil, nil // not SVG properties
	if lns.Color != nil {
		tsty.Color = lns.Color
	}
	// the document is in dots, for which px is the unit: the size of the
	// font has the DPI and the relative size of the style already
	tsty.FontSize.Px(run.Font.Size)
	sty.Size = 1

	props := map[string]any{}
	tsty.ToProperties(sty, props)
	props["font-family"] = run.Font.FamilyString(ctsty)
	delete(props, "stroke-color") // it is stroke in SVG
	props["stroke"] = "none"
	if sc := sty.StrokeColor(); sc != nil {
		props["stroke"] = colors.AsHex(sc)
	}
	return props
}

func (rs *Renderer) RenderImage(pr *pimage.Params) {
	usrc := imagex.Unwrap(pr.Source)
	umask := imagex.Unwrap(pr.Mask)
	cg := rs.gpStack.Peek()

	nilSrc := usrc == nil
	if r, ok := usrc.(*image.RGBA); ok && r == nil {
		nilSrc = true
	}
	if pr.Rect == (image.Rectangle{}) {
		pr.Rect = image.Rectangle{Max: rs.size.ToPoint()}
	}

	// todo: handle masks!

	// Fast path for [image.Uniform]
	if u, ok := usrc.(*image.Uniform); nilSrc || ok && umask == nil {
		r := svg.NewRect(cg)
		r.Pos = math32.FromPoint(pr.Rect.Min)
		r.Size = math32.FromPoint(pr.Rect.Size())
		if ok {
			r.SetProperty("fill", colors.AsHex(u.C))
		} else {
			r.SetProperty("fill", colors.Transparent)
		}
		return
	}

	if gr, ok := usrc.(gradient.Gradient); ok {
		_ = gr
		// todo: handle:
		return
	}

	sz := pr.Rect.Size()
	rimg := usrc
	if pr.Original != nil {
		uorig := imagex.Unwrap(pr.Original)
		if !reflectx.IsNil(reflect.ValueOf(uorig)) {
			sc := float32(uorig.Bounds().Size().X) / float32(usrc.Bounds().Size().X)
			if sc > 1.2 {
				rimg = uorig
			}
		}
	}

	simg := svg.NewImage(cg)
	simg.SetImage(rimg, 0, 0)
	simg.Size.Set(float32(sz.X), float32(sz.Y))
	simg.Pos = math32.FromPoint(pr.Rect.Min.Add(pr.SourcePos))
	if pr.Cmd == pimage.Transform {
		simg.Paint.Transform = pr.Transform
		simg.SetTransformProperty()
	}
	// todo: ViewBox?
}

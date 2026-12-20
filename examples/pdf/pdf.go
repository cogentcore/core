// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command pdf is an example of showing the pages of a PDF file
// with the pdf package: run it with the name of a PDF file, or
// with none for a small generated document.
package main

import (
	"fmt"
	"os"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/pdf"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// PageView shows a page of a PDF document, scaled to fit in its box.
type PageView struct {
	core.WidgetBase

	// Document is the document shown.
	Document *pdf.Document

	// Page is the index of the page shown, starting at 0.
	Page int
}

func (pv *PageView) Init() {
	pv.WidgetBase.Init()
	pv.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300))
		s.Grow.Set(1, 1)
		s.Background = colors.Scheme.SurfaceContainerHighest
	})
}

// SetPage sets the page shown, clamped to the pages of the document.
func (pv *PageView) SetPage(page int) {
	if pv.Document == nil {
		return
	}
	pv.Page = max(0, min(page, pv.Document.NumPages()-1))
	pv.NeedsRender()
}

func (pv *PageView) Render() {
	pv.WidgetBase.Render()
	if pv.Document == nil || pv.Page >= pv.Document.NumPages() {
		return
	}
	p := pv.Document.Pages[pv.Page]
	pos, sz := pv.Geom.Pos.Content, pv.Geom.Size.Actual.Content
	psz := p.Size()
	if psz.X <= 0 || psz.Y <= 0 || sz.X <= 0 || sz.Y <= 0 {
		return
	}
	// the page, scaled to fit and centered, on white paper
	sc := min(sz.X/psz.X, sz.Y/psz.Y)
	off := pos.Add(sz.Sub(psz.MulScalar(sc)).MulScalar(0.5))
	pc := &pv.Scene.Painter
	pc.PushContext(nil, render.NewBoundsRect(pv.Geom.ContentBBox, sides.Floats{}))
	pc.Fill.Color = colors.Uniform(colors.White)
	pc.Stroke.Color = nil
	pc.Rectangle(off.X, off.Y, psz.X*sc, psz.Y*sc)
	pc.Draw()
	p.Render(pc, math32.Translate2D(off.X, off.Y).Scale(sc, sc))
	pc.PopContext()
}

// demo returns a small PDF document made with the paint PDF renderer.
func demo() []byte {
	pc := paint.NewPainter(math32.Vec2(400, 300))
	pc.Fill.Color = colors.Uniform(colors.Orange)
	pc.Rectangle(40, 40, 140, 100)
	pc.Draw()
	g := gradient.NewLinear().AddStop(colors.Blue, 0).AddStop(colors.Green, 1)
	pc.Fill.Color = g
	pc.Circle(280, 110, 70)
	pc.Draw()
	pc.Fill.Color = nil
	pc.Stroke.Color = colors.Uniform(colors.Black)
	pc.Stroke.Width.Dp(4)
	pc.MoveTo(40, 250)
	pc.QuadTo(200, 150, 360, 250)
	pc.Draw()
	return paint.RenderToPDF(pc)
}

func main() {
	b := core.NewBody("PDF")
	var doc *pdf.Document
	var err error
	if len(os.Args) > 1 {
		doc, err = pdf.Open(os.Args[1])
	} else {
		doc, err = pdf.NewDocument(demo())
	}
	if errors.Log(err) != nil {
		doc = nil
	}
	pv := tree.New[PageView](b)
	pv.Document = doc
	label := core.NewText(b)
	label.Updater(func() {
		if pv.Document == nil {
			label.SetText("No document")
			return
		}
		label.SetText(fmt.Sprintf("Page %d of %d", pv.Page+1, pv.Document.NumPages()))
	})
	setPage := func(page int) {
		pv.SetPage(page)
		label.Update()
	}
	pv.OnKeyChord(func(e events.Event) {
		switch e.KeyChord() {
		case "PageDown", "RightArrow", "DownArrow", " ":
			setPage(pv.Page + 1)
			e.SetHandled()
		case "PageUp", "LeftArrow", "UpArrow":
			setPage(pv.Page - 1)
			e.SetHandled()
		}
	})
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(func(p *tree.Plan) {
			tree.Add(p, func(w *core.FileButton) {
				w.SetExtensions(".pdf")
				w.OnChange(func(e events.Event) {
					d, err := pdf.Open(w.Filename)
					if errors.Log(err) != nil {
						core.ErrorSnackbar(w, err)
						return
					}
					pv.Document = d
					setPage(0)
				})
			})
			tree.Add(p, func(w *core.Button) {
				w.SetIcon(icons.NavigateBefore).SetTooltip("Previous page")
				w.OnClick(func(e events.Event) { setPage(pv.Page - 1) })
			})
			tree.Add(p, func(w *core.Button) {
				w.SetIcon(icons.NavigateNext).SetTooltip("Next page")
				w.OnClick(func(e events.Event) { setPage(pv.Page + 1) })
			})
		})
	})
	b.RunMainWindow()
}

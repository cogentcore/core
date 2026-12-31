// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pdfcore provides core widgets for showing PDF documents
// read with the pdf package.
package pdfcore

//go:generate core generate

import (
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/pdf"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// Viewer is a widget that shows a page of a PDF document,
// scaled to fit in its box, on white paper. The arrow and page keys
// go to the next and previous pages, and [Viewer.MakeToolbar]
// makes a toolbar to open a file and go through its pages.
// It sends an [events.Change] event when the page or document changes.
type Viewer struct {
	core.WidgetBase

	// Document is the document shown.
	Document *pdf.Document `set:"-"`

	// Page is the index of the page shown, starting at 0.
	Page int `set:"-"`

	// Filename is the name of the file of the document, if it was opened
	// from a file.
	Filename core.Filename `set:"-"`
}

func (vw *Viewer) Init() {
	vw.WidgetBase.Init()
	vw.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Focusable)
		s.Min.Set(units.Dp(300))
		s.Grow.Set(1, 1)
		s.Background = colors.Scheme.SurfaceContainerHighest
	})
	vw.OnKeyChord(func(e events.Event) {
		switch e.KeyChord() {
		case "PageDown", "RightArrow", "DownArrow", " ":
			vw.NextPage()
			e.SetHandled()
		case "PageUp", "LeftArrow", "UpArrow":
			vw.PreviousPage()
			e.SetHandled()
		}
	})
}

// SetDocument sets the document shown, showing its first page.
func (vw *Viewer) SetDocument(doc *pdf.Document) *Viewer {
	vw.Document = doc
	vw.Page = 0
	vw.Update()
	vw.SendChange()
	return vw
}

// Open opens the PDF file of the given name, showing its first page.
func (vw *Viewer) Open(filename core.Filename) error { //types:add
	doc, err := pdf.Open(string(filename))
	if err != nil {
		return err
	}
	vw.Filename = filename
	vw.SetDocument(doc)
	return nil
}

// NumPages returns the number of pages of the document, 0 if none.
func (vw *Viewer) NumPages() int {
	if vw.Document == nil {
		return 0
	}
	return vw.Document.NumPages()
}

// SetPage sets the index of the page shown, starting at 0, clamped
// to the pages of the document.
func (vw *Viewer) SetPage(page int) *Viewer {
	page = max(0, min(page, vw.NumPages()-1))
	if page == vw.Page {
		return vw
	}
	vw.Page = page
	vw.Update()
	vw.SendChange()
	return vw
}

// NextPage shows the next page.
func (vw *Viewer) NextPage() { //types:add
	vw.SetPage(vw.Page + 1)
}

// PreviousPage shows the previous page.
func (vw *Viewer) PreviousPage() { //types:add
	vw.SetPage(vw.Page - 1)
}

func (vw *Viewer) Render() {
	vw.WidgetBase.Render()
	if vw.Page < 0 || vw.Page >= vw.NumPages() {
		return
	}
	p := vw.Document.Pages[vw.Page]
	pos, sz := vw.Geom.Pos.Content, vw.Geom.Size.Actual.Content
	psz := p.Size()
	if psz.X <= 0 || psz.Y <= 0 || sz.X <= 0 || sz.Y <= 0 {
		return
	}
	// the page is scaled to fit and centered, on white paper
	sc := min(sz.X/psz.X, sz.Y/psz.Y)
	off := pos.Add(sz.Sub(psz.MulScalar(sc)).MulScalar(0.5))
	pc := &vw.Scene.Painter
	pc.PushContext(nil, render.NewBoundsRect(vw.Geom.ContentBBox, sides.Floats{}))
	pc.Fill.Color = colors.Uniform(colors.White)
	pc.Stroke.Color = nil
	pc.Rectangle(off.X, off.Y, psz.X*sc, psz.Y*sc)
	pc.Draw()
	p.Render(pc, math32.Translate2D(off.X, off.Y).Scale(sc, sc))
	pc.PopContext()
}

// MakeToolbar makes a toolbar for the viewer: to open a file, go
// to the previous and next pages, with the page number. Its items
// are updated when the page changes.
func (vw *Viewer) MakeToolbar(p *tree.Plan) {
	// update updates the given toolbar item when the page changes
	update := func(w core.Widget) {
		vw.OnChange(func(e events.Event) { w.AsWidget().Update() })
	}
	tree.Add(p, func(w *core.FuncButton) {
		w.SetFunc(vw.Open).SetIcon(icons.Open)
		w.Args[0].SetValue(vw.Filename)
		w.Args[0].SetTag(`extension:".pdf"`)
	})
	tree.Add(p, func(w *core.FuncButton) {
		w.SetFunc(vw.PreviousPage).SetIcon(icons.NavigateBefore).SetText("")
		w.FirstStyler(func(s *styles.Style) { s.SetEnabled(vw.Page > 0) })
		update(w)
	})
	tree.Add(p, func(w *core.Text) {
		w.Updater(func() {
			if vw.NumPages() == 0 {
				w.SetText("No document")
				return
			}
			w.SetText(translate.Sprintf("Page %d of %d", vw.Page+1, vw.NumPages()))
		})
		update(w)
	})
	tree.Add(p, func(w *core.FuncButton) {
		w.SetFunc(vw.NextPage).SetIcon(icons.NavigateNext).SetText("")
		w.FirstStyler(func(s *styles.Style) { s.SetEnabled(vw.Page < vw.NumPages()-1) })
		update(w)
	})
}

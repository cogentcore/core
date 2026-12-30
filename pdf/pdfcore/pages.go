// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdfcore

import (
	"image"
	"image/draw"
	"slices"
	"strconv"
	"sync/atomic"

	"cogentcore.org/core/colors"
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

const (
	// maxPageDots is the largest number of dots of a page that is rendered
	// to an image: a larger one (as at a high zoom) is rendered in the scene.
	maxPageDots = 32 << 20

	// maxImageDots is the number of dots of the images of pages that are
	// kept, besides those of the pages that are visible.
	maxImageDots = 48 << 20
)

// Pages is a widget that shows all of the pages of a PDF document in a
// column, as in browsers, for a frame that scrolls. The pages are at their
// actual size, or as wide as the widget if that is narrower, times the
// [Pages.Zoom]. They are rendered to images in another goroutine as they are
// scrolled into view, so that scrolling only draws the images.
type Pages struct {
	core.Frame

	// Document is the document shown.
	Document *pdf.Document `set:"-"`

	// Zoom is the zoom factor of the pages, with 0 the same as 1. See
	// [Pages.UpdateZoom] to change that of a document that is shown.
	Zoom float32

	// Filename is the name of the file of the document, if it was opened
	// from a file.
	Filename core.Filename `set:"-"`

	// Async, if set, runs the given function with the lock of the scene of
	// the widget, or returns false if it can not (as it is not shown). It
	// is for a widget that is moved between scenes; the default is
	// [core.WidgetBase.AsyncLockIfShown].
	Async func(f func()) bool `set:"-" json:"-" xml:"-" display:"-"`

	// queue are the pages to render, the latest last. It, and the images,
	// are only used with the lock of the scene.
	queue []*pageBox

	// drawn are the pages with images, the latest last.
	drawn []*pageBox

	// rendering is whether there is a goroutine that renders the queue. The
	// document is only used by it, or with the lock while there is none.
	rendering atomic.Bool
}

func (pp *Pages) Init() {
	pp.Frame.Init()
	pp.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
		s.Align.Items = styles.Center
		s.Padding.Set(units.Dp(8))
		s.Gap.Set(units.Dp(8))
		s.Background = colors.Scheme.SurfaceContainerHighest
	})
	pp.OnShow(func(e events.Event) {
		// those requested before the scene was shown, when the lock was
		// not available
		pp.startRendering()
	})
	pp.Maker(func(p *tree.Plan) {
		if pp.Document == nil {
			return
		}
		for i := range pp.Document.Pages {
			tree.AddAt(p, pageName(i), func(w *pageBox) {
				w.pages, w.index = pp, i
			})
		}
	})
}

// SetDocument sets the document shown.
func (pp *Pages) SetDocument(doc *pdf.Document) *Pages {
	pp.Document = doc
	pp.queue, pp.drawn = nil, nil
	pp.DeleteChildren()
	return pp
}

// Open opens the PDF file of the given name, at its first page.
func (pp *Pages) Open(filename core.Filename) error { //types:add
	doc, err := pdf.Open(string(filename))
	if err != nil {
		return err
	}
	pp.Filename = filename
	pp.SetDocument(doc).Update()
	pp.Defer(func() { pp.ScrollToPage(0) })
	return nil
}

// ZoomIn makes the pages larger.
func (pp *Pages) ZoomIn() { //types:add
	pp.stepZoom(1.25)
}

// ZoomOut makes the pages smaller.
func (pp *Pages) ZoomOut() { //types:add
	pp.stepZoom(1 / 1.25)
}

// stepZoom multiplies the zoom factor by the given one, within limits.
func (pp *Pages) stepZoom(by float32) {
	zoom := pp.Zoom
	if zoom <= 0 {
		zoom = 1
	}
	pp.UpdateZoom(math32.Clamp(zoom*by, 0.25, 5))
}

// MakeToolbar makes a toolbar for the pages: to open a file, and to zoom.
func (pp *Pages) MakeToolbar(p *tree.Plan) {
	tree.Add(p, func(w *core.FuncButton) {
		w.SetFunc(pp.Open).SetIcon(icons.Open)
		w.Args[0].SetValue(pp.Filename)
		w.Args[0].SetTag(`extension:".pdf"`)
	})
	tree.Add(p, func(w *core.FuncButton) {
		w.SetFunc(pp.ZoomOut).SetIcon(icons.ZoomOut).SetText("")
	})
	tree.Add(p, func(w *core.FuncButton) {
		w.SetFunc(pp.ZoomIn).SetIcon(icons.ZoomIn).SetText("")
	})
}

// ScrollToPage scrolls to the page of the given index, starting at 0,
// returning whether there is one.
func (pp *Pages) ScrollToPage(index int) bool {
	if index < 0 || index >= pp.NumChildren() {
		return false
	}
	pp.Child(index).(*pageBox).ScrollThisToTop()
	return true
}

// UpdateZoom sets the zoom factor and updates the pages, keeping what is at
// the top of the view there.
func (pp *Pages) UpdateZoom(zoom float32) {
	var top *pageBox
	var at float32 // as a proportion of the page
	for _, c := range pp.Children {
		pb := c.(*pageBox)
		if h := pb.Geom.Size.Actual.Total.Y; pb.IsVisible() && h > 0 {
			top, at = pb, (float32(pb.Geom.TotalBBox.Min.Y)-pb.Geom.Pos.Total.Y)/h
			break
		}
	}
	pp.SetZoom(zoom).Update()
	if top == nil {
		return
	}
	pp.Defer(func() { // once it is laid out
		if top.This == nil {
			return
		}
		y := top.Geom.Pos.Total.Y + at*top.Geom.Size.Actual.Total.Y
		for n := pp.This; n != nil; n = n.AsTree().Parent {
			if fr := core.AsFrame(n); fr != nil && fr.HasScroll[math32.Y] {
				fr.ScrollDimToStart(math32.Y, int(math32.Round(y)))
				return
			}
		}
	})
}

// IsRendering returns whether pages are being rendered to their images.
func (pp *Pages) IsRendering() bool {
	return pp.rendering.Load()
}

// async runs the given function with the lock (see [Pages.Async]).
func (pp *Pages) async(f func()) bool {
	if pp.Async != nil {
		return pp.Async(f)
	}
	if !pp.AsyncLockIfShown() {
		return false
	}
	defer pp.AsyncUnlock()
	f()
	return true
}

// request adds the given page to those to render, with the lock.
func (pp *Pages) request(pb *pageBox) {
	if sz := pb.dots(); sz.X <= 0 || sz.Y <= 0 || sz.X*sz.Y > maxPageDots || pb.hasImage() {
		return
	}
	pp.queue = slices.DeleteFunc(pp.queue, func(o *pageBox) bool { return o == pb })
	pp.queue = append(pp.queue, pb)
	pp.startRendering()
}

// startRendering starts rendering the queue, if there is any and it is not
// being rendered, with the lock.
func (pp *Pages) startRendering() {
	if len(pp.queue) > 0 && pp.rendering.CompareAndSwap(false, true) {
		go pp.renderQueue()
	}
}

// next takes the latest page of the queue that is still in view, or next to
// one that is, or returns nil if there is none, with the lock.
func (pp *Pages) next() *pageBox {
	for len(pp.queue) > 0 {
		pb := pp.queue[len(pp.queue)-1]
		pp.queue = pp.queue[:len(pp.queue)-1]
		if pb.This != nil && !pb.hasImage() && pb.near() {
			return pb
		}
	}
	return nil
}

// renderQueue renders the pages of the queue to their images, without the
// lock, until there are none.
func (pp *Pages) renderQueue() {
	var pb *pageBox
	var page *pdf.Page
	var size image.Point
	next := func() {
		if pb = pp.next(); pb == nil {
			pp.rendering.Store(false)
			pp.renderLarge()
			return
		}
		page, size = pp.Document.Pages[pb.index], pb.dots()
	}
	if !pp.async(next) {
		pp.rendering.Store(false)
		return
	}
	for pb != nil {
		img := renderPage(page, size)
		if !pp.async(func() {
			if pb.This != nil {
				pb.image, pb.size = img, size
				pp.drawn = append(slices.DeleteFunc(pp.drawn, func(o *pageBox) bool { return o == pb }), pb)
				pp.dropImages()
				pb.NeedsRender()
			}
			next()
		}) {
			pp.rendering.Store(false)
			return
		}
	}
}

// renderLarge renders the pages in view that are too large for an image again,
// which are not rendered in the scene while others are rendered to images.
func (pp *Pages) renderLarge() {
	for _, c := range pp.Children {
		pb := c.(*pageBox)
		if sz := pb.dots(); sz.X*sz.Y > maxPageDots && pb.IsVisible() {
			pb.NeedsRender()
		}
	}
}

// dropImages drops the images of the pages that were rendered first and are
// not in view, over [maxImageDots].
func (pp *Pages) dropImages() {
	total := 0
	for _, pb := range slices.Backward(pp.drawn) {
		total += pb.size.X * pb.size.Y
		if total > maxImageDots && !pb.near() {
			pb.image, pb.size = nil, image.Point{}
		}
	}
	pp.drawn = slices.DeleteFunc(pp.drawn, func(pb *pageBox) bool { return pb.image == nil })
}

// renderPage returns an image of the given page, of the given size, on
// white paper.
func renderPage(page *pdf.Page, size image.Point) image.Image {
	sz := math32.FromPoint(size)
	pc := paint.NewPainter(sz)
	drawPage(pc, page, math32.B2(0, 0, sz.X, sz.Y))
	return paint.RenderToImage(pc)
}

// drawPage renders the given page in the given box, on white paper.
func drawPage(pc *paint.Painter, page *pdf.Page, box math32.Box2) {
	pc.Fill.Color = colors.Uniform(colors.White)
	pc.Stroke.Color = nil
	pc.Rectangle(box.Min.X, box.Min.Y, box.Size().X, box.Size().Y)
	pc.Draw()
	page.RenderFit(pc, box)
}

// pageBox is the widget of a page of a [Pages].
type pageBox struct {
	core.WidgetBase
	pages *Pages
	index int

	// image is the page rendered at the given size, if it has been.
	image image.Image
	size  image.Point
}

// pageName returns the name of the widget of the page of the given index.
func pageName(index int) string { return "page-" + strconv.Itoa(index+1) }

func (pb *pageBox) Init() {
	pb.WidgetBase.Init()
	pb.Styler(func(s *styles.Style) {
		size := pb.pages.Document.Pages[pb.index].Size()
		if size.X <= 0 || size.Y <= 0 {
			return
		}
		// the width in dots: a point is 1/72 of an inch, and a Dp is as the CSS px
		// of browsers, 1/96 of an inch
		width := func(uc *units.Context) float32 {
			w := uc.Dots(units.UnitDp) * size.X * 96 / 72
			if uc.Paw > 0 { // (not known at first)
				w = min(w, uc.Paw)
			}
			if pb.pages.Zoom > 0 {
				w *= pb.pages.Zoom
			}
			return math32.Round(w)
		}
		s.Min.X = units.Custom(width)
		s.Min.Y = units.Custom(func(uc *units.Context) float32 {
			return math32.Round(width(uc) * size.Y / size.X)
		})
		s.Max = s.Min
	})
}

// dots returns the size of the page in dots.
func (pb *pageBox) dots() image.Point {
	return pb.Geom.Size.Actual.Content.ToPointRound()
}

// hasImage returns whether it has an image of its size.
func (pb *pageBox) hasImage() bool {
	return pb.image != nil && pb.size == pb.dots()
}

// near returns whether the page, or one next to it, is in view.
func (pb *pageBox) near() bool {
	for i := max(pb.index-1, 0); i <= pb.index+1 && i < pb.pages.NumChildren(); i++ {
		if pb.pages.Child(i).(*pageBox).IsVisible() {
			return true
		}
	}
	return false
}

func (pb *pageBox) Render() {
	pb.WidgetBase.Render()
	pp := pb.pages
	pos, size := pb.Geom.Pos.Content.Round(), pb.dots()
	if pp.Document == nil || size.X <= 0 || size.Y <= 0 {
		return
	}
	pc := &pb.Scene.Painter
	pc.PushContext(nil, render.NewBoundsRect(pb.Geom.ContentBBox, sides.Floats{}))
	defer pc.PopContext()
	box := math32.Box2{Min: pos, Max: pos.Add(math32.FromPoint(size))}
	switch {
	case pb.hasImage():
		rect := image.Rectangle{Max: size}.Add(pos.ToPoint())
		vis := rect.Intersect(pb.Geom.ContentBBox)
		pc.DrawImage(pb.image, nil, vis, vis.Min.Sub(rect.Min), draw.Src)
	case size.X*size.Y > maxPageDots && !pp.rendering.Load():
		drawPage(pc, pp.Document.Pages[pb.index], box)
		return
	default: // the paper, until it has been rendered
		pc.Fill.Color = colors.Uniform(colors.White)
		pc.Stroke.Color = nil
		pc.Rectangle(box.Min.X, box.Min.Y, float32(size.X), float32(size.Y))
		pc.Draw()
	}
	// those next to it are rendered before they are scrolled into view
	for _, i := range []int{pb.index - 1, pb.index + 1, pb.index} {
		if i >= 0 && i < pp.NumChildren() {
			pp.request(pp.Child(i).(*pageBox))
		}
	}
}

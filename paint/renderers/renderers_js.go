// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package renderers

import (
	"image"
	"image/draw"
	"syscall/js"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/paint/renderers/htmlcanvas"
	"cogentcore.org/core/paint/renderers/rasterx"
	_ "cogentcore.org/core/text/shaped/shapers"
)

func init() {
	paint.NewSourceRenderer = htmlcanvas.New
	paint.NewImageRenderer = rasterx.New
	if js.Global().Get("document").Truthy() {
		rasterx.TextRenderer = renderText
	}
}

// renderText renders the given text onto the given image with the canvas
// of the browser, which has the fonts of the text (as that of an SVG).
func renderText(img *image.RGBA, txt *render.Text) bool {
	// The canvas only has the region of the text, with a margin for the
	// parts of glyphs that are outside of its bounds, which can start at
	// its top or at its baseline.
	ctx := txt.Context
	bb := txt.Text.Bounds.Translate(txt.Position)
	bb.ExpandByScalar(bb.Size().Y)
	region := bb.MulMatrix2(ctx.Cumulative).ToRect().Intersect(img.Rect).Intersect(ctx.Bounds.Rect.ToRect())
	if region.Empty() {
		return true
	}
	org := math32.FromPoint(region.Min)
	ctx.Cumulative = math32.Translate2D(-org.X, -org.Y).Mul(ctx.Cumulative)
	tx := *txt
	tx.Context = ctx
	rs := htmlcanvas.NewImage(math32.FromPoint(region.Size()))
	rs.RenderText(&tx)
	draw.Draw(img, region, rs.Image(), image.Point{}, draw.Over)
	return true
}

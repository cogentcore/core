// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"strconv"
	"strings"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/types"
	"golang.org/x/net/html"
)

// The canvas element is a replaced element: a box ([CanvasBox]) of the size
// of its width and height attributes, which are the size of its image in
// pixels and not lengths of CSS, so that its CSS can scale it. What scripts
// draw on it is shown by an app that runs them (see [CanvasBox.SetFrame]),
// as this package does not. Its children, which are for browsers without
// canvases, are not shown.

// CanvasDefaultWidth and CanvasDefaultHeight are the size of a canvas
// element without a width or height, as in browsers.
const (
	CanvasDefaultWidth  = 300
	CanvasDefaultHeight = 150
)

// CanvasBox is the box of a canvas element, which shows an image of what
// is drawn on it, stretched to the box. On desktop platforms, when the box
// is on a single color, the GPU scales and draws the image, as the frames
// of a [VideoBox], and also when it is fixed under the rest of the page
// (see [core.WidgetBase.StartsLayer]). Otherwise (as for a canvas over an image) it is drawn in
// the scene, for what is under and over it to be seen.
type CanvasBox struct {
	VideoBox
}

var _ = types.AddType(&types.Type{Name: "cogentcore.org/core/htmlcore/htmlengine.CanvasBox", IDName: "canvas-box",
	Doc: "CanvasBox is the box of a canvas element.", Embeds: []types.Field{{Name: "VideoBox"}}, Instance: &CanvasBox{}})

// CanvasSize returns the size of the given canvas element in pixels, by its
// attributes.
func CanvasSize(n *html.Node) (width, height int) {
	size := func(attr string, def int) int {
		v := strings.TrimSpace(GetAttr(n, attr))
		end := 0
		for end < len(v) && (v[end] >= '0' && v[end] <= '9' || (end == 0 && v[end] == '+')) {
			end++
		}
		if i, err := strconv.ParseInt(v[:end], 10, 32); err == nil {
			return int(i)
		}
		return def
	}
	return size("width", CanvasDefaultWidth), size("height", CanvasDefaultHeight)
}

// handleCanvas handles a canvas element: a [CanvasBox].
func handleCanvas(ctx *Context) core.Widget {
	cb := New[CanvasBox](ctx)
	w, h := CanvasSize(ctx.Node)
	// (as of a video, see [resolver.videoSize])
	cb.SetProperty("video-size", math32.Vec2(float32(max(w, 1)), float32(max(h, 1))))
	img := core.NewImage(cb)
	cb.Image = img
	img.NaturalDp = true
	img.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Set(units.Zero())
		s.ObjectFit = cb.Styles.ObjectFit
		s.Min.Zero()
	})
	return cb
}

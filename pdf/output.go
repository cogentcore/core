// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"image"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/styles/units"
)

// These functions render with the renderers of the paint package:
// import _ "cogentcore.org/core/paint/renderers" to install them,
// as core does.

// Painter returns a new painter of the size of the page at the given
// scale (pixels per point; 1 is 72 dpi), with the page rendered on a
// white background.
func (p *Page) Painter(scale float32) *paint.Painter {
	sz := p.Size().MulScalar(scale).Ceil()
	pc := paint.NewPainter(sz)
	pc.Fill.Color = colors.Uniform(colors.White)
	pc.Clear()
	p.Render(pc, math32.Scale2D(scale, scale))
	return pc
}

// RenderImage renders the page to an image at the given scale (pixels
// per point; 1 is 72 dpi), on a white background.
func (p *Page) RenderImage(scale float32) image.Image {
	return paint.RenderToImage(p.Painter(scale))
}

// RenderSVG renders the page to an SVG document at the given scale
// (pixels per point).
func (p *Page) RenderSVG(scale float32) []byte {
	return paint.RenderToSVG(p.Painter(scale))
}

// RenderPDF renders the page to a PDF document of the same size.
func (p *Page) RenderPDF() []byte {
	pc := p.Painter(1)
	un := units.NewContext()
	un.DPI = 72
	rd := paint.NewPDFRenderer(pc.Size, un)
	return rd.Render(pc.RenderDone()).Source()
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command pdf is an example of showing the pages of a PDF file
// with the pdfcore Pages widget: run it with the name of a PDF file, or
// with none for a small generated document.
package main

import (
	"os"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/pdf"
	"cogentcore.org/core/pdf/pdfcore"
	"cogentcore.org/core/styles"
)

// demo returns a small PDF document made with the paint PDF renderer.
func demo() []byte {
	pc := paint.NewPainter(math32.Vec2(400, 300))
	pc.Fill.Color = colors.Uniform(colors.Orange)
	pc.Rectangle(40, 40, 140, 100)
	pc.Draw()
	pc.Fill.Color = gradient.NewLinear().AddStop(colors.Blue, 0).AddStop(colors.Green, 1)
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
	fr := core.NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
		s.Overflow.Set(styles.OverflowAuto)
	})
	pp := pdfcore.NewPages(fr)
	if len(os.Args) > 1 {
		errors.Log(pp.Open(core.Filename(os.Args[1])))
	} else if doc, err := pdf.NewDocument(demo()); errors.Log(err) == nil {
		pp.SetDocument(doc)
	}
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(pp.MakeToolbar)
	})
	b.RunMainWindow()
}

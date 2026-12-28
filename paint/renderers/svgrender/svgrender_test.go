// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svgrender_test

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"strconv"
	"strings"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/pimage"
	"cogentcore.org/core/paint/ppath"
	_ "cogentcore.org/core/paint/renderers"
	. "cogentcore.org/core/paint/renderers/svgrender"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRenderer tests rendering paths, contexts, text, and images to an
// SVG document, and rendering that back to an image.
func TestRenderer(t *testing.T) {
	size := math32.Vec2(100, 80)
	rs := New(size).(*Renderer)
	un, sz := rs.Size()
	assert.Equal(t, units.UnitDot, un)
	assert.Equal(t, size, sz)
	assert.Nil(t, rs.Image(), "nothing rendered yet")
	assert.Nil(t, rs.Source())

	pc := paint.NewPainter(size)
	pc.Fill.Color = colors.Uniform(colors.Red)
	pc.Rectangle(5, 5, 10, 10)
	pc.Draw()
	pc.PushContext(nil, nil)
	pc.Transform = math32.Translate2D(20, 0)
	pc.Rectangle(0, 0, 10, 10)
	pc.Draw()
	pc.PopContext()
	pc.Transform = math32.Identity2()

	tsty := text.NewStyle()
	fsty := rich.NewStyle()
	tsty.ToDots(&pc.UnitContext)
	tx := rich.NewText(fsty, []rune("Hi there"))
	lns := shaped.NewShaper().WrapLines(tx, fsty, tsty, math32.Vec2(100, 40))
	pc.DrawText(lns, math32.Vec2(5, 30))

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{0, 0, 255, 255}), image.Point{}, draw.Src)
	big := image.NewRGBA(image.Rect(0, 0, 8, 8))
	pc.DrawImage(img, big, image.Rect(50, 50, 54, 54), image.Point{}, draw.Over)
	pc.DrawImage(colors.Uniform(colors.Green), nil, image.Rect(60, 60, 70, 70), image.Point{}, draw.Over)
	pc.Render.Add(&pimage.Params{Cmd: pimage.Draw, Op: draw.Over})
	pc.DrawImage(gradient.NewLinear().AddStop(colors.Red, 0).AddStop(colors.Blue, 1), nil, image.Rect(0, 0, 4, 4), image.Point{}, draw.Over)
	pc.Render.Add(pimage.NewTransform(math32.Rotate2D(0.3), math32.Identity2(), image.Rect(70, 10, 74, 14), img, nil, draw.Over))

	rs.Render(pc.RenderDone())
	src := string(rs.Source())
	require.NotEmpty(t, src)
	assert.Equal(t, 2, strings.Count(src, "<path"), src)
	assert.Contains(t, src, "translate(20", "the pushed context transform")
	assert.Contains(t, src, ">Hi there<", "the text run")
	assert.Equal(t, 2, strings.Count(src, "<rect"), "the uniform color, and the nil image, which fills the whole size")
	assert.Contains(t, src, `width="100"`)
	assert.Contains(t, src, "fill:#008000", "the green rectangle")
	assert.Contains(t, src, `viewBox="0 0 100 80"`)
	assert.Equal(t, 2, strings.Count(src, "<image"), "the drawn and transformed images")

	im := rs.Image()
	require.NotNil(t, im)
	assert.Equal(t, image.Rect(0, 0, 100, 80), im.Bounds())
	r, _, _, _ := im.At(10, 10).RGBA()
	assert.Equal(t, uint32(0xffff), r, "the red rectangle")

	rs.SetSize(units.UnitDot, math32.Vec2(50, 50))
	_, sz = rs.Size()
	assert.Equal(t, math32.Vec2(50, 50), sz)
}

// textStyles returns the attributes of the text elements of the given SVG
// document, by their text, with the properties of their style.
func textStyles(t *testing.T, src []byte) map[string]map[string]string {
	t.Helper()
	res := map[string]map[string]string{}
	var cur map[string]string
	dec := xml.NewDecoder(bytes.NewReader(src))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return res
		}
		require.NoError(t, err)
		switch x := tok.(type) {
		case xml.StartElement:
			cur = nil
			if x.Name.Local != "text" {
				continue
			}
			cur = map[string]string{}
			for _, a := range x.Attr {
				if a.Name.Local != "style" {
					cur[a.Name.Local] = a.Value
					continue
				}
				for p := range strings.SplitSeq(a.Value, ";") {
					if k, v, ok := strings.Cut(p, ":"); ok {
						cur[k] = v
					}
				}
			}
		case xml.CharData:
			if cur != nil {
				res[string(x)] = cur
			}
		case xml.EndElement:
			cur = nil
		}
	}
}

// TestTextStyle tests that text has the font that it was shaped with, with
// its size in dots, which are the units of the document, and its own colors,
// not those of the last path, which the style of the painter has.
func TestTextStyle(t *testing.T) {
	for _, dpi := range []float32{160, 320} {
		pc := paint.NewPainter(math32.Vec2(400, 300))
		pc.Stroke.Color = colors.Uniform(colors.Gray)
		pc.Stroke.Width.Pt(2)
		pc.Fill.Color = colors.Uniform(colors.Red)
		pc.Fill.Opacity = 0.5
		pc.Line(0, 0, 10, 10)
		pc.Draw()

		// as in a plot, whose units are not those of the painter
		uc := pc.UnitContext
		uc.DPI = dpi
		sc := dpi / 160
		sh := shaped.NewShaper()
		lines := func(tx rich.Text, fsty *rich.Style, size float32) *shaped.Lines {
			tsty := text.NewStyle()
			tsty.FontSize.Dp(size)
			tsty.CustomFont = "My Font"
			tsty.Color = colors.Blue
			tsty.ToDots(&uc)
			return sh.WrapLines(tx, fsty, tsty, math32.Vec2(400, 100))
		}
		plain := rich.NewStyle()
		big := rich.NewStyle()
		big.Size = 1.5
		big.Weight = rich.Bold
		big.Family = rich.Monospace
		big.SetFillColor(colors.Green)
		tx := rich.NewText(plain, []rune("plain"))
		tx.AddSpan(big, []rune("big"))
		pc.DrawText(lines(tx, plain, 20), math32.Vec2(5, 30))
		pc.DrawText(lines(rich.NewText(plain, []rune("default")), plain, 16), math32.Vec2(5, 60))
		custom := rich.NewStyle()
		custom.Family = rich.Custom
		custom.SetStrokeColor(colors.Orange)
		pc.DrawText(lines(rich.NewText(custom, []rune("custom")), custom, 12), math32.Vec2(5, 90))
		pc.Transform = math32.Rotate2DAround(math32.DegToRad(-90), math32.Vec2(20, 200))
		pc.DrawText(lines(rich.NewText(plain, []rune("rotated")), plain, 20), math32.Vec2(20, 200))

		rend := pc.RenderDone()
		rs := New(pc.Size).(*Renderer)
		src := rs.Render(rend).Source()
		sts := textStyles(t, src)
		px := func(v float32) string { return fmt.Sprintf("%gpx", v*sc) }
		for txt, want := range map[string]struct{ size, family, fill, stroke string }{
			"plain":   {px(20), "Noto Sans", "#0000FF", "none"},
			"big":     {px(30), "Roboto Mono", "#008000", "none"},
			"default": {px(16), "Noto Sans", "#0000FF", "none"},
			"custom":  {px(12), "My Font", "#0000FF", "#FFA500"},
			"rotated": {px(20), "Noto Sans", "#0000FF", "none"},
		} {
			st := sts[txt]
			require.NotNil(t, st, "%s in %s", txt, src)
			assert.Equal(t, want.size, st["font-size"], "%s at %g", txt, dpi)
			fam, _, _ := strings.Cut(st["font-family"], ",")
			assert.Equal(t, want.family, fam, txt)
			assert.Equal(t, want.fill, st["fill"], txt)
			assert.Equal(t, want.stroke, st["stroke"], txt)
			assert.NotContains(t, st, "stroke-width", txt)
			assert.NotContains(t, st, "fill-opacity", txt)
		}
		assert.Equal(t, "bold", sts["big"]["font-weight"])
		assert.Regexp(t, `^matrix\(\S+,-1,1,`, sts["rotated"]["transform"], "rotated by -90 degrees")

		// the text is not changed by rendering it
		again := New(pc.Size).Render(rend).Source()
		assert.Equal(t, sts, textStyles(t, again))
	}
}

// TestStrokeWidth tests that the width of a stroke is in dots, which are
// the units of the document, for units that depend on the DPI.
func TestStrokeWidth(t *testing.T) {
	pc := paint.NewPainter(math32.Vec2(100, 80))
	pc.Stroke.Color = colors.Uniform(colors.Black)
	pc.Stroke.Width.Pt(7.2)
	pc.Line(0, 0, 10, 10)
	pc.Draw()
	src := string(New(pc.Size).Render(pc.RenderDone()).Source())
	assert.Contains(t, src, "stroke-width:16px", "7.2pt at 160 DPI")
}

// TestSuperSub tests that superscripts are above the baseline of the text
// and subscripts are below it.
func TestSuperSub(t *testing.T) {
	pc := paint.NewPainter(math32.Vec2(200, 80))
	fsty, tsty := rich.NewStyle(), text.NewStyle()
	tsty.ToDots(&pc.UnitContext)
	super, sub := rich.NewStyle(), rich.NewStyle()
	super.Special = rich.Super
	sub.Special = rich.Sub
	tx := rich.NewText(fsty, []rune("base"))
	tx.AddSpan(super, []rune("up"))
	tx.AddSpan(sub, []rune("down"))
	pc.DrawText(shaped.NewShaper().WrapLines(tx, fsty, tsty, math32.Vec2(200, 40)), math32.Vec2(5, 30))
	sts := textStyles(t, New(pc.Size).Render(pc.RenderDone()).Source())
	y := func(txt string) float64 {
		require.NotNil(t, sts[txt], txt)
		v, err := strconv.ParseFloat(sts[txt]["y"], 32)
		require.NoError(t, err)
		return v
	}
	assert.InDelta(t, y("base")-0.25*16, y("up"), 0.01)
	assert.InDelta(t, y("base")+0.14*16, y("down"), 0.01)
}

// TestDashes tests that the dashes of a stroke are in the document, in
// dots, and are those of the image rendered from it.
func TestDashes(t *testing.T) {
	pc := paint.NewPainter(math32.Vec2(100, 20))
	pc.Stroke.Color = colors.Uniform(colors.Black)
	pc.Stroke.Width.Dot(4)
	pc.Stroke.Dashes = []float32{20, 10.5}
	pc.Line(0, 10, 100, 10)
	pc.Draw()
	pc.Stroke.Dashes = nil
	pc.Line(0, 18, 100, 18)
	pc.Draw()
	rs := New(pc.Size).(*Renderer)
	src := string(rs.Render(pc.RenderDone()).Source())
	assert.Contains(t, src, "stroke-dasharray:20,10.5;", src)
	assert.Equal(t, 1, strings.Count(src, "stroke-dasharray"), "not for the solid line")
	img := rs.Image()
	alpha := func(x, y int) uint32 { _, _, _, a := img.At(x, y).RGBA(); return a }
	assert.NotZero(t, alpha(10, 10), "in the first dash")
	assert.Zero(t, alpha(25, 10), "in the first gap")
	assert.NotZero(t, alpha(25, 18), "the solid line")
}

// TestMath tests that math is drawn as the path of its glyphs, at its
// position in the line, with the color of the text, not as its TeX source.
func TestMath(t *testing.T) {
	pc := paint.NewPainter(math32.Vec2(200, 80))
	pc.Stroke.Color = colors.Uniform(colors.Red) // not that of the text
	fsty, tsty := rich.NewStyle(), text.NewStyle()
	tsty.Color = colors.Blue
	tsty.ToDots(&pc.UnitContext)
	bold := rich.NewStyle()
	bold.Weight = rich.Bold // a run of its own
	tx := rich.NewText(fsty, []rune("before "))
	tx.AddSpan(bold, []rune("x^2"))
	tx.AddSpan(fsty, []rune(" after"))
	lns := shaped.NewShaper().WrapLines(tx, fsty, tsty, math32.Vec2(200, 40))
	require.Len(t, lns.Lines[0].Runs, 3)
	// as from TeX, which needs its packages to be installed
	run := lns.Lines[0].Runs[1].AsBase()
	run.Math.Path = *ppath.New().Rectangle(0, -10, 8, 10)
	run.Math.BBox = math32.B2(0, -10, 8, 0)
	run.MaxBounds = run.Math.BBox
	pc.DrawText(lns, math32.Vec2(5, 30))
	src := New(pc.Size).Render(pc.RenderDone()).Source()
	sts := textStyles(t, src)
	assert.Contains(t, sts, "before ")
	assert.Contains(t, sts, " after")
	assert.NotContains(t, string(src), "x^2")
	assert.Equal(t, 1, strings.Count(string(src), "<path"), string(src))
	_, ps, _ := strings.Cut(string(src), "<path")
	ps, _, _ = strings.Cut(ps, "/>")
	assert.Contains(t, ps, "fill:#0000FF")
	assert.Contains(t, ps, "stroke:none")
	pos := math32.Vec2(5, 30).Add(lns.Lines[0].Offset)
	pos.X += lns.Lines[0].Runs[0].Advance()
	assert.Contains(t, ps, fmt.Sprintf("translate(%g,%g)", pos.X, pos.Y))
}

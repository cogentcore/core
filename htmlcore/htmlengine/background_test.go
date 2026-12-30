// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

// TestBackgroundShorthand tests that the background shorthand without a
// color (as "0 0", with which a page may reset its buttons) makes the
// background transparent, and that one with a gradient of an
// unsupported kind keeps the color before it.
func TestBackgroundShorthand(t *testing.T) {
	b := core.NewBody()
	ctx := NewContext()
	assert.NoError(t, ReadHTMLString(ctx, b, "<style>.reset{background:0 0}.grad{background:#336699;background:conic-gradient(red, blue)}</style>"+
		"<button class=\"reset\">reset</button><button class=\"plain\">plain</button><div class=\"grad\">grad</div>"))
	bg := map[string]string{}
	core.RenderImage(b, core.Locked(b, func() {
		b.WalkDown(func(n tree.Node) bool {
			if wb := core.AsWidget(n); wb != nil {
				if cl := fmt.Sprint(wb.Property("class")); cl == "reset" || cl == "plain" || cl == "grad" {
					c := "none"
					if wb.Styles.Background != nil {
						c = colors.AsHex(colors.ToUniform(wb.Styles.Background))
					}
					bg[cl] = c
				}
			}
			return tree.Continue
		})
	}))
	assert.Contains(t, []string{"none", "#00000000"}, bg["reset"], "transparent")
	assert.Equal(t, "#EFEFEF", bg["plain"], "the default of buttons")
	assert.Equal(t, "#336699", bg["grad"], "the fallback color")
}

// TestComputedValue tests the values of properties as cascaded for the
// computed styles of scripts: of the rule that applies, inherited for
// inherited properties, and not for others.
func TestComputedValue(t *testing.T) {
	b := core.NewBody()
	ctx := NewContext()
	assert.NoError(t, ReadHTMLString(ctx, b, `<style>:root{--c:green} .a{text-align:center;color:var(--c);width:10px} .a .b{color:inherit;width:inherit} .c{text-align:initial}</style>`+
		`<div class="a"><h1 class="b">x</h1><p class="c" style="color: red !important">y</p></div>`))
	var doc *html.Node
	b.WalkDown(func(n tree.Node) bool {
		if nd, ok := core.AsWidget(n).Property("node").(*html.Node); ok && doc == nil {
			for doc = nd; doc.Parent != nil; doc = doc.Parent {
			}
		}
		return tree.Continue
	})
	h1 := css.SelectNodes(doc, "h1")[0]
	p := css.SelectNodes(doc, "p")[0]
	assert.Equal(t, "center", ctx.ComputedValue(h1, "text-align"), "inherited")
	assert.Equal(t, "green", ctx.ComputedValue(h1, "color"), "inherit, with var()")
	assert.Equal(t, "10px", ctx.ComputedValue(h1, "width"), "width: inherit")
	assert.Equal(t, "", ctx.ComputedValue(p, "width"), "not inherited")
	assert.Equal(t, "", ctx.ComputedValue(p, "text-align"), "initial")
	assert.Equal(t, "red", ctx.ComputedValue(p, "color"), "the inline style")
	assert.Equal(t, "green", ctx.ComputedValue(p, "--c"), "a custom property")
	assert.Equal(t, "", ctx.ComputedValue(p, "--C"), "custom properties are case sensitive")
}

// TestBackgroundInherit tests a background-color of inherit over the
// background of an earlier rule (as highlighted code blocks, a pre with
// background-color: inherit of the gray of its highlight block, over a
// green for pre): it is that of the parent.
func TestBackgroundInherit(t *testing.T) {
	src := `<style>pre { background-color: #eeffcc } .hl { background: #f8f8f8 } .hl pre { background-color: inherit }</style>` +
		`<div class="hl"><pre id="code">code</pre></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.Equal(t, color.RGBA{248, 248, 248, 255}, colors.AsRGBA(colors.ToUniform(ws["code"].Styles.Background)))
	})
}

// TestBackgroundImageChildren tests that a background image is drawn in all
// of the box of its element, also with an element in it, which draws the
// part of the image that is behind it.
func TestBackgroundImageChildren(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 40, 80)) // red over blue
	draw.Draw(im, im.Bounds(), colors.Uniform(colors.Red), image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(0, 40, 40, 80), colors.Uniform(colors.Blue), image.Point{}, draw.Src)
	clear := base64.StdEncoding.EncodeToString(pngOf(t, image.NewRGBA(image.Rect(0, 0, 4, 4))))
	b := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), b, `<div style="width:100px;height:200px;background:url(data:image/png;base64,`+
		base64.StdEncoding.EncodeToString(pngOf(t, im))+`) no-repeat center / cover"><img width="20" height="20" src="data:image/png;base64,`+clear+`"></div>`))
	var box math32.Box2
	img := core.RenderImage(b, func() {}, core.Locked(b, func() {
		for w := range b.AllWidgets() {
			if _, ok := w.AsWidget().Styles.Background.(*maskFill); ok {
				box = math32.B2FromRect(w.AsWidget().Geom.TotalBBox)
			}
		}
	}))
	at := func(x, y float32) color.RGBA {
		p := box.Min.Add(box.Size().Mul(math32.Vec2(x, y)))
		return img.RGBAAt(int(p.X), int(p.Y))
	}
	assert.Equal(t, colors.Red, at(0.05, 0.03), "behind the element in it")
	assert.Equal(t, colors.Red, at(0.8, 0.3))
	assert.Equal(t, colors.Blue, at(0.1, 0.7))
	assert.Equal(t, colors.Blue, at(0.9, 0.95))
}

// pngOf returns the given image as a PNG.
func pngOf(t *testing.T, im image.Image) []byte {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, im))
	return buf.Bytes()
}

// TestBackgroundGradients tests the gradients of backgrounds, with their
// own sizes and positions over the color of the element, as the lines of the
// grid of kaioreilly.com, and those of the elements in it, which do not
// draw them again.
func TestBackgroundGradients(t *testing.T) {
	const css = `html{--u:20px;--x:5px;--g:rgba(0,0,0,.5)} body{margin:0;background:#fff}
div{width:100px;height:40px}
.grid{background-color:#fff;background-image:linear-gradient(to right,var(--g) 1px,transparent 1px),linear-gradient(to bottom,var(--g) 1px,transparent 1px);background-position:var(--x) 0;background-size:var(--u) var(--u),calc(var(--u)/2) calc(var(--u)/2)}
.short{background:linear-gradient(red,red) 10px 0/20px 20px no-repeat #0f0}
.none{background:linear-gradient(red,red);background:#00f}
.off{background-image:linear-gradient(red,red);background-image:none;background-color:#0ff}
.over{position:relative;background:#f00} .over p{position:absolute;margin:0;inset:0;background:linear-gradient(90deg,transparent 50%,#00f 50%)}
.box{background:linear-gradient(red 50%,#00f 50%)} .box div{height:20px;width:50px;margin-top:0} .over p span{display:block;height:20px;width:80px}`
	b := core.NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
	ctx := NewContext()
	assert.NoError(t, ReadHTMLString(ctx, b, "<style>"+css+`</style><body><div class="grid"><div><div></div></div></div><div class="short"></div><div class="none"></div><div class="off"></div><div class="over"><p><span>.</span></p></div><div class="box"><div></div><div></div></div></body>`))
	pos := map[string]image.Point{}
	dp := float32(1)
	img := core.RenderImage(b, core.Locked(b, func() {
		dp = b.Styles.UnitContext.Dots(units.UnitDp)
		b.WalkDown(func(n tree.Node) bool {
			if wb := core.AsWidget(n); wb != nil {
				if cl := fmt.Sprint(wb.Property("class")); cl != "" && wb.Property("tag") == "div" {
					pos[cl] = wb.Geom.TotalBBox.Min
				}
			}
			return tree.Continue
		})
	}))
	at := func(cl string, x, y float32) string {
		p := pos[cl]
		return colors.AsHex(colors.AsRGBA(img.At(p.X+int((x+0.5)*dp), p.Y+int((y+0.5)*dp))))
	}
	gray := at("grid", 5, 5)
	assert.Contains(t, []string{"#7F7F7F", "#808080", "#7E7E7E"}, gray, "a line")
	assert.Equal(t, gray, at("grid", 25, 5), "the next one")
	assert.Equal(t, gray, at("grid", 12, 10), "a line across")
	assert.Equal(t, "#FFFFFF", at("grid", 12, 5), "between the lines")
	assert.Equal(t, "#00FF00", at("short", 5, 5))
	assert.Equal(t, "#FF0000", at("short", 15, 5))
	assert.Equal(t, "#00FF00", at("short", 15, 25), "not repeated")
	assert.Equal(t, "#0000FF", at("none", 5, 5), "a later shorthand")
	assert.Equal(t, "#00FFFF", at("off", 5, 5), "none")
	assert.Equal(t, "#FF0000", at("over", 5, 5), "seen through an overlay")
	assert.Equal(t, "#0000FF", at("over", 75, 5))
	assert.Equal(t, "#FF0000", at("box", 5, 15), "an element in the box of the gradient does not draw all of it")
	assert.Equal(t, "#0000FF", at("box", 5, 25))
}

// TestBackgroundFillRect tests that rendering a rectangle of a background
// with gradients has the colors of its pixels.
func TestBackgroundFillRect(t *testing.T) {
	layers := parseBackgroundLayers(css.DefaultLengthEnv(), "linear-gradient(45deg, rgba(255,0,0,.5), blue) 3px 5px/20px 10px, radial-gradient(#0f0, transparent) no-repeat 0 0/30px 30px, linear-gradient(to right, red, #0008)", true)
	assert.Len(t, layers, 3)
	bf := &backgroundFill{dp: 1, color: color.RGBA{10, 20, 30, 255}, shared: &placedLayers{}}
	for _, l := range layers {
		bf.layers = append(bf.layers, fillLayer{mask: l.own, grad: l.grad})
	}
	bf.Update(1, math32.B2(10, 20, 90, 70), math32.Identity2())
	r := image.Rect(5, 15, 100, 80)
	img := bf.RenderRect(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !assert.Equal(t, bf.At(x, y), color.Color(img.RGBAAt(x, y)), "%d,%d", x, y) {
				return
			}
		}
	}
}

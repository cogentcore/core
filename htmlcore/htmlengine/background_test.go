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
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

// TestBackgroundShorthand tests that the background shorthand without a
// color (as "0 0", with which a page may reset its buttons) makes the
// background transparent, and that one with a gradient (not supported)
// keeps the color before it.
func TestBackgroundShorthand(t *testing.T) {
	b := core.NewBody()
	ctx := NewContext()
	assert.NoError(t, ReadHTMLString(ctx, b, "<style>.reset{background:0 0}.grad{background:#336699;background:linear-gradient(red, blue)}</style>"+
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

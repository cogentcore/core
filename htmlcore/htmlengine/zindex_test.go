// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestZIndexFlexItem tests that a flex item with a z-index, which is not
// positioned, is rendered over the items after it with lower ones, as in
// CSS (as a site header whose dropdown menus are over
// the sticky header of the page, a grid item with a lower z-index), and
// that the z-index of a static element that is not a flex or grid item
// has no effect.
func TestZIndexFlexItem(t *testing.T) {
	src := `<div style="display: flex; flex-direction: column; width: 300px">` +
		`<header id="header" style="z-index: 20; background: gray"><div style="position: relative; width: 100px; height: 40px">` +
		`<div id="menu" style="position: absolute; top: 40px; width: 100px; height: 100px; background: red"></div></div></header>` +
		`<main id="main" style="z-index: 10; height: 200px; background: blue"><div id="block" style="z-index: 5">text</div></main></div>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	ws := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				ws[id] = wb
			}
		}
		return tree.Continue
	})
	var c image.Point
	img := core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		require.NotNil(t, ws["menu"])
		bb := ws["menu"].Geom.TotalBBox
		c = bb.Min.Add(bb.Size().Div(2))
		assert.Equal(t, 20, ws["header"].Styles.ZIndex)
		assert.Equal(t, 0, ws["block"].Styles.ZIndex, "the z-index of a block in a block has no effect")
	}))
	assert.Equal(t, color.RGBA{255, 0, 0, 255}, color.RGBAModel.Convert(img.At(c.X, c.Y)), "the menu is over the main")
}

// TestBorderTriangle tests the borders of a box of no size with a colored
// top and transparent sides, which is a triangle in CSS (as the arrow of
// a custom select, in its ::after): the sides of a
// border are filled between its outer and inner edges, with mitered
// corners.
func TestBorderTriangle(t *testing.T) {
	src := `<div id="tri" style="width: 0; height: 0; border-top: 20px solid red; border-right: 20px solid transparent; border-left: 20px solid transparent"></div>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	var tri *core.WidgetBase
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "tri" {
			tri = wb
		}
		return tree.Continue
	})
	require.NotNil(t, tri)
	var bb image.Rectangle
	img := core.RenderImage(bd, func() {}, core.Locked(bd, func() { bb = tri.Geom.TotalBBox }))
	red := color.RGBA{255, 0, 0, 255}
	at := func(fx, fy float32) color.RGBA {
		x := bb.Min.X + int(fx*float32(bb.Dx()))
		y := bb.Min.Y + int(fy*float32(bb.Dy()))
		return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
	}
	assert.Equal(t, red, at(0.5, 0.2), "the middle of the top is red")
	assert.Equal(t, red, at(0.5, 0.8), "the point of the triangle is red")
	assert.NotEqual(t, red, at(0.1, 0.8), "the corners below its sides are not")
	assert.NotEqual(t, red, at(0.9, 0.8), "the corners below its sides are not")
	assert.NotEqual(t, red, at(0.3, 0.75), "beside its sloped edges, it is not")
	assert.NotEqual(t, red, at(0.7, 0.75), "beside its sloped edges, it is not")
}

// TestImageBorderRadius tests that an image is in its rounded corners (as
// the round avatars of lobste.rs, in lines of text): the corners of a red
// image with a border-radius of 50% are not red, and its center is.
func TestImageBorderRadius(t *testing.T) {
	red := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := range red.Pix {
		red.Pix[i] = []uint8{255, 0, 0, 255}[i%4]
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, red))
	src := `<p>by <img id="avatar" style="border-radius: 50%; width: 32px; height: 32px" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"> someone</p>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	var av *core.WidgetBase
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "avatar" {
			av = wb
		}
		return tree.Continue
	})
	require.NotNil(t, av)
	var bb image.Rectangle
	img := core.RenderImage(bd, func() {}, core.Locked(bd, func() { bb = av.Geom.ContentBBox }))
	at := func(x, y int) color.RGBA { return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) }
	c := bb.Min.Add(bb.Size().Div(2))
	assert.Equal(t, color.RGBA{255, 0, 0, 255}, at(c.X, c.Y), "the center is red")
	assert.NotEqual(t, color.RGBA{255, 0, 0, 255}, at(bb.Min.X+1, bb.Min.Y+1), "the corner is not")
}

// TestModalDialog tests a dialog that scripts show as modal (marked with
// ModalAttr, as by showModal), with the style of browsers for :modal and a
// fixed width (as a "jump to" dialog): it is centered in the
// window, as high as its content, over the page; a closed dialog is not
// shown.
func TestModalDialog(t *testing.T) {
	src := `<div style="height: 600px">page</div><dialog id="modal" open ` + css.ModalAttr + ` style="width: 300px"><p>Jump to</p></dialog>` +
		`<dialog id="closed"><p>closed</p></dialog>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		m := ws["modal"]
		require.NotNil(t, m)
		bb := m.Geom.TotalBBox
		sc := m.Scene.Geom.TotalBBox
		assert.InDelta(t, float32(sc.Min.X+sc.Max.X)/2, float32(bb.Min.X+bb.Max.X)/2, float64(3*dp), "centered across")
		assert.InDelta(t, float32(sc.Min.Y+sc.Max.Y)/2, float32(bb.Min.Y+bb.Max.Y)/2, float64(3*dp), "centered down")
		assert.Less(t, float32(bb.Dy()), 150*dp, "as high as its content")
		if c := ws["closed"]; c != nil {
			assert.True(t, c.Geom.TotalBBox.Empty(), "the closed dialog is not shown")
		}
	})
}

// TestButtonAlign tests the alignment of the content of buttons: centered
// by default, and at the start of one with text-align: left and a display
// of flex (as a "jump to" button).
func TestButtonAlign(t *testing.T) {
	src := `<button id="a" style="width: 300px">Center</button><button id="b" style="width: 300px; display: flex; text-align: left">Jump to</button>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.Equal(t, styles.Center, ws["a"].Styles.Justify.Content)
		assert.Equal(t, styles.Start, ws["b"].Styles.Justify.Content)
	})
}

// TestModalDialogList tests a modal dialog that is a flex column of a header
// and a list that scrolls, with a max-height of a percentage of the window (as
// the search dialog of MDN), in an element of no height: it is as high as its content, at its margin from
// the top, up to its max-height, to which its list shrinks.
func TestModalDialogList(t *testing.T) {
	for _, mx := range []string{"60%", "calc(100% - 100px)"} {
		for _, n := range []int{0, 2, 60} {
			src := `<div style="height: 600px; width: 700px">page</div><section><dialog id="d" open ` + css.ModalAttr +
				` style="display: flex; flex-direction: column; padding: 0; border: 0; width: 300px; margin: 60px auto 10px; max-height: ` + mx + `">` +
				`<div id="h" style="height: 50px; flex-shrink: 0">head</div><ul id="u" style="margin: 0; padding: 0; overflow: auto">` +
				strings.Repeat(`<li style="height: 20px">x</li>`, n) + `</ul></dialog></section>`
			widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
				list := ws["u"].Geom.Size.Actual.Total.Y / dp
				assert.InDelta(t, 60, float32(ws["h"].Geom.TotalBBox.Min.Y)/dp, 2, "at its margin")
				if n < 60 {
					assert.InDelta(t, 20*n, list, 3, "%s, %d items", mx, n)
					return
				}
				assert.Greater(t, list, float32(150), "%s, many items", mx)
				assert.Less(t, list, float32(600), "%s, many items", mx)
				assert.True(t, ws["u"].This.(*core.Frame).HasScroll[math32.Y], "%s: it scrolls", mx)
			})
		}
	}
}

// TestShadowAroundTransparent tests that the shadow of an element with no
// background is only around it, also of one that is over others, as in CSS (as
// the line at the left of the links of the contents of MDN).
func TestShadowAroundTransparent(t *testing.T) {
	for _, st := range []string{"position: absolute; left: 0", "display: inline-block; margin-left: 20px"} {
		bd := core.NewBody()
		require.NoError(t, ReadHTMLString(NewContext(), bd, `<div style="position: relative; width: 60px; height: 40px; margin: 10px 40px"><a id="a" style="`+st+
			`; width: 60px; height: 30px; box-shadow: -10px 0 0 rgb(255, 0, 0)"></a></div>`))
		var bb image.Rectangle
		img := core.RenderImage(bd, func() {}, core.Locked(bd, func() {
			bd.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
				if cwb.Property("id") == "a" {
					bb = cwb.Geom.TotalBBox
					bb.Min = bb.Min.Add(cwb.Styles.TotalMargin().Pos().ToPointFloor())
				}
				return tree.Continue
			})
		}))
		require.False(t, bb.Empty())
		y := (bb.Min.Y + bb.Max.Y) / 2
		at := func(x int) color.RGBA { return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) }
		assert.Equal(t, color.RGBA{255, 0, 0, 255}, at(bb.Min.X-4), "%s: the shadow at its left", st)
		assert.NotEqual(t, color.RGBA{255, 0, 0, 255}, at((bb.Min.X+bb.Max.X)/2), "%s: none in it", st)
	}
}

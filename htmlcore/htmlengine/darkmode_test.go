// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

// darkColors has the colors that an element is rendered with.
type darkColors struct{ text, bg, border color.RGBA }

// readDark reads the given page in dark mode, and returns the colors of its
// elements with an id, and its context.
func readDark(t *testing.T, page string) (map[string]darkColors, *Context) {
	t.Helper()
	b := core.NewBody()
	ctx := NewContext()
	ctx.DarkMode = true
	require.NoError(t, ReadHTMLString(ctx, b, page))
	res := map[string]darkColors{}
	core.RenderImage(b, core.Locked(b, func() {
		b.WalkDown(func(n tree.Node) bool {
			wb := core.AsWidget(n)
			if wb == nil {
				return tree.Continue
			}
			if nd, ok := wb.Property("node").(*html.Node); ok && GetAttr(nd, "id") != "" {
				s := &wb.Styles
				rgba := func(c image.Image) color.RGBA {
					if c == nil {
						return color.RGBA{}
					}
					return colors.ToUniform(c)
				}
				res[GetAttr(nd, "id")] = darkColors{rgba(s.Color), rgba(s.Background), rgba(s.Border.Color.Top)}
			}
			return tree.Continue
		})
	}))
	return res, ctx
}

// tone returns the tone of the given color.
func tone(c color.RGBA) float32 { return hctOf(c).Tone }

// TestDarkMode tests that plain light backgrounds are inverted in dark mode,
// with the text and borders on them, and that others are kept, with theirs.
func TestDarkMode(t *testing.T) {
	c, _ := readDark(t, `<p id="none">x</p><p id="gray" style="color:#333">x</p>
<div id="white" style="background:white"><p id="inwhite">x</p><p id="inherit" style="color:inherit">x</p></div>
<div id="card" style="background:#eee;border:1px solid #ccc">x</div>
<div id="button" style="background:#0a58ca;color:white">x<p id="inbutton">x</p></div>
<div id="yellow" style="background:#ffd800"><p id="inyellow">x</p><div id="nested" style="background:#fff">x</div></div>
<div id="black" style="background:black;color:white">x</div>
<div id="rule" style="border-top:3px solid #ffd800">x</div>
<div id="clear" style="background:rgba(255,255,255,0.5)">x</div>`)
	surface := darkSurface()
	white, black := colors.White, colors.Black
	assert.Greater(t, tone(c["none"].text), float32(85), "text with no color")
	assert.Greater(t, tone(c["gray"].text), float32(60))
	assert.Less(t, tone(c["gray"].text), tone(c["none"].text), "less contrast, as in the page")
	assert.Equal(t, surface, c["white"].bg)
	assert.Equal(t, c["none"].text, c["inwhite"].text)
	assert.Equal(t, c["none"].text, c["inherit"].text, "inverted once")
	assert.Greater(t, tone(c["card"].bg), tone(surface), "a gray card is still seen on the page")
	assert.Less(t, tone(c["card"].bg), float32(30))
	assert.Less(t, tone(c["card"].border), float32(45))
	assert.Equal(t, color.RGBA{0x0a, 0x58, 0xca, 255}, c["button"].bg, "a colored background is kept")
	assert.Equal(t, white, c["button"].text)
	assert.Equal(t, white, c["inbutton"].text, "inherited")
	assert.Equal(t, black, c["inyellow"].text, "text with no color on a kept background")
	assert.Equal(t, surface, c["nested"].bg)
	assert.Equal(t, c["none"].text, c["nested"].text)
	assert.Equal(t, white, c["black"].text)
	assert.Greater(t, tone(c["black"].bg), tone(surface), "seen on the inverted page")
	assert.Equal(t, color.RGBA{0xff, 0xd8, 0, 255}, c["rule"].border, "a light color is seen on dark")
	assert.EqualValues(t, 128, c["clear"].bg.A)
	assert.Less(t, tone(c["clear"].bg), float32(20))
}

// TestDarkModeScheme tests that the dark styles of a page are used in dark
// mode, and kept, on a dark canvas if the page supports a dark color scheme.
func TestDarkModeScheme(t *testing.T) {
	page := `<style>#a{background:white;color:black}@media (prefers-color-scheme: dark){#a{background:#1d1d1d;color:#ddd}}</style>
<div id="a">x</div><p id="b">x</p><p id="c" style="color:#eee">x</p><p id="d" style="color:#111">x</p>`
	c, ctx := readDark(t, `<html><head><meta name="color-scheme" content="light dark"></head><body>`+page+`</body></html>`)
	assert.Equal(t, color.RGBA{0x1d, 0x1d, 0x1d, 255}, c["a"].bg)
	assert.Equal(t, color.RGBA{0xdd, 0xdd, 0xdd, 255}, c["a"].text)
	assert.Greater(t, tone(c["b"].text), float32(85))
	assert.Equal(t, color.RGBA{0xee, 0xee, 0xee, 255}, c["c"].text, "for the dark canvas")
	assert.Greater(t, tone(c["d"].text), float32(80), "which would not be seen")
	assert.True(t, ctx.MediaMatches("(prefers-color-scheme: dark)"))
	assert.False(t, ctx.MediaMatches("(prefers-color-scheme: light)"))
	assert.True(t, ctx.NewPage().DarkMode)
	assert.False(t, NewContext().MediaMatches("(prefers-color-scheme: dark)"))
}

// TestDarkMarkup tests the colors of the markup of text in dark mode.
func TestDarkMarkup(t *testing.T) {
	_, ctx := readDark(t, `<p>x</p>`)
	doc, err := html.Parse(strings.NewReader(`<div style="background:#036"><span>x</span></div><p><span>y</span></p>`))
	require.NoError(t, err)
	var spans []*html.Node
	for n := range doc.Descendants() {
		if n.Data == "span" {
			spans = append(spans, n)
		}
	}
	require.Len(t, spans, 2)
	clr, bg := ctx.darkMarkup(spans[0], "white", "")
	assert.Equal(t, "#FFFFFF", clr, "on a kept background")
	assert.Equal(t, "", bg)
	clr, _ = ctx.darkMarkup(spans[1], "#000", "")
	assert.Equal(t, colors.AsHex(invertTone(colors.Black)), clr)
	assert.Equal(t, clr, darkSVG(ctx.darkRoot(), "fill", "black"))
	assert.Equal(t, "none", darkSVG(ctx.darkRoot(), "fill", "none"))
}

// TestDarkImage tests that only the images that are dark drawings on a
// transparent background are inverted in dark mode.
func TestDarkImage(t *testing.T) {
	ctx := NewContext()
	ctx.DarkMode = true
	drawing := func(bg, fg color.Color) image.Image {
		im := image.NewNRGBA(image.Rect(0, 0, 20, 20))
		for y := range 20 {
			for x := range 20 {
				im.Set(x, y, bg)
				if x > 5 && x < 12 {
					im.Set(x, y, fg)
				}
			}
		}
		return im
	}
	on := ctx.darkRoot()
	logo := drawing(color.Transparent, color.Black)
	im := ctx.darkImage(on, logo)
	assert.Greater(t, tone(colors.AsRGBA(im.At(8, 8))), float32(85))
	assert.Zero(t, colors.AsRGBA(im.At(0, 0)).A)
	assert.Greater(t, tone(colors.AsRGBA(ctx.darkImage(darkState{colors.Black, darkKeep}, logo).At(8, 8))), float32(85), "on the dark styles of a page")
	for _, keep := range []image.Image{drawing(color.White, color.Black), drawing(color.Transparent, color.White), drawing(color.Transparent, color.RGBA{200, 0, 0, 255})} {
		assert.Equal(t, keep, ctx.darkImage(on, keep))
	}
	assert.Equal(t, logo, ctx.darkImage(darkState{colors.White, darkKeep}, logo), "on a light background that is kept")
	ctx.DarkMode = false
	assert.Equal(t, logo, ctx.darkImage(on, logo))
}

// TestDarkBackgroundImage tests that the text on a background image is kept
// with it in dark mode only if the image is what the text is on: not if it
// could not be gotten, or is an icon beside the text.
func TestDarkBackgroundImage(t *testing.T) {
	data := func(w, h int) string {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(im, im.Bounds(), colors.Uniform(colors.White), image.Point{}, draw.Src)
		var b bytes.Buffer
		require.NoError(t, png.Encode(&b, im))
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	}
	c, _ := readDark(t, `<div id="cover" style="background:url(`+data(8, 8)+`) no-repeat center / cover">x</div>
<div id="icon" style="background:url(`+data(8, 9)+`) no-repeat left center">x</div>
<div id="large" style="background:url(`+data(300, 60)+`) no-repeat">x</div>
<div id="missing" style="background:url(data:image/png;base64,AAAA) no-repeat center / cover">x</div>
<div id="iconwhite" style="background:white url(`+data(9, 8)+`) no-repeat">x</div>
<div id="pill" style="background:#ed4b56;color:#010101;;background:#ff3040;padding:8px"><span id="one" style="color:#fefefe;display:block">1</span></div>`)
	assert.Equal(t, colors.Black, c["cover"].text)
	assert.Equal(t, colors.Black, c["large"].text)
	for _, id := range []string{"icon", "missing", "iconwhite"} {
		assert.Greater(t, tone(c[id].text), float32(85), id)
	}
	assert.Equal(t, color.RGBA{0xff, 0x30, 0x40, 255}, c["pill"].bg, "with an empty declaration in its style")
	assert.Equal(t, color.RGBA{0xfe, 0xfe, 0xfe, 255}, c["one"].text)
}

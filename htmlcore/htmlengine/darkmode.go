// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"image"
	"image/color"
	"strings"
	"sync"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/cam/hct"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/styles"
	"golang.org/x/net/html"
)

// The dark mode (see [Context.DarkMode]) adapts the colors of pages, which
// are mostly made for a light background, to a dark one. The cascade is
// that of the page, in its own colors, and the colors are only changed for
// what is rendered, by the background that they are on in the page (see
// [darkState]):
//   - A plain light background (light, and of little color) is inverted,
//     by its tone in the HCT color space, which keeps its hue, and so are
//     the text and the borders on it: they contrast as in the page.
//   - Another background (dark, colored, or an image) is kept, with the
//     text on it, as of a colored button or a banner.
//   - Images are kept, but those that are dark drawings on a transparent
//     background, as logos, which would not be seen, are inverted.
//
// The dark styles of a page (of prefers-color-scheme: dark) are used too,
// and are then kept as they are, being dark, while the parts of the page
// that they leave light are inverted.

// darkMode is what is done with the colors on a background in dark mode.
type darkMode int32

const (
	// darkInvert is for a plain light background, which is inverted, with
	// the colors on it.
	darkInvert darkMode = iota

	// darkKeep is for a background that is kept, with the colors on it.
	darkKeep

	// darkCanvas is for the canvas of a page that supports a dark color
	// scheme, which is dark: the light colors on it are for it, and the
	// dark ones, which would not be seen, are inverted.
	darkCanvas
)

// darkState is the state of an element for dark mode.
type darkState struct {
	// bg is the background that the element is on in the page (including
	// its own), which is opaque.
	bg color.RGBA

	// mode is what is done with the colors on it.
	mode darkMode
}

// darkBlock has the colors of an element in the page, for dark mode, which
// its children inherit, instead of those that it is rendered with.
type darkBlock struct {
	darkState

	// color is the color of the text of the element in the page, and auto is
	// whether no color is set, so that it is the default one (see
	// [darkState.defaultColor]).
	color image.Image
	auto  bool

	// background is the background of the element in the page.
	background image.Image
}

// tones are the tones of the dark mode, and the limits of its cases.
const (
	// darkTextTone is the tone that black is inverted to (as of the text
	// of the dark color scheme).
	darkTextTone = 90

	// invertedMidTone is the tone that the grays in the middle are inverted
	// to, which are readable on both backgrounds.
	invertedMidTone = 54

	// lightTone is the minimum tone of a plain light background, and
	// lightChroma is its maximum chroma: a more colored one is kept.
	lightTone, lightChroma = 70, 32

	// liftedTone is the tone that backgrounds that are darker, and not
	// colored, are lifted to on a background that was inverted, on which
	// they would not be seen (as a black button).
	liftedTone = 22

	// neutralChroma is the maximum chroma of a color that is seen as a gray.
	neutralChroma = 10
)

// darkSurface returns the background of a page in dark mode, which white is
// inverted to: that of the dark color scheme of the app.
func darkSurface() color.RGBA {
	return colors.ToUniform(colors.Schemes.Dark.Surface)
}

// hctOf returns the given color in the HCT color space, without its alpha.
func hctOf(c color.RGBA) hct.HCT {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.A = 255
	return hct.FromColor(n)
}

// withTone returns the given color with the given tone, and the same alpha.
func withTone(c color.RGBA, h hct.HCT, tone float32) color.RGBA {
	r := h.WithTone(tone).AsRGBA()
	return colors.AsRGBA(color.NRGBA{r.R, r.G, r.B, c.A})
}

// invertedTones caches the results of [invertTone], which takes a while, as
// pages have few colors, for many elements.
var invertedTones sync.Map

// toneKey is the key of [invertedTones]: a color and the dark surface.
type toneKey struct{ c, surface color.RGBA }

// invertTone returns the given color with its tone inverted, for dark
// mode: white is the [darkSurface], and black a light gray, and grays
// between them that are readable on white are on the dark surface.
func invertTone(c color.RGBA) color.RGBA {
	if c.A == 0 {
		return c
	}
	surface := darkSurface()
	k := toneKey{c, surface}
	if r, ok := invertedTones.Load(k); ok {
		return r.(color.RGBA)
	}
	h := hctOf(c)
	low := hctOf(surface).Tone
	var res color.RGBA
	const mid, midTone = 60, invertedMidTone
	switch {
	case h.Tone > 99.5: // exactly, as it is next to the app
		res = colors.AsRGBA(color.NRGBA{surface.R, surface.G, surface.B, c.A})
	case h.Tone > mid:
		res = withTone(c, h, midTone-(h.Tone-mid)*(midTone-low)/(100-mid))
	default:
		res = withTone(c, h, darkTextTone-h.Tone*(darkTextTone-midTone)/mid)
	}
	invertedTones.Store(k, res)
	return res
}

// isPlainLight returns whether the given opaque background is a plain light
// one, which is inverted in dark mode.
func isPlainLight(c color.RGBA) bool {
	h := hctOf(c)
	return h.Tone >= lightTone && h.Chroma <= lightChroma
}

// on returns the state of an element with the given background on the state
// that it is in, and the background that it is rendered with; image is
// whether it also has a background image, which is over the color.
func (ds darkState) on(bg color.RGBA, image bool) (darkState, color.RGBA) {
	if bg.A == 0 && !image {
		return ds, bg
	}
	eff := bg
	if bg.A < 255 {
		eff = colors.AlphaBlend(ds.bg, bg)
	}
	if !image && isPlainLight(eff) {
		return darkState{eff, darkInvert}, invertTone(bg)
	}
	res := bg
	if ds.mode == darkInvert {
		if bg.A > 0 && bg.A < 255 {
			res = eff // as over the light background, which is not there
		}
		if h := hctOf(res); !image && h.Tone < liftedTone && h.Chroma < neutralChroma {
			res = withTone(res, h, liftedTone)
		}
	}
	return darkState{eff, darkKeep}, res
}

// background returns the state and the rendered background for the given
// background (see [darkState.on]), which can be a gradient.
func (ds darkState) background(bg image.Image, image bool) (darkState, image.Image) {
	g, ok := bg.(gradient.Gradient)
	if !ok {
		st, res := ds.on(colors.ToUniform(bg), image)
		return st, colors.Uniform(res)
	}
	stops := g.AsBase().Stops
	if len(stops) == 0 {
		return ds, bg
	}
	// inverted only if all of its colors are, and otherwise kept, on the
	// color in the middle of it
	invert := !image
	for _, s := range stops {
		if st, _ := ds.on(stopColor(s), false); st.mode != darkInvert {
			invert = false
		}
	}
	mid, _ := ds.on(stopColor(stops[len(stops)/2]), false)
	if !invert {
		mid.mode = darkKeep
		return mid, bg
	}
	g = gradient.CopyOf(g)
	stops = g.AsBase().Stops
	for i := range stops {
		stops[i].Color = invertTone(stops[i].Color)
	}
	return mid, g
}

// stopColor returns the color of the given stop, with its opacity.
func stopColor(s gradient.Stop) color.RGBA {
	return colors.ApplyOpacity(s.Color, s.Opacity)
}

// foreground returns the color that the given color of the text (or a
// border) on the background of the state is rendered with.
func (ds darkState) foreground(c color.RGBA) color.RGBA {
	switch ds.mode {
	case darkInvert:
		// a light color that is not a gray is seen on both
		if h := hctOf(c); h.Chroma > lightChroma && h.Tone > invertedMidTone {
			return c
		}
		return invertTone(c)
	case darkCanvas:
		if hctOf(c).Tone < 50 {
			return invertTone(c)
		}
	}
	return c
}

// foregroundImage is [darkState.foreground] for a color of a style.
func (ds darkState) foregroundImage(c image.Image) image.Image {
	u, ok := c.(*image.Uniform)
	if !ok || u == nil {
		return c
	}
	return colors.Uniform(ds.foreground(colors.AsRGBA(u.C)))
}

// defaultColor returns the color of the text of the page on the background
// of the state if no color is set: black, or white on a dark background, on
// which it could not be read in the page either.
func (ds darkState) defaultColor() color.RGBA {
	if ds.mode != darkInvert && hctOf(ds.bg).Tone < 50 {
		return colors.ToUniform(colors.Schemes.Dark.OnSurface)
	}
	return colors.Black
}

// darkRoot returns the state of the canvas of the page: white, unless it
// supports a dark color scheme (of the color-scheme property of its root,
// or its meta element).
func (c *Context) darkRoot() darkState {
	if c.darkCanvas {
		return darkState{darkSurface(), darkCanvas}
	}
	return darkState{colors.White, darkInvert}
}

// setDarkCanvas sets whether the page with the given root supports a dark
// color scheme, once its style sheets have been read.
func (c *Context) setDarkCanvas(root *html.Node) {
	c.darkCanvas, c.darkNodes = false, nil
	if !c.DarkMode {
		return
	}
	dark := func(v string) bool {
		for _, f := range strings.Fields(strings.ToLower(v)) {
			if f == "dark" {
				return true
			}
		}
		return false
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "html":
				c.darkCanvas = c.darkCanvas || dark(c.declaration(n, "color-scheme"))
			case "meta":
				if strings.EqualFold(strings.TrimSpace(GetAttr(n, "name")), "color-scheme") {
					c.darkCanvas = c.darkCanvas || dark(GetAttr(n, "content"))
				}
			case "body":
				return
			}
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(root)
}

// darkParent returns the colors that the children of the given widget
// inherit, in the page: those of it, or of the nearest one that it is in
// that has them.
func (c *Context) darkParent(pw core.Widget) darkBlock {
	for pw != nil {
		if bs := c.blocks[pw]; bs != nil && bs.dark != nil {
			return *bs.dark
		}
		pw, _ = pw.AsTree().Parent.(core.Widget)
	}
	return darkBlock{darkState: c.darkRoot(), auto: true}
}

// darkStyle is the dark mode of an element as it is styled: the
// declarations apply to the colors in the page, between [Context.startDark]
// and [darkStyle.apply], which sets those that it is rendered with.
type darkStyle struct {
	parent darkBlock

	// start is the color before the declarations of the element, and own is
	// whether that is of the theme of a widget, which is kept.
	start  image.Image
	own    bool
	border [4]image.Image
}

// startDark sets the color of the given style to that of the page, for the
// declarations of the element to apply to. plain is whether the look of the
// widget is all from CSS.
func (c *Context) startDark(pw core.Widget, s *styles.Style, plain bool) *darkStyle {
	d := &darkStyle{parent: c.darkParent(pw), own: !plain}
	if plain {
		if d.parent.auto {
			s.Color = colors.Uniform(d.parent.defaultColor())
		} else {
			s.Color = d.parent.color
		}
	}
	d.start = s.Color
	d.border = borderColors(s)
	return d
}

// isBackdrop returns whether the given background image, if any, is what
// the text of its element is on in the page, which is then kept with the
// text: one that could be gotten, that is not mostly transparent, and that
// covers the element, or is large, unlike an icon beside the text.
func (c *Context) isBackdrop(m *cssMask) bool {
	if m == nil || m.url == "" {
		return false
	}
	src := c.maskSourceOf(m.url)
	if src == nil {
		return false
	}
	covers := !m.hasRepeat || m.repeat || strings.Contains(m.size, "cover") || strings.HasPrefix(m.size, "100%")
	if !covers && (src.size.X < 200 || src.size.Y < 50) {
		return false
	}
	return src.raster == nil || !isMostlyClear(src.raster)
}

// isMostlyClear returns whether most of the given image is transparent, on
// samples of its pixels.
func isMostlyClear(im image.Image) bool {
	if o, ok := im.(interface{ Opaque() bool }); ok && o.Opaque() {
		return false
	}
	b := im.Bounds()
	step := max(1, max(b.Dx(), b.Dy())/50)
	total, clear := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			total++
			if _, _, _, a := im.At(x, y).RGBA(); a < 0x8000 {
				clear++
			}
		}
	}
	return clear*2 > total
}

// borderColors returns the colors of the sides of the border.
func borderColors(s *styles.Style) [4]image.Image {
	bc := &s.Border.Color
	return [4]image.Image{bc.Top, bc.Right, bc.Bottom, bc.Left}
}

// apply sets the colors that the element is rendered with, from those of
// its declarations, and those of the page in the state of its block. The
// background is before any mask or background image is applied to it.
func (d *darkStyle) apply(c *Context, st *cssState, s *styles.Style, bs *blockState) {
	db := &darkBlock{darkState: d.parent.darkState, color: s.Color, background: s.Background}
	bs.dark = db
	image := c.isBackdrop(st.bgImage)
	mask := st.mask != nil && st.mask.url != ""
	switch {
	case st.hasBg && (mask || st.bgCurrentColor): // drawn with it, as an icon
		s.Background = d.parent.foregroundImage(s.Background)
	case st.hasBg && s.Background != nil:
		db.darkState, s.Background = d.parent.darkState.background(s.Background, image)
	case image:
		db.mode = darkKeep
	}

	changed := s.Color != d.start
	switch {
	case changed:
		s.Color = db.foregroundImage(s.Color)
	case d.own: // of the theme, unless it is on a background of the page
		db.color, db.auto = nil, true
		if st.hasBg && st.background != nil {
			s.Color = colors.Uniform(db.foreground(db.defaultColor()))
		}
	case d.parent.auto:
		db.auto = true
		s.Color = colors.Uniform(db.foreground(db.defaultColor()))
	default:
		s.Color = db.foregroundImage(s.Color)
	}

	// the borders are on the background around the element, but go with its
	// own if that is kept (as the border of a button in its color)
	on := d.parent.darkState
	if db.mode == darkKeep {
		on.mode = darkKeep
	}
	for i, bc := range borderColors(s) {
		if bc != nil && bc != d.border[i] {
			css.SetSide(&s.Border.Color, i, on.foregroundImage(bc))
		}
	}
}

// darkNode returns the colors of the given element in the page from its
// declarations and those of the elements it is in, for what is rendered
// before it is styled, as the markup of text.
func (c *Context) darkNode(n *html.Node) darkBlock {
	if !c.DarkMode || n == nil || n.Type == html.DocumentNode {
		return darkBlock{darkState: c.darkRoot(), auto: true}
	}
	if n.Type != html.ElementNode {
		return c.darkNode(n.Parent)
	}
	if db, ok := c.darkNodes[n]; ok {
		return db
	}
	db := c.darkNode(n.Parent)
	if db.auto {
		db.color = nil
	}
	bg := ""
	st := &cssState{env: c.readEnv()} // for its background image
	for _, d := range c.declarations(n) {
		if d.invalid {
			continue
		}
		switch d.Property {
		case "background", "background-color", "background-image", "background-size", "background-repeat":
			if op := compileBackgroundImage(d.Property, d.Value); op != nil {
				op(st, nil, nil)
			}
			if d.Property == "background" || d.Property == "background-color" {
				bg = css.BackgroundColor(d.Value)
			}
		case "color":
			if strings.EqualFold(d.Value, "inherit") || strings.EqualFold(d.Value, "unset") {
				continue
			}
			if cl, ok := css.ParseColor(d.Value).(*image.Uniform); ok {
				db.color, db.auto = cl, false
			}
		}
	}
	hasImage := c.isBackdrop(st.bgImage)
	if cl, ok := css.ParseColor(bg).(*image.Uniform); ok {
		db.darkState, _ = db.on(colors.AsRGBA(cl.C), hasImage)
	} else if hasImage {
		db.mode = darkKeep
	}
	if c.darkNodes == nil {
		c.darkNodes = map[*html.Node]darkBlock{}
	}
	c.darkNodes[n] = db
	return db
}

// darkMarkup returns the values of the color and background-color of the
// style of the markup of the given element of text that it is rendered
// with, from those of its declarations ("" if it has none).
func (c *Context) darkMarkup(n *html.Node, clr, bg string) (rclr, rbg string) {
	db := c.darkNode(n)
	own := false // whether it has a background of its own
	if u, ok := css.ParseColor(bg).(*image.Uniform); ok {
		_, r := c.darkNode(n.Parent).on(colors.AsRGBA(u.C), false)
		own = r.A > 0
		rbg = colors.AsHex(r)
	}
	if u, ok := css.ParseColor(clr).(*image.Uniform); ok {
		rclr = colors.AsHex(db.foreground(colors.AsRGBA(u.C)))
	} else if own { // the text of what it is in is for another background
		cl := db.defaultColor()
		if !db.auto {
			cl = colors.ToUniform(db.color)
		}
		rclr = colors.AsHex(db.foreground(cl))
	}
	return rclr, rbg
}

// svgColorProperties are the properties of the elements of an svg with colors.
var svgColorProperties = map[string]bool{"fill": true, "stroke": true, "color": true, "stop-color": true}

// darkSVG returns the value of the given property of an element of the svg
// on the background of the given state: the grays are inverted, if it is.
func darkSVG(ds darkState, prop, val string) string {
	if ds.mode == darkKeep || !svgColorProperties[prop] {
		return val
	}
	switch v := strings.ToLower(strings.TrimSpace(val)); {
	case v == "", v == "none", v == "inherit", v == "transparent", v == "currentcolor", v == "unset", strings.HasPrefix(v, "url("), strings.HasPrefix(v, "context-"):
		return val
	}
	u, ok := css.ParseColor(val).(*image.Uniform)
	if !ok {
		return val
	}
	cl := colors.AsRGBA(u.C)
	if hctOf(cl).Chroma > neutralChroma {
		return val
	}
	return colors.AsHex(ds.foreground(cl))
}

// darkImage returns the given image of an element with the given state as
// it is rendered in dark mode: that of a dark drawing on a transparent background, as a
// logo or an icon, on a background that is inverted, or dark (as of the
// dark styles of the page), has its grays inverted, and others are as they
// are.
func (c *Context) darkImage(ds darkState, im image.Image) image.Image {
	if !c.DarkMode || im == nil {
		return im
	}
	if ds.mode == darkKeep && hctOf(ds.bg).Tone >= 40 { // seen on it
		return im
	}
	if !isDarkDrawing(im) {
		return im
	}
	var grays [256]color.RGBA
	for i := range grays {
		grays[i] = invertTone(color.RGBA{uint8(i), uint8(i), uint8(i), 255})
	}
	b := im.Bounds()
	res := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := color.NRGBAModel.Convert(im.At(x, y)).(color.NRGBA)
			if g, ok := grayOf(p); ok {
				r := grays[g]
				p = color.NRGBA{r.R, r.G, r.B, p.A}
			}
			res.SetNRGBA(x, y, p)
		}
	}
	return res
}

// grayOf returns the gray level of the given color, and whether it is a gray.
func grayOf(p color.NRGBA) (uint8, bool) {
	hi, lo := max(p.R, p.G, p.B), min(p.R, p.G, p.B)
	return uint8((int(p.R) + int(p.G) + int(p.B)) / 3), hi-lo < 28
}

// isDarkDrawing returns whether the given image is a drawing on a
// transparent background that is mostly of dark grays, without light
// ones, on samples of its pixels.
func isDarkDrawing(im image.Image) bool {
	if o, ok := im.(interface{ Opaque() bool }); ok && o.Opaque() {
		return false
	}
	b := im.Bounds()
	step := max(1, max(b.Dx(), b.Dy())/200)
	total, clear, dark, light := 0, 0, 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			total++
			p := color.NRGBAModel.Convert(im.At(x, y)).(color.NRGBA)
			if p.A < 128 {
				clear++
				continue
			}
			if g, ok := grayOf(p); ok && g < 110 {
				dark++
			} else if ok && g > 180 {
				light++
			}
		}
	}
	drawn := total - clear
	return drawn > 0 && clear*20 > total && dark*2 > drawn && light*20 < drawn
}

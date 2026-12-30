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
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// bgLayer is a layer of a background with gradients: a gradient, or the URL
// of an image, with its own size, position and repeat if it is of the
// background shorthand (and otherwise those of the lists of the element).
type bgLayer struct {
	grad *css.Gradient
	url  string
	own  *cssMask
}

// parseBackgroundLayers returns the layers of the given background-image, or
// background shorthand, the top one first, or nil if one is not supported.
func parseBackgroundLayers(env *css.LengthEnv, val string, shorthand bool) []bgLayer {
	var layers []bgLayer
	hasGradient := false
	for _, v := range css.SplitTopLevel(val, ',') {
		var l bgLayer
		var pos, size, repeat []string
		fields := []string{strings.TrimSpace(v)}
		if shorthand {
			fields = css.SplitTopLevelSpaces(spaceSlashes(v))
			l.own = &cssMask{repeat: true, hasRepeat: true}
		}
		inSize := false
		for _, f := range fields {
			lf := strings.ToLower(f)
			switch {
			case strings.HasPrefix(lf, "url("):
				l.url = css.MaskURL(f)
			case strings.Contains(lf, "gradient("):
				if l.grad = css.ParseGradient(env, f); l.grad == nil {
					return nil
				}
				hasGradient = true
			case lf == "none":
			case !shorthand:
				return nil // (as an image-set)
			case lf == "/":
				inSize = true
			case strings.HasSuffix(lf, "repeat"), strings.HasPrefix(lf, "repeat-"), lf == "round", lf == "space":
				repeat = append(repeat, lf)
			case strings.HasSuffix(lf, "-box"), lf == "fixed", lf == "scroll", lf == "local":
			case inSize && len(size) < 2 && (lf == "cover" || lf == "contain" || lf == "auto" || css.IsPositionWord(lf) || strings.HasPrefix(lf, "calc(")):
				size = append(size, lf)
			case css.IsPositionWord(lf):
				pos = append(pos, lf)
			}
		}
		if l.own != nil {
			l.own.position = strings.Join(pos, " ")
			l.own.size = css.ResolveMaskSize(env, strings.Join(size, " "))
			if len(repeat) > 0 {
				l.own.repeatValue(strings.Join(repeat, " "))
			}
		}
		if l.grad != nil || l.url != "" {
			layers = append(layers, l)
		}
	}
	if !hasGradient {
		return nil
	}
	return layers
}

// spaceSlashes returns the given value with spaces around the slashes that
// are not in parentheses.
func spaceSlashes(v string) string {
	return strings.Join(css.SplitTopLevel(v, '/'), " / ")
}

// compileBackgroundLayers compiles the given background-image, or background
// shorthand, that has gradients. One that is not supported is no image.
func compileBackgroundLayers(prop, val string) styleOp {
	return func(st *cssState, s, ps *styles.Style) {
		if st.bgImage == nil || prop == "background" {
			st.bgImage = &cssMask{}
		}
		st.bgImage.url = ""
		st.bgImage.layers = parseBackgroundLayers(st.env, val, prop == "background")
	}
}

// applyBackgroundLayers sets the background of the given style to the layers
// of the background of the given state, over its color. In dark mode, in which the colors of the text on them are
// changed, only the faint ones are shown (as the lines of a grid), and none
// are if they are only drawn in the text, which is not supported.
func (c *Context) applyBackgroundLayers(st *cssState, s *styles.Style) {
	if st.bgClipText {
		return
	}
	m := st.bgImage
	bf := &backgroundFill{dp: s.UnitContext.Dots(units.UnitDp), shared: &placedLayers{}}
	if bf.dp <= 0 {
		bf.dp = 1
	}
	switch bg := s.Background.(type) {
	case nil:
	case *image.Uniform:
		bf.color = colors.AsRGBA(bg.C)
	default:
		return
	}
	nth := func(list string, i int) string { // (the lists repeat)
		vs := css.SplitTopLevel(list, ',')
		return strings.TrimSpace(vs[i%len(vs)])
	}
	for i, l := range m.layers {
		if st.dark != nil && (l.grad == nil || !l.grad.IsFaint()) {
			continue
		}
		mk := l.own
		if mk == nil || m.size != "" || m.position != "" || m.hasRepeat { // (set after the shorthand)
			nm := cssMask{repeat: true}
			if mk != nil {
				nm = *mk
			}
			if mk == nil || m.size != "" {
				nm.size = nth(m.size, i)
			}
			if mk == nil || m.position != "" {
				nm.position = nth(m.position, i)
			}
			if m.hasRepeat {
				nm.repeatValue(nth(m.repeats, i))
			}
			mk = &nm
		}
		fl := fillLayer{mask: mk, grad: l.grad}
		if l.url != "" {
			if fl.src = c.maskSourceOf(l.url); fl.src == nil {
				continue
			}
		}
		bf.layers = append(bf.layers, fl)
	}
	if len(bf.layers) > 0 {
		s.Background = bf
	}
}

// backgroundFill is the background of an element with gradients: its layers
// (the top one first), each a gradient or an image, tiled by its size,
// position and repeat, over its color. As a [maskFill], it is a
// [gradient.Gradient], to be updated with the box of the element.
type backgroundFill struct {
	base    gradient.Base
	color   color.RGBA
	layers  []fillLayer
	dp      float32
	opacity float32
	box     image.Rectangle

	// over is the last one returned by Over.
	over *backgroundFill

	// shared is what the copies of the fill have in common.
	shared *placedLayers
}

// fillLayer is a layer of a [backgroundFill].
type fillLayer struct {
	mask *cssMask
	grad *css.Gradient
	src  *maskSource
}

// placedLayers are the layers of a [backgroundFill], placed in a box of a
// size, and its last rendering.
type placedLayers struct {
	mu     sync.Mutex
	size   image.Point
	layers []placedLayer

	// rendered is the last rendering, of the given origin of the box.
	rendered *image.RGBA
	origin   image.Point
}

// placedLayer is a placed layer: its tile, at a position in the box.
type placedLayer struct {
	mask *cssMask
	tile image.Rectangle
	rgba *image.RGBA         // the pixels of the tile
	grad *css.PlacedGradient // or its gradient, for a large one
}

// maxGradientTile is the largest number of pixels of a gradient tile that
// is rendered in advance.
const maxGradientTile = 1 << 20

func (bf *backgroundFill) AsBase() *gradient.Base { return &bf.base }

func (bf *backgroundFill) CopyGradient() gradient.Gradient {
	cp := *bf
	cp.base = gradient.Base{ApplyFuncs: bf.base.ApplyFuncs.Clone()}
	return &cp
}

func (bf *backgroundFill) ColorModel() color.Model { return color.RGBAModel }

func (bf *backgroundFill) Bounds() image.Rectangle { return image.Rect(-1e9, -1e9, 1e9, 1e9) }

// IsTranslucent returns whether what is under the fill can be seen (see
// [styles.TranslucentBackground]).
func (bf *backgroundFill) IsTranslucent() bool {
	if bf.color.A == 255 {
		return false
	}
	for _, l := range bf.layers {
		if l.grad != nil && l.grad.IsOpaque() && l.mask.repeat && !l.mask.noRepeatX && !l.mask.noRepeatY {
			return false // (it covers all of it)
		}
	}
	return true
}

// Over returns the fill over the given color.
func (bf *backgroundFill) Over(c color.RGBA) image.Image {
	c = blendOver(bf.color, c)
	if bf.over == nil || bf.over.color != c {
		bf.over = &backgroundFill{color: c, layers: bf.layers, dp: bf.dp, shared: &placedLayers{}}
	}
	return bf.over
}

// Update places the fill in the given box (in pixels), unless it is already
// placed in that of its element (see [gradient.Place]).
func (bf *backgroundFill) Update(opacity float32, box math32.Box2, objTransform math32.Matrix2) {
	bf.opacity = opacity
	if gradient.IsPlaced(bf) {
		return
	}
	bf.base.Box = box
	bf.box = box.ToRect()
}

// place returns the layers placed in the box, with the lock held.
func (bf *backgroundFill) place() []placedLayer {
	pl := bf.shared
	if size := bf.box.Size(); pl.layers == nil || pl.size != size {
		pl.size, pl.rendered = size, nil
		pl.layers = make([]placedLayer, 0, len(bf.layers))
		for _, l := range bf.layers {
			if p := l.place(math32.FromPoint(size), bf.dp); p != nil {
				pl.layers = append(pl.layers, *p)
			}
		}
	}
	return pl.layers
}

// place returns the layer placed in a box of the given size, or nil if it
// is not seen.
func (l *fillLayer) place(box math32.Vector2, dp float32) *placedLayer {
	isz := box
	if l.src != nil && l.src.size.X > 0 && l.src.size.Y > 0 {
		isz = l.src.size.MulScalar(dp)
	}
	if isz.X <= 0 || isz.Y <= 0 {
		return nil
	}
	sz := isz
	if fs := strings.Fields(l.mask.size); l.src != nil {
		sz = css.MaskSize(l.mask.size, box, isz, dp)
	} else if len(fs) > 0 && fs[0] != "cover" && fs[0] != "contain" {
		// (a gradient has no aspect ratio: auto is the size of the box)
		for len(fs) < 2 {
			fs = append(fs, "auto")
		}
		for i, f := range fs[:2] {
			if f == "auto" {
				fs[i] = "100%"
			}
		}
		sz = css.MaskSize(strings.Join(fs[:2], " "), box, isz, dp)
	}
	px, py := css.MaskPosition(l.mask.position)
	ox, oy := css.MaskOffset(l.mask.position)
	pos := math32.Vec2(px*(box.X-sz.X)+ox*dp, py*(box.Y-sz.Y)+oy*dp).ToPointRound()
	tile := image.Rectangle{Min: pos, Max: pos.Add(sz.ToPointRound())}
	if tile.Empty() {
		return nil
	}
	p := &placedLayer{mask: l.mask, tile: tile}
	size := tile.Size()
	if l.src != nil {
		p.rgba = (&maskFill{src: l.src}).renderRGBA(size)
		if p.rgba == nil {
			return nil
		}
		return p
	}
	p.grad = l.grad.Place(math32.FromPoint(size), dp)
	if size.X*size.Y <= maxGradientTile {
		p.rgba = image.NewRGBA(image.Rectangle{Max: size})
		for y := range size.Y {
			for x := range size.X {
				p.rgba.SetRGBA(x, y, p.grad.At(float32(x)+0.5, float32(y)+0.5))
			}
		}
	}
	return p
}

// at returns the color of the layer at the given position in the box.
func (p *placedLayer) at(pt image.Point) color.RGBA {
	pt, in := p.mask.tilePoint(pt.Sub(p.tile.Min), p.tile.Size())
	switch {
	case !in:
		return color.RGBA{}
	case p.rgba != nil:
		return p.rgba.RGBAAt(pt.X, pt.Y)
	}
	return p.grad.At(float32(pt.X)+0.5, float32(pt.Y)+0.5)
}

// blendOver returns the (premultiplied) color a over b.
func blendOver(a, b color.RGBA) color.RGBA {
	switch a.A {
	case 0:
		return b
	case 255:
		return a
	}
	ia := 255 - uint32(a.A)
	mix := func(a, b uint8) uint8 { return uint8(uint32(a) + (uint32(b)*ia+127)/255) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), mix(a.A, b.A)}
}

// colorAt returns the color of the given placed layers over the color of the
// fill at the given position in the box, without its opacity.
func (bf *backgroundFill) colorAt(layers []placedLayer, pt image.Point) color.RGBA {
	c := bf.color
	for i := len(layers) - 1; i >= 0; i-- {
		c = blendOver(layers[i].at(pt), c)
	}
	return c
}

// At returns the color of the fill at the given pixel.
func (bf *backgroundFill) At(x, y int) color.Color {
	bf.shared.mu.Lock()
	c := bf.colorAt(bf.place(), image.Pt(x, y).Sub(bf.box.Min))
	bf.shared.mu.Unlock()
	if o := bf.opacity; o < 1 {
		c = color.RGBA{uint8(float32(c.R) * o), uint8(float32(c.G) * o), uint8(float32(c.B) * o), uint8(float32(c.A) * o)}
	}
	return bf.base.ApplyFuncs.Apply(c)
}

// RenderRect returns the pixels in the given rectangle (see
// [pimage.RectImage]), which are kept for the elements in the element, which
// draw them again.
func (bf *backgroundFill) RenderRect(r image.Rectangle) *image.RGBA {
	if bf.opacity < 1 || len(bf.base.ApplyFuncs) > 0 || r.Empty() {
		return nil
	}
	pl := bf.shared
	pl.mu.Lock()
	defer pl.mu.Unlock()
	layers := bf.place()
	if pl.rendered != nil && pl.origin == bf.box.Min && r.In(pl.rendered.Rect) {
		return pl.rendered
	}
	img := image.NewRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[img.PixOffset(r.Min.X, y):]
		row = row[:4*r.Dx()]
		if c := bf.color; c.A > 0 {
			for i := 0; i < len(row); i += 4 {
				row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, c.A
			}
		}
		for i := len(layers) - 1; i >= 0; i-- {
			layers[i].renderRow(row, r.Min.X-bf.box.Min.X, y-bf.box.Min.Y)
		}
	}
	pl.rendered, pl.origin = img, bf.box.Min
	return img
}

// renderRow renders the layer over the given pixels of a row, from the given
// position in the box.
func (p *placedLayer) renderRow(row []uint8, x, y int) {
	size := p.tile.Size()
	n := len(row) / 4
	for i := 0; i < n; {
		pt, in := p.mask.tilePoint(image.Pt(x+i, y).Sub(p.tile.Min), size)
		if !in {
			if pt.X >= 0 { // (below or above it, or after it)
				return
			}
			i -= pt.X // to its start
			continue
		}
		run := min(size.X-pt.X, n-i) // in this tile
		for k := range run {
			var c color.RGBA
			if p.rgba != nil {
				px := p.rgba.Pix[p.rgba.PixOffset(pt.X+k, pt.Y):]
				if px[3] == 0 {
					continue
				}
				c = color.RGBA{px[0], px[1], px[2], px[3]}
			} else {
				c = p.grad.At(float32(pt.X+k)+0.5, float32(pt.Y)+0.5)
			}
			d := row[4*(i+k):]
			c = blendOver(c, color.RGBA{d[0], d[1], d[2], d[3]})
			d[0], d[1], d[2], d[3] = c.R, c.G, c.B, c.A
		}
		i += run
	}
}

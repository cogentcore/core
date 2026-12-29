// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	stddraw "image/draw"
	"io"
	"io/fs"
	"os"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/paint/renderers/rasterx"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
	"golang.org/x/image/draw"
)

// Image is a widget that renders an [image.Image].
// See [styles.Style.ObjectFit] to control the image rendering within
// the allocated size. The default minimum requested size is the pixel
// size in [units.Dp] units (1/160th of an inch).
//
// An animated image ([imagex.Animated], as an animated GIF) shows its
// first frame with a play wedge over it, and plays only when the wedge
// is clicked, which pauses it again (see [Image.Play]): it does not play
// by itself, as constantly moving images are a distraction.
type Image struct {
	WidgetBase

	// Image is the [image.Image].
	Image image.Image `xml:"-" json:"-"`

	// NaturalDp is whether the natural size of the image (when it has no
	// Min size) is its size in pixels in dp, as for the CSS px of images
	// in web pages, rather than in dots: on a screen with two dots per dp,
	// it is twice as large, as in browsers (as the photos of the postings
	// of craigslist.org, which were half their size on retina screens).
	NaturalDp bool `set:"-" display:"-"`

	// Density is the number of pixels of the image per dp of its natural
	// size with NaturalDp (as of a candidate of the srcset of an img in a
	// web page, as an image of 2x is shown at half its size in pixels);
	// 0 is 1.
	Density float32 `set:"-" display:"-"`

	// prevImage is the cached last [Image.Image].
	prevImage image.Image

	// prevRenderImage is the cached last rendered image with any transformations applied.
	prevRenderImage image.Image

	// prevObjectFit is the cached [styles.Style.ObjectFit] of the last rendered image.
	prevObjectFit styles.ObjectFits

	// prevSize is the cached allocated size for the last rendered image.
	prevSize math32.Vector2

	// player has the frames of an animated image, once it plays.
	player *imagex.AnimationPlayer

	// playing is whether the animated image is playing.
	playing bool

	// frameTime is the time in ms that the current frame has been shown.
	frameTime float32

	// prevFrame is the [imagex.AnimationPlayer.Count] of the frame of the
	// last rendered image, -1 for an image that is not playing.
	prevFrame int

	// wedge is the center and radius of the play wedge of an animated
	// image, as last rendered, in which a click plays or pauses it.
	wedge math32.Vector3

	// fitWidth is the width that the image was last fit to in
	// [Image.SizeUp], from the width of its parent, which it keeps while
	// its parent has room for it.
	fitWidth float32
}

func (im *Image) WidgetValue() any { return &im.Image }

func (im *Image) Init() {
	im.WidgetBase.Init()
	im.Styler(func(s *styles.Style) {
		s.ObjectFit = styles.FitContain
		if im.animated() != nil {
			s.SetAbilities(true, abilities.Clickable, abilities.Hoverable)
			s.Cursor = cursors.Pointer
		}
	})
	// first, before any click handler of its own, as of a link that it is
	// in, which gets the clicks outside of the wedge
	im.OnFirst(events.Click, func(e events.Event) {
		if im.animated() == nil || !im.inWedge(e.Pos()) {
			return
		}
		e.SetHandled()
		if im.playing {
			im.Pause()
		} else {
			im.Play()
		}
	})
}

// animated returns the image as an [imagex.Animated], or nil if it is not one.
func (im *Image) animated() *imagex.Animated {
	a, _ := im.Image.(*imagex.Animated)
	return a
}

// IsPlaying returns whether the animated image is playing (see [Image.Play]).
func (im *Image) IsPlaying() bool {
	return im.playing && im.player != nil && im.player.Animated() == im.animated()
}

// Play plays the animated image ([imagex.Animated]), if it is one, from
// where it was paused, or from its start, until it ends or [Image.Pause]
// is called, while it is visible.
func (im *Image) Play() {
	a := im.animated()
	if a == nil || im.IsPlaying() {
		return
	}
	if im.player == nil || im.player.Animated() != a || im.player.Ended {
		im.player = a.NewPlayer()
	}
	im.playing = true
	im.frameTime = 0
	p := im.player
	im.Animate(func(an *Animation) {
		if !im.playing || im.player != p || im.animated() != p.Animated() {
			an.Done = true
			return
		}
		im.frameTime += an.Dt
		delay := float32(p.Delay().Milliseconds())
		if im.frameTime < delay {
			return
		}
		im.frameTime -= delay
		if im.frameTime > delay { // (behind, as after a pause of the scene)
			im.frameTime = 0
		}
		if !p.Next() {
			im.playing = false
			an.Done = true
		}
		im.NeedsRender()
	})
	im.NeedsRender()
}

// Pause pauses the animated image, if it is playing (see [Image.Play]).
func (im *Image) Pause() {
	if !im.playing {
		return
	}
	im.playing = false
	im.NeedsRender()
}

// inWedge returns whether the given position is in the play wedge of an
// animated image.
func (im *Image) inWedge(pos image.Point) bool {
	if im.wedge.Z <= 0 {
		return false
	}
	d := math32.FromPoint(pos).Sub(math32.Vec2(im.wedge.X, im.wedge.Y))
	return d.Length() <= im.wedge.Z
}

// Open sets the image to the image located at the given filename.
// An animated GIF is an [imagex.Animated], which plays when its play
// wedge is clicked.
func (im *Image) Open(filename Filename) error { //types:add
	f, err := os.Open(string(filename))
	if err != nil {
		return err
	}
	defer f.Close()
	return im.read(f)
}

// OpenFS sets the image to the image located at the given filename in the
// given fs, as [Image.Open] does.
func (im *Image) OpenFS(fsys fs.FS, filename string) error {
	f, err := fsys.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	return im.read(f)
}

// read sets the image to the image read from the given reader, which is
// an [imagex.Animated] for an animated GIF.
func (im *Image) read(r io.Reader) error {
	img, _, err := imagex.ReadAnimated(r)
	if err != nil {
		return err
	}
	im.SetImage(img)
	return nil
}

func (im *Image) SizeUp() {
	im.WidgetBase.SizeUp()
	if im.Image != nil {
		sz := &im.Geom.Size
		obj := im.aspectSize(math32.FromPoint(im.Image.Bounds().Size()))
		if dp := im.Styles.UnitContext.Dots(units.UnitDp); im.NaturalDp && dp > 0 {
			obj = obj.MulScalar(dp)
			if im.Density > 0 {
				obj = obj.DivScalar(im.Density)
			}
		}
		csz := sz.Actual.Content
		minX, minY := im.Styles.Min.X, im.Styles.Min.Y
		// A width that is exactly relative to the parent (both Min and Max)
		// is set in SizeDown: until then, the image is of its own size, for
		// the size of a parent that is sized by it, unless its height is
		// relative to the parent too: it then fills the parent.
		relX := relativeToParent(minX) && relativeToParent(im.Styles.Max.X) && !relativeToParent(minY)
		noX := minX.Value == 0 || relX
		// if only one min size is specified, then allow the other to expand
		if minY.Value != 0 && noX {
			csz.X = math32.Floor((im.Styles.Min.Y.Dots / obj.Y) * obj.X)
		} else if !noX && minY.Value == 0 {
			csz.Y = im.roundHeight((im.Styles.Min.X.Dots / obj.X) * obj.Y)
		} else if noX && minY.Value == 0 {
			pwd := float32(0)
			pwb := im.parentWidget()
			if pwb != nil && !relX { // (it fits in the parent in SizeDown)
				psz := pwb.Geom.Size.Alloc.Content.Sub(pwb.Geom.Size.InnerSpace)
				pwd = 0.95 * psz.X
			}
			w := obj.X
			if pwd > 0 {
				w = min(obj.X, pwd)
				// The width of the parent is from its last layout, in
				// which it may have been sized by the image (as a table
				// cell or inline block around it): its width is kept while
				// the parent has room for it, or it would shrink by 5% on
				// each layout (as the logos of emails did).
				if im.fitWidth > w && im.fitWidth <= min(obj.X, pwd/0.95) {
					w = im.fitWidth
				}
			}
			// a max of a fixed size (as max-width: 200px), while one
			// relative to the parent is applied in [Image.SizeDown]
			if mx := im.Styles.Max.X; mx.Dots > 0 && !relativeToParent(mx) {
				w = min(w, mx.Dots)
			} else if relX && mx.Custom != nil { // its limit in any parent
				uc := im.Styles.UnitContext
				uc.Paw, uc.Pah = math32.MaxFloat32/1000, math32.MaxFloat32/1000
				w = min(w, mx.Custom(&uc))
			}
			im.fitWidth = w
			if w == obj.X {
				csz = obj
			} else {
				csz.X = w
				csz.Y = im.roundHeight((w / obj.X) * obj.Y)
			}
		}
		osz := styles.ObjectSizeFromFit(im.Styles.ObjectFit, obj, csz)
		sz.Actual.Content = osz
		sz.SetTotalFromContent(&sz.Actual)
	}
	if mx := im.Styles.Max.X; relativeToParent(mx) {
		// an image whose max width is relative to its parent
		// (as the responsive images of max-width: 100% in web pages) can be as
		// narrow as its parent, however wide it is, as its min-content
		// width is nothing in CSS (a compressible replaced element), so
		// that a table cell with it is narrowed to fit its table, and
		// it is within the cell (as the ad of width="970" atop a
		// newsletter in a table of 600px, which overflowed it), also before
		// it is loaded
		im.Geom.Size.MinWidth = math32.Ceil(im.Geom.Size.Space.X)
	}
}

// aspectSize returns the given size of the image with the aspect ratio of
// [styles.Style.AspectRatio], if it is set, which is the aspect of the box
// of the image (as the aspect-ratio property of CSS, as for a video of
// another aspect than its box, which then fits in the box by ObjectFit).
func (im *Image) aspectSize(size math32.Vector2) math32.Vector2 {
	if r := im.Styles.AspectRatio; r > 0 && size.X > 0 {
		size.Y = size.X / r
	}
	return size
}

// roundHeight returns the given height of the image rounded down, or up
// for an [styles.Style.AspectRatio], as the height of the aspect ratio of
// other widgets is.
func (im *Image) roundHeight(h float32) float32 {
	if im.Styles.AspectRatio > 0 {
		return math32.Ceil(h)
	}
	return math32.Floor(h)
}

// relativeToParent returns whether the given length is relative to the size
// of the parent (a custom length can be too, as min(2rem, 100%)).
func relativeToParent(v units.Value) bool {
	return v.Unit == units.UnitPw || v.Unit == units.UnitPh || v.Custom != nil
}

// SizeDown sets the height of an image whose width is relative
// to its parent, or is limited by a Max relative to it (as an image of
// max-width: 100% in web pages), and whose height is not set, from that
// width, which is only known now, keeping the aspect ratio of the image.
func (im *Image) SizeDown(iter int) bool {
	redo := im.WidgetBase.SizeDown(iter)
	minX, minY, maxX := im.Styles.Min.X, im.Styles.Min.Y, im.Styles.Max.X
	if im.Image == nil || minY.Value != 0 || (!relativeToParent(minX) && !relativeToParent(maxX)) {
		return redo
	}
	sz := &im.Geom.Size
	obj := im.aspectSize(math32.FromPoint(im.Image.Bounds().Size()))
	w := sz.Actual.Content.X
	h := im.roundHeight((w / obj.X) * obj.Y)
	if w <= 0 || sz.Actual.Content.Y == h {
		return redo
	}
	sz.Actual.Content.Y = h
	sz.SetTotalFromContent(&sz.Actual)
	return true
}

func (im *Image) Render() {
	im.WidgetBase.Render()

	im.wedge = math32.Vector3{}
	if im.Image == nil {
		return
	}
	// the current frame of an animated image that played, else the image
	src, frame := im.Image, -1
	if a := im.animated(); a != nil {
		src = a.RGBA
		if im.player != nil && im.player.Animated() == a {
			src, frame = im.player.Frame, im.player.Count
		}
	}
	r := im.Geom.ContentBBox
	if r == (image.Rectangle{}) || im.Image.Bounds().Size() == (image.Point{}) {
		return
	}
	sp := im.Geom.ScrollOffset()

	useLocalResize := false
	if TheApp.Platform() == system.Web && im.Scene != nil {
		// we are using an image renderer, e.g. PDF, offline rendering.
		// note that there is no way to get transformed image back from javascript :(
		// which would be the cleaner solution here.
		if _, ok := im.Scene.Renderer.(*rasterx.Renderer); ok {
			if _, ok := im.prevRenderImage.(*imagex.JSRGBA); ok {
				im.prevImage = nil // clear
			}
			useLocalResize = true
		}
	}

	var rimg image.Image
	if im.prevImage == im.Image && frame == im.prevFrame && im.Styles.ObjectFit == im.prevObjectFit && im.Geom.Size.Actual.Content == im.prevSize {
		rimg = im.prevRenderImage
	} else {
		im.prevImage = im.Image
		im.prevFrame = frame
		im.prevObjectFit = im.Styles.ObjectFit
		im.prevSize = im.Geom.Size.Actual.Content
		if useLocalResize {
			rimg = im.Styles.ResizeImageLocal(src, im.Geom.Size.Actual.Content)
		} else {
			rimg = im.Styles.ResizeImage(src, im.Geom.Size.Actual.Content)
		}
		// the image is in its rounded corners, as in CSS (as the round
		// avatars of lobste.rs)
		if radius := im.Styles.Border.Radius.Dots(); !sides.AreZero(radius.Sides) {
			rimg = roundCorners(rimg, radius)
		}
		im.prevRenderImage = rimg
	}
	// the image is centered in the content box when it is smaller, as by
	// ObjectFit contain, as object-position is 50% 50% by default in CSS
	if isz, box := rimg.Bounds().Size(), im.Geom.Size.Actual.Content.ToPoint(); isz.X < box.X || isz.Y < box.Y {
		off := image.Pt(max(box.X-isz.X, 0)/2, max(box.Y-isz.Y, 0)/2)
		org := im.Geom.Pos.Content.ToPoint().Add(off)
		r = image.Rectangle{Min: org, Max: org.Add(isz)}.Intersect(im.Geom.ContentBBox)
		if r.Empty() {
			return
		}
		sp = r.Min.Sub(org)
	}
	pim := im.Scene.Painter.DrawImage(rimg, src, r, sp, draw.Over)
	if id, ok := im.Properties["id"]; ok {
		pim.Anchor = id.(string)
	}
	if im.animated() != nil {
		im.renderWedge(r)
	}
}

// renderWedge renders the play wedge of an animated image in the center
// of the given visible box of its image, while it is not playing, and a
// pause sign there while it is playing and hovered.
func (im *Image) renderWedge(r image.Rectangle) {
	sz := math32.FromPoint(r.Size())
	rad := min(im.Styles.UnitContext.Dp(24), min(sz.X, sz.Y)/3)
	if rad < 4 {
		return
	}
	c := math32.FromPoint(r.Min).Add(sz.MulScalar(0.5))
	im.wedge = math32.Vec3(c.X, c.Y, rad)
	playing := im.IsPlaying()
	if playing && !im.StateIs(states.Hovered) {
		return
	}
	pc := &im.Scene.Painter
	pc.Stroke.Color = nil
	pc.Fill.Color = colors.Uniform(color.RGBA{0, 0, 0, 140})
	pc.Circle(c.X, c.Y, rad)
	pc.Draw()
	pc.Fill.Color = colors.Uniform(color.White)
	if playing {
		w, h := 0.22*rad, rad
		pc.Rectangle(c.X-1.5*w, c.Y-h/2, w, h)
		pc.Rectangle(c.X+0.5*w, c.Y-h/2, w, h)
	} else {
		pc.Polygon(math32.Vec2(c.X-0.35*rad, c.Y-0.5*rad), math32.Vec2(c.X-0.35*rad, c.Y+0.5*rad), math32.Vec2(c.X+0.55*rad, c.Y))
	}
	pc.Draw()
}

func (im *Image) MakeToolbar(p *tree.Plan) {
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(im.Open).SetIcon(icons.Open)
	})
}

// roundCorners returns the given image with its corners rounded by the
// given radii (top left, top right, bottom right, bottom left), outside of
// which it is transparent, with antialiased edges.
func roundCorners(img image.Image, radius sides.Floats) image.Image {
	b := img.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	radius = paint.ClampBorderRadius(radius, w, h)
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	mask := image.NewAlpha(out.Bounds())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			// the center of the corner that the pixel is in, if any
			var r, cx, cy float32
			switch {
			case px < radius.Top && py < radius.Top:
				r, cx, cy = radius.Top, radius.Top, radius.Top
			case px > w-radius.Right && py < radius.Right:
				r, cx, cy = radius.Right, w-radius.Right, radius.Right
			case px > w-radius.Bottom && py > h-radius.Bottom:
				r, cx, cy = radius.Bottom, w-radius.Bottom, h-radius.Bottom
			case px < radius.Left && py > h-radius.Left:
				r, cx, cy = radius.Left, radius.Left, h-radius.Left
			}
			a := float32(1)
			if r > 0 {
				d := math32.Hypot(px-cx, py-cy)
				a = math32.Clamp(r-d+0.5, 0, 1)
			}
			mask.SetAlpha(x, y, color.Alpha{uint8(a*255 + 0.5)})
		}
	}
	stddraw.DrawMask(out, out.Bounds(), img, b.Min, mask, image.Point{}, stddraw.Over)
	return out
}

// Icon renders an [icons.Icon].
// The rendered version is cached for the current size.
// Icons do not render a background or border independent of their SVG object.
// The size of an Icon is determined by the [styles.Font.Size] property.
type Icon struct {
	WidgetBase

	// Icon is the [icons.Icon] used to render the [Icon].
	Icon icons.Icon

	// prevIcon is the previously rendered icon.
	prevIcon icons.Icon

	// prevColor is the previously rendered color, as uniform.
	prevColor color.RGBA

	// prevOpacity is the previously rendered opacity.
	prevOpacity float32

	// image representation of the icon, cached for faster drawing.
	pixels image.Image
}

func (ic *Icon) WidgetValue() any { return &ic.Icon }

func (ic *Icon) Init() {
	ic.WidgetBase.Init()
	ic.FinalStyler(func(s *styles.Style) {
		s.Min = s.IconSize
	})
}

// RerenderSVG forcibly renders the icon, returning the [svg.SVG]
// used to render.
func (ic *Icon) RerenderSVG() *svg.SVG {
	ic.pixels = nil
	ic.prevIcon = ""
	return ic.renderSVG()
}

// renderSVG renders the icon if necessary, returning the [svg.SVG]
// used to render if it was rendered, otherwise nil.
func (ic *Icon) renderSVG() *svg.SVG {
	sz := ic.Geom.Size.Actual.Content.ToPoint()
	if sz == (image.Point{}) {
		return nil
	}
	var isz image.Point
	if ic.pixels != nil {
		isz = ic.pixels.Bounds().Size()
	}
	cc := colors.ToUniform(ic.Styles.Color)
	if ic.Icon == ic.prevIcon && sz == isz && ic.prevColor == cc && ic.prevOpacity == ic.Styles.Opacity && !ic.NeedsRebuild() {
		return nil
	}
	ic.pixels = nil
	if !ic.Icon.IsSet() {
		ic.prevIcon = ic.Icon
		return nil
	}
	sv := svg.NewSVG(ic.Geom.Size.Actual.Content)
	err := sv.ReadXML(strings.NewReader(string(ic.Icon)))
	if errors.Log(err) != nil || sv.Root == nil || !sv.Root.HasChildren() {
		return nil
	}
	icons.AddUsed(ic.Icon)
	ic.prevIcon = ic.Icon
	sv.Root.ViewBox.PreserveAspectRatio.SetFromStyle(&ic.Styles)
	sv.TextShaper = ic.Scene.TextShaper()
	clr := gradient.ApplyOpacity(ic.Styles.Color, ic.Styles.Opacity)
	sv.DefaultFill = clr
	sv.Scale = 1
	ic.pixels = sv.RenderImage()
	ic.prevColor = cc
	ic.prevOpacity = ic.Styles.Opacity
	return sv
}

func (ic *Icon) Render() {
	ic.renderSVG()
	if ic.pixels == nil {
		return
	}
	r := ic.Geom.ContentBBox
	sp := ic.Geom.ScrollOffset()
	ic.Scene.Painter.DrawImage(ic.pixels, nil, r, sp, draw.Over)
}

// Canvas is a widget that can be arbitrarily drawn to by setting
// its Draw function using [Canvas.SetDraw].
type Canvas struct {
	WidgetBase

	// Draw is the function used to draw the content of the
	// canvas every time that it is rendered. The paint context
	// is automatically normalized to the size of the canvas,
	// so you should specify points on a 0-1 scale.
	Draw func(pc *paint.Painter)

	// painter is the paint painter used for drawing.
	painter *paint.Painter
}

func (c *Canvas) Init() {
	c.WidgetBase.Init()
	c.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(256))
	})
}

func (c *Canvas) Render() {
	c.WidgetBase.Render()

	sz := c.Geom.Size.Actual.Content
	c.painter = &c.Scene.Painter
	sty := styles.NewPaint()
	sty.Transform = math32.Translate2D(c.Geom.Pos.Content.X, c.Geom.Pos.Content.Y).Scale(sz.X, sz.Y)
	// the canvas is clipped to its box, so that its drawing, including
	// Clear, does not affect other widgets (#1601); its whole box, with
	// its padding, so that the strokes along the edges of its content
	// are not cut in half
	c.painter.PushContext(sty, render.NewBoundsRect(c.Geom.TotalBBox, sides.Floats{}))
	c.painter.VectorEffect = ppath.VectorEffectNonScalingStroke
	c.Draw(c.painter)
	c.painter.PopContext()
}

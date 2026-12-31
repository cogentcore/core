// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js

package htmlengine

import (
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"strings"
	"sync"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/renderers/rasterx"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/types"
)

// VideoBox is the box of a video element on desktop platforms (see
// video.go), of the size of its video (see [resolver.videoSize]), with an
// [core.Image] in it ([VideoBox.Image]) that shows its poster, and the
// frames of the video, which an app that plays videos shows in it. The
// app can add controls over it (as video.Controls), for which the box is
// positioned (relative), and is rendered as a whole when they change
// ([VideoBox.RenderGroup]), as they are partly transparent over the image.
type VideoBox struct {
	core.Frame

	// Image shows the poster of the video, and its frames (nil for Audio).
	Image *core.Image

	// Audio is whether it is the box of an audio element with controls,
	// a bar (see handleAudio).
	Audio bool

	// mu guards frame and changed, which are set as the video plays.
	mu sync.Mutex

	// frame is the frame of the video to show (see [VideoBox.SetFrame]),
	// and changed is whether it changed since it was last drawn.
	frame   *image.RGBA
	changed bool

	// canvas is whether it is the box of a canvas (see [CanvasBox]), and
	// under is the color under its frame when the GPU draws it, or nil
	// when it is in the image of the scene.
	canvas bool
	under  image.Image

	// underLayer is whether the GPU draws the frame of a canvas under the
	// layer of its scene (see [core.WidgetBase.StartsLayer]).
	underLayer bool

	// directScene is the scene that the box is a direct render of, if
	// any, which is that of the box (see [VideoBox.syncDirect]).
	directScene *core.Scene
}

// (the type is registered when the package is initialized, as typegen
// does, not when the first one is made, as when a page is read in another
// goroutine, which would change the types while others read them)
var _ = types.AddType(&types.Type{Name: "cogentcore.org/core/htmlcore/htmlengine.VideoBox", IDName: "video-box",
	Doc: "VideoBox is the box of a video element on desktop platforms.", Embeds: []types.Field{{Name: "Frame"}}, Instance: &VideoBox{}})

// The frames of a video are drawn by the GPU, scaled to fit the image of
// its box, as of the video widget of the video package: the box is a
// direct render of its scene ([core.Scene.AddDirectRender]), whose region
// of the box is transparent once it has a frame ([VideoBox.Render]); its
// render source draws the frame there, after the scene, and then the
// region of the box of the scene over it, with what is over the video (its
// controls, and the titles and overlays of players of pages).

// SetFrame sets the frame of the video to show in the box (in place of
// its poster), which is drawn when the box is rendered next. It is called
// with the lock of the scene.
func (vb *VideoBox) SetFrame(frame *image.RGBA) {
	vb.mu.Lock()
	vb.frame, vb.changed = frame, true
	vb.mu.Unlock()
	if vb.Image != nil {
		vb.Image.SetImage(nil) // (the poster)
	}
	vb.syncDirect()
}

// syncDirect makes the box a direct render of its scene, and not of the
// scene that it was in before, if any, as it is moved into another scene
// when it is kept as its page is read again (as by its scripts, which
// read the content of a page in another scene): its frames were not drawn
// in the scene that it was moved into, which showed black.
func (vb *VideoBox) syncDirect() {
	if vb.directScene == vb.Scene {
		return
	}
	if vb.directScene != nil {
		vb.directScene.DeleteDirectRender(vb)
	}
	vb.directScene = vb.Scene
	if vb.Scene != nil {
		vb.Scene.AddDirectRender(vb)
	}
}

// VideoFrame returns the frame of the video shown in the box, if any
// (see [VideoBox.SetFrame]).
func (vb *VideoBox) VideoFrame() *image.RGBA {
	vb.mu.Lock()
	defer vb.mu.Unlock()
	return vb.frame
}

// currentFrame returns the frame to show, if any, and whether it is the
// one drawn last.
func (vb *VideoBox) currentFrame() (*image.RGBA, bool) {
	vb.mu.Lock()
	defer vb.mu.Unlock()
	unchanged := !vb.changed
	vb.changed = false
	return vb.frame, unchanged
}

// hasFrame returns whether the box has a frame to show.
func (vb *VideoBox) hasFrame() bool {
	vb.mu.Lock()
	defer vb.mu.Unlock()
	return vb.frame != nil
}

// Render renders the box, whose content is left transparent once it has
// a frame, which its render source draws there.
func (vb *VideoBox) Render() {
	vb.Frame.Render()
	if vb.hasFrame() {
		vb.syncDirect()
		vb.Scene.Painter.BlitBox(vb.Geom.Pos.Content, vb.Geom.Size.Actual.Content, nil)
	}
}

func (vb *VideoBox) Destroy() {
	if vb.directScene != nil {
		vb.directScene.DeleteDirectRender(vb)
		vb.directScene = nil
	}
	vb.Frame.Destroy()
}

// RenderSource returns the source that draws the frame of the box, scaled
// by the GPU to fit its image (by the object fit of the image), with black
// around it, and the region of the box of the scene over it.
func (vb *VideoBox) RenderSource(op draw.Op) composer.Source {
	if !vb.IsVisible() {
		// (as in a tab that is not the current one, in which it still has
		// its position: it was drawn over the current one; a frame set
		// until it is visible again is still a change)
		return nil
	}
	frame, unchanged := vb.currentFrame()
	if frame == nil || vb.Scene == nil {
		return nil
	}
	rd, ok := vb.Scene.Renderer.(*rasterx.Renderer)
	if !ok || (vb.canvas && vb.under == nil && !vb.underLayer) {
		return nil
	}
	visible := vb.Geom.ContentBBox
	if visible.Empty() {
		return nil
	}
	off := vb.Scene.SceneGeom.Pos
	fs := &frameSource{box: visible.Add(off), frame: frame, unchanged: unchanged,
		scene: rd.Image(), sceneBox: visible, scenePos: visible.Min.Add(off), under: vb.under}
	if vb.underLayer {
		fs.scene = nil // (what is over it is in the layer, and what is under it is seen)
	} else if fs.under == nil {
		fs.under = colors.Uniform(color.Black)
	}

	// The region of the image (or of the content of the box) that the
	// frame is fit in, and the part of it that is visible.
	pos, size := vb.Geom.Pos.Content, vb.Geom.Size.Actual.Content
	fit := styles.FitContain
	if img := vb.Image; img != nil && img.Geom.Size.Actual.Content.X > 0 {
		pos, size, fit = img.Geom.Pos.Content, img.Geom.Size.Actual.Content, img.Styles.ObjectFit
	}
	fsz := math32.FromPoint(frame.Bounds().Size())
	osz := styles.ObjectSizeFromFit(fit, fsz, size)
	if fit == styles.FitScaleDown && osz.X >= fsz.X {
		osz = fsz
	}
	fpos := pos.Add(size.Sub(osz).MulScalar(0.5)) // (centered)
	fr := image.Rectangle{Min: fpos.ToPointFloor(), Max: fpos.Add(osz).ToPointCeil()}
	dest := fr.Intersect(visible)
	if dest.Empty() || fr.Dx() <= 0 || fr.Dy() <= 0 {
		return fs
	}
	sx := fsz.X / float32(fr.Dx())
	sy := fsz.Y / float32(fr.Dy())
	fs.srcBBox = image.Rect(int(float32(dest.Min.X-fr.Min.X)*sx), int(float32(dest.Min.Y-fr.Min.Y)*sy),
		int(float32(dest.Max.X-fr.Min.X)*sx), int(float32(dest.Max.Y-fr.Min.Y)*sy))
	fs.destBBox = dest.Add(off)
	return fs
}

// frameSource is the [composer.Source] of a [VideoBox] with a frame.
type frameSource struct {
	// box is the visible part of the content of the box, in the
	// coordinates of the window, which is filled with the color under.
	box   image.Rectangle
	under image.Image

	// destBBox and srcBBox are the regions of the window and of the frame
	// in which the visible part of the frame is drawn.
	destBBox, srcBBox image.Rectangle

	frame     *image.RGBA
	unchanged bool

	// scene is the image of the scene, and sceneBox is the region of the
	// box in it, which is drawn at scenePos in the window, over the frame.
	scene    image.Image
	sceneBox image.Rectangle
	scenePos image.Point
}

func (fs *frameSource) Draw(c composer.Composer) {
	cd, ok := c.(*composer.ComposerDrawer)
	if !ok {
		return
	}
	if fs.under != nil {
		cd.Drawer.Copy(fs.box.Min, fs.under, fs.box, draw.Src, composer.Unchanged)
	}
	if !fs.destBBox.Empty() {
		cd.Drawer.Scale(fs.destBBox, fs.frame, fs.srcBBox, 0, draw.Over, fs.unchanged)
	}
	if fs.scene != nil { // (it is already on the GPU, drawn before)
		cd.Drawer.Copy(fs.scenePos, fs.scene, fs.sceneBox, draw.Over, composer.Unchanged)
	}
}

func (vb *VideoBox) Init() {
	vb.Frame.Init()
	vb.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative // (the containing block of its image)
		s.Padding.Zero()
		s.Gap.Zero()
	})
}

// RenderGroup returns true: the box is rendered as a whole when any widget
// in it needs to be rendered (see [VideoBox]).
func (vb *VideoBox) RenderGroup() bool { return true }

// SetVideoSize sets the size of the video, which is the size of the box,
// or of its aspect when only its width or its height is set by its CSS
// (as the size of a video once it is opened, which updates the box).
func (vb *VideoBox) SetVideoSize(width, height int) {
	vb.SetProperty("video-size", math32.Vec2(float32(width), float32(height)))
}

// handleAudio handles an audio element with controls: a [VideoBox] that
// is Audio, without an image, with the URL of the audio in its "video-src"
// property, for an app to play it with its controls (see video.go).
func handleAudio(ctx *Context) core.Widget {
	vb := New[VideoBox](ctx)
	vb.Audio = true
	vb.SetProperty("audio", true)
	vb.SetProperty("video-src", ctx.VideoSource(ctx.Node))
	vb.SetVideoSize(0, 0) // (sized as audio, see [resolver.audioSize])
	return vb
}

// handleVideo handles a video element: a [VideoBox] with an image of its
// poster, of the default size without one, with the URL of the video in
// its "video-src" property, for an app to play it (see video.go).
func handleVideo(ctx *Context) core.Widget {
	vb := New[VideoBox](ctx)
	vb.SetProperty("video-src", ctx.VideoSource(ctx.Node))
	vb.SetVideoSize(0, 0) // the default size
	img := core.NewImage(vb)
	vb.Image = img
	img.Styler(func(s *styles.Style) {
		// it fills the box, with the video contained in it, keeping its
		// aspect ratio, as in browsers
		s.Position = styles.PositionContainer
		s.Inset.Set(units.Zero())
		s.ObjectFit = styles.FitContain
		s.Min.Zero()
	})
	img.NaturalDp = true // in CSS px (see core.Image.NaturalDp)
	poster := strings.TrimSpace(GetAttr(ctx.Node, "poster"))
	if poster == "" {
		return vb
	}
	load := func() image.Image {
		im, err := readImage(ctx, poster)
		if err != nil || im == nil {
			slog.Debug("error loading the poster of a video", "url", poster, "err", err)
			return nil
		}
		return im
	}
	setPoster := func(im image.Image) {
		img.SetImage(im)
		sz := im.Bounds().Size()
		vb.SetVideoSize(sz.X, sz.Y) // until the video is opened
	}
	if !ctx.DelayedImageLoad {
		if im := load(); im != nil {
			setPoster(im)
		}
		return vb
	}
	go func() {
		if im := load(); im != nil && vb.AsyncLockIfShown() {
			setPoster(im)
			vb.Update()
			vb.AsyncUnlock()
		}
	}()
	return vb
}

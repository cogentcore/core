// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package htmlengine

import (
	"image"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/video"
)

// handleAudio handles an audio element with controls: a [video.Video] of
// its audio, with the controls of the browser, of the size of an audio
// element (see [resolver.audioSize]).
func handleAudio(ctx *Context) core.Widget {
	w := handleVideo(ctx)
	w.AsWidget().SetProperty("audio", true)
	return w
}

// handleVideo handles a video element: a [video.Video], which is a video
// element of the browser on the web, with the attributes of the element
// (see video.go).
func handleVideo(ctx *Context) core.Widget {
	n := ctx.Node
	v := New[video.Video](ctx)
	if src := ctx.VideoSource(n); src != "" {
		v.Media, _ = video.OpenMedia(src, nil) // (no error on the web)
	}
	v.Muted = HasAttr(n, "muted")
	v.Loop = HasAttr(n, "loop")
	v.Controls = HasAttr(n, "controls")
	if poster := strings.TrimSpace(GetAttr(n, "poster")); poster != "" {
		if u, err := ParseRelativeURL(poster, ctx.PageURL); err == nil && ctx.PageURL != "" {
			poster = u.String()
		}
		v.Poster = poster
	}
	// its size is that of its video once the browser knows it (see
	// [resolver.videoSize]), which updates the video then
	v.SetProperty("video-size", math32.Vector2{})
	v.Styler(func(s *styles.Style) {
		if v.Media != nil {
			v.SetProperty("video-size", math32.Vec2(float32(v.Media.Width), float32(v.Media.Height)))
		}
	})
	if v.Media != nil && HasAttr(n, "autoplay") {
		errors.Log(v.Play(0, 0))
	}
	return v
}

// VideoBox is the box of a video element on desktop platforms (see
// video_notjs.go). On the web, a video element is a [video.Video], so a
// VideoBox is never made; it is here so that the package has the same
// symbols on all platforms (as for the mvm symbols in mvmcore).
type VideoBox struct {
	core.Frame

	// Image shows the poster of the video, and its frames.
	Image *core.Image
}

// RenderGroup returns true, as on desktop platforms.
func (vb *VideoBox) RenderGroup() bool { return true }

// SetFrame does nothing, as a VideoBox is never made on the web.
func (vb *VideoBox) SetFrame(frame *image.RGBA) {}

// VideoFrame returns nil, as a VideoBox is never made on the web.
func (vb *VideoBox) VideoFrame() *image.RGBA { return nil }

// SetVideoSize sets the size of the video, as on desktop platforms.
func (vb *VideoBox) SetVideoSize(width, height int) {
	vb.SetProperty("video-size", math32.Vec2(float32(width), float32(height)))
}

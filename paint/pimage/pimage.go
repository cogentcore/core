// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pimage provides the render items for drawing images (drawing,
// transforming, and blurring them), and image utilities.
package pimage

//go:generate core generate

import (
	"image"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/math32"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// RectImage is an image whose colors are computed, as the layers of the
// background of an HTML element, which renders the pixels in a rectangle
// much faster than by getting the color of each.
type RectImage interface {
	image.Image

	// RenderRect returns an image with the pixels in the given rectangle
	// (at the same coordinates), which are not to be changed, or nil if
	// the colors are to be gotten by At instead.
	RenderRect(r image.Rectangle) *image.RGBA
}

// Cmds are possible commands to perform for [Params].
type Cmds int32 //enums:enum

const (
	// Draw Source image using draw.Draw equivalent function,
	// without any transformation. If Mask is non-nil it is used.
	Draw Cmds = iota

	// Draw Source image with transform. If Mask is non-nil, it is used.
	Transform

	// blurs the Rect region with the given blur radius.
	// The blur radius passed to this function is the actual Gaussian
	// standard deviation (σ).
	Blur

	// Sets pixel from Source image at Pos
	SetPixel
)

// Params for image operations. This is a Render Item.
type Params struct {
	// Command to perform.
	Cmd Cmds

	// Rect is the rectangle to draw into. This is the bounds for Transform source.
	// If empty, the entire destination image Bounds() are used.
	Rect image.Rectangle

	// SourcePos is the position for the source image in Draw,
	// and the location for SetPixel.
	SourcePos image.Point

	// Draw operation: Src or Over
	Op draw.Op

	// Source to draw.
	Source image.Image

	// Original is the original source image, which is used for
	// high-resolution renderers (e.g., PDF).
	Original image.Image

	// Mask, used if non-nil.
	Mask image.Image

	// MaskPos is the position for the mask
	MaskPos image.Point

	// Transform for image transform, just for the image.
	Transform math32.Matrix2

	// Cumulative is the cumulative image transform including all prior transforms.
	Cumulative math32.Matrix2

	// Clip, if not empty, is the rectangle of the destination that a
	// Transform draws within: the clip bounds of the context it is drawn
	// in, as for paths (an image in an SVG is not drawn outside of it).
	Clip image.Rectangle

	// BlurRadius is the Gaussian standard deviation for Blur function
	BlurRadius float32

	// Anchor provides a named link destination associated with this text item.
	// Used for document navigation, e.g., in PDF rendering. Must be a unique name.
	// Is set in [core.Text] based on the id property, which is set by [content].
	Anchor string
}

func (pr *Params) IsRenderItem() {}

func (pr *Params) String() string {
	return "image: " + pr.Cmd.String()
}

// NewClear returns a new Clear that renders entire image with given source image.
func NewClear(src image.Image, sp image.Point, op draw.Op) *Params {
	pr := &Params{Cmd: Draw, Rect: image.Rectangle{}, Source: imagex.WrapJS(src), SourcePos: sp, Op: op}
	return pr
}

// NewDraw returns a new Draw operation with given parameters.
// Does nothing if rect is empty.
func NewDraw(rect image.Rectangle, src, orig image.Image, sp image.Point, op draw.Op) *Params {
	if rect == (image.Rectangle{}) {
		return nil
	}
	pr := &Params{Cmd: Draw, Rect: rect, Source: imagex.WrapJS(src), Original: orig, SourcePos: sp, Op: op}
	return pr
}

// NewDrawMask returns a new DrawMask operation with given parameters.
// Does nothing if rect is empty.
func NewDrawMask(rect image.Rectangle, src, orig image.Image, sp image.Point, op draw.Op, mask image.Image, mp image.Point) *Params {
	if rect == (image.Rectangle{}) {
		return nil
	}
	pr := &Params{Cmd: Draw, Rect: rect, Source: imagex.WrapJS(src), Original: orig, SourcePos: sp, Op: op, Mask: imagex.WrapJS(mask), MaskPos: mp}
	return pr
}

// NewTransform returns a new Transform operation with given parameters,
// where m is the specific Transform for the image, and cm is the Cumulative including it.
// Does nothing if rect is empty.
func NewTransform(m, cm math32.Matrix2, rect image.Rectangle, src, orig image.Image, op draw.Op) *Params {
	if rect == (image.Rectangle{}) {
		return nil
	}
	pr := &Params{Cmd: Transform, Transform: m, Cumulative: cm, Rect: rect, Source: imagex.WrapJS(src), Original: orig, Op: op}
	return pr
}

// NewTransformMask returns a new Transform Mask operation with given parameters.
// where m is the specific Transform for the image, and cm is the Cumulative including it.
// Does nothing if rect is empty.
func NewTransformMask(m, cm math32.Matrix2, rect image.Rectangle, src, orig image.Image, op draw.Op, mask image.Image, mp image.Point) *Params {
	if rect == (image.Rectangle{}) {
		return nil
	}
	pr := &Params{Cmd: Transform, Transform: m, Cumulative: cm, Rect: rect, Source: imagex.WrapJS(src), Original: orig, Op: op, Mask: imagex.WrapJS(mask), MaskPos: mp}
	return pr
}

// NewBlur returns a new Blur operation with given parameters.
// Does nothing if rect is empty.
func NewBlur(rect image.Rectangle, blurRadius float32) *Params {
	if rect == (image.Rectangle{}) {
		return nil
	}
	pr := &Params{Cmd: Blur, Rect: rect, BlurRadius: blurRadius}
	return pr
}

// NewSetPixel returns a new SetPixel operation with given parameters.
func NewSetPixel(at image.Point, clr image.Image) *Params {
	pr := &Params{Cmd: SetPixel, SourcePos: at, Source: clr}
	return pr
}

// transparent returns whether the given image is a uniform transparent
// color.
func transparent(src image.Image) bool {
	u, ok := imagex.Unwrap(src).(*image.Uniform)
	if !ok {
		return false
	}
	_, _, _, a := u.RGBA()
	return a == 0
}

// Render performs the image operation on given destination image.
// This uses the native Go image package draw function.
func (pr *Params) Render(dest *image.RGBA) {
	switch pr.Cmd {
	case Draw:
		if pr.Op == draw.Over && transparent(pr.Source) {
			// (it changes nothing, but draw blends each pixel: the
			// transparent backgrounds of web pages, as of nytimes.com,
			// took most of the time of rendering them)
			return
		}
		if pr.Rect == (image.Rectangle{}) {
			pr.Rect = dest.Bounds()
		}
		if pr.Mask != nil {
			draw.DrawMask(dest, pr.Rect, imagex.Unwrap(pr.Source), pr.SourcePos, imagex.Unwrap(pr.Mask), pr.MaskPos, pr.Op)
		} else {
			if pr.Source == nil {
				return
			}
			if ri, ok := pr.Source.(RectImage); ok && pr.SourcePos == pr.Rect.Min {
				r := pr.Rect.Intersect(dest.Bounds())
				if img := ri.RenderRect(r); img != nil {
					draw.Draw(dest, r, img, r.Min, pr.Op)
					return
				}
			}
			draw.Draw(dest, pr.Rect, imagex.Unwrap(pr.Source), pr.SourcePos, pr.Op)
		}
	case Transform:
		m := pr.Cumulative
		s2d := f64.Aff3{float64(m.XX), float64(m.XY), float64(m.X0), float64(m.YX), float64(m.YY), float64(m.Y0)}
		tdraw := draw.BiLinear
		if !pr.Clip.Empty() { // the same coordinates, within the clip
			dest = dest.SubImage(pr.Clip).(*image.RGBA)
		}
		if pr.Mask != nil {
			tdraw.Transform(dest, s2d, imagex.Unwrap(pr.Source), pr.Rect, pr.Op, &draw.Options{
				DstMask:  imagex.Unwrap(pr.Mask),
				DstMaskP: pr.MaskPos,
			})
		} else {
			tdraw.Transform(dest, s2d, imagex.Unwrap(pr.Source), pr.Rect, pr.Op, nil)
		}
	case Blur:
		sub := dest.SubImage(pr.Rect)
		sub = GaussianBlur(sub, float64(pr.BlurRadius))
		draw.Draw(dest, pr.Rect, sub, pr.Rect.Min, draw.Src)
	case SetPixel:
		x := pr.SourcePos.X
		y := pr.SourcePos.Y
		dest.Set(x, y, imagex.Unwrap(pr.Source).At(x, y))
	}
}

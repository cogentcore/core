// Copyright (c) 2021, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg

import (
	"errors"
	"image"
	"image/color"
	"log"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/math32"
)

// Image is an SVG image (bitmap)
type Image struct {
	NodeBase

	// position of the top-left of the image
	Pos math32.Vector2 `svg:"x,y"`

	// rendered size of the image (imposes a scaling on image when it is rendered)
	Size math32.Vector2 `svg:"width,height"`

	// file name of image loaded -- set by OpenImage
	Filename string

	// how to scale and align the image
	ViewBox ViewBox `xml:"viewbox"`

	// Pixels are the image pixels, which has imagex.WrapJS already applied,
	// and has JSON marshal / unmarshal abilities for copy / paste of element.
	Pixels *imagex.JSON `xml:"-" display:"-" set:"-"`
}

func (g *Image) SVGName() string { return "image" }

func (g *Image) SetNodePos(pos math32.Vector2) {
	g.Pos = pos
}

func (g *Image) SetNodeSize(sz math32.Vector2) {
	g.Size = sz
}

// SetImage sets the image to a copy of the given one, with all of its pixels,
// and the Size that it is rendered with, which scales it. If only one of width
// and height is > 0, the other one keeps the aspect ratio of the image. If both
// are, the image is stretched to them. If neither is, the Size is that of the
// image, unless it is already set.
func (g *Image) SetImage(img image.Image, width, height float32) {
	if img == nil {
		return
	}
	img = imagex.Unwrap(img)
	g.Pixels = imagex.NewJSON(imagex.WrapJS(imagex.CloneAsRGBA(img)))
	sz := math32.FromPoint(img.Bounds().Size())
	if sz.X == 0 || sz.Y == 0 {
		return
	}
	switch {
	case width > 0 && height > 0:
		g.Size.Set(width, height)
		g.ViewBox.PreserveAspectRatio.Align.Set(AlignNone) // else not stretched in other apps
	case width > 0:
		g.Size.Set(width, width*sz.Y/sz.X)
	case height > 0:
		g.Size.Set(height*sz.X/sz.Y, height)
	case g.Size == math32.Vector2{}:
		g.Size = sz
	}
}

func (g *Image) DrawImage(sv *SVG) {
	if g.Pixels == nil || g.Pixels.Image == nil {
		return
	}
	pc := g.Painter(sv)
	pc.DrawImageScaled(g.Pixels.Image, nil, g.Pos.X, g.Pos.Y, g.Size.X, g.Size.Y)
}

func (g *Image) LocalBBox(sv *SVG) math32.Box2 {
	bb := math32.Box2{}
	bb.Min = g.Pos
	bb.Max = g.Pos.Add(g.Size)
	return bb.Canon()
}

func (g *Image) Render(sv *SVG) {
	vis := g.IsVisible(sv)
	if !vis {
		return
	}
	if g.pushLayer(sv) {
		defer g.Painter(sv).PopContext()
	}
	g.DrawImage(sv)
	g.RenderChildren(sv)
}

// ApplyTransform applies the given 2D transform to the geometry of this node
// each node must define this for itself
func (g *Image) ApplyTransform(sv *SVG, xf math32.Matrix2) {
	rot := xf.ExtractRot()
	if rot != 0 {
		g.Paint.Transform.SetMul(xf)
		g.SetTransformProperty()
	} else {
		g.Pos = xf.MulPoint(g.Pos)
		g.Size = xf.MulVector(g.Size)
		g.GradientApplyTransform(sv, xf)
	}
}

// OpenImage opens the image file and sets the image to it, with the given
// width and height, which can be 0 (see [Image.SetImage]).
func (g *Image) OpenImage(filename string, width, height float32) error {
	img, _, err := imagex.Open(filename)
	if err != nil {
		log.Printf("svg.OpenImage -- could not open file: %v, err: %v\n", filename, err)
		return err
	}
	g.Filename = filename
	g.SetImage(img, width, height)
	return nil
}

// SaveImage saves current image to a file
func (g *Image) SaveImage(filename string) error {
	if g.Pixels == nil || g.Pixels.Image == nil {
		return errors.New("svg.SaveImage Pixels is nil")
	}
	return imagex.Save(g.Pixels.Image, filename)
}

// ColorAt returns the color of the pixel of the image that is rendered at
// the given point, in the coordinates of its [NodeBase.BBox], and whether
// the point is on the image. The image is taken to fill its Size, as it does
// unless its ViewBox keeps its aspect ratio within a Size of another one.
func (g *Image) ColorAt(pt math32.Vector2) (color.Color, bool) {
	if g.Pixels == nil || g.Pixels.Image == nil || g.Size.X <= 0 || g.Size.Y <= 0 {
		return nil, false
	}
	img := g.Pixels.Image
	lpt := g.ParentTransform(true).Inverse().MulPoint(pt).Sub(g.Pos).Div(g.Size)
	if lpt.X < 0 || lpt.Y < 0 || lpt.X >= 1 || lpt.Y >= 1 {
		return nil, false
	}
	ib := img.Bounds()
	x := ib.Min.X + int(lpt.X*float32(ib.Dx()))
	y := ib.Min.Y + int(lpt.Y*float32(ib.Dy()))
	return img.At(x, y), true
}

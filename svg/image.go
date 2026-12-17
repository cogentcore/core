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
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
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

// pixelsOfSize returns the Pixels as an imagex.Image of given size.
// makes a new one if not already the correct size.
func (g *Image) pixelsOfSize(nwsz image.Point) image.Image {
	if nwsz.X == 0 || nwsz.Y == 0 {
		return nil
	}
	if g.Pixels != nil && g.Pixels.Image != nil && g.Pixels.Image.Bounds().Size() == nwsz {
		return g.Pixels.Image
	}
	g.Pixels = imagex.NewJSON(imagex.WrapJS(image.NewRGBA(image.Rectangle{Max: nwsz})))
	return g.Pixels.Image
}

// SetImage sets an image for the bitmap, and resizes to the size of the image
// or the specified size. Pass 0 for width and/or height to use the actual image size
// for that dimension. Copies from given image into internal image for this bitmap.
func (g *Image) SetImage(img image.Image, width, height float32) {
	if img == nil {
		return
	}
	img = imagex.Unwrap(img)
	sz := img.Bounds().Size()
	if width <= 0 && height <= 0 {
		cp := imagex.CloneAsRGBA(img)
		g.Pixels = imagex.NewJSON(imagex.WrapJS(cp))
		if g.Size.X == 0 && g.Size.Y == 0 {
			g.Size = math32.FromPoint(sz)
		}
	} else {
		tsz := sz
		transformer := draw.BiLinear
		scx := float32(1)
		scy := float32(1)
		if width > 0 {
			scx = width / float32(sz.X)
			tsz.X = int(width)
		}
		if height > 0 {
			scy = height / float32(sz.Y)
			tsz.Y = int(height)
		}
		pxi := g.pixelsOfSize(tsz)
		px := imagex.Unwrap(pxi).(*image.RGBA)
		m := math32.Scale2D(scx, scy)
		s2d := f64.Aff3{float64(m.XX), float64(m.XY), float64(m.X0), float64(m.YX), float64(m.YY), float64(m.Y0)}
		transformer.Transform(px, s2d, img, img.Bounds(), draw.Over, nil)
		if g.Size.X == 0 && g.Size.Y == 0 {
			g.Size = math32.FromPoint(tsz)
		}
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

// OpenImage opens an image for the bitmap, and resizes to the size of the image
// or the specified size -- pass 0 for width and/or height to use the actual image size
// for that dimension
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

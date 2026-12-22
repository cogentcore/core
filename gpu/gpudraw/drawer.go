// Copyright 2024 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gpudraw draws images and fills onto a render surface or texture
// with the GPU, as for compositing the windows of an app.
package gpudraw

//go:generate core generate

import (
	"image"
	"image/draw"
	"sync"
	"sync/atomic"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/gpu"
	"cogentcore.org/core/gpu/drawmatrix"
)

// These draw.Op constants are provided so that users of this package don't
// have to explicitly import "image/draw".  We also add the fill operations.
const (
	// Over = alpha blend with existing content.
	Over = draw.Over

	// Src = copy source to destination with no blending ("blit").
	Src = draw.Src

	// fillOver is used internally for the fill version of Over.
	fillOver = draw.Src + 1

	// fillSrc is used internally for the fill version of Src.
	fillSrc = draw.Src + 2
)

// AllocChunk is number of images / matrix elements to allocate
// at a time, to reduce number of reallocations.
// Should be set to the rough scale of number of items expected.
var AllocChunk = 16

// Drawer is the overall GPUDraw implementation, which draws Textures
// or Fills solid colors to a render target.
// A sequence of drawing operations is programmed for each render pass,
// between Start and End calls, which is then uploaded and performed
// in one GPU render pass, according to the recorded order of operations.
type Drawer struct {
	// drawing system
	System *gpu.GraphicsSystem

	// opList is the list of drawing operations made on the current pass.
	// This is recorded after Start and executed at End.
	opList []draw.Op

	// lastOpN is the number of items in the last opList, which is
	// reset to 0, but can be recovered for Redraw.
	lastOpN int

	// opMatrices are the matrices of the operations in opList, kept
	// to be resized for a Redraw after the destination is resized.
	opMatrices []drawmatrix.Matrix

	// lastDestSize is the size of the destination of the last draw.
	lastDestSize image.Point

	// images manages the list of images and their allocation
	// to Value indexes.
	images images

	// size of current image, set via Use* methods
	curImageSize image.Point

	// corners is whether to draw the corners, with cornerRadius, which
	// has the bits of a float32 (see [Drawer.SetTopCorners]).
	corners      atomic.Bool
	cornerRadius atomic.Uint32

	// use Lock, Unlock on Drawer for all impl routines
	sync.Mutex
}

// AsGPUDrawer represents a type that can be used as a [Drawer].
type AsGPUDrawer interface {

	// AsGPUDrawer returns the drawer as a [Drawer].
	// It may return nil if it cannot be used as a [Drawer].
	AsGPUDrawer() *Drawer
}

// NewDrawer returns a new [Drawer] configured for rendering
// to given Renderer.
func NewDrawer(gp *gpu.GPU, rd gpu.Renderer) *Drawer {
	dw := &Drawer{}
	dw.configSystem(gp, rd)
	return dw
}

// AsGPUDrawer implements [AsGPUDrawer].
func (dw *Drawer) AsGPUDrawer() *Drawer {
	return dw
}

func (dw *Drawer) Release() {
	if dw.System == nil {
		return
	}
	dw.System.Release()
	dw.System = nil
}

func (dw *Drawer) Renderer() any {
	if dw.System == nil {
		return nil
	}
	return dw.System.Renderer
}

// DestSize returns the size of the render destination
func (dw *Drawer) DestSize() image.Point {
	return dw.System.Renderer.Render().Format.Size
}

// DestBounds returns the bounds of the render destination
func (dw *Drawer) DestBounds() image.Rectangle {
	return dw.System.Renderer.Render().Format.Bounds()
}

// Start starts recording a sequence of draw / fill actions,
// which will be performed on the GPU at End().
// This must be called prior to any Drawer operations.
func (dw *Drawer) Start() {
	dw.Lock()
	defer dw.Unlock()

	// always use the default background color for clearing in general
	dw.System.SetClearColor(colors.ToUniform(colors.Scheme.Surface))

	dw.opList = dw.opList[:0]
	dw.opMatrices = dw.opMatrices[:0]
	dw.images.start()
}

// End ends image drawing rendering process on render target.
func (dw *Drawer) End() {
	dw.Lock()
	defer dw.Unlock()
	dw.lastOpN = len(dw.opList)
	if dw.lastOpN == 0 {
		return
	}
	dw.lastDestSize = dw.DestSize()
	//	write up to GPU
	dw.drawAll()
	dw.opList = dw.opList[:0]
}

// Occluded returns whether the render target is a surface that was occluded
// (hidden) at the last draw, so that nothing was drawn (see
// [gpu.Surface.Occluded]).
func (dw *Drawer) Occluded() bool {
	if dw.System == nil { // released, as when the app quits
		return false
	}
	sf, ok := dw.System.Renderer.(*gpu.Surface)
	return ok && sf.Occluded()
}

// Redraw re-renders the last draw
func (dw *Drawer) Redraw() {
	dw.Lock()
	defer dw.Unlock()
	if dw.lastOpN == 0 {
		return
	}
	dw.opList = dw.opList[:dw.lastOpN]
	dw.resizeLast()
	dw.drawAll()
	dw.opList = dw.opList[:0]
}

// resizeLast sets the matrices of the operations of the last draw for the
// current size of the destination, if it was resized since then, so that
// a Redraw draws them at the same pixels, instead of stretching them over
// the new size. A window is redrawn so while it is resized, until it is
// rendered for its new size, and the stretching made the widgets grow and
// shrink while a window was resized on Linux (#1319).
func (dw *Drawer) resizeLast() {
	sz := dw.DestSize()
	if sz == dw.lastDestSize || len(dw.opMatrices) < dw.lastOpN {
		return
	}
	mvr := errors.Log1(dw.System.Vars().VarByName(0, "Matrix"))
	mvl := mvr.Values.Values[0]
	for i := range dw.lastOpN {
		gpu.SetDynamicValueFrom(mvl, i, []drawmatrix.Matrix{drawmatrix.Resize(&dw.opMatrices[i], dw.lastDestSize, sz)})
	}
}

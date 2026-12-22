// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpudraw

import (
	"math"

	"cogentcore.org/core/gpu"
	"cogentcore.org/core/gpu/drawmatrix"
	"cogentcore.org/core/math32"
	"github.com/oliverbestmann/webgpu/wgpu"
)

// SetTopCorners makes the drawer round the top corners of the render
// destination with the given radius in pixels, at the end of each draw, for
// a window with a transparent surface (see [gpu.Surface.SetTransparent]):
// the destination is transparent outside of them, and opaque everywhere
// else, whatever is drawn. All of it is opaque if the radius is 0.
// It can be called from any goroutine, and applies to the next draw.
func (dw *Drawer) SetTopCorners(radius float32) {
	dw.cornerRadius.Store(math.Float32bits(radius))
	dw.corners.Store(true)
}

// configCorners configures the pipeline that draws the corners, which
// multiplies the colors of the destination, and sets its alpha.
func (dw *Drawer) configCorners() {
	pl := dw.System.AddGraphicsPipeline("corners")
	dw.ConfigPipeline(pl, true)
	pl.Blend = &wgpu.BlendState{
		Color: wgpu.BlendComponent{
			Operation: wgpu.BlendOperationAdd,
			SrcFactor: wgpu.BlendFactorZero,
			DstFactor: wgpu.BlendFactorSrc,
		},
		Alpha: wgpu.BlendComponent{
			Operation: wgpu.BlendOperationAdd,
			SrcFactor: wgpu.BlendFactorOne,
			DstFactor: wgpu.BlendFactorZero,
		},
	}
	sh := pl.AddShader("corners")
	sh.OpenFileFS(shaders, "shaders/corners.wgsl")
	pl.AddEntry(sh, gpu.VertexShader, "vs_main")
	pl.AddEntry(sh, gpu.FragmentShader, "fs_main")
}

// setCorners sets the matrix for drawing the corners in the given matrix
// value, after those of the operations, returning whether to draw them
// (see [Drawer.SetTopCorners]).
func (dw *Drawer) setCorners(mvl *gpu.Value) bool {
	if !dw.corners.Load() {
		return false
	}
	n := len(dw.opList)
	if n >= mvl.DynamicN() {
		mvl.SetDynamicN(n + AllocChunk)
	}
	dr := dw.DestBounds()
	mtx := drawmatrix.Config(dr.Size(), math32.Identity3(), dr.Max, dr, math32.NoFlipY)
	radius := math.Float32frombits(dw.cornerRadius.Load())
	math32.Vec4(float32(dr.Dx()), radius, 0, 0).ToSlice(mtx.UVP[:], 12) // last column
	gpu.SetDynamicValueFrom(mvl, n, []drawmatrix.Matrix{*mtx})
	return true
}

// drawCorners draws the corners, set by [Drawer.setCorners].
func (dw *Drawer) drawCorners(rp *wgpu.RenderPassEncoder, mvl *gpu.Value) {
	mvl.DynamicIndex = len(dw.opList)
	pl := dw.System.GraphicsPipelines["corners"]
	pl.BindPipeline(rp)
	pl.BindDrawIndexed(rp)
}

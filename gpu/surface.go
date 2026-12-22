// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"image"
	"slices"
	"sync"
	"sync/atomic"

	"cogentcore.org/core/base/errors"
	"github.com/oliverbestmann/webgpu/wgpu"
)

// Surface manages the physical device for the visible image
// of a window surface, and the swapchain for presenting images.
// It provides an encapsulated source of TextureView textures
// for the rendering process to draw on.
// It implements the Renderer interface, which defines the
// primary API (GetCurrentTexture() -> Present()).
type Surface struct {
	// Render helper for this Surface.
	render Render

	// Format has the current rendering surface size and
	// rendering texture format.  This format may be different
	// from the actual physical swapchain format, in case there
	// is a different view (e.g., srgb)
	Format TextureFormat

	// pointer to gpu device, needed for properties.
	GPU *GPU

	// Device for this surface, which we own.
	// Each window surface has its own device, configured for that surface.
	device *Device

	// WebGPU handle for surface
	surface *wgpu.Surface

	config *wgpu.SurfaceConfiguration

	// curTexture is the view of the current surface texture,
	// released in Present.
	curTexture *wgpu.TextureView

	// curSurfaceTexture is the current texture of the surface, which
	// we own until Present (see [wgpu.Surface.GetCurrentTexture]).
	// It belongs to the surface, so it is released, not destroyed.
	curSurfaceTexture *wgpu.Texture

	// occluded is whether the surface was occluded (hidden) when
	// [Surface.GetCurrentTexture] was last called (see [Surface.Occluded]).
	occluded atomic.Bool

	// pending is the texture that [Surface.Occluded] got when the surface
	// was no longer occluded, for the next [Surface.GetCurrentTexture].
	pending *wgpu.SurfaceTexture

	sync.Mutex
}

// NewSurface returns a new surface initialized for given GPU and WebGPU
// Surface handle, obtained from a valid window.
//   - size should reflect the actual size of the surface,
//     and can be updated with SetSize method.
//   - samples is the multisampling anti-aliasing parameter: 1 = none
//     4 = typical default value for smooth "no jaggy" edges.
//   - depthFmt is the depth buffer format.  use UndefinedType for none
//     or Depth32 recommended for best performance.
func NewSurface(gp *GPU, wsurf *wgpu.Surface, size image.Point, samples int, depthFmt Types) *Surface {
	sf := &Surface{}
	sf.Defaults()
	sf.init(gp, wsurf, size, samples, depthFmt)
	return sf
}

func (sf *Surface) Defaults() {
	// sf.NFrames = 3 // requested, will be updated with actual
	sf.Format.Defaults()
	sf.Format.Set(1024, 768, wgpu.TextureFormatRGBA8UnormSrgb)
	sf.Format.SetMultisample(4)
}

func (sf *Surface) init(gp *GPU, ws *wgpu.Surface, size image.Point, samples int, depthFmt Types) error {
	sf.GPU = gp
	sf.surface = ws
	dev, err := gp.NewDevice() // surface owns this device
	if errors.Log(err) != nil {
		return err
	}
	sf.device = dev
	// note: Format.Format will be determined in InitConfig,
	// based on GetCapabilities call.
	sf.Format.SetMultisample(samples)
	sf.Format.Size = size
	sf.InitConfig() // can change the format
	sf.render.Config(sf.device, &sf.Format, depthFmt)
	return nil
}

func (sf *Surface) Device() *Device { return sf.device }
func (sf *Surface) Render() *Render { return &sf.render }

// SetSize must be called when the render surface (e.g., window) is resized.
// WebGPU does not have any internal mechanism for tracking this, so we
// need to drive it from external events.
func (sf *Surface) SetSize(sz image.Point) {
	if sf.Format.Size == sz || sz.X == 0 || sz.Y == 0 {
		return
	}
	// The depth and multisample textures are remade by Reconfig, under
	// the lock held from GetCurrentTexture to Present, so that they are
	// not destroyed while a frame that uses them is being rendered.
	sf.Format.Size = sz
	sf.config.Width = uint32(sf.Format.Size.X)
	sf.config.Height = uint32(sf.Format.Size.Y)
	sf.Reconfig()
}

func (sf *Surface) Size() image.Point {
	return sf.Format.Bounds().Size()
}

// GetCurrentTexture returns a TextureView that is the current
// target for rendering. The TextureView can be nil AND the err
// also nil, in which case nothing is to be rendered: the surface
// needs to be reconfigured, or it is occluded (see [Surface.Occluded]).
func (sf *Surface) GetCurrentTexture() (*wgpu.TextureView, error) {
	sf.Lock() // we remain locked until submit!
	var stexture wgpu.SurfaceTexture
	if sf.pending != nil {
		stexture = *sf.pending
		sf.pending = nil
	} else {
		var err error
		stexture, err = sf.surface.TryGetCurrentTexture()
		if errors.Log(err) != nil {
			sf.Unlock()
			return nil, err
		}
	}
	// An occluded surface (as of a window that is covered, or on another
	// space) has no texture until it is shown again. The frame is skipped,
	// instead of waiting for it, as the caller can hold the lock of its
	// window, which other windows then wait on, such as to open a new one.
	occluded := stexture.Status == wgpu.SurfaceGetCurrentTextureStatusOccluded
	sf.occluded.Store(occluded)
	if occluded {
		sf.Unlock()
		return nil, nil
	}
	texture, ok := stexture.Get()
	if !ok {
		if texture != nil {
			texture.Release()
		}
		sf.Unlock()
		return nil, nil
	}
	// Note: we need to specify a descriptor here so that we use the correct
	// format, which may be different from the default format, such as when
	// it is srgb.
	view, err := texture.TryCreateView(&wgpu.TextureViewDescriptor{
		MipLevelCount:   texture.GetMipLevelCount(),
		ArrayLayerCount: texture.GetDepthOrArrayLayers(),
		Format:          sf.Format.Format,
	})
	if errors.Log(err) != nil {
		texture.Release()
		sf.Unlock()
		return nil, err
	}
	sf.curSurfaceTexture = texture
	sf.curTexture = view
	return view, nil
}

// Occluded returns whether the surface is occluded (hidden), as it was
// when [Surface.GetCurrentTexture] was last called, so that nothing was
// rendered: the frame is to be rendered again once it is shown. While it
// was, it checks whether it still is, which is much cheaper than rendering
// to find out; the texture that it gets when it is not is kept for the next
// [Surface.GetCurrentTexture].
func (sf *Surface) Occluded() bool {
	if !sf.occluded.Load() {
		return false
	}
	sf.Lock()
	defer sf.Unlock()
	if sf.pending != nil || sf.surface == nil {
		return false
	}
	stexture, err := sf.surface.TryGetCurrentTexture()
	if err != nil { // (rendering reports it)
		return false
	}
	if stexture.Status == wgpu.SurfaceGetCurrentTextureStatusOccluded {
		return true
	}
	sf.pending = &stexture
	sf.occluded.Store(false)
	return false
}

// releasePending releases the texture got by [Surface.Occluded], if it
// was not used, as the surface is changed. It must be called locked.
func (sf *Surface) releasePending() {
	if sf.pending != nil && sf.pending.Texture != nil {
		sf.pending.Texture.Release()
	}
	sf.pending = nil
}

// Present is the final step for showing the rendered texture to the window.
// The current texture is automatically Released and Unlock() is called.
func (sf *Surface) Present() {
	sf.surface.Present()
	if sf.curTexture != nil {
		sf.curTexture.Release()
		sf.curTexture = nil
	}
	// We own the surface texture natively, so it must be released after
	// Present and before the next one, or it leaks with its device
	// reference (see [wgpu.Surface.GetCurrentTexture]).
	if sf.curSurfaceTexture != nil {
		sf.curSurfaceTexture.Release()
		sf.curSurfaceTexture = nil
	}
	sf.Unlock()
}

// InitConfig does the initial configuration of the surface.
// This assumes that all existing items have been destroyed.
func (sf *Surface) InitConfig() error {
	caps := sf.surface.GetCapabilities(sf.GPU.GPU)
	// Some drivers (e.g., on some Windows devices) report no formats
	// or alpha modes: fall back on the standard ones instead of panicking.
	trgFmt := wgpu.TextureFormatBGRA8Unorm
	if len(caps.Formats) > 0 {
		trgFmt = caps.Formats[0]
	} else {
		errors.Log(errors.New("gpu.Surface: surface capabilities have no Formats; using BGRA8Unorm"))
	}
	viewFmt := trgFmt
	switch trgFmt {
	case wgpu.TextureFormatBGRA8Unorm:
		viewFmt = wgpu.TextureFormatBGRA8UnormSrgb
	case wgpu.TextureFormatRGBA8Unorm:
		viewFmt = wgpu.TextureFormatRGBA8UnormSrgb
	}
	var viewFmts []wgpu.TextureFormat
	if viewFmt != trgFmt {
		viewFmts = append(viewFmts, viewFmt)
	}

	alphaMode := wgpu.CompositeAlphaModeOpaque
	if len(caps.AlphaModes) > 0 {
		alphaMode = caps.AlphaModes[0]
	} else {
		errors.Log(errors.New("gpu.Surface: surface capabilities have no AlphaModes; using Opaque"))
	}
	sf.config = &wgpu.SurfaceConfiguration{
		Usage:       wgpu.TextureUsageRenderAttachment,
		Format:      trgFmt,
		Width:       uint32(sf.Format.Size.X),
		Height:      uint32(sf.Format.Size.Y),
		PresentMode: wgpu.PresentModeFifo,
		AlphaMode:   alphaMode,
		ViewFormats: viewFmts,
	}

	sf.Format.Format = viewFmt
	sf.Config()
	return nil
}

// SetTransparent makes the surface transparent where the alpha of what is
// drawn is less than 1 (premultiplied), returning whether that is supported
// for this surface. The window must be a transparent one as well. The
// surface is otherwise opaque.
func (sf *Surface) SetTransparent() bool {
	caps := sf.surface.GetCapabilities(sf.GPU.GPU)
	if !slices.Contains(caps.AlphaModes, wgpu.CompositeAlphaModePremultiplied) {
		return false
	}
	if sf.config.AlphaMode != wgpu.CompositeAlphaModePremultiplied {
		sf.config.AlphaMode = wgpu.CompositeAlphaModePremultiplied
		sf.Reconfig()
	}
	return true
}

// SetMailbox makes [Surface.Present] replace the frame that is waiting to be
// shown, if any, instead of waiting until it has been, returning whether that
// is supported for this surface. There is no tearing in either case. On
// Wayland, the wait is for the compositor, which does not show the frames of a
// window that is hidden or covered, so it can last forever.
func (sf *Surface) SetMailbox() bool {
	caps := sf.surface.GetCapabilities(sf.GPU.GPU)
	if !slices.Contains(caps.PresentModes, wgpu.PresentModeMailbox) {
		return false
	}
	if sf.config.PresentMode != wgpu.PresentModeMailbox {
		sf.config.PresentMode = wgpu.PresentModeMailbox
		sf.Reconfig()
	}
	return true
}

// Config configures the surface based on the surface configuration.
func (sf *Surface) Config() {
	sf.surface.Configure(sf.device.Device, sf.config)
}

// Reconfig reconfigures the surface.
// This must be called when the window is resized.
// Must update the swapChainConfig parameters prior to calling!
// It returns false if the swapchain size is zero.
func (sf *Surface) Reconfig() bool {
	sf.Lock()
	defer sf.Unlock()
	sf.releasePending()
	sf.Config()
	sf.render.SetSize(sf.Format.Size)
	return true
}

func (sf *Surface) Release() {
	sf.render.Release()
	sf.Lock() // (see [Surface.Occluded])
	sf.releasePending()
	if sf.surface != nil {
		sf.surface.Release()
		sf.surface = nil
	}
	sf.Unlock()
	if sf.device != nil {
		sf.device.Release()
		sf.device = nil
	}
	sf.GPU = nil
}

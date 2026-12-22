// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"image"
	"log"
	"math"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// On Wayland, the content scale of a monitor is an integer, which is that
// of the display settings rounded up (2 for 125%), and only windows know the
// actual one. This has the actual scales by that of the monitor, as last
// found from a window, for the screens. The screen of a window has its own
// scale (see [Window.scaledScreen]). It is only used on the main thread.
var waylandScales = map[float32]float32{}

// probingScale is whether [probeWaylandScale] is running, on the main
// thread, as it runs the callbacks of the other windows.
var probingScale bool

// isWayland returns whether the app runs on Wayland.
func isWayland() bool {
	return glfw.GetPlatform() == glfw.PlatformWayland
}

// probeWaylandScales finds the actual scales of the current monitors that
// are not known yet. It must be called on the main thread, without
// [App.Mu], which the callbacks of the windows can lock.
func probeWaylandScales() {
	if !isWayland() || probingScale {
		return
	}
	for _, mon := range glfw.GetMonitors() {
		ms, _ := mon.GetContentScale()
		if _, ok := waylandScales[ms]; ok || ms <= 1 {
			continue
		}
		// (known from here on in any case, so that this is done once)
		waylandScales[ms] = ms
		if s := probeWaylandScale(); isScaleOf(s, ms) {
			waylandScales[ms] = s
		}
	}
}

// probeWaylandScale returns the scale of a new window, which it gets once
// it is shown. Nothing is drawn in the window, so it does not appear.
func probeWaylandScale() float32 {
	probingScale = true
	defer func() { probingScale = false }()
	glfw.WindowHint(glfw.Visible, glfw.False)
	glfw.WindowHint(glfw.Decorated, glfw.False)
	glfw.WindowHint(glfw.ClientAPI, glfw.NoAPI)
	glfw.WindowHint(glfw.ScaleFramebuffer, glfw.True)
	w, err := glfw.CreateWindow(16, 16, "", nil, nil)
	if err != nil {
		return 0
	}
	defer w.Destroy()
	w.Show()
	s, _ := w.GetContentScale()
	if ScreenDebug {
		log.Printf("ScreenDebug: probeWaylandScale: %g\n", s)
	}
	return s
}

// isScaleOf returns whether the given actual scale can be that of a monitor
// with the given content scale, which is rounded up.
func isScaleOf(scale, monitor float32) bool {
	return scale > 0 && math32.Ceil(scale) == monitor
}

// setScreenScale sets the scale of the given screen on Wayland, where the
// pixel size of the screen is that of its video mode, and the units of the
// window manager are pixels divided by the scale.
func setScreenScale(sc *system.Screen, scale float32) {
	sc.DevicePixelRatio = scale
	sc.WindowScale = scale
	sc.Geometry.Max = sc.Geometry.Min.Add(image.Pt(
		int(math32.Round(float32(sc.PixelSize.X)/scale)),
		int(math32.Round(float32(sc.PixelSize.Y)/scale))))
}

// contentScaleChanged is called on the main thread with the scale of the
// window on Wayland, when it is first shown and when it changes.
func (w *Window) contentScaleChanged(gw *glfw.Window, x, y float32) {
	if x <= 0 {
		return
	}
	if ScreenDebug {
		log.Printf("ScreenDebug: window %q has content scale %g\n", w.Nm, x)
	}
	w.contentScale.Store(math.Float32bits(x))
	if ms := math32.Ceil(x); waylandScales[ms] != x {
		waylandScales[ms] = x
		w.App.GetScreens()
	}
	if w.pixelRatio() != x {
		go w.updateGeometry()
	}
}

// scaledScreen returns the given screen with the scale of the window, if it
// has another one, as a copy. This is only so on Wayland.
func (w *Window) scaledScreen(sc *system.Screen) *system.Screen {
	scale := math.Float32frombits(w.contentScale.Load())
	if scale == 0 || scale == sc.DevicePixelRatio {
		return sc
	}
	wsc := *sc
	setScreenScale(&wsc, scale)
	wsc.UpdateLogicalDPI()
	return &wsc
}

// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package core

import (
	"image"
	"path/filepath"
	"strconv"
	"syscall/js"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/renderers/htmlcanvas"
	"cogentcore.org/core/system/composer"
	"golang.org/x/image/draw"
)

// grabRenderFrom grabs the rendered image from the given widget.
// If it returns nil, then the image could not be fetched.
func grabRenderFrom(w Widget) *image.RGBA {
	wb := w.AsWidget()
	if wb.Geom.TotalBBox.Empty() { // the widget is offscreen
		return nil
	}
	// rendered by the browser, with its text, as in the canvas of the
	// scene, rather than by rasterx, which has no fonts on the web (#1552)
	imgRend := htmlcanvas.NewImage(math32.FromPoint(wb.Scene.SceneGeom.Size))
	wb.RenderWidget()
	rend := wb.Scene.Painter.RenderDone()
	imgRend.Render(rend)
	scimg := imgRend.Image()
	if scimg == nil {
		return nil
	}
	sz := wb.Geom.TotalBBox.Size()
	img := image.NewRGBA(image.Rectangle{Max: sz})
	// over the background of the parent, as the widget is shown, where it
	// does not render its own background
	if pbg := wb.parentActualBackground(); pbg != nil {
		draw.Draw(img, img.Bounds(), pbg, wb.Geom.TotalBBox.Min, draw.Src)
	}
	draw.Draw(img, img.Bounds(), scimg, wb.Geom.TotalBBox.Min, draw.Over)
	return img
}

func (ps *paintSource) Draw(c composer.Composer) {
	cw := c.(*composer.ComposerWeb)
	rd := ps.renderer.(*htmlcanvas.Renderer)

	elem := cw.Element(ps, "canvas")
	_, size := ps.renderer.Size()
	cw.SetElementGeom(elem, ps.drawPos, size.ToPoint())
	rd.SetCanvas(elem)
	ps.renderer.Render(ps.render)
}

func (ss *scrimSource) Draw(c composer.Composer) {
	cw := c.(*composer.ComposerWeb)
	clr := colors.ApplyOpacity(colors.ToUniform(colors.Scheme.Scrim), 0.5)
	elem := cw.Element(ss, "div")
	cw.SetElementGeom(elem, ss.bbox.Min, ss.bbox.Size())
	elem.Get("style").Set("backgroundColor", colors.AsHex(clr))
}

func (w *renderWindow) fillInsets(c composer.Composer) {
	// no-op
}

// windowImage returns an image of the given window, for the tests (see
// [RenderImage]), composited from the elements of its composer.
func windowImage(rw *renderWindow) *image.RGBA {
	cw, ok := rw.SystemWindow.Composer().(*composer.ComposerWeb)
	if !ok {
		return nil
	}
	return cw.Image(rw.SystemWindow.Size())
}

// testImageName returns the name of the test image of the given name in
// testdata (see [AssertRender]): in testdata/js on the web, as the
// browser renders text and paths differently than on other platforms.
func testImageName(name string) string {
	return "js/" + name
}

// clearTestWindow closes the stages left in the window of the tests by
// earlier tests (as dialogs, or windows that were not closed), so that a
// test starts with an empty window, as elsewhere, where the window of a
// test is closed with all of its stages, whereas on the web there is one
// window, which stays.
func clearTestWindow() {
	cw := getCurrentRenderWindow()
	if cw == nil {
		return
	}
	rc := cw.renderContext()
	rc.Lock()
	defer rc.Unlock()
	for range 100 { // (in case a stage does not close)
		st := cw.mains.top()
		if st == nil {
			return
		}
		cw.mains.deleteStage(st) // (with its popups)
	}
}

// nativeImagesDiffer are the names of the test images (see [AssertRender])
// that differ on the web from those of the other platforms, as they should,
// with the reason for it.
var nativeImagesDiffer = map[string]string{}

// nativeTestImage returns the test image of the given name in testdata of
// the other platforms, which that of the web is compared with, or nil if
// there is none, if it is one of [nativeImagesDiffer], or if the images are
// only updated and not compared.
func nativeTestImage(name string) image.Image {
	if imagex.UpdateTestImages || nativeImagesDiffer[name] != "" {
		return nil
	}
	img, _, err := imagex.Open(filepath.Join("testdata", name+".png"))
	if err != nil {
		return nil
	}
	return img
}

// setTestWindowSize sets the size of the window of the tests, which is the
// frame of the tests in the page of the test runner, and updates the app for
// it. It returns a function that restores the previous size.
func setTestWindowSize(size image.Point) func() {
	fe := js.Global().Get("frameElement")
	if !fe.Truthy() {
		return func() {}
	}
	set := func(size image.Point) {
		// (important, as the test runner sets the size of the frame again)
		style := fe.Get("style")
		style.Call("setProperty", "width", strconv.Itoa(size.X)+"px", "important")
		style.Call("setProperty", "height", strconv.Itoa(size.Y)+"px", "important")
		// The browser only sends the event with its next frame, so it is sent
		// here for the app to have the size now.
		js.Global().Get("visualViewport").Call("dispatchEvent", js.Global().Get("Event").New("resize"))
	}
	prev := image.Pt(js.Global().Get("innerWidth").Int(), js.Global().Get("innerHeight").Int())
	set(size)
	return func() { set(prev) }
}

// assertNativeRender asserts that the given image of a test on the web is
// similar to that of the other platforms of the given name: apart from the
// edges of text and paths, which the browser draws differently, and the few
// pixels that it can place them at a different position.
func assertNativeRender(t imagex.TestingT, img, native image.Image, name string) {
	sz, nsz := img.Bounds().Size(), native.Bounds().Size()
	if sz != nsz {
		t.Errorf("AssertRender: the image of %s on the web has a size of %v, and that of the other platforms %v", name, sz, nsz)
		return
	}
	// The limits are above the differences of the images that look the same,
	// which are mostly in large text and in the widths of columns of text.
	total := sz.X * sz.Y
	differs := func(n, limit int, what string) {
		if n > limit {
			t.Errorf("AssertRender: the image of %s on the web, in testdata/%s, differs from that of the other platforms, in testdata/%s, in %d %s, more than the limit of %d", name, testImageName(name), name, n, what, limit)
		}
	}
	differs(imagex.DifferentPixels(native, img, 3, 40), min(200+total/1000, total/50), "pixels")
	differs(imagex.DifferentBlocks(native, img, 16, 8), 20+total/10000, "blocks of pixels")
}

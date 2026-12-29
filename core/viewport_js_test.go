// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package core

import (
	"image"
	"io/fs"
	"strings"
	"syscall/js"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/jscp"
	"cogentcore.org/core/text/fonts/noto"
	"github.com/oliverbestmann/webgpu/jsx"
)

// init makes the window of the tests on the web (see the core:js-test
// directive in testing_test.go) the size of a desktop window, as the tests
// expect, rather than that of a phone, which is the default size of the
// frame of the tests in the browser, with the spacing of the offscreen
// platform of the other tests (see [DefaultSpacing]), rather than that of
// the desktop platform of the browser.
func init() {
	LoadAllSettings() // (first, as in NewBody, which then does not load them again)
	AppearanceSettings.Spacing = 100
	loadTestFonts()
	setTestWindowSize(image.Pt(1280, 1024))
	nativeImagesDiffer["button/shortcut-menu"] = "Cmd+S, that of the system, instead of Ctrl+S"
}

// loadTestFonts loads the Noto Sans fonts of the other platforms in the page
// of the tests, which does not have the web fonts that the pages of apps do.
func loadTestFonts() {
	fonts := js.Global().Get("document").Get("fonts")
	for _, de := range errors.Log1(fs.ReadDir(noto.Embedded, ".")) {
		_, variant, _ := strings.Cut(strings.TrimSuffix(de.Name(), ".ttf"), "-")
		weight, style := "400", "normal"
		if strings.HasPrefix(variant, "Medium") {
			weight = "500"
		} else if strings.HasPrefix(variant, "Bold") {
			weight = "700"
		}
		if strings.HasSuffix(variant, "Italic") {
			style = "italic"
		}
		data := errors.Log1(fs.ReadFile(noto.Embedded, de.Name()))
		face := js.Global().Get("FontFace").New("Noto Sans", jscp.StableBytesToJS(data), map[string]any{"weight": weight, "style": style})
		if _, ok := jsx.Await(face.Call("load")); ok {
			fonts.Call("add", face)
		}
	}
}

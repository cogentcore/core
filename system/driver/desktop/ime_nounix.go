// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux && !freebsd && !netbsd && !openbsd

package desktop

import "github.com/cogentcore/glfw4/v3.4/glfw"

// imeInitApp sets up input methods (IME) for the app before GLFW is
// initialized, which is only needed on Linux and the BSDs, returning a function
// to call after it is initialized.
func imeInitApp() (restore func()) { return func() {} }

// imeFocus is called when the window gets or loses the focus,
// which only the input methods on Linux and the BSDs need.
func (w *Window) imeFocus(focused bool) {}

// imeMoved is called when the window moves, which only the input
// methods on Linux and the BSDs need, for the location of the caret on the screen.
func (w *Window) imeMoved() {}

// imeKey returns whether the input method handled the key, which only
// happens on Linux and the BSDs: elsewhere, it gets the keys through the window system.
func (w *Window) imeKey(ky glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) bool {
	return false
}

// imeChar returns whether the char callback is for a key that
// the input method handled, which only happens on Linux and the BSDs.
func (w *Window) imeChar() bool { return false }

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !darwin

package desktop

// setNativeFullscreen returns false: there is no fullscreen of the system
// that is used instead of a fullscreen monitor of GLFW (see the darwin
// version).
func (w *Window) setNativeFullscreen(on bool) bool { return false }

// syncNativeFullscreen does nothing (see the darwin version).
func (w *Window) syncNativeFullscreen() {}

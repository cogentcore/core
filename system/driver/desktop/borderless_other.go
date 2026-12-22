// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !darwin && !windows

package desktop

// borderlessDecorated is whether [system.Borderless] windows are made as
// decorated windows with a hidden title bar, as on macOS: here they are
// undecorated, and maximized by the driver.
const borderlessDecorated = false

// setBorderlessStyle does nothing here, where borderless windows are
// undecorated.
func (w *Window) setBorderlessStyle() {}

// setShadow does nothing here, where the shadow does not depend on
// whether the window is maximized, or is handled by glfw (on Wayland).
func (w *Window) setShadow(on bool) {}

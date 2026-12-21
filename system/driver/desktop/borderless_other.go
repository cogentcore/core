// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !darwin

package desktop

// borderlessDecorated is whether [system.Borderless] windows are made as
// decorated windows with a hidden title bar, as on macOS: here they are
// undecorated, and maximized by the driver.
const borderlessDecorated = false

// setBorderlessStyle does nothing here, where borderless windows are
// undecorated.
func (w *Window) setBorderlessStyle() {}

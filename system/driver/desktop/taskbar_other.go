// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !darwin && !windows && !((linux || freebsd || netbsd || openbsd) && (x11 || !wayland))

package desktop

// setAppTaskbar does nothing on this platform.
func setAppTaskbar(show bool) {}

// setTaskbar does nothing on this platform.
func (w *Window) setTaskbar(show bool) {}

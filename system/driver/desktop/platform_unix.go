// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

import (
	"os"

	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// setPlatformHint tells glfw to use X11 if the environment only has an X11
// display (see [useX11]), and glfw was built with X11, which it is not with
// only the wayland build tag. It must be called before [glfw.Init].
func setPlatformHint() {
	if glfw.PlatformSupported(glfw.PlatformX11) && useX11(os.Getenv) {
		glfw.InitHint(glfw.PlatformHint, int(glfw.PlatformX11))
	}
}

// useX11 returns whether the given environment has an X11 display and no
// Wayland one, as after unsetting WAYLAND_DISPLAY to run an app with X11
// in a Wayland session. glfw tries Wayland first in this case, which
// succeeds there, because libwayland uses the wayland-0 display by default.
func useX11(getenv func(key string) string) bool {
	return getenv("DISPLAY") != "" && getenv("WAYLAND_DISPLAY") == "" && getenv("WAYLAND_SOCKET") == ""
}

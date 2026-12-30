// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUseX11(t *testing.T) {
	use := func(env map[string]string) bool {
		return useX11(func(key string) string { return env[key] })
	}
	assert.True(t, use(map[string]string{"DISPLAY": ":0"}))
	assert.True(t, use(map[string]string{"DISPLAY": ":0", "XDG_SESSION_TYPE": "wayland"}))
	assert.False(t, use(map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}))
	assert.False(t, use(map[string]string{"DISPLAY": ":0", "WAYLAND_SOCKET": "5"}))
	assert.False(t, use(map[string]string{"WAYLAND_DISPLAY": "wayland-0"}))
	assert.False(t, use(nil))
}

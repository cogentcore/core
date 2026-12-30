// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (darwin && !ios) || windows || (linux && !android) || freebsd || netbsd || openbsd

package systray

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWhiteIcon tests the color of an icon with one color, which is white on
// GNOME with a light theme too, as its top bar is always dark.
func TestWhiteIcon(t *testing.T) {
	assert.True(t, whiteIcon("linux", "ubuntu:GNOME", false))
	assert.True(t, whiteIcon("linux", "GNOME", true))
	assert.False(t, whiteIcon("linux", "KDE", false))
	assert.True(t, whiteIcon("linux", "KDE", true))
	assert.False(t, whiteIcon("windows", "", false))
	assert.True(t, whiteIcon("windows", "", true))
	assert.False(t, whiteIcon("darwin", "", true))
}

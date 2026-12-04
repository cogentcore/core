// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && !android

package desktop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLauncherEntry tests the signal of the badge of the app's icon on
// Linux: a count, or none, for the desktop file of the app.
func TestLauncherEntry(t *testing.T) {
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", "")
	t.Setenv("BAMF_DESKTOP_FILE_HINT", "")
	assert.Equal(t, "cogent-mail.desktop", desktopFileID("Cogent Mail"))
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", "/usr/share/applications/org.example.Mail.desktop")
	assert.Equal(t, "org.example.Mail.desktop", desktopFileID("Cogent Mail"))

	uri, props := launcherEntry("cogent-mail.desktop", "12")
	assert.Equal(t, "application://cogent-mail.desktop", uri)
	assert.Equal(t, int64(12), props["count"].Value())
	assert.Equal(t, true, props["count-visible"].Value())
	for _, label := range []string{"", "new"} {
		_, props = launcherEntry("cogent-mail.desktop", label)
		assert.Equal(t, false, props["count-visible"].Value(), label)
		assert.Equal(t, int64(0), props["count"].Value(), label)
	}
}

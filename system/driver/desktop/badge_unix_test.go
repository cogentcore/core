// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLauncherEntry tests the signal of the badge of the app's icon on
// Linux: a count, or none, for the desktop file of the app.
func TestLauncherEntry(t *testing.T) {
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", "")
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE_PID", "")
	t.Setenv("BAMF_DESKTOP_FILE_HINT", "")
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	id := "com.example.zzmail"
	assert.Equal(t, "cogent-mail.desktop", desktopFileID("Cogent Mail", id))
	require.NoError(t, os.MkdirAll(filepath.Join(data, "applications"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(data, "applications", id+".desktop"), nil, 0o644))
	assert.Equal(t, id+".desktop", desktopFileID("Cogent Mail", id), "installed")
	assert.Equal(t, "cogent-mail.desktop", desktopFileID("Cogent Mail", ""))
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", "/usr/share/applications/org.example.Mail.desktop")
	assert.Equal(t, "org.example.Mail.desktop", desktopFileID("Cogent Mail", id))
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE_PID", "1")
	assert.Equal(t, id+".desktop", desktopFileID("Cogent Mail", id), "launched another app, which started this one")
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE_PID", strconv.Itoa(os.Getpid()))
	assert.Equal(t, "org.example.Mail.desktop", desktopFileID("Cogent Mail", id))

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

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/icons"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInstallLinuxDesktop tests the desktop entry and the icons that
// core install writes for an app on Linux, in a data directory of the test.
func TestInstallLinuxDesktop(t *testing.T) {
	tmp := t.TempDir()
	app := filepath.Join(tmp, "app")
	require.NoError(t, os.MkdirAll(app, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(app, "icon.svg"), []byte(icons.CogentCore), 0o644))
	t.Chdir(app)
	data := filepath.Join(tmp, "data")

	c := &config.Config{Name: "ZZ App", ID: "com.example.zzapp", About: "An app for testing", Opens: []string{"Markdown"}}
	require.NoError(t, installLinuxDesktop(c, data, "/home/me/go bin/zzapp"))

	b, err := os.ReadFile(filepath.Join(data, "applications", "com.example.zzapp.desktop"))
	require.NoError(t, err)
	assert.Equal(t, `[Desktop Entry]
Type=Application
Version=1.0
Name=ZZ App
Comment=An app for testing
Exec="/home/me/go bin/zzapp" %F
Icon=com.example.zzapp
Terminal=false
StartupWMClass=com.example.zzapp
MimeType=text/markdown;
`, string(b))
	for _, f := range []string{"scalable/apps/com.example.zzapp.svg", "48x48/apps/com.example.zzapp.png", "256x256/apps/com.example.zzapp.png"} {
		assert.FileExists(t, filepath.Join(data, "icons", "hicolor", f))
	}
}

// TestDesktopExec tests the quoting of the path of an executable for the
// Exec key of a desktop entry.
func TestDesktopExec(t *testing.T) {
	assert.Equal(t, "/usr/bin/app", desktopExec("/usr/bin/app"))
	assert.Equal(t, `"/a b/app"`, desktopExec("/a b/app"))
	assert.Equal(t, `"/a b/\\$x\\"y"`, desktopExec(`/a b/$x"y`))
	assert.Equal(t, "/a/100%%", desktopExec("/a/100%"))
}

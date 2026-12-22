// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package android

import (
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSetHomeEnv tests that the home and cache directories are set from
// the directories of the app, as on Android, where they are not set, so
// that the text shaper finds a cache directory and loads the system fonts.
func TestSetHomeEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the cache directory of Windows does not depend on HOME")
	}
	files, cache := t.TempDir(), t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("FILESDIR", files)
	t.Setenv("TMPDIR", cache)
	_, err := os.UserCacheDir()
	assert.Error(t, err, "no cache directory, as on Android")
	setHomeEnv()
	_, err = os.UserCacheDir()
	assert.NoError(t, err)
	// (on Android and Linux, the cache directory is $XDG_CACHE_HOME)
	assert.Equal(t, cache, os.Getenv("XDG_CACHE_HOME"))
	assert.Equal(t, files, os.Getenv("HOME"))

	// directories that are set are kept
	t.Setenv("HOME", "/home/a")
	setHomeEnv()
	assert.Equal(t, "/home/a", os.Getenv("HOME"))
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestExecutable tests that the executable is named after the directory
// of the app, not after the output directory (#1503, #1630).
func TestExecutable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "myapp")
	assert.NoError(t, os.Mkdir(dir, 0777))
	t.Chdir(dir)
	c := &Config{}
	c.Build.Output = filepath.Join("out", "bin", "darwin")
	assert.Equal(t, filepath.Join("out", "bin", "darwin", "myapp"), c.Executable("darwin"))
	assert.Equal(t, filepath.Join("out", "bin", "darwin", "myapp.exe"), c.Executable("windows"))
}

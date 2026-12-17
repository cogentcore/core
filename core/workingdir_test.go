// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWorkingDir tests that the working directory set from a file or a
// directory is saved, and restored, or the home directory if the saved
// one is gone, and that SetWorkingDir does nothing in tests (offscreen).
func TestWorkingDir(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	t.Chdir(t.TempDir())
	start, _ := os.Getwd()
	tmp, err := filepath.EvalSymlinks(t.TempDir()) // macOS /var -> /private/var
	require.NoError(t, err)
	saved := filepath.Join(tmp, "working-directory")
	proj := filepath.Join(tmp, "project")
	require.NoError(t, os.Mkdir(proj, 0755))
	doc := filepath.Join(proj, "doc.txt")
	require.NoError(t, os.WriteFile(doc, nil, 0666))

	SetWorkingDir(doc)
	wd, _ := os.Getwd()
	assert.Equal(t, start, wd, "not offscreen, for tests")

	getwd := func() string {
		wd, err := os.Getwd()
		require.NoError(t, err)
		wd, err = filepath.EvalSymlinks(wd)
		require.NoError(t, err)
		return wd
	}
	require.NoError(t, setWorkingDir(doc, saved))
	assert.Equal(t, proj, getwd(), "the directory of a file")
	require.NoError(t, setWorkingDir(tmp, saved))
	assert.Equal(t, tmp, getwd(), "a directory")
	require.NoError(t, setWorkingDir(proj, saved))

	require.NoError(t, os.Chdir(start))
	require.NoError(t, chdirSaved(saved))
	assert.Equal(t, proj, getwd(), "restored")

	require.NoError(t, os.RemoveAll(proj))
	require.NoError(t, chdirSaved(saved))
	home, _ := os.UserHomeDir()
	home, _ = filepath.EvalSymlinks(home)
	assert.Equal(t, home, getwd(), "the home directory, when it is gone")
}

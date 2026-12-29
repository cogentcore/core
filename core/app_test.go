// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"os"
	"path/filepath"
	"testing"

	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSceneInit(t *testing.T) {
	TheApp.SetSceneInit(func(sc *Scene) {
		sc.SetWidgetInit(func(w Widget) {
			switch w := w.(type) {
			case *Button:
				w.Styler(func(s *styles.Style) {
					s.Border.Radius = styles.BorderRadiusSmall
				})
			}
		})
	})
	defer func() {
		TheApp.SetSceneInit(nil)
	}()
	b := NewBody()
	NewButton(b).SetText("Test")
	AssertRender(t, b, "app/scene-init")
}

// TestAppIconImages tests that the large image of the app icon, for the
// Dock on macOS, is only for the app's own icon, not the default one.
func TestAppIconImages(t *testing.T) {
	icon := AppIcon
	t.Cleanup(func() {
		AppIcon = icon
		appIconImagesCache = nil
	})
	sizes := func() []int {
		appIconImagesCache = nil
		var szs []int
		for _, img := range appIconImages() {
			szs = append(szs, img.Bounds().Dx())
		}
		return szs
	}
	AppIcon = string(icons.CogentCore)
	assert.Equal(t, []int{16, 32, 48}, sizes(), "the default icon")
	AppIcon = string(icons.Folder)
	assert.Equal(t, []int{16, 32, 48, 512}, sizes(), "the app's own icon")
}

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

	require.NoError(t, os.Chdir(start)) // (Windows does not remove the current directory)
	require.NoError(t, os.RemoveAll(proj))
	require.NoError(t, chdirSaved(saved))
	home, _ := os.UserHomeDir()
	home, _ = filepath.EvalSymlinks(home)
	assert.Equal(t, home, getwd(), "the home directory, when it is gone")
}

// TestIsLauncherDir tests that the working directory is only taken as that
// of a desktop launcher in the directories that they use.
func TestIsLauncherDir(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	tmp := t.TempDir()
	mk := func(elems ...string) string {
		dir := filepath.Join(append([]string{tmp}, elems...)...)
		require.NoError(t, os.MkdirAll(dir, 0755))
		return dir
	}
	home, src := mk("home"), mk("home", "src", "video")
	bin, bundle := mk("home", "go", "bin"), mk("Video.app", "Contents", "MacOS")
	win, prog := mk("Windows", "System32"), mk("Program Files", "Video")
	t.Setenv("SystemRoot", filepath.Dir(win))
	t.Setenv("ProgramFiles", filepath.Dir(prog))
	t.Setenv("ProgramFiles(x86)", "")
	exe := filepath.Join(bin, "video")

	root := filepath.VolumeName(tmp) + string(filepath.Separator)
	for _, dir := range []string{root, home, bin, bundle, win, prog} {
		assert.True(t, isLauncherDir(dir, exe, home), dir)
	}
	assert.False(t, isLauncherDir(src, exe, home), "a command run in another directory")
	assert.False(t, isLauncherDir(src, filepath.Join(src, "video"), home), "core run")
	assert.False(t, isLauncherDir(bin, filepath.Join(src, "video"), home), "a bin directory of another executable")
	assert.False(t, isLauncherDir(mk("Program Files 2"), exe, home))
}

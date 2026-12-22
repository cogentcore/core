// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"archive/zip"
	"encoding/json"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBtbnLatest(t *testing.T) {
	assert.Nil(t, btbnAssetPattern("darwin", "arm64"), "Homebrew on macOS")
	assert.Nil(t, btbnAssetPattern("freebsd", "amd64"))
	assert.Equal(t, "9", ffmpegMajor())

	// (names of the assets of the releases of BtbN)
	latest := []string{
		"ffmpeg-master-latest-linux64-lgpl-shared.tar.xz",
		"ffmpeg-n8.1-latest-linux64-lgpl-shared-8.1.tar.xz",
		"ffmpeg-n9.1-latest-linux64-gpl-shared-9.1.tar.xz",
		"ffmpeg-n9.1-latest-linux64-lgpl-9.1.tar.xz",
		"ffmpeg-n9.1-latest-linux64-lgpl-shared-9.1.tar.xz",
		"ffmpeg-n9.1-latest-linuxarm64-lgpl-shared-9.1.tar.xz",
		"ffmpeg-n9.1-latest-win64-lgpl-shared-9.1.zip",
		"ffmpeg-n9.1-latest-winarm64-lgpl-shared-9.1.zip",
		"ffmpeg-n9.10-latest-winarm64-lgpl-shared-9.10.zip",
	}
	newer := []string{"ffmpeg-n10.0-latest-linux64-lgpl-shared-10.0.tar.xz"}
	older := []string{
		"ffmpeg-N-128247-g11ef8d60d6-linux64-lgpl-shared.tar.xz",
		"ffmpeg-n9.0.2-39-g7adfbe40dc-linux64-lgpl-shared-9.0.tar.xz",
	}
	oldest := []string{"ffmpeg-n9.0.1-11-ge47273f4d9-linux64-lgpl-shared-9.0.tar.xz"}

	release := func(names []string) (rel btbnRelease) {
		for _, name := range names {
			rel.Assets = append(rel.Assets, btbnAsset{Name: name})
		}
		return rel
	}
	// find returns the name of the asset that is found in the given
	// releases, of which the first one is the latest
	find := func(goos, goarch string, releases ...[]string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/releases/tags/latest" {
				json.NewEncoder(w).Encode(release(releases[0]))
				return
			}
			var all []btbnRelease
			for _, names := range releases {
				all = append(all, release(names))
			}
			json.NewEncoder(w).Encode(all)
		}))
		defer srv.Close()
		asset, err := btbnLatest(srv.URL+"/releases", btbnAssetPattern(goos, goarch))
		if err != nil {
			return err.Error()
		}
		return asset.Name
	}
	assert.Equal(t, latest[4], find("linux", "amd64", latest, older))
	assert.Equal(t, latest[5], find("linux", "arm64", latest, older))
	assert.Equal(t, latest[6], find("windows", "amd64", latest, older))
	assert.Equal(t, latest[8], find("windows", "arm64", latest, older), "the highest minor version")
	assert.Equal(t, older[1], find("linux", "amd64", newer, older, oldest), "no longer in the latest release")
	assert.Contains(t, find("linux", "amd64", newer), "have none of FFmpeg 9")
}

// fakeFFmpegTree makes the files of a build of BtbN in the given top
// directory under dir.
func fakeFFmpegTree(t *testing.T, dir, top, lib string) {
	for _, f := range []string{"lib/pkgconfig/libavutil.pc", "include/libavutil/avutil.h", "lib/" + lib} {
		p := filepath.Join(dir, top, f)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0777))
		require.NoError(t, os.WriteFile(p, []byte(f), 0666))
	}
}

func TestInstallFFmpegArchive(t *testing.T) {
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("no tar")
	}
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "cache", "ffmpeg")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "old"), 0777)) // a previous version

	// a tar.xz of Linux
	top := "ffmpeg-n9.0-latest-linux64-lgpl-shared-9.0"
	src := filepath.Join(tmp, "src")
	fakeFFmpegTree(t, src, top, "libavutil.so.61")
	archive := filepath.Join(tmp, top+".tar.xz")
	if out, err := exec.Command("tar", "-cJf", archive, "-C", src, top).CombinedOutput(); err != nil {
		t.Skipf("tar cannot make an xz archive here: %s", out)
	}
	require.NoError(t, installFFmpegArchive(archive, dir, "linux stamp"))
	assert.FileExists(t, filepath.Join(dir, "lib", "pkgconfig", "libavutil.pc"))
	assert.FileExists(t, filepath.Join(dir, "lib", "libavutil.so.61"))
	assert.NoDirExists(t, filepath.Join(dir, "old"), "replaced")
	b, err := os.ReadFile(filepath.Join(dir, "core-build.txt"))
	require.NoError(t, err)
	assert.Equal(t, "linux stamp", strings.TrimSpace(string(b)))

	// a zip of Windows, which the tar of Windows and macOS (bsdtar)
	// extracts, and GNU tar does not (as on the Linux of CI)
	version, _ := exec.Command(tarCommand(), "--version").CombinedOutput()
	if strings.Contains(string(version), "bsdtar") {
		top = "ffmpeg-n9.0-latest-win64-lgpl-shared-9.0"
		zipFile := filepath.Join(tmp, top+".zip")
		f, err := os.Create(zipFile)
		require.NoError(t, err)
		zw := zip.NewWriter(f)
		for _, name := range []string{"lib/pkgconfig/libavutil.pc", "bin/avutil-61.dll"} {
			w, err := zw.Create(top + "/" + name)
			require.NoError(t, err)
			w.Write([]byte(name))
		}
		require.NoError(t, zw.Close())
		require.NoError(t, f.Close())
		require.NoError(t, installFFmpegArchive(zipFile, dir, "windows stamp"))
		assert.FileExists(t, filepath.Join(dir, "bin", "avutil-61.dll"))
		assert.NoFileExists(t, filepath.Join(dir, "lib", "libavutil.so.61"), "replaced")
	}

	// an archive without pkg-config files is not installed
	bad := filepath.Join(tmp, "bad")
	require.NoError(t, os.MkdirAll(filepath.Join(bad, "x", "lib"), 0777))
	badArchive := filepath.Join(tmp, "x.tar.xz")
	require.NoError(t, exec.Command("tar", "-cJf", badArchive, "-C", bad, "x").Run())
	assert.Error(t, installFFmpegArchive(badArchive, dir, "bad"))
	assert.FileExists(t, filepath.Join(dir, "lib", "pkgconfig", "libavutil.pc"), "kept")
}

func TestSetFFmpegEnv(t *testing.T) {
	// the cache directory of the user is in the temporary directory
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, ".cache"))
	t.Setenv("LocalAppData", filepath.Join(tmp, "AppData"))
	t.Setenv("PKG_CONFIG_PATH", "/old")
	t.Setenv("CGO_LDFLAGS", "")
	t.Setenv("PATH", os.Getenv("PATH"))
	dir := ffmpegDir()
	require.NotEmpty(t, dir)
	require.True(t, strings.HasPrefix(dir, tmp), dir)
	assert.False(t, ffmpegInstalled())

	fakeFFmpegTree(t, filepath.Dir(dir), filepath.Base(dir), "libavutil.so.61")
	require.True(t, ffmpegInstalled())
	SetFFmpegEnv()
	pc := filepath.Join(dir, "lib", "pkgconfig")
	assert.Equal(t, pc+string(os.PathListSeparator)+"/old", os.Getenv("PKG_CONFIG_PATH"))
	switch runtime.GOOS {
	case "linux":
		assert.Equal(t, "-Wl,-rpath,"+filepath.Join(dir, "lib"), os.Getenv("CGO_LDFLAGS"))
	case "windows":
		assert.True(t, strings.HasPrefix(os.Getenv("PATH"), filepath.Join(dir, "bin")))
	}
}

func TestFFmpegEnvHelp(t *testing.T) {
	help := ffmpegEnvHelp("linux", "/home/me/.cache/cogentcore/ffmpeg")
	assert.Contains(t, help, `
export PKG_CONFIG_PATH="/home/me/.cache/cogentcore/ffmpeg/lib/pkgconfig:$PKG_CONFIG_PATH"
export CGO_LDFLAGS="-Wl,-rpath,/home/me/.cache/cogentcore/ffmpeg/lib"
`)
	help = ffmpegEnvHelp("windows", `C:\Users\me\AppData\Local\cogentcore\ffmpeg`)
	assert.Contains(t, help, `
export PKG_CONFIG_PATH="C:/Users/me/AppData/Local/cogentcore/ffmpeg/lib/pkgconfig"
export PATH="/c/Users/me/AppData/Local/cogentcore/ffmpeg/bin:$PATH"
`)
	assert.Empty(t, ffmpegEnvHelp("darwin", "/x"), "Homebrew on macOS")
}

func TestWindowsInstallerTemplate(t *testing.T) {
	// The installer is valid Go, with and without files of FFmpeg.
	for _, files := range [][]string{nil, {"avutil-61.dll", "FFmpeg-LICENSE.txt"}} {
		var b strings.Builder
		require.NoError(t, windowsInstallerTmpl.Execute(&b, &windowsInstallerData{Name: "My App", Doc: "an app", Files: files}))
		src := b.String()
		_, err := parser.ParseFile(token.NewFileSet(), "installer.go", src, 0)
		require.NoError(t, err, src)
		for _, f := range files {
			assert.Contains(t, src, `files.ReadFile("files/`+f+`")`)
			assert.Contains(t, src, `dir+"\\`+f+`"`)
		}
		assert.Equal(t, files != nil, strings.Contains(src, "//go:embed files"))
	}
}

func TestFFmpegWindowsFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("lists the packages of an app")
	}
	// The Go environment stays that of the user while HOME (and so the
	// cache directory of FFmpeg) is a temporary directory.
	for _, name := range []string{"GOPATH", "GOMODCACHE", "GOCACHE", "GOENV"} {
		out, err := exec.Command("go", "env", name).Output()
		require.NoError(t, err)
		t.Setenv(name, strings.TrimSpace(string(out)))
	}
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, ".cache"))
	t.Setenv("LocalAppData", filepath.Join(tmp, "AppData"))
	t.Chdir(filepath.Join("..", "examples", "video"))

	// The video example uses FFmpeg, whose DLLs are not installed yet.
	_, err := ffmpegWindowsFiles()
	assert.ErrorContains(t, err, "core setup -video")

	dir := ffmpegDir()
	for _, f := range []string{"bin/avutil-61.dll", "bin/avcodec-63.dll", "bin/ffmpeg.exe", "LICENSE.txt"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0777))
		require.NoError(t, os.WriteFile(filepath.Join(dir, f), []byte(f), 0666))
	}
	files, err := ffmpegWindowsFiles()
	require.NoError(t, err)
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	assert.ElementsMatch(t, []string{"avutil-61.dll", "avcodec-63.dll", "LICENSE.txt"}, names, "the DLLs and license, not the programs")

	// built without video, it does not use FFmpeg
	t.Setenv("GOFLAGS", "-tags=novideo")
	files, err = ffmpegWindowsFiles()
	require.NoError(t, err)
	assert.Empty(t, files)
}

// TestInstallPkgConfig tests that the pkg-config that is installed on
// Windows builds from its source alone, and finds the packages of the
// directory that it is installed in.
func TestInstallPkgConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ffmpeg")
	pc := filepath.Join(dir, "lib", "pkgconfig")
	require.NoError(t, os.MkdirAll(pc, 0777))
	require.NoError(t, os.WriteFile(filepath.Join(pc, "libavutil.pc"), []byte("Version: 61.2\nLibs: -lavutil\n"), 0666))
	exe := filepath.Join(dir, "bin", "pkg-config.exe")
	require.NoError(t, installPkgConfig(exe))
	t.Setenv("PKG_CONFIG_PATH", "")
	out, err := exec.Command(exe, "--modversion", "libavutil").CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, "61.2", strings.TrimSpace(string(out)))
	assert.Error(t, exec.Command(exe, "--libs", "none").Run())
}

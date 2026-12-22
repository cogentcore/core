// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"cogentcore.org/core/base/exec"
	"cogentcore.org/core/base/logx"
)

// The video package (cogentcore.org/core/video) decodes video on desktop
// platforms with FFmpeg through go-astiav, which requires the development
// libraries of one major version of FFmpeg: [ffmpegVersion]. core setup
// -video installs them, and core update -video updates them:
//   - on macOS, with Homebrew (ffmpeg, or ffmpeg@9 once Homebrew has moved
//     on to a newer FFmpeg);
//   - on Linux and Windows (amd64 and arm64), as the prebuilt shared LGPL
//     builds of BtbN (https://github.com/FFmpeg-Builds/FFmpeg-Builds), which are
//     extracted into [ffmpegDir], as the FFmpeg packages of most systems
//     are older; FFmpeg of the system is used if it is the right version.
// The core command then builds and runs apps with the FFmpeg in
// [ffmpegDir] (see [SetFFmpegEnv]).

const (
	// ffmpegVersion is the version of FFmpeg that the go-astiav version of
	// the video package requires (see its README), which must be updated
	// with go-astiav in go.mod. Later minor versions work too, as they have
	// the same major versions of the libraries.
	ffmpegVersion = "9.0"

	// ffmpegAvutilMajor is the major version of libavutil of [ffmpegVersion],
	// by which an installed FFmpeg is checked.
	ffmpegAvutilMajor = 61

	// ffmpegReleases is the GitHub API URL of the releases of BtbN, whose
	// "latest" one has the latest builds of the newest two versions of
	// FFmpeg, which are made daily. Of the others, the last one of each
	// month is kept for two years.
	ffmpegReleases = "https://api.github.com/repos/FFmpeg-Builds/FFmpeg-Builds/releases"
)

// ffmpegMajor returns the major version of [ffmpegVersion].
func ffmpegMajor() string {
	major, _, _ := strings.Cut(ffmpegVersion, ".")
	return major
}

// ffmpegDir returns the directory that the FFmpeg of BtbN is installed in,
// in the cache directory of the user, or "" if there is none.
func ffmpegDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "cogentcore", "ffmpeg")
}

// ffmpegInstalled returns whether the FFmpeg of BtbN is installed in
// [ffmpegDir], with its pkg-config files.
func ffmpegInstalled() bool {
	dir := ffmpegDir()
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "lib", "pkgconfig", "libavutil.pc"))
	return err == nil
}

// SetFFmpegEnv sets the environment of the core command for building and
// running apps with the FFmpeg installed in [ffmpegDir] by core setup
// -video, if any: its pkg-config files, and its shared libraries for the
// apps (an rpath on Linux, and the PATH on Windows, for core run). With
// FFmpeg of Homebrew that is not linked (ffmpeg@9), its pkg-config files.
func SetFFmpegEnv() {
	prepend := func(name, value string) {
		if old := os.Getenv(name); old != "" {
			value += string(os.PathListSeparator) + old
		}
		os.Setenv(name, value)
	}
	if ffmpegInstalled() {
		dir := ffmpegDir()
		prepend("PKG_CONFIG_PATH", filepath.Join(dir, "lib", "pkgconfig"))
		switch runtime.GOOS {
		case "linux":
			lib := filepath.Join(dir, "lib")
			os.Setenv("CGO_LDFLAGS", strings.TrimSpace(os.Getenv("CGO_LDFLAGS")+" -Wl,-rpath,"+lib))
		case "windows":
			prepend("PATH", filepath.Join(dir, "bin"))
		}
		return
	}
	if runtime.GOOS == "darwin" {
		// a versioned formula is keg-only (not linked), so it is not found
		// by pkg-config without its path
		formula := "ffmpeg@" + ffmpegMajor()
		pc := filepath.Join(brewPrefix(), "opt", formula, "lib", "pkgconfig")
		if _, err := os.Stat(pc); err == nil {
			prepend("PKG_CONFIG_PATH", pc)
		}
	}
}

// ffmpegEnvHelp returns the message of core setup -video on how to build
// apps with the go command itself, which does not find the FFmpeg in the
// given [ffmpegDir], for the given operating system: the settings of the
// shell that are the same as those of [SetFFmpegEnv]. On Windows, they are
// for Git Bash, whose paths have forward slashes, with /c/ for C:\ in PATH.
func ffmpegEnvHelp(goos, dir string) string {
	var lines []string
	switch goos {
	case "linux":
		lines = []string{
			`export PKG_CONFIG_PATH="` + dir + `/lib/pkgconfig:$PKG_CONFIG_PATH"`,
			`export CGO_LDFLAGS="-Wl,-rpath,` + dir + `/lib"`,
		}
	case "windows":
		dir = strings.ReplaceAll(dir, `\`, "/")
		path := dir
		if drive, rest, ok := strings.Cut(dir, ":"); ok {
			path = "/" + strings.ToLower(drive) + rest
		}
		lines = []string{
			`export PKG_CONFIG_PATH="` + dir + `/lib/pkgconfig"`,
			`export PATH="` + path + `/bin:$PATH"`,
		}
	default:
		return ""
	}
	return "core build, core run and core install use this FFmpeg. To also build apps with go build, add these lines to ~/.bashrc (or that of your shell) and open a new terminal:\n\n" + strings.Join(lines, "\n") + "\n"
}

// brewPrefix returns the prefix of Homebrew, /opt/homebrew on Apple
// silicon and /usr/local on Intel.
func brewPrefix() string {
	if runtime.GOARCH == "arm64" {
		return "/opt/homebrew"
	}
	return "/usr/local"
}

// systemFFmpegOK returns whether pkg-config finds FFmpeg of [ffmpegVersion],
// and its version.
func systemFFmpegOK() (bool, string) {
	v, err := exec.Silent().Output("pkg-config", "--modversion", "libavutil")
	if err != nil {
		return false, ""
	}
	v = strings.TrimSpace(v)
	major, _, _ := strings.Cut(v, ".")
	m, err := strconv.Atoi(major)
	return err == nil && m == ffmpegAvutilMajor, v
}

// setupFFmpeg installs FFmpeg for the video package (see ffmpeg.go), or
// updates it if update.
func setupFFmpeg(update bool) error {
	if _, err := exec.LookPath("pkg-config"); err != nil && runtime.GOOS != "windows" {
		// (go-astiav finds FFmpeg with it; Homebrew installs it with ffmpeg)
		defer logx.PrintlnError("pkg-config is needed to build with FFmpeg; install it with the package manager of the system (as pkg-config or pkgconf)")
	}
	if runtime.GOOS == "darwin" {
		return setupFFmpegBrew(update)
	}
	if ok, v := systemFFmpegOK(); ok && !ffmpegInstalled() {
		logx.PrintlnWarn("FFmpeg " + ffmpegVersion + " is already installed on the system (libavutil " + v + ")")
		return nil
	}
	if err := setupFFmpegBtbN(update); err != nil || runtime.GOOS != "windows" {
		return err
	}
	bin := filepath.Join(ffmpegDir(), "bin")
	if _, err := exec.LookPath("pkg-config"); err != nil {
		if err := installPkgConfig(filepath.Join(bin, "pkg-config.exe")); err != nil {
			return fmt.Errorf("installing pkg-config: %w", err)
		}
		logx.PrintlnWarn("installed pkg-config in " + bin)
	}
	// for the DLLs that the installed apps load, and pkg-config for go build
	return windowsUserAddPath(bin)
}

// pkgConfigSource is the source of the pkg-config that [installPkgConfig]
// builds.
//
//go:embed pkgconfig/main.go
var pkgConfigSource []byte

// installPkgConfig builds the pkg-config of cmd/pkgconfig as the given
// executable, for Windows, whose compilers may not come with one, as
// llvm-mingw. It is in the directory of FFmpeg, whose packages it finds.
func installPkgConfig(exe string) error {
	tmp, err := os.MkdirTemp("", "core-pkgconfig-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, "main.go")
	if err := os.WriteFile(src, pkgConfigSource, 0666); err != nil {
		return err
	}
	xc := exec.Major().SetDir(tmp).SetEnv("GOWORK", "off").SetEnv("GOFLAGS", "").SetEnv("CGO_ENABLED", "0")
	return xc.Run("go", "build", "-o", exe, src)
}

// setupFFmpegBrew installs or updates FFmpeg with Homebrew.
func setupFFmpegBrew(update bool) error {
	if _, err := exec.LookPath("brew"); err != nil {
		return errors.New("installing FFmpeg for video needs Homebrew: see https://brew.sh")
	}
	// the ffmpeg formula, if it is of the version, or else the formula of
	// the version (as Homebrew keeps ffmpeg@7 and ffmpeg@8 for older ones)
	formula := "ffmpeg"
	out, err := exec.Silent().Output("brew", "info", "--json=v2", "--formula", "ffmpeg")
	if err != nil {
		return err
	}
	var info struct {
		Formulae []struct {
			Versions struct{ Stable string }
		}
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil || len(info.Formulae) == 0 {
		return fmt.Errorf("reading the version of the ffmpeg formula of Homebrew: %w", err)
	}
	if !strings.HasPrefix(info.Formulae[0].Versions.Stable, ffmpegMajor()+".") {
		formula = "ffmpeg@" + ffmpegMajor()
	}
	vc := exec.Verbose().SetBuffer(false)
	if update {
		logx.PrintlnWarn("updating FFmpeg (" + formula + ") with Homebrew")
		if err := vc.Run("brew", "upgrade", formula); err == nil {
			return nil
		}
	}
	logx.PrintlnWarn("installing FFmpeg (" + formula + ") with Homebrew")
	return vc.Run("brew", "install", formula)
}

// btbnAsset is an asset of the release of BtbN.
type btbnAsset struct {
	Name      string    `json:"name"`
	URL       string    `json:"browser_download_url"`
	UpdatedAt time.Time `json:"updated_at"`
	Size      int64     `json:"size"`
}

// btbnAssetPattern returns the pattern of the names of the assets of the
// prebuilt shared LGPL builds of BtbN for the given platform, of any minor
// version of the major version of [ffmpegVersion], or nil if there is none.
// The minor version is its first group.
func btbnAssetPattern(goos, goarch string) *regexp.Regexp {
	var plat, ext string
	switch goos + "/" + goarch {
	case "linux/amd64":
		plat, ext = "linux64", "tar.xz"
	case "linux/arm64":
		plat, ext = "linuxarm64", "tar.xz"
	case "windows/amd64":
		plat, ext = "win64", "zip"
	case "windows/arm64":
		plat, ext = "winarm64", "zip"
	default:
		return nil
	}
	// as ffmpeg-n9.1-latest-linux64-lgpl-shared-9.1.tar.xz in the latest
	// release, and ffmpeg-n9.0.2-39-g7adfbe40dc-linux64-lgpl-shared-9.0.tar.xz
	return regexp.MustCompile(`^ffmpeg-n[0-9.]+(?:-latest|-[0-9]+-g[0-9a-f]+)?-` + plat + `-lgpl-shared-` + ffmpegMajor() + `\.([0-9]+)\.` + regexp.QuoteMeta(ext) + `$`)
}

// setupFFmpegBtbN installs or updates the prebuilt FFmpeg of BtbN in
// [ffmpegDir]. It is only downloaded again for an update with a newer
// build than the installed one.
func setupFFmpegBtbN(update bool) error {
	pattern := btbnAssetPattern(runtime.GOOS, runtime.GOARCH)
	dir := ffmpegDir()
	if pattern == nil || dir == "" {
		return fmt.Errorf("there is no prebuilt FFmpeg for %s/%s: install the development libraries of FFmpeg %s yourself (found with pkg-config)", runtime.GOOS, runtime.GOARCH, ffmpegVersion)
	}
	stamp := filepath.Join(dir, "core-build.txt") // the asset and its time (see installFFmpegArchive)
	if ffmpegInstalled() && !update {
		logx.PrintlnWarn("FFmpeg " + ffmpegMajor() + " is already installed in " + dir)
		logx.PrintlnWarn(ffmpegEnvHelp(runtime.GOOS, dir))
		return nil
	}
	asset, err := btbnLatest(ffmpegReleases, pattern)
	if err != nil {
		return err
	}
	want := asset.Name + " " + asset.UpdatedAt.UTC().Format(time.RFC3339)
	if b, err := os.ReadFile(stamp); err == nil && ffmpegInstalled() && strings.TrimSpace(string(b)) == want {
		logx.PrintlnWarn("FFmpeg " + ffmpegMajor() + " in " + dir + " is up to date")
		return nil
	}
	logx.PrintlnWarn(fmt.Sprintf("downloading FFmpeg %s (%s, %d MB)", ffmpegMajor(), asset.Name, asset.Size>>20))
	if err := os.MkdirAll(filepath.Dir(dir), 0777); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "ffmpeg-download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, asset.Name)
	if err := download(asset.URL, archive); err != nil {
		return err
	}
	if err := installFFmpegArchive(archive, dir, want); err != nil {
		return err
	}
	logx.PrintlnWarn("installed FFmpeg " + ffmpegMajor() + " in " + dir)
	logx.PrintlnWarn(ffmpegEnvHelp(runtime.GOOS, dir))
	return nil
}

// installFFmpegArchive extracts the given archive of BtbN into the given
// directory of FFmpeg, replacing it, and records the given stamp of its
// build in it. The archive has one top directory (the name of the asset
// without its extension), which becomes the directory. Both GNU tar (with
// xz) and the tar of Windows (bsdtar) extract the archives.
func installFFmpegArchive(archive, dir, stamp string) error {
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "ffmpeg-extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	name := filepath.Base(archive)
	if err := exec.Verbose().SetBuffer(false).Run(tarCommand(), "-xf", archive, "-C", tmp); err != nil {
		return fmt.Errorf("extracting %s: %w", name, err)
	}
	top := strings.TrimSuffix(strings.TrimSuffix(name, ".zip"), ".tar.xz")
	if _, err := os.Stat(filepath.Join(tmp, top, "lib", "pkgconfig")); err != nil {
		return fmt.Errorf("%s has no %s/lib/pkgconfig", name, top)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(tmp, top), dir); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "core-build.txt"), []byte(stamp+"\n"), 0666)
}

// btbnRelease is a release of BtbN.
type btbnRelease struct {
	Assets []btbnAsset `json:"assets"`
}

// find returns the asset of the release whose name matches the given
// pattern (see [btbnAssetPattern]), with the highest minor version, or nil
// if there is none.
func (rel *btbnRelease) find(pattern *regexp.Regexp) *btbnAsset {
	var asset *btbnAsset
	best := -1
	for i := range rel.Assets {
		m := pattern.FindStringSubmatch(rel.Assets[i].Name)
		if m == nil {
			continue
		}
		if minor, err := strconv.Atoi(m[1]); err == nil && minor > best {
			asset, best = &rel.Assets[i], minor
		}
	}
	return asset
}

// btbnLatest returns the newest asset of the releases of BtbN, at the given
// API URL, whose name matches the given pattern: that of the latest release,
// or else, once that no longer has builds of the major version, that of the
// newest of the older releases that has one.
func btbnLatest(releases string, pattern *regexp.Regexp) (*btbnAsset, error) {
	var latest btbnRelease
	if err := getJSON(releases+"/tags/latest", &latest); err != nil {
		return nil, fmt.Errorf("getting the latest release of the FFmpeg builds: %w", err)
	}
	if asset := latest.find(pattern); asset != nil {
		return asset, nil
	}
	var all []btbnRelease // newest first
	if err := getJSON(releases+"?per_page=100", &all); err != nil {
		return nil, fmt.Errorf("getting the releases of the FFmpeg builds: %w", err)
	}
	for i := range all {
		if asset := all[i].find(pattern); asset != nil {
			return asset, nil
		}
	}
	return nil, fmt.Errorf("the FFmpeg builds have none of FFmpeg %s for %s/%s", ffmpegMajor(), runtime.GOOS, runtime.GOARCH)
}

// getJSON gets the JSON at the given URL into the given value.
func getJSON(url string, v any) error {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// download downloads the given URL to the given file.
func download(url, file string) error {
	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: %s", url, resp.Status)
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ffmpegWindowsFiles returns the files of FFmpeg to package with the app
// in the current directory for Windows, if it uses FFmpeg (the video
// package, without the novideo build tag): the DLLs of the FFmpeg of BtbN
// in [ffmpegDir], which the app needs next to its executable, and the
// license of FFmpeg (LGPL), which goes with them.
func ffmpegWindowsFiles() ([]string, error) {
	// (CGO_ENABLED, which is off by default for another platform, as the
	// package of go-astiav is only cgo)
	out, err := exec.Silent().SetEnv("GOOS", "windows").SetEnv("CGO_ENABLED", "1").Output("go", "list", "-deps", ".")
	if err != nil {
		return nil, fmt.Errorf("finding whether the app uses FFmpeg: %w", err)
	}
	if !slices.Contains(strings.Fields(out), "github.com/asticode/go-astiav") {
		return nil, nil
	}
	dir := ffmpegDir()
	dlls, _ := filepath.Glob(filepath.Join(dir, "bin", "*.dll"))
	if len(dlls) == 0 {
		return nil, errors.New("the app uses FFmpeg (the video package), whose DLLs are not installed: run core setup -video on Windows, or build the app with the novideo build tag")
	}
	if lic := filepath.Join(dir, "LICENSE.txt"); fileExists(lic) {
		dlls = append(dlls, lic)
	}
	return dlls, nil
}

// fileExists returns whether the given file exists.
func fileExists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

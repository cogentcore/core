// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"time"

	"cogentcore.org/core/base/exec"
	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/base/logx"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/cmd/generate"
	"cogentcore.org/core/cmd/rendericon"
)

// linuxIconSizes are the sizes of the PNG icons that are installed on
// Linux, along with the SVG icon.
var linuxIconSizes = []int{48, 128, 256}

// installLinux installs the app of the given config for the user on
// Linux or FreeBSD: the executable with go install, with the flags of core build,
// and a desktop entry and icons for it in the data directory of the user
// (see [installLinuxDesktop]), so that it is in the launcher of the
// desktop, with its icon, and opens its types of files (Opens), and a
// later go install updates it.
func installLinux(c *config.Config, p config.Platform) error {
	if err := generate.ContentCode(".", &c.ContentCode); err != nil {
		logx.PrintlnWarn("warning:", err)
	}
	args := append([]string{"install"}, desktopBuildFlags(c, p)...)
	if err := exec.Major().SetEnv("GOOS", p.OS).SetEnv("GOARCH", p.Arch).Run("go", args...); err != nil {
		return err
	}
	target, err := exec.Output("go", "list", "-f", "{{.Target}}")
	if err != nil {
		return err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return fmt.Errorf("install: go install does not install an executable here")
	}
	data, err := linuxDataDir()
	if err != nil {
		return err
	}
	if err := installLinuxDesktop(c, data, target); err != nil {
		return err
	}
	icons := filepath.Join(data, "icons", "hicolor")
	// the caches of the desktop entries (for their types of files) and of
	// the icons, which are not needed: the icon cache is only updated if
	// there is one, which would hide the new icons
	cmds := [][]string{{"update-desktop-database", filepath.Join(data, "applications")}}
	if _, err := os.Stat(filepath.Join(icons, "icon-theme.cache")); err == nil {
		cmds = append(cmds, []string{"gtk-update-icon-cache", "-f", "-t", icons})
	}
	for _, cmd := range cmds {
		if _, err := osexec.LookPath(cmd[0]); err == nil {
			if err := exec.Run(cmd[0], cmd[1:]...); err != nil {
				logx.PrintlnWarn("warning:", err)
			}
		}
	}
	return nil
}

// linuxDataDir returns the data directory of the user on Linux:
// $XDG_DATA_HOME, or else ~/.local/share.
func linuxDataDir() (string, error) {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

// linuxAppID returns the ID of the app of the given config, by which its
// desktop entry and icons are named, and which its windows have as their
// Wayland app_id and X11 WM_CLASS: [config.Config.ID], or else the name.
func linuxAppID(c *config.Config) string {
	if c.ID != "" {
		return c.ID
	}
	return c.Name
}

// installLinuxDesktop writes the desktop entry and the icons of the app
// of the given config, which runs the given executable, in the given data
// directory (see [linuxDataDir]): applications/<ID>.desktop, and
// icons/hicolor/scalable/apps/<ID>.svg, with PNGs of [linuxIconSizes],
// from the icon.svg of the app, which is made if there is none, as for
// core pack.
func installLinuxDesktop(c *config.Config, data, exe string) error {
	id := linuxAppID(c)
	icons := filepath.Join(data, "icons", "hicolor")
	for _, sz := range linuxIconSizes {
		// this makes the icon.svg of Cogent Core if there is none, as for core pack
		ic, err := rendericon.Render(sz)
		if err != nil {
			return err
		}
		dir := filepath.Join(icons, fmt.Sprintf("%dx%d", sz, sz), "apps")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := imagex.Save(ic, filepath.Join(dir, id+".png")); err != nil {
			return err
		}
	}
	dir := filepath.Join(icons, "scalable", "apps")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := fsx.CopyFile(filepath.Join(dir, id+".svg"), "icon.svg", 0o644); err != nil {
		return err
	}
	// the desktop (as GNOME Shell) only looks for new icons once the time of
	// the directory of the icon theme changes, which adding files to its
	// existing directories of sizes does not do
	now := time.Now()
	if err := os.Chtimes(icons, now, now); err != nil {
		return err
	}

	about := c.About
	if about == "" {
		about = c.Name
	}
	dfd := &desktopFileData{
		Name:    c.Name,
		Doc:     about,
		Exec:    desktopExec(exe),
		Icon:    id,
		WMClass: id,
	}
	mts, err := openTypes(c.Opens)
	if err != nil {
		return err
	}
	dfd.MimeTypes = mimeTypeList(mts)
	var b strings.Builder
	if err := desktopFileTmpl.Execute(&b, dfd); err != nil {
		return err
	}
	apps := filepath.Join(data, "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(apps, id+".desktop"), []byte(b.String()), 0o644)
}

// desktopExec returns the given path of an executable for the Exec key of
// a desktop entry: quoted if it has characters that must be, with the
// characters that must be escaped in quotes escaped, and % doubled.
func desktopExec(exe string) string {
	exe = strings.ReplaceAll(exe, "%", "%%")
	if !strings.ContainsAny(exe, " \t\n\"'\\><~|&;$*?#()`") {
		return exe
	}
	r := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`)
	return `"` + r.Replace(exe) + `"`
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cogentcore.org/core/base/exec"
	"cogentcore.org/core/base/logx"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/cmd/generate"
	"cogentcore.org/core/cmd/rendericon"
)

// windowsIconSizes are the sizes of the images in the icon of an app that
// is installed on Windows, which picks the one that fits.
var windowsIconSizes = []int{16, 24, 32, 48, 64, 256}

// installWindows installs the app of the given config for the user on
// Windows: the executable with go install, with the flags of core build,
// which a later go install updates, and an icon, a Start menu shortcut,
// and the types of files that it opens (Opens) for it (see
// [installWindowsFiles] and [windowsRegistryValues]). None of it needs
// the rights of an administrator.
func installWindows(c *config.Config, p config.Platform) error {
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
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if local == "" || roaming == "" {
		return fmt.Errorf("install: LOCALAPPDATA and APPDATA must be set")
	}
	ico := filepath.Join(local, "Programs", c.Name, c.Name+".ico")
	if err := writeWindowsIcon(ico); err != nil {
		return err
	}
	lnk := filepath.Join(roaming, "Microsoft", "Windows", "Start Menu", "Programs", c.Name+".lnk")
	about := c.About
	if about == "" {
		about = c.Name
	}
	if err := windowsShortcut(lnk, target, about, ico, windowsAppID(c)); err != nil {
		return fmt.Errorf("install: making the Start menu shortcut: %w", err)
	}
	vals, err := windowsRegistryValues(c, target, ico)
	if err != nil {
		return err
	}
	return windowsSetRegistry(vals)
}

// windowsAppID returns the AppUserModelID of the app of the given config,
// which its shortcut and its windows have, so that the taskbar groups
// them, and which its notifications use: [config.Config.ID], or else
// one made from the name, as the app does when it has no ID.
func windowsAppID(c *config.Config) string {
	if c.ID != "" {
		return c.ID
	}
	name := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\\' {
			return -1
		}
		return r
	}, c.Name)
	return "CogentCore." + name
}

// writeWindowsIcon writes the icon (.ico) of the app, rendered from its
// icon.svg in [windowsIconSizes], which is made if there is none, as for
// core pack, to the given file, making its directory.
func writeWindowsIcon(file string) error {
	var pngs [][]byte
	for _, sz := range windowsIconSizes {
		ic, err := rendericon.Render(sz)
		if err != nil {
			return err
		}
		var b bytes.Buffer
		if err := png.Encode(&b, ic); err != nil {
			return err
		}
		pngs = append(pngs, b.Bytes())
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, icoFile(windowsIconSizes, pngs), 0o644)
}

// icoFile returns an .ico file of the given PNG images of the given
// sizes, which Windows reads since Vista.
func icoFile(sizes []int, pngs [][]byte) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	// the header: reserved, type 1 (icon), and the number of images
	b.Write(le.AppendUint16(nil, 0))
	b.Write(le.AppendUint16(nil, 1))
	b.Write(le.AppendUint16(nil, uint16(len(pngs))))
	off := 6 + 16*len(pngs)
	for i, p := range pngs {
		// the width and height are a byte each, with 0 for 256
		sz := byte(sizes[i] % 256)
		b.Write([]byte{sz, sz, 0, 0})
		b.Write(le.AppendUint16(nil, 1))  // planes
		b.Write(le.AppendUint16(nil, 32)) // bits per pixel
		b.Write(le.AppendUint32(nil, uint32(len(p))))
		b.Write(le.AppendUint32(nil, uint32(off)))
		off += len(p)
	}
	for _, p := range pngs {
		b.Write(p)
	}
	return b.Bytes()
}

// windowsRegistryValue is a string value of a key of the registry of the
// current user, with Name empty for the default value of the key.
type windowsRegistryValue struct {
	Key, Name, Value string
}

// windowsRegistryValues returns the values of the registry of the user
// for the types of files that the app of the given config opens
// (Opens), which runs the given executable, with the given icon: a
// ProgID for the app, which opens a file by running the executable with
// it, and which is in the OpenWithProgids of each extension of those
// types, so that Explorer offers the app for them in Open with, without
// making it their default app.
func windowsRegistryValues(c *config.Config, exe, ico string) ([]windowsRegistryValue, error) {
	mts, err := openTypes(c.Opens)
	if err != nil {
		return nil, err
	}
	if len(mts) == 0 {
		return nil, nil
	}
	pid := windowsAppID(c)
	pkey := `Software\Classes\` + pid
	vals := []windowsRegistryValue{
		{Key: pkey, Value: c.Name},
		{Key: pkey, Name: "AppUserModelID", Value: pid},
		{Key: pkey + `\DefaultIcon`, Value: ico},
		{Key: pkey + `\shell\open\command`, Value: `"` + exe + `" "%1"`},
	}
	var exts []string
	for _, mt := range mts {
		for _, ext := range mt.Exts {
			ext = strings.ToLower(ext)
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			if !slices.Contains(exts, ext) {
				exts = append(exts, ext)
			}
		}
	}
	for _, ext := range exts {
		vals = append(vals, windowsRegistryValue{Key: `Software\Classes\` + ext + `\OpenWithProgids`, Name: pid})
	}
	return vals, nil
}

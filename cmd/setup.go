// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"cogentcore.org/core/base/exec"
	"cogentcore.org/core/base/logx"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/cmd/mobile"
	"cogentcore.org/core/cmd/web"
)

// Setup installs platform-specific dependencies for the current platform,
// and the latest versions of the Go tools for developing with Cogent Core:
// goimports, goalimports, and goalls (which core update keeps updated).
// It only needs to be called once per system.
//
// With the video option, it also installs FFmpeg for the video package
// (cogentcore.org/core/video), which it needs on desktop platforms.
// With the js option, it installs the tools of the js platform (see
// [web.SetupJS]).
// With the androidsim option, it also installs the Android SDK and makes
// an Android virtual device for the emulator (see [mobile.SetupAndroidSim]).
// With the print option, it only prints the system packages that it
// installs for the current platform (see [SetupPackages]).
func Setup(c *config.Config) error { //types:add
	if c.Print {
		fmt.Println(strings.Join(SetupPackages(), " "))
		return nil
	}
	err := setupPlatform()
	if c.Video {
		if verr := setupFFmpeg(false); verr != nil {
			err = errors.Join(err, fmt.Errorf("FFmpeg: %w", verr))
		}
	}
	if c.JS {
		if jerr := web.SetupJS(); jerr != nil {
			err = errors.Join(err, fmt.Errorf("the js tools: %w", jerr))
		}
	}
	if c.AndroidSim {
		if aerr := mobile.SetupAndroidSim(); aerr != nil {
			err = errors.Join(err, fmt.Errorf("the Android emulator: %w", aerr))
		}
	}
	for _, t := range goDevTools() {
		logx.PrintlnWarn("installing " + t.name)
		if terr := installGoTool(t); terr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", t.name, terr))
		}
	}
	return err
}

// setupPlatform installs platform-specific dependencies for the current platform.
func setupPlatform() error {
	vc := exec.Verbose().SetBuffer(false)
	switch runtime.GOOS {
	case "darwin":
		p, err := exec.Output("xcode-select", "-p")
		if err != nil || p == "" {
			err := vc.Run("xcode-select", "--install")
			if err != nil {
				return err
			}
		} else {
			logx.PrintlnWarn("xcode tools already installed")
		}
		return nil
	case "freebsd":
		cmd, args := freeBSDPackages.cmd()
		return vc.Run(cmd, args...)
	case "linux":
		ld := findLinuxDistro()
		if ld == nil {
			return errors.New("unknown Linux distro; please file a bug report at https://github.com/cogentcore/core/issues")
		}
		if ld.tool == "apt" { // special case for apt
			err := vc.Run("sudo", "apt", "update")
			if err != nil {
				return err
			}
		}
		cmd, args := ld.cmd()
		return vc.Run(cmd, args...)
	case "windows":
		return setupWindows(vc)
	}
	return fmt.Errorf("platform %q not supported for core setup", runtime.GOOS)
}

// SetupPackages returns the system packages that setup installs for the
// current platform: on Linux, the packages for the package manager of its
// distribution, on FreeBSD, those for pkg, and nil on other platforms or an
// unknown distribution.
func SetupPackages() []string {
	if runtime.GOOS == "freebsd" {
		return freeBSDPackages.packages
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	if ld := findLinuxDistro(); ld != nil {
		return ld.packages
	}
	return nil
}

// findLinuxDistro returns the supported Linux distribution whose package
// manager is installed, or nil if there is none.
func findLinuxDistro() *linuxDistro {
	for _, ld := range linuxDistros {
		if _, err := exec.LookPath(ld.tool); err == nil {
			return ld
		}
	}
	return nil
}

// linuxDistro represents the data needed to install dependencies for a specific Linux
// distribution family with the same installation steps.
type linuxDistro struct {

	// name contains the user-friendly name(s) of the Linux distribution(s).
	name string

	// sudo is whether the package manager requires sudo.
	sudo bool

	// tool is the name of the package manager used for installation.
	tool string

	// command contains the subcommand(s) in the package manager used to install packages.
	command []string

	// packages are the packages that need to be installed.
	packages []string
}

// cmd returns the command and arguments to install the packages for the Linux distribution.
func (ld *linuxDistro) cmd() (cmd string, args []string) {
	if ld.sudo {
		cmd = "sudo"
		args = append(args, ld.tool)
	} else {
		cmd = ld.tool
	}
	args = append(args, ld.command...)
	args = append(args, ld.packages...)
	return
}

func (ld *linuxDistro) String() string {
	cmd, args := ld.cmd()
	return fmt.Sprintf("%-15s %s %s", ld.name+":", cmd, strings.Join(args, " "))
}

// freeBSDPackages has the packages of FreeBSD, whose compiler is in the
// base system. Vulkan needs mesa-dri, with its software driver lavapipe.
var freeBSDPackages = &linuxDistro{name: "FreeBSD", sudo: true, tool: "pkg", command: []string{"install"}, packages: []string{
	"pkgconf", "libX11", "libXcursor", "libXrandr", "libXinerama", "libXi", "libXxf86vm", "wayland", "libxkbcommon", "libepoll-shim", "mesa-libs", "mesa-dri", "vulkan-loader",
}}

// linuxDistros contains the supported Linux distributions,
// based on https://docs.fyne.io/started.
var linuxDistros = []*linuxDistro{
	{name: "Debian/Ubuntu", sudo: true, tool: "apt", command: []string{"install"}, packages: []string{
		"gcc", "g++", "libgl1-mesa-dev", "libegl1-mesa-dev", "mesa-vulkan-drivers", "xorg-dev", "libwayland-dev", "libxkbcommon-dev",
	}},
	{name: "Fedora", sudo: true, tool: "dnf", command: []string{"install"}, packages: []string{
		"gcc", "gcc-c++", "libX11-devel", "libXcursor-devel", "libXrandr-devel", "libXinerama-devel", "mesa-libGL-devel", "libXi-devel", "libXxf86vm-devel", "mesa-vulkan-drivers", "wayland-devel", "libxkbcommon-devel",
	}},
	{name: "Arch", sudo: true, tool: "pacman", command: []string{"-S"}, packages: []string{
		"xorg-server-devel", "libxcursor", "libxrandr", "libxinerama", "libxi", "vulkan-swrast", "wayland", "libxkbcommon",
	}},
	{name: "Solus", sudo: true, tool: "eopkg", command: []string{"it", "-c"}, packages: []string{
		"system.devel", "mesalib-devel", "libxrandr-devel", "libxcursor-devel", "libxi-devel", "libxinerama-devel", "vulkan", "wayland-devel", "libxkbcommon-devel",
	}},
	{name: "openSUSE", sudo: true, tool: "zypper", command: []string{"install"}, packages: []string{
		"gcc", "gcc-c++", "libXcursor-devel", "libXrandr-devel", "libxkbcommon", "Mesa-libGL-devel", "libXi-devel", "libXinerama-devel", "libXxf86vm-devel", "libvulkan1", "wayland-devel",
	}},
	{name: "Void", sudo: true, tool: "xbps-install", command: []string{"-S"}, packages: []string{
		"base-devel", "xorg-server-devel", "libXrandr-devel", "libXcursor-devel", "libXinerama-devel", "vulkan-loader", "wayland-devel", "libxkbcommon-devel",
	}},
	{name: "Alpine", sudo: true, tool: "apk", command: []string{"add"}, packages: []string{
		"gcc", "g++", "libxcursor-dev", "libxrandr-dev", "libxinerama-dev", "libxi-dev", "linux-headers", "mesa-dev", "vulkan-loader", "wayland-dev", "libxkbcommon-dev",
	}},
	{name: "NixOS", sudo: false, tool: "nix-shell", command: []string{"-p"}, packages: []string{
		"libGL", "pkg-config", "xorg.libX11.dev", "xorg.libXcursor", "xorg.libXi", "xorg.libXinerama", "xorg.libXrandr", "xorg.libXxf86vm", "mesa.drivers", "vulkan-loader", "wayland", "libxkbcommon",
	}},
}

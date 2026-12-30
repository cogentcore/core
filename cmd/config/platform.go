// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package config

import (
	"errors"
	"fmt"
	"strings"
)

// Note: the maps in this file are derived from https://github.com/golang/go/blob/master/src/go/build/syslist.go

// Platform is a platform with an operating system and an architecture
type Platform struct {
	OS   string
	Arch string
}

// String returns the platform as a string in the form "os/arch"
func (p Platform) String() string {
	return p.OS + "/" + p.Arch
}

// OSSupported determines whether the given operating system is supported by Cogent Core. If it is, it returns nil.
// If it isn't, it returns an error detailing the issue with the operating system (not found or not supported).
func OSSupported(os string) error {
	// The web platform of earlier versions is now two platforms.
	if os == "web" {
		return errors.New("the web platform has been replaced by js and wasm: use js (recommended; compiles to JavaScript with GoScript) or wasm (compiles to WebAssembly)")
	}
	supported, ok := supportedOS[os]
	if !ok {
		return fmt.Errorf("could not find operating system %s; please check that you spelled it correctly", os)
	}
	if !supported {
		return fmt.Errorf("operating system %s exists but is not supported by Cogent Core", os)
	}
	return nil
}

// ArchSupported determines whether the given architecture is supported by Cogent Core. If it is, it returns nil.
// If it isn't, it also returns an error detailing the issue with the architecture (not found or not supported).
func ArchSupported(arch string) error {
	supported, ok := supportedArch[arch]
	if !ok {
		return fmt.Errorf("could not find architecture %s; please check that you spelled it correctly", arch)
	}
	if !supported {
		return fmt.Errorf("architecture %s exists but is not supported by Cogent Core", arch)
	}
	return nil
}

// SetString sets the platform from the given string of format os[/arch]
func (p *Platform) SetString(platform string) error {
	before, after, found := strings.Cut(platform, "/")
	p.OS = before
	err := OSSupported(before)
	if err != nil {
		return fmt.Errorf("error parsing platform: %w", err)
	}
	if !found {
		p.Arch = "*"
		return nil
	}
	p.Arch = after
	err = ArchSupported(after)
	if err != nil {
		return fmt.Errorf("error parsing platform: %w", err)
	}
	return nil
}

// ArchsForOS returns contains all of the architectures supported for
// each operating system.
var ArchsForOS = map[string][]string{
	"darwin":  {"386", "amd64", "arm", "arm64"},
	"windows": {"386", "amd64", "arm", "arm64"},
	"linux":   {"386", "amd64", "arm", "arm64"},
	"freebsd": {"amd64", "arm64"},
	"android": {"386", "amd64", "arm", "arm64"},
	"ios":     {"arm64"},
	// the iOS simulator, on the Mac with the same architecture
	"iossimulator": {"arm64", "amd64"},
}

// supportedOS is a map containing all operating systems and whether they are supported by Cogent Core.
var supportedOS = map[string]bool{
	"aix":       false,
	"android":   true,
	"darwin":    true,
	"dragonfly": false,
	"freebsd":   true, // needs wgpu-native built for it (see docs/content/desktop.md)
	"hurd":      false,
	"illumos":   false,
	"ios":       true,
	// iossimulator is the iOS simulator (GOOS ios), on macOS
	"iossimulator": true,
	"js":           true,
	"wasm":         true,
	"linux":        true,
	"nacl":         false,
	"netbsd":       false,
	"openbsd":      false,
	"plan9":        false,
	"solaris":      false,
	"wasip1":       false,
	"windows":      true,
	"zos":          false,
}

// IsBSD returns whether the given operating system is one of the BSDs that
// the desktop driver has build tags for, of which only FreeBSD is supported
// and tested.
func IsBSD(os string) bool {
	return os == "freebsd" || os == "netbsd" || os == "openbsd"
}

// supportedArch is a map containing all computer architectures and whether they are supported by Cogent Core.
var supportedArch = map[string]bool{
	"386":         true,
	"amd64":       true,
	"amd64p32":    true,
	"arm":         true,
	"armbe":       true,
	"arm64":       true,
	"arm64be":     true,
	"loong64":     false,
	"mips":        false,
	"mipsle":      false,
	"mips64":      false,
	"mips64le":    false,
	"mips64p32":   false,
	"mips64p32le": false,
	"ppc":         false,
	"ppc64":       false,
	"ppc64le":     false,
	"riscv":       false,
	"riscv64":     false,
	"s390":        false,
	"s390x":       false,
	"sparc":       false,
	"sparc64":     false,
	"wasm":        true,
}

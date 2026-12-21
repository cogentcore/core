// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"cogentcore.org/core/cmd/config"
)

// Cross compiling desktop apps (#1107): the windowing (glfw) and GPU
// (wgpu_native) libraries need cgo, which Go turns off when cross compiling,
// and a C compiler for the target platform.

// crossCompiling returns whether building for the given desktop platform
// is cross compiling from the current one.
func crossCompiling(p config.Platform) bool {
	if p.OS != runtime.GOOS {
		return true
	}
	return p.Arch != "*" && p.Arch != runtime.GOARCH
}

// crossCompiler is a C compiler for cross compiling.
type crossCompiler struct {

	// CC and CXX are the values of the CC and CXX environment variables.
	CC, CXX string

	// Zig is whether it is zig cc, which needs some extra linker flags
	// (see [crossEnv]).
	Zig bool
}

// crossCompilerTriples are the target names of the cross compilers that
// [findCrossCompiler] looks for (MinGW-w64, llvm-mingw, Linux GCC), and of
// zig, for each platform.
var crossCompilerTriples = map[string]struct{ compilers, zig string }{
	"windows/amd64": {"x86_64-w64-mingw32-clang x86_64-w64-mingw32-gcc", "x86_64-windows-gnu"},
	"windows/arm64": {"aarch64-w64-mingw32-clang", "aarch64-windows-gnu"},
	"windows/386":   {"i686-w64-mingw32-clang i686-w64-mingw32-gcc", "x86-windows-gnu"},
	"linux/amd64":   {"x86_64-linux-gnu-gcc", "x86_64-linux-gnu"},
	"linux/arm64":   {"aarch64-linux-gnu-gcc", "aarch64-linux-gnu"},
	"linux/386":     {"i686-linux-gnu-gcc", "x86-linux-gnu"},
}

// findCrossCompiler returns a C compiler for cross compiling for the given
// platform, found with lookPath: a cross compiler for the target, or else zig.
func findCrossCompiler(p config.Platform, lookPath func(string) (string, error)) (*crossCompiler, error) {
	triples, ok := crossCompilerTriples[p.String()]
	if !ok {
		return nil, fmt.Errorf("cross compiling for %s is not supported: build it on %s, or set CC to a C compiler for it", p, p.OS)
	}
	// A clang or gcc made for the target (MinGW-w64, llvm-mingw, Linux GCC)
	for _, cc := range strings.Fields(triples.compilers) {
		if _, err := lookPath(cc); err != nil {
			continue
		}
		cxx := strings.TrimSuffix(cc, "gcc") + "g++"
		if strings.HasSuffix(cc, "clang") {
			cxx = cc + "++"
		}
		return &crossCompiler{CC: cc, CXX: cxx}, nil
	}
	// zig cc, which can compile for any of them
	if _, err := lookPath("zig"); err == nil {
		target := " -target " + triples.zig
		return &crossCompiler{CC: "zig cc" + target, CXX: "zig c++" + target, Zig: true}, nil
	}
	install := "zig (https://ziglang.org/download, or brew install zig)"
	if p.OS == "windows" {
		install += " or MinGW-w64 (" + strings.ReplaceAll(triples.compilers, " ", " or ") + ")"
	} else {
		install += " or a GCC cross compiler (" + triples.compilers + ")"
	}
	return nil, fmt.Errorf("cross compiling for %s needs a C compiler for it, as Cogent Core uses cgo for windowing and the GPU: install %s, or set CC to one", p, install)
}

// crossEnv returns the environment variables for cross compiling for the
// given desktop platform with cgo, using getenv and lookPath to get the
// environment variables and compilers that the user has.
// The CC environment variable, if set, is used as the C compiler, and else
// it looks for one with [findCrossCompiler]. The CGO_*FLAGS of go env
// are for the current platform, and it uses those of the environment
// instead (only), so that, for example, flags of the macOS linker do not
// get to a Windows linker. With zig, it adds the linker flags it needs.
// stubs is the directory of the stub libraries that zig needs to link for
// Windows (see [crossStubs]). hostOS is the current OS: on macOS, the
// C compiler of Xcode builds for the other architecture of macOS.
func crossEnv(p config.Platform, hostOS string, getenv func(string) string, lookPath func(string) (string, error), stubs string) (map[string]string, error) {
	env := map[string]string{"CGO_ENABLED": "1"}
	if p.OS == "darwin" && hostOS == "darwin" {
		return env, nil
	}
	for _, v := range []string{"CGO_CFLAGS", "CGO_CXXFLAGS", "CGO_LDFLAGS"} {
		env[v] = getenv(v)
		if env[v] == "" {
			env[v] = "-O2 -g" // the default of Go
		}
	}
	if getenv("CC") != "" {
		return env, nil
	}
	if p.OS == "darwin" || p.OS == "ios" {
		return nil, fmt.Errorf("building for %s needs the macOS SDK and Apple linker: build it on a Mac, or set CC to a C compiler for it", p)
	}
	cc, err := findCrossCompiler(p, lookPath)
	if err != nil {
		return nil, err
	}
	env["CC"], env["CXX"] = cc.CC, cc.CXX
	if !cc.Zig {
		return env, nil
	}
	ld := env["CGO_LDFLAGS"]
	switch {
	case p.OS == "windows":
		// MinGW in zig does not have libruntimeobject, which wgpu_native links
		// but does not need.
		ld += " " + quoteFlag("-L"+stubs)
		if p.Arch == "amd64" {
			// This wgpu_native is built with MinGW (others with MSVC), and needs
			// the unwinder of libgcc.
			ld += " -lunwind"
		}
	case p.OS == "linux":
		// wgpu_native needs the unwinder of libgcc, and the libraries of the
		// target (libX11 etc.) may need a newer glibc than zig links by default.
		ld += " -lunwind -Wl,--allow-shlib-undefined"
	}
	env["CGO_LDFLAGS"] = ld
	return env, nil
}

// quoteFlag returns the given cgo flag, quoted if it has a space.
func quoteFlag(flag string) string {
	if strings.ContainsAny(flag, " \t") {
		return `"` + flag + `"`
	}
	return flag
}

// crossStubs makes the directory of the stub libraries that zig needs to
// cross compile for Windows, in the Cogent Core directory of the user cache
// directory, and returns it: an empty libruntimeobject.a.
func crossStubs() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "cogentcore", "cross-stubs")
	err = os.MkdirAll(dir, 0o755)
	if err != nil {
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(dir, "libruntimeobject.a"), []byte("!<arch>\n"), 0o644)
}

// crossHint returns a hint for a failed cross compile for the given platform.
func crossHint(p config.Platform) string {
	if p.OS != "linux" {
		return ""
	}
	return "; cross compiling for Linux needs the development headers and libraries of the target (X11, Wayland, xkbcommon, GL); " +
		"pass their directories with CGO_CFLAGS=-I... and CGO_LDFLAGS=-L..., or build on Linux (see https://cogentcore.org/core/desktop#cross-compiling)"
}

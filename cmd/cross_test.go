// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"errors"
	"runtime"
	"testing"

	"cogentcore.org/core/cmd/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeEnv returns getenv and lookPath functions for the given environment
// variables and commands on the path.
func fakeEnv(vars map[string]string, path ...string) (func(string) string, func(string) (string, error)) {
	getenv := func(v string) string { return vars[v] }
	lookPath := func(cmd string) (string, error) {
		for _, p := range path {
			if p == cmd {
				return "/bin/" + cmd, nil
			}
		}
		return "", errors.New("not found")
	}
	return getenv, lookPath
}

func TestCrossCompiling(t *testing.T) {
	assert.False(t, crossCompiling(config.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}))
	assert.False(t, crossCompiling(config.Platform{OS: runtime.GOOS, Arch: "*"}))
	other := "windows"
	if runtime.GOOS == "windows" {
		other = "linux"
	}
	assert.True(t, crossCompiling(config.Platform{OS: other, Arch: runtime.GOARCH}))
	assert.True(t, crossCompiling(config.Platform{OS: runtime.GOOS, Arch: "riscv64"}))
}

func TestCrossEnvZigWindows(t *testing.T) {
	getenv, lookPath := fakeEnv(nil, "zig")
	env, err := crossEnv(config.Platform{OS: "windows", Arch: "amd64"}, "darwin", getenv, lookPath, "/stubs dir")
	require.NoError(t, err)
	assert.Equal(t, "1", env["CGO_ENABLED"])
	assert.Equal(t, "zig cc -target x86_64-windows-gnu", env["CC"])
	assert.Equal(t, "zig c++ -target x86_64-windows-gnu", env["CXX"])
	assert.Equal(t, `-O2 -g "-L/stubs dir" -lunwind`, env["CGO_LDFLAGS"])
	assert.Equal(t, "-O2 -g", env["CGO_CFLAGS"])

	env, err = crossEnv(config.Platform{OS: "windows", Arch: "arm64"}, "darwin", getenv, lookPath, "/stubs")
	require.NoError(t, err)
	assert.Equal(t, "zig cc -target aarch64-windows-gnu", env["CC"])
	assert.Equal(t, "-O2 -g -L/stubs", env["CGO_LDFLAGS"], "MSVC library: no unwinder")
}

func TestCrossEnvZigLinux(t *testing.T) {
	getenv, lookPath := fakeEnv(map[string]string{"CGO_CFLAGS": "-I/x/include", "CGO_LDFLAGS": "-L/x/lib"}, "zig")
	env, err := crossEnv(config.Platform{OS: "linux", Arch: "arm64"}, "darwin", getenv, lookPath, "")
	require.NoError(t, err)
	assert.Equal(t, "zig cc -target aarch64-linux-gnu", env["CC"])
	assert.Equal(t, "-I/x/include", env["CGO_CFLAGS"])
	assert.Equal(t, "-L/x/lib -lunwind -Wl,--allow-shlib-undefined", env["CGO_LDFLAGS"])
}

func TestCrossEnvCompilers(t *testing.T) {
	// A MinGW compiler for the target is used before zig.
	getenv, lookPath := fakeEnv(nil, "zig", "x86_64-w64-mingw32-gcc")
	env, err := crossEnv(config.Platform{OS: "windows", Arch: "amd64"}, "darwin", getenv, lookPath, "/stubs")
	require.NoError(t, err)
	assert.Equal(t, "x86_64-w64-mingw32-gcc", env["CC"])
	assert.Equal(t, "x86_64-w64-mingw32-g++", env["CXX"])
	assert.Equal(t, "-O2 -g", env["CGO_LDFLAGS"])

	getenv, lookPath = fakeEnv(nil, "aarch64-w64-mingw32-clang")
	env, err = crossEnv(config.Platform{OS: "windows", Arch: "arm64"}, "darwin", getenv, lookPath, "/stubs")
	require.NoError(t, err)
	assert.Equal(t, "aarch64-w64-mingw32-clang", env["CC"])
	assert.Equal(t, "aarch64-w64-mingw32-clang++", env["CXX"])

	// The CC of the environment is used as is.
	getenv, lookPath = fakeEnv(map[string]string{"CC": "my-cc"}, "zig")
	env, err = crossEnv(config.Platform{OS: "darwin", Arch: "arm64"}, "darwin", getenv, lookPath, "")
	require.NoError(t, err)
	assert.NotContains(t, env, "CC")
	assert.Equal(t, "1", env["CGO_ENABLED"])
}

func TestCrossEnvErrors(t *testing.T) {
	getenv, lookPath := fakeEnv(nil)
	_, err := crossEnv(config.Platform{OS: "windows", Arch: "amd64"}, "darwin", getenv, lookPath, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "install zig")
	assert.Contains(t, err.Error(), "x86_64-w64-mingw32-gcc")

	getenv, lookPath = fakeEnv(nil, "zig")
	_, err = crossEnv(config.Platform{OS: "darwin", Arch: "arm64"}, "linux", getenv, lookPath, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "macOS SDK")

	env, err := crossEnv(config.Platform{OS: "darwin", Arch: "amd64"}, "darwin", getenv, lookPath, "")
	require.NoError(t, err, "other architecture of macOS on macOS")
	assert.Equal(t, map[string]string{"CGO_ENABLED": "1"}, env)

	_, err = crossEnv(config.Platform{OS: "freebsd", Arch: "amd64"}, "darwin", getenv, lookPath, "")
	require.Error(t, err)
}

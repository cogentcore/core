// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package cmd provides utilities for managing
// apps and packages that use the Cogent Core framework.
package cmd

//go:generate core generate

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"runtime"
	"strings"

	"cogentcore.org/core/base/exec"
	"cogentcore.org/core/base/logx"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/cmd/generate"
	"cogentcore.org/core/cmd/mobile"
	"cogentcore.org/core/cmd/web"
)

// Build builds an executable for the package
// at the config path for the config platforms.
func Build(c *config.Config) error { //types:add
	if len(c.Build.Target) == 0 {
		return errors.New("build: expected at least 1 platform")
	}
	// the go build reports the errors of the app if this fails
	if err := generate.ContentCode(".", &c.ContentCode); err != nil {
		logx.PrintlnWarn("warning:", err)
	}
	for _, platform := range c.Build.Target {
		err := config.OSSupported(platform.OS)
		if err != nil {
			return err
		}
		if platform.Arch != "*" {
			err := config.ArchSupported(platform.Arch)
			if err != nil {
				return err
			}
		}
		if platform.OS == "android" || platform.OS == "ios" || platform.OS == "iossimulator" {
			return mobile.Build(c)
		}
		if platform.OS == "wasm" || platform.OS == "js" {
			err := os.MkdirAll(c.Build.Output, 0777)
			if err != nil {
				return err
			}
			return web.Build(c)
		}
		err = buildDesktop(c, platform)
		if err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	return nil
}

// buildDesktop builds an executable for the config package for the given desktop platform.
func buildDesktop(c *config.Config, platform config.Platform) error {
	xc := exec.Major()
	xc.Env["GOOS"] = platform.OS
	xc.Env["GOARCH"] = platform.Arch

	// Cross compiling needs cgo and a C compiler for the target (see crossEnv).
	cross := crossCompiling(platform)
	if cross {
		stubs := ""
		if platform.OS == "windows" {
			var err error
			stubs, err = crossStubs()
			if err != nil {
				return err
			}
		}
		env, err := crossEnv(platform, runtime.GOOS, os.Getenv, exec.LookPath, stubs)
		if err != nil {
			return err
		}
		maps.Copy(xc.Env, env)
	}

	args := append([]string{"build"}, desktopBuildFlags(c, platform)...)
	args = append(args, "-o", c.Executable(platform.OS))

	err := xc.Run("go", args...)
	if err != nil {
		hint := ""
		if cross {
			hint = crossHint(platform)
		}
		return fmt.Errorf("error building for platform %s/%s: %w%s", platform.OS, platform.Arch, err, hint)
	}

	return nil
}

// desktopBuildFlags returns the flags of go build (or go install) for the
// config package for the given desktop platform: its build tags and
// linker flags (see [config.LinkerFlags]).
func desktopBuildFlags(c *config.Config, platform config.Platform) []string {
	var args []string
	var tags []string
	if c.Build.Debug {
		tags = append(tags, "debug")
	}
	if config.IsBSD(platform.OS) {
		tags = append(tags, "x11") // glfw only links with one of x11 and wayland there
	}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	if c.Build.Trimpath {
		args = append(args, "-trimpath")
	}
	ldflags := ""
	if platform.OS == "windows" {
		// see https://stackoverflow.com/questions/23250505/how-do-i-create-an-executable-from-golang-that-doesnt-open-a-console-window-whe
		if c.Build.Windowsgui {
			ldflags += " -H=windowsgui"
		}
	}
	ldflags += " " + config.LinkerFlags(c)
	return append(args, "-ldflags", ldflags)
}

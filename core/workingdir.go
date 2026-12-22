// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"os"
	"path/filepath"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/system"
	"golang.org/x/term"
)

// SetWorkingDir sets the current working directory of the app to the
// given directory, or the directory of the given file, and saves it, so
// that it is restored when the app is started again (see
// [restoreWorkingDir]), and the [FilePicker] starts in it. Apps call it
// when a project or document level file is opened or saved under a new
// name (Save As), with the name of that file. Errors are logged. It does
// nothing on the web and offscreen platforms, where there is no working
// directory to keep (or tests must keep theirs).
func SetWorkingDir(path string) {
	if p := TheApp.Platform(); p == system.Web || p == system.Offscreen || path == "" {
		return
	}
	errors.Log(setWorkingDir(path, workingDirFile()))
}

// setWorkingDir changes to the given directory, or the directory of the
// given file, and saves it in the given file.
func setWorkingDir(path, file string) error {
	dir, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(dir+"\n"), 0666)
}

// workingDirFile returns the file in which the working directory of the
// app is saved.
func workingDirFile() string {
	return filepath.Join(TheApp.AppDataDir(), "working-directory")
}

// restoreWorkingDir restores the working directory saved by
// [SetWorkingDir] on desktop platforms, if the app was started from the
// Finder, the dock, or a desktop launcher, where the working directory is
// of no use (see [isLauncherDir]). If none is saved, or it no longer exists,
// it is the home directory. When started from a terminal, or by a command
// run in another directory, as from Cogent Code (which has no terminal for
// it), the working directory is kept.
func restoreWorkingDir() {
	switch TheApp.Platform() {
	case system.MacOS, system.Linux, system.Windows:
	default:
		return
	}
	if startedFromTerminal() {
		return
	}
	if wd, err := os.Getwd(); err == nil {
		exe, _ := os.Executable()
		home, _ := os.UserHomeDir()
		if !isLauncherDir(wd, exe, home) {
			return
		}
	}
	errors.Log(chdirSaved(workingDirFile()))
}

// isLauncherDir returns whether the given working directory is one that
// desktop launchers start apps in, given the executable of the app and the
// home directory: a root directory (macOS), the home directory (Linux), one
// within an app bundle, or on Windows, that of the system, or of the
// executable of an installed app (as in the shortcuts of core install),
// but not that of one built in the directory of its source, as by core run.
func isLauncherDir(wd, exe, home string) bool {
	wd = filepath.Clean(wd)
	if filepath.Dir(wd) == wd || sameDir(wd, home) {
		return true
	}
	if strings.Contains(filepath.ToSlash(wd)+"/", ".app/Contents/") {
		return true
	}
	if sameDir(wd, filepath.Dir(exe)) && strings.EqualFold(filepath.Base(wd), "bin") {
		return true
	}
	for _, env := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)"} { // (only set on Windows)
		if dir := os.Getenv(env); dir != "" && isWithin(wd, dir) {
			return true
		}
	}
	return false
}

// sameDir returns whether the given paths are of the same existing
// directory, even through different links.
func sameDir(a, b string) bool {
	as, err := os.Stat(a)
	if err != nil {
		return false
	}
	bs, err := os.Stat(b)
	return err == nil && os.SameFile(as, bs)
}

// isWithin returns whether the given path is the given directory or in it,
// ignoring case, for the paths of Windows.
func isWithin(path, dir string) bool {
	path, dir = strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(dir))
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// chdirSaved changes to the directory saved in the given file,
// or the home directory if there is none or it does not exist.
func chdirSaved(file string) error {
	if b, err := os.ReadFile(file); err == nil {
		dir := strings.TrimSpace(string(b))
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return os.Chdir(dir)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return os.Chdir(home)
}

// startedFromTerminal returns whether the app was started from a terminal,
// as its standard input is one (not /dev/null, as from the Finder).
func startedFromTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

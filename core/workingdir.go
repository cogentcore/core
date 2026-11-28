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
// [SetWorkingDir] on desktop platforms, if the app was not started from a
// terminal, as from the Finder, the dock, or a desktop launcher, where the
// working directory is the root, or within the app bundle, and of no use.
// If none is saved, or it no longer exists, it is the home directory.
// When started from a terminal, the working directory of the shell is kept.
func restoreWorkingDir() {
	switch TheApp.Platform() {
	case system.MacOS, system.Linux, system.Windows:
	default:
		return
	}
	if startedFromTerminal() {
		return
	}
	errors.Log(chdirSaved(workingDirFile()))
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

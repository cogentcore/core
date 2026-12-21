// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build windows

package exec

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

var getConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")

// HideConsole keeps the given command from opening a console window when
// this process has no console, as a GUI app (built with -H windowsgui)
// started from Explorer: otherwise, each console command, such as git, opens
// a window of its own while it runs. A process with a console, as one run
// from a terminal, shares it with its commands, which is unchanged. It only
// does something on Windows.
func HideConsole(cmd *exec.Cmd) {
	if hasConsole() {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

// hasConsole returns whether this process has a console window.
func hasConsole() bool {
	if getConsoleWindow.Find() != nil {
		return true // (no way to tell: as before)
	}
	h, _, _ := getConsoleWindow.Call()
	return h != 0
}

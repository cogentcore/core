// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !windows

package exec

import "os/exec"

// HideConsole keeps the given command from opening a console window when
// this process has no console, as a GUI app (built with -H windowsgui)
// started from Explorer: otherwise, each console command, such as git, opens
// a window of its own while it runs. A process with a console, as one run
// from a terminal, shares it with its commands, which is unchanged. It only
// does something on Windows.
func HideConsole(cmd *exec.Cmd) {}

// CloseOwnConsole closes the console window of this process if it is the
// only process in it: the one that Windows opens for a program that is not
// built with -H windowsgui, as with a plain go install, when it is started
// from the Start menu, the taskbar, or Explorer. GUI apps call this when
// they start. It returns whether it closed the console, and only does
// something on Windows.
func CloseOwnConsole() bool { return false }

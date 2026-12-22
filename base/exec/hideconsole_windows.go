// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build windows

package exec

import (
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	getConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	freeConsole           = kernel32.NewProc("FreeConsole")
)

// HideConsole keeps the given command from opening a console window when
// this process has no console, as a GUI app (built with -H windowsgui)
// started from Explorer: otherwise, each console command, such as git, opens
// a window of its own while it runs. A process with a console, as one run
// from a terminal, shares it with its commands, which is unchanged. Whether
// this process has a console is that at its start ([startConsole], see also
// [CloseOwnConsole]), not
// later, when a GUI app may be attached to the pseudo-console of a terminal
// in it for a while (see text/terminal/pty), which would otherwise leave a
// command started then, or as it detaches, with a console window. It only
// does something on Windows.
func HideConsole(cmd *exec.Cmd) {
	if startConsole.Load() {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

// startConsole is whether this process had a console when it started,
// that [CloseOwnConsole] has not closed.
var startConsole atomic.Bool

func init() { startConsole.Store(hasConsole()) }

// hasConsole returns whether this process has a console window.
func hasConsole() bool {
	if getConsoleWindow.Find() != nil {
		return true // (no way to tell: as before)
	}
	h, _, _ := getConsoleWindow.Call()
	return h != 0
}

// CloseOwnConsole closes the console window of this process if it is the
// only process in it: the one that Windows opens for a program that is not
// built with -H windowsgui, as with a plain go install, when it is started
// from the Start menu, the taskbar, or Explorer. The console of a terminal
// that this process is started from also has the shell in it, and is not
// closed. GUI apps call this when they start. The standard files of this
// process that are the console then discard their output, as those of a GUI
// app do. It returns whether it closed the console, and only does something
// on Windows.
func CloseOwnConsole() bool {
	if !startConsole.Load() || getConsoleProcessList.Find() != nil {
		return false
	}
	var pids [2]uint32
	n, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n != 1 {
		return false
	}
	// The files are changed in place, as others have pointers to them, such
	// as loggers, before the console is closed, after which its handles can
	// be those of other files.
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return false
	}
	ids := [3]uint32{windows.STD_INPUT_HANDLE, windows.STD_OUTPUT_HANDLE, windows.STD_ERROR_HANDLE}
	for i, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		var mode uint32
		if h, err := windows.GetStdHandle(ids[i]); err == nil && windows.GetConsoleMode(h, &mode) == nil {
			windows.SetStdHandle(ids[i], windows.Handle(null.Fd()))
		}
		if f != nil && windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil {
			consoleFiles = append(consoleFiles, *f)
			*f = *null
		}
	}
	startConsole.Store(false)
	r, _, _ := freeConsole.Call()
	return r != 0
}

// consoleFiles are the standard files of the console that [CloseOwnConsole]
// closed, which are kept so that they are not closed when they are garbage
// collected, as their handles can then be those of other files.
var consoleFiles []os.File

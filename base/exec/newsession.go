// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux || darwin

package exec

import (
	"os/exec"
	"syscall"
)

// newSession makes the given command run in a session of its own, without
// the terminal of this process, if any, which an interactive shell takes
// over, stopping this process.
func newSession(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build windows

package exec

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// TestCloseOwnConsole tests that [CloseOwnConsole] closes the console of a
// process that is alone in it, whose output is then discarded, and which
// can still run commands, and not one that it shares with this one.
func TestCloseOwnConsole(t *testing.T) {
	if file := os.Getenv("CORE_TEST_CONSOLE"); file != "" {
		had := hasConsole()
		stderr := os.Stderr // as a logger has it
		closed := CloseOwnConsole()
		runtime.GC()
		_, err := fmt.Fprintln(stderr, "output")
		_, err2 := fmt.Println("output")
		cmd := exec.Command("cmd", "/c", "echo hi")
		HideConsole(cmd)
		out, err3 := cmd.Output()
		os.WriteFile(file, fmt.Appendf(nil, "%v %v %v %v %v %v %q", had, closed, hasConsole(), err, err2, err3, out), 0o666)
		return
	}
	run := func(flags uint32) string {
		file := filepath.Join(t.TempDir(), "out")
		cmd := exec.Command(os.Args[0], "-test.run=^TestCloseOwnConsole$")
		cmd.Env = append(os.Environ(), "CORE_TEST_CONSOLE="+file)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
		require.NoError(t, cmd.Run())
		b, err := os.ReadFile(file)
		require.NoError(t, err)
		return string(b)
	}
	assert.Equal(t, `true true false <nil> <nil> <nil> "hi\r\n"`, run(windows.CREATE_NEW_CONSOLE))
	if hasConsole() {
		assert.Equal(t, `true false true <nil> <nil> <nil> "hi\r\n"`, run(0))
	}
}

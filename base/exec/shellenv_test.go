// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package exec

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLoadShellEnv tests that an app started from the desktop gets the
// variables that ~/.bashrc sets only in an interactive shell.
func TestLoadShellEnv(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || (runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		t.Skip("needs bash")
	}
	home := t.TempDir()
	write := func(name, text string) {
		require.NoError(t, os.WriteFile(filepath.Join(home, name), []byte(text), 0666))
	}
	write(".bash_profile", ". ~/.bashrc\n")
	write(".bashrc", `case $- in *i*) ;; *) return;; esac
echo hello from bashrc
export PATH="$PATH:/my/bin" SHELLENV_TEST="two
lines" PS1="prompt"
`)
	path := os.Getenv("PATH")
	t.Setenv("HOME", home)
	t.Setenv("SHELL", bash)
	t.Setenv("PATH", path)
	t.Setenv("SHELLENV_TEST", "old")
	t.Setenv("PS1", "old")

	// started from a terminal
	t.Setenv("TERM", "xterm")
	require.NoError(t, LoadShellEnv())
	assert.Equal(t, path, os.Getenv("PATH"))

	// started from the desktop
	require.NoError(t, os.Unsetenv("TERM"))
	require.NoError(t, LoadShellEnv())
	assert.Contains(t, filepath.SplitList(os.Getenv("PATH")), "/my/bin")
	assert.Equal(t, "two\nlines", os.Getenv("SHELLENV_TEST"))
	assert.Equal(t, "old", os.Getenv("PS1"))
	assert.Empty(t, os.Getenv("TERM"))

	// startup files that do not finish, or end the shell
	timeout := ShellEnvTimeout
	defer func() { ShellEnvTimeout = timeout }()
	ShellEnvTimeout = 300 * time.Millisecond
	os.Setenv("SHELLENV_TEST", "kept")
	write(".bashrc", "sleep 20\n")
	start := time.Now()
	assert.ErrorContains(t, LoadShellEnv(), "too long")
	assert.Less(t, time.Since(start), 5*time.Second)
	ShellEnvTimeout = timeout
	write(".bashrc", "exit 1\n")
	assert.Error(t, LoadShellEnv())
	assert.Equal(t, "kept", os.Getenv("SHELLENV_TEST"))
}

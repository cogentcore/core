// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package exec

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// ShellEnvTimeout is the longest time that [LoadShellEnv] waits for the
// startup files of the shell of the user.
var ShellEnvTimeout = 5 * time.Second

// LoadShellEnv sets the environment variables of this process to those of
// an interactive login shell of the user, such as the PATH that is set in
// ~/.bashrc or ~/.zshrc. An app started from the desktop (the dock, a
// launcher or a file manager), on Linux, macOS and the BSDs, does not get those, so it
// does not find the commands that the user has installed. It does nothing
// for a process started from a terminal (with TERM set), which has the
// environment of its shell, and on other platforms.
//
// It runs the shell, so it takes as long as opening a terminal. It must be
// called at the start of main, before anything uses the environment. If it
// returns an error, the environment is unchanged.
func LoadShellEnv() error {
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "netbsd", "openbsd":
	default:
		return nil
	}
	sh := os.Getenv("SHELL")
	if sh == "" || os.Getenv("TERM") != "" {
		return nil
	}
	env, err := shellEnv(sh)
	if err != nil {
		return err
	}
	for k, v := range env {
		if old, has := os.LookupEnv(k); IsShellVar(k) || (has && old == v) {
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	return nil
}

// shellEnv returns the environment of an interactive login shell, using the
// given shell. The standard ~/.bashrc of many systems does nothing in a shell
// that is not interactive.
func shellEnv(sh string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ShellEnvTimeout)
	defer cancel()
	// the marker comes after any output of the startup files
	cmd := exec.CommandContext(ctx, sh, "-lic", `printf "\001ENV\001"; env -0 2>/dev/null || env`)
	newSession(cmd)
	cmd.WaitDelay = time.Second // for programs that the startup files left running
	out, err := cmd.Output()
	_, after, ok := bytes.CutLast(out, []byte("\001ENV\001"))
	if ctx.Err() != nil {
		return nil, errors.New("getting the environment of the shell " + sh + ": its startup files took too long")
	}
	if !ok {
		return nil, errors.Join(errors.New("getting the environment of the shell "+sh+": no output"), err)
	}
	return ParseEnv(after), nil
}

// shellVars are the variables of a shell itself, its terminal and its
// session (see [IsShellVar]).
var shellVars = map[string]bool{
	"_": true, "SHLVL": true, "PWD": true, "OLDPWD": true, "PS1": true, "PS2": true,
	"PS4": true, "PROMPT_COMMAND": true, "TERM": true, "COLUMNS": true, "LINES": true,
	"SSH_CLIENT": true, "SSH_CONNECTION": true, "SSH_TTY": true,
}

// IsShellVar returns whether the environment variable of the given name is
// one of a shell itself, its terminal or its session, or a function of bash,
// which are not for the commands run elsewhere with the environment of the
// shell.
func IsShellVar(name string) bool {
	return shellVars[name] || strings.HasPrefix(name, "BASH_FUNC_")
}

// envName matches the name of an environment variable.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ParseEnv returns the variables of the given output of env, separated by
// NUL (env -0), or else by newlines (when values with newlines are lost).
func ParseEnv(out []byte) map[string]string {
	sep := []byte("\n")
	if bytes.IndexByte(out, 0) >= 0 {
		sep = []byte{0}
		if j := bytes.LastIndexByte(out, 0); j >= 0 {
			out = out[:j] // anything after the last one is not of env
		}
	}
	env := map[string]string{}
	for kv := range bytes.SplitSeq(out, sep) {
		k, v, ok := strings.Cut(string(kv), "=")
		if ok && envName.MatchString(k) {
			env[k] = v
		}
	}
	return env
}

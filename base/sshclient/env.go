// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sshclient

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"time"

	"cogentcore.org/core/base/exec"
)

// loginEnvCmd prints the environment of a command on the host, and then,
// after a marker, that of an interactive login shell of the user, after
// another marker, such that output of its startup files comes before it.
// The variables are separated by NUL (GNU env -0), or else by newlines.
const loginEnvCmd = `env -0 2>/dev/null || env; printf '\001END\001'; ` +
	`"$SHELL" -lic 'printf "\001ENV\001"; env -0 2>/dev/null || env' </dev/null`

// getLoginEnv gets the environment variables that an interactive login
// shell of the user on the host sets, as in its ~/.bashrc after the check
// that the shell is interactive, such as PATH (see [Config.LoginEnv]),
// which are then set for each command, as [Client.exports].
func (cl *Client) getLoginEnv() {
	ses, err := cl.NewSession(NonInteractive)
	if err != nil {
		return
	}
	defer ses.Close()
	timeout := cl.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	stop := time.AfterFunc(timeout, func() { ses.Close() }) // as for a .bashrc that waits
	defer stop.Stop()
	var buf bytes.Buffer
	ses.Stdout, ses.Stderr = &buf, nil
	ses.Run(loginEnvCmd) // the exit status is that of the shell
	plain, login, ok := bytes.Cut(buf.Bytes(), []byte("\001END\001"))
	if !ok {
		return
	}
	_, after, ok := bytes.CutLast(login, []byte("\001ENV\001"))
	if !ok {
		return
	}
	cl.exports = loginExports(exec.ParseEnv(plain), exec.ParseEnv(after))
}

// loginExports returns the shell code that sets the variables of the
// given login environment that differ from those of the given plain one,
// to start a command with, or "" if there are none.
func loginExports(plain, login map[string]string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(login)) {
		v := login[k]
		if exec.IsShellVar(k) || plain[k] == v {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("export")
		}
		b.WriteString(" ")
		b.WriteString(k)
		b.WriteString("='")
		b.WriteString(strings.ReplaceAll(v, "'", `'\''`))
		b.WriteString("'")
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String() + "; "
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux && !darwin

package exec

import "os/exec"

// newSession is not used on this platform (see [LoadShellEnv]).
func newSession(cmd *exec.Cmd) {}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js && !android && !ios && !windows

package icons

import "os/exec"

// hideConsole does nothing, as only Windows opens console windows.
func hideConsole(cmd *exec.Cmd) {}

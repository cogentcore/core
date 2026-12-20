// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !windows

package cmd

import "errors"

var errNotWindows = errors.New("can only install for windows on windows")

func windowsShortcut(lnk, exe, desc, ico, appID string) error {
	return errNotWindows
}

func windowsSetRegistry(vals []windowsRegistryValue) error {
	return errNotWindows
}

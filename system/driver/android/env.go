// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package android

import "os"

// setHomeEnv sets $HOME to the files directory of the app (FILESDIR) and
// $XDG_CACHE_HOME to its cache directory (TMPDIR), if they are not set,
// as they are not on Android, so that [os.UserHomeDir] and
// [os.UserCacheDir] work. Without a cache directory, the text shaper did
// not load the system fonts, so text in scripts other than Latin, Greek,
// and Cyrillic, and emojis, were blank.
func setHomeEnv() {
	if os.Getenv("HOME") == "" {
		if dir := os.Getenv("FILESDIR"); dir != "" {
			os.Setenv("HOME", dir)
		}
	}
	if os.Getenv("XDG_CACHE_HOME") == "" {
		if dir := os.Getenv("TMPDIR"); dir != "" {
			os.Setenv("XDG_CACHE_HOME", dir)
		}
	}
}

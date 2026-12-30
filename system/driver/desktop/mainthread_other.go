// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !darwin && !windows && !linux && !freebsd && !netbsd && !openbsd

package desktop

// onMainThread returns true, as the main thread is not known on these
// platforms (see the versions for macOS, Linux, the BSDs, and Windows).
func onMainThread() bool {
	return true
}

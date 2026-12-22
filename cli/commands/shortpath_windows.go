// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package commands

import "syscall"

// shortPath returns the short (8.3) form of the given path of a file, which
// has no spaces, or the path itself if there is none.
func shortPath(file string) string {
	p, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return file
	}
	buf := make([]uint16, syscall.MAX_PATH)
	n, err := syscall.GetShortPathName(p, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return file
	}
	return syscall.UTF16ToString(buf[:n])
}

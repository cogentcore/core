// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin && cgo && !ios

package fileinfo

import "cogentcore.org/core/base/fileinfo/internal/mactrash"

// trash moves the file or directory at the given path to the trash, with
// NSFileManager, which is faster than asking the Finder to, and does not
// make .DS_Store files (#1499).
func trash(path string) error {
	return mactrash.Trash(path)
}

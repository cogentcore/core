// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !darwin || !cgo || ios

package fileinfo

import (
	"errors"
	"os"

	"github.com/Bios-Marcel/wastebasket/v2"
)

// trash moves the file or directory at the given path to the trash /
// recycling bin, or deletes it on platforms that do not have one
// (mobile and web).
func trash(path string) error {
	err := wastebasket.Trash(path)
	if errors.Is(err, wastebasket.ErrPlatformNotSupported) {
		return os.RemoveAll(path)
	}
	return err
}

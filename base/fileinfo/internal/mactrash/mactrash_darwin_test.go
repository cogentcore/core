// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin && cgo && !ios

package mactrash

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTrashMissing tests that moving a file that does not exist to the
// trash with NSFileManager returns its error (without putting test files
// in the trash of the user).
func TestTrashMissing(t *testing.T) {
	err := Trash(filepath.Join(t.TempDir(), "missing.txt"))
	assert.ErrorContains(t, err, "missing.txt")
}

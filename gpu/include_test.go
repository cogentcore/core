// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
)

// TestIncludeFS tests that all of the #include statements of a file are
// replaced by the files that they include, also those after the lines of
// an earlier one, and that a file is only included once.
func TestIncludeFS(t *testing.T) {
	fsys := fstest.MapFS{
		"a.wgsl": {Data: []byte("a1\na2\na3\na4")},
		"b.wgsl": {Data: []byte("b1\n#include \"a.wgsl\"")},
	}
	code := "x1\n#include \"a.wgsl\"\nx2\n#include \"b.wgsl\"\nx3"
	assert.Equal(t, "x1\n// #include \"a.wgsl\"\na1\na2\na3\na4\nx2\n// #include \"b.wgsl\"\nb1\n// #include \"a.wgsl\"\nx3", IncludeFS(fsys, "", code))
}

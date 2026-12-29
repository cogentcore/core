// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTestPackageDirs(t *testing.T) {
	// a package, a pattern, and one that is in both
	pkgs, err := testPackageDirs([]string{"./config", "./...", "../base/num"})
	assert.NoError(t, err)
	got := map[string]bool{}
	for _, p := range pkgs {
		assert.NotContains(t, got, p.importPath)
		got[p.importPath] = p.pattern
	}
	assert.Equal(t, false, got["cogentcore.org/core/cmd/config"])
	assert.Equal(t, true, got["cogentcore.org/core/cmd"])
	assert.Contains(t, got, "cogentcore.org/core/base/num")

	// a package without tests exists, so it is not an error
	pkgs, err = testPackageDirs([]string{"../examples/basic"})
	assert.NoError(t, err)
	assert.Empty(t, pkgs)

	// all of the paths that match nothing are reported, even with others that do;
	// base/num without ./ is looked for in the standard library
	_, err = testPackageDirs([]string{"../base/num", "base/num", "./nosuch", "./nosuch/...", "../docs/content/..."})
	if assert.Error(t, err) {
		for _, pat := range []string{`"base/num"`, `"./nosuch"`, `"./nosuch/..."`, `"../docs/content/..."`} {
			assert.Contains(t, err.Error(), "no package matches "+pat)
		}
		assert.NotContains(t, err.Error(), `"../base/num"`)
	}
}

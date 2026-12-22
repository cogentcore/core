// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows/registry"
)

// TestRegistryAddPath tests adding to a Path in the registry, in a key of
// its own, not that of the user.
func TestRegistryAddPath(t *testing.T) {
	const key = `Software\CogentCoreTestAddPath`
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.ALL_ACCESS)
	require.NoError(t, err)
	t.Cleanup(func() {
		k.Close()
		registry.DeleteKey(registry.CURRENT_USER, key)
	})
	add := func(dir string, want bool) {
		t.Helper()
		changed, err := registryAddPath(registry.CURRENT_USER, key, dir)
		require.NoError(t, err)
		assert.Equal(t, want, changed)
	}
	add(`C:\a`, true)
	add(`C:\a`, false)
	add(`%USERPROFILE%\b`, true)
	s, typ, err := k.GetStringValue("Path")
	require.NoError(t, err)
	assert.Equal(t, `C:\a;%USERPROFILE%\b`, s)
	assert.Equal(t, uint32(registry.EXPAND_SZ), typ)

	require.NoError(t, k.SetStringValue("Path", `C:\c`))
	add(`C:\a`, true)
	s, typ, err = k.GetStringValue("Path")
	require.NoError(t, err)
	assert.Equal(t, `C:\c;C:\a`, s)
	assert.Equal(t, uint32(registry.SZ), typ, "the type is kept")
}

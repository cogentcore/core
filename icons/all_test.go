// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package icons

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"cogentcore.org/core/base/fetch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// resetAll forgets the icons of All, and sets a temporary cache
// directory and the given fetch.URL for the test.
func resetAll(t *testing.T, get func(string) ([]byte, error)) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	old := fetch.URL
	fetch.URL = get
	all, allNames = nil, nil
	t.Cleanup(func() {
		fetch.URL = old
		all, allNames = nil, nil
	})
}

// TestAll tests getting all of the icons, from fetch.URL and then from the
// cache file, with their names, and an old cache file when they cannot
// be fetched.
func TestAll(t *testing.T) {
	n := 0
	resetAll(t, func(url string) ([]byte, error) {
		n++
		assert.Equal(t, AllURL, url)
		return json.Marshal(map[string]Icon{"Abc": Abc, "Add": "<svg>add</svg>"})
	})
	m, err := All()
	require.NoError(t, err)
	assert.Equal(t, Abc, m["Abc"])
	assert.Equal(t, Icon("<svg>add</svg>"), m["Add"])
	assert.Equal(t, "Abc", Name(Abc))
	assert.Equal(t, "", Name(Blank))
	_, err = All()
	require.NoError(t, err)
	assert.Equal(t, 1, n, "fetched once")

	// Another run of the app gets them from the cache file.
	cache := allFile().CacheFile()
	require.FileExists(t, cache)
	all, allNames = nil, nil
	m, err = All()
	require.NoError(t, err)
	assert.Len(t, m, 2)
	assert.Equal(t, 1, n, "from the cache file")

	// An old cache file is fetched again, but used if that fails.
	old := time.Now().Add(-2 * allFile().MaxAge)
	require.NoError(t, os.Chtimes(cache, old, old))
	fetch.URL = func(string) ([]byte, error) { return nil, errors.New("offline") }
	all, allNames = nil, nil
	m, err = All()
	require.NoError(t, err)
	assert.Len(t, m, 2)
}

// TestAllNoFetch tests that All fails without fetch.URL or a cache file.
func TestAllNoFetch(t *testing.T) {
	resetAll(t, nil)
	_, err := All()
	assert.Error(t, err)
}

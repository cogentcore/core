// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fetch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestFile tests getting a file from its URL, then from the
// copy of it, and from an old copy when it cannot be fetched.
func TestFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	old := URL
	defer func() { URL = old }()

	f := &File{URL: "https://example.com/data.json", Cache: "My App/data.json", MaxAge: time.Hour}
	URL = nil
	_, err := f.Get()
	assert.ErrorContains(t, err, "httpfetch")
	b, current := f.Cached()
	assert.Nil(t, b)
	assert.False(t, current)

	n := 0
	URL = func(url string) ([]byte, error) {
		n++
		assert.Equal(t, f.URL, url)
		return []byte("data"), nil
	}
	for range 2 {
		b, err = f.Get()
		assert.NoError(t, err)
		assert.Equal(t, "data", string(b))
	}
	assert.Equal(t, 1, n, "from the copy")
	files, err := os.ReadDir(filepath.Dir(f.CacheFile()))
	assert.NoError(t, err)
	assert.Len(t, files, 1, "no temporary files")

	ago := time.Now().Add(-2 * f.MaxAge)
	assert.NoError(t, os.Chtimes(f.CacheFile(), ago, ago))
	b, current = f.Cached()
	assert.Equal(t, "data", string(b))
	assert.False(t, current)
	URL = func(string) ([]byte, error) { return nil, errors.New("offline") }
	b, err = f.Get()
	assert.NoError(t, err)
	assert.Equal(t, "data", string(b))
	_, err = f.Fetch()
	assert.Error(t, err)
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package icons

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFetchJS tests the fetch of the browser (or Node), with a data URL,
// and a URL that cannot be fetched.
func TestFetchJS(t *testing.T) {
	b, err := Fetch("data:application/json,%7B%22Abc%22%3A%22%3Csvg%3E%22%7D")
	assert.NoError(t, err)
	assert.Equal(t, `{"Abc":"<svg>"}`, string(b))
	_, err = Fetch("http://127.0.0.1:1/icons.json")
	assert.ErrorContains(t, err, "icons: fetching")
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package fetch

import (
	"syscall/js"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFetchJS tests the fetch of the browser (or Node), with a data URL,
// and a URL that cannot be fetched.
func TestFetchJS(t *testing.T) {
	b, err := URL("data:application/json,%7B%22Abc%22%3A%22%3Csvg%3E%22%7D")
	assert.NoError(t, err)
	assert.Equal(t, `{"Abc":"<svg>"}`, string(b))
	_, err = URL("http://127.0.0.1:1/icons.json")
	assert.ErrorContains(t, err, "fetch: ")

	// a missing file: the fetch succeeds, with an error status
	old := js.Global().Get("fetch")
	defer js.Global().Set("fetch", old)
	missing := js.FuncOf(func(this js.Value, args []js.Value) any {
		return js.Global().Get("Promise").Call("resolve", map[string]any{"ok": false, "status": 404, "statusText": "Not Found"})
	})
	defer missing.Release()
	js.Global().Set("fetch", missing)
	_, err = URL("https://example.com/icons.json")
	assert.ErrorContains(t, err, "404 Not Found")
}

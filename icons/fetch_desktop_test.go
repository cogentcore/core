// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js && !android && !ios

package icons

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFetchCommand tests getting a file with curl (or wget), and a file
// that is not found.
func TestFetchCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/icons.json" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"Abc":"<svg>"}`))
	}))
	defer srv.Close()
	b, err := fetchCommand(srv.URL + "/icons.json")
	assert.NoError(t, err)
	assert.Equal(t, `{"Abc":"<svg>"}`, string(b))
	_, err = fetchCommand(srv.URL + "/none.json")
	assert.ErrorContains(t, err, "icons: fetching")

	// wget, if it is installed
	save := fetchCommands
	defer func() { fetchCommands = save }()
	fetchCommands = save[1:]
	b, err = fetchCommand(srv.URL + "/icons.json")
	if err == nil {
		assert.Equal(t, `{"Abc":"<svg>"}`, string(b))
	}
	fetchCommands = nil
	_, err = fetchCommand(srv.URL + "/icons.json")
	assert.ErrorContains(t, err, "neither curl nor wget")
}

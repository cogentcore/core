// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package iconsfetch sets [icons.Fetch] to get all of the standard icons
// ([icons.All]) with the HTTP client of Go, for the icon chooser, on
// mobile platforms, which otherwise do not get them, as the HTTP client
// adds several megabytes to apps. Import it in an app whose users choose
// icons on mobile:
//
//	import _ "cogentcore.org/core/icons/iconsfetch"
//
// It is not needed on web, where the browser fetches them, nor on desktop,
// where curl does.
package iconsfetch

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"cogentcore.org/core/icons"
)

func init() {
	icons.Fetch = Fetch
}

// Fetch returns the content at the given URL with the HTTP client of Go.
func Fetch(url string) ([]byte, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("icons: fetching %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("icons: fetching %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package httpfetch sets [fetch.URL] to get files with the HTTP client of
// Go on mobile platforms, which otherwise do not get them, as the HTTP
// client adds several megabytes to apps. Import it in an app that needs files
// from the web on mobile, such as translations, or all of the standard icons
// for its users to choose from:
//
//	import _ "cogentcore.org/core/base/fetch/httpfetch"
//
// It is not needed on web, where the browser fetches them, nor on desktop,
// where curl does.
package httpfetch

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"cogentcore.org/core/base/fetch"
)

func init() {
	fetch.URL = URL
}

// URL returns the content at the given URL with the HTTP client of Go.
func URL(url string) ([]byte, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch: %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

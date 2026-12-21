// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package icons

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AllURL is the URL of the JSON file of all of the standard icons, an
// object of their names (as in the names of their variables, such as
// AccountCircleFill) and their SVG data, which [All] gets. Apps only
// include the icons that they use, so all of them are only available
// this way, as for choosing icons.
var AllURL = "https://cogentcore.org/core/icons.json"

// Fetch returns the content at the given URL, which [All] uses to get
// [AllURL], without an HTTP client in apps, which adds several megabytes:
// on web, with the fetch of the browser, and on desktop, with curl (or
// wget). On mobile, it is nil unless the app imports
// cogentcore.org/core/icons/iconsfetch, so [All] only has the icons of
// its cache file.
var Fetch func(url string) ([]byte, error)

// allMaxAge is how long the cache file of [All] is used before it is
// fetched again.
const allMaxAge = 30 * 24 * time.Hour

var (
	// all are the icons of [All], once they have been gotten.
	all map[string]Icon

	// allNames are the names of the icons of all.
	allNames map[Icon]string

	allMu sync.Mutex
)

// All returns all of the standard icons, by name (see [AllURL]). It gets
// them the first time from the cache file in the cache directory of the
// user (on platforms that have one), or else (or once the file is a month
// old) with [Fetch] from [AllURL], saving them to the cache file. It is
// meant to be called in a goroutine, as fetching them takes time. If they
// cannot be fetched, the icons of an old cache file are returned.
func All() (map[string]Icon, error) {
	allMu.Lock()
	defer allMu.Unlock()
	if all != nil {
		return all, nil
	}
	cache := allCacheFile()
	b, cerr := os.ReadFile(cache)
	if cerr != nil || allStale(cache) {
		fb, err := fetchAll()
		switch {
		case err == nil:
			b = fb
			if cache != "" {
				os.MkdirAll(filepath.Dir(cache), 0o755)
				os.WriteFile(cache, b, 0o644)
			}
		case cerr != nil: // no old cache file either
			return nil, err
		}
	}
	var m map[string]Icon
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	all = m
	allNames = make(map[Icon]string, len(m))
	for name, ic := range m {
		allNames[ic] = name
	}
	return all, nil
}

// Loaded returns all of the standard icons, by name, if [All] has gotten
// them, or else nil, without getting them.
func Loaded() map[string]Icon {
	allMu.Lock()
	defer allMu.Unlock()
	return all
}

// Name returns the name of the given icon (as in the name of its
// variable, such as AccountCircleFill), if it is one of the icons of
// [All], once they have been gotten, or "".
func Name(ic Icon) string {
	allMu.Lock()
	defer allMu.Unlock()
	return allNames[ic]
}

// fetchAll fetches the icons of [AllURL] with [Fetch].
func fetchAll() ([]byte, error) {
	if Fetch == nil {
		return nil, errors.New("icons: all of the icons cannot be fetched on this platform, as icons.Fetch is nil")
	}
	return Fetch(AllURL)
}

// allCacheFile returns the cache file of [All], or "" if there is no
// cache directory.
func allCacheFile() string {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "Cogent Core", "icons.json")
}

// allStale returns whether the given cache file is old enough to be
// fetched again.
func allStale(file string) bool {
	fi, err := os.Stat(file)
	return err != nil || time.Since(fi.ModTime()) > allMaxAge
}

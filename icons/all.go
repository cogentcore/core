// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package icons

import (
	"encoding/json"
	"sync"
	"time"

	"cogentcore.org/core/base/fetch"
)

// AllURL is the URL of the JSON file of all of the standard icons, an
// object of their names (as in the names of their variables, such as
// AccountCircleFill) and their SVG data, which [All] gets. Apps only
// include the icons that they use, so all of them are only available
// this way, as for choosing icons.
var AllURL = "https://cogentcore.org/core/icons.json"

// allFile returns the file of [AllURL].
func allFile() *fetch.File {
	return &fetch.File{URL: AllURL, Cache: "Cogent Core/icons.json", MaxAge: 30 * 24 * time.Hour}
}

var (
	// all are the icons of [All], once they have been gotten.
	all map[string]Icon

	// allNames are the names of the icons of all.
	allNames map[Icon]string

	allMu sync.Mutex
)

// All returns all of the standard icons, by name (see [AllURL]). It gets
// them the first time from the copy in the cache directory of the user, or
// else, or once that is a month old, from [AllURL] (see [fetch.File]; on
// mobile, the app must import cogentcore.org/core/base/fetch/httpfetch for
// this). It is meant to be called in a goroutine, as fetching them takes time.
func All() (map[string]Icon, error) {
	allMu.Lock()
	defer allMu.Unlock()
	if all != nil {
		return all, nil
	}
	b, err := allFile().Get()
	if err != nil {
		return nil, err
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

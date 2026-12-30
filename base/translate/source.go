// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package translate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fetch"
)

// OnLoad is called in a goroutine when translations to the current language
// have been downloaded (see [AddURL]), so that the text can be displayed
// again. The core package sets it to update all of the windows.
var OnLoad func()

// source is where catalogs are from.
type source struct {

	// catalogs are the catalogs that there are now, by language.
	catalogs map[string]*Catalog

	// url is the URL of the directory of the catalogs that are downloaded,
	// and languages are the languages that it has catalogs for.
	url       string
	languages []string

	// loading are the languages whose catalogs
	// have been or are being downloaded.
	loading map[string]bool
}

// AddURL adds the catalogs for the given languages in the directory at the
// given URL, each named by its language, as de.json. The app does not include
// them: that of the current language is downloaded when it is needed, and
// again once it is a week old, with a copy in the cache directory of the user
// (see [fetch.File]). On mobile, this needs an app that imports
// cogentcore.org/core/base/fetch/httpfetch. If the translations cannot be
// downloaded, the text is not translated. The directory must also have
// a catalog of the [SourceLanguage], for the [TestLanguage].
//
// The core translate command makes a package that calls this.
func AddURL(url string, languages ...string) {
	mu.Lock()
	defer mu.Unlock()
	sources = append(sources, &source{
		catalogs:  map[string]*Catalog{},
		url:       strings.TrimSuffix(url, "/"),
		languages: append([]string{SourceLanguage}, languages...),
		loading:   map[string]bool{},
	})
	loadSources()
	updateTable()
}

// loadSources gets the catalogs of the current language that are downloaded
// and that there are not yet, with the lock held: from the copies of them now,
// if there are any, and otherwise, or if those are old, in the background.
func loadSources() {
	t := current.Load()
	if t == nil {
		return
	}
	l := t.catalogLanguage()
	for _, src := range sources {
		if !src.has(l) || src.loading[l] {
			continue
		}
		src.loading[l] = true
		f := src.file(l)
		b, isCurrent := f.Cached()
		if b != nil {
			if err := src.read(l, b); err != nil {
				errors.Log(err)
				isCurrent = false
			}
		}
		if !isCurrent {
			go src.download(l, f, b)
		}
	}
}

// has returns whether the catalog of the
// given language is downloaded from the source.
func (src *source) has(language string) bool {
	for _, l := range src.languages {
		if l == language {
			return true
		}
	}
	return false
}

// file returns the file of the catalog of the given language.
func (src *source) file(language string) *fetch.File {
	url := src.url + "/" + language + ".json"
	_, path, _ := strings.Cut(url, "://")
	return &fetch.File{
		URL:    url,
		Cache:  "Cogent Core/translations/" + strings.NewReplacer(":", "-", "..", "-").Replace(path),
		MaxAge: 7 * 24 * time.Hour,
	}
}

// read sets the catalog of the given language
// from the given JSON, with the lock held.
func (src *source) read(language string, b []byte) error {
	c := &Catalog{}
	if err := json.Unmarshal(b, c); err != nil {
		return fmt.Errorf("translate: %s: %w", src.file(language).URL, err)
	}
	src.catalogs[language] = c
	return nil
}

// download downloads the catalog of the given language from the given file,
// for which there was the given old copy, if any.
func (src *source) download(language string, f *fetch.File, old []byte) {
	b, err := f.Fetch()
	if err != nil && old != nil {
		return // offline, for example, which is fine with the copy
	}
	mu.Lock()
	changed := false
	if err == nil && !bytes.Equal(b, old) {
		err = src.read(language, b)
		changed = err == nil
	}
	if err != nil {
		delete(src.loading, language) // tried again when the language is set again
	}
	isCurrent := false
	if t := current.Load(); changed && t != nil && t.catalogLanguage() == language {
		updateTable()
		isCurrent = true
	}
	mu.Unlock()
	errors.Log(err)
	if isCurrent && OnLoad != nil {
		OnLoad()
	}
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package translate

import (
	"errors"
	"testing"
	"time"

	"cogentcore.org/core/base/fetch"
	"github.com/stretchr/testify/assert"
)

// TestAddURL tests downloading translations, using the copies of them,
// also when there are newer ones or when they cannot be downloaded.
func TestAddURL(t *testing.T) {
	setCatalogs(t, nil)
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	oldURL, oldLoad := fetch.URL, OnLoad
	t.Cleanup(func() { fetch.URL, OnLoad = oldURL, oldLoad })
	loaded := make(chan bool, 10)
	OnLoad = func() { loaded <- true }
	fetched := make(chan string, 10)
	content := `{"Messages": [{"Source": "Save", "Text": "Speichern"}]}`
	fetch.URL = func(url string) ([]byte, error) {
		fetched <- url
		return []byte(content), nil
	}
	wait := func(c chan bool) {
		select {
		case <-c:
		case <-time.After(10 * time.Second):
			t.Fatal("not loaded")
		}
	}
	const url = "https://example.com/app/translations"

	AddURL(url+"/", "de", "fr")
	assert.Equal(t, []string{"de", "fr"}, Languages())
	SetLanguage("en-US")
	SetLanguage("it")
	assert.Empty(t, fetched, "not needed")
	SetLanguage("de-DE")
	wait(loaded)
	assert.Equal(t, url+"/de.json", <-fetched)
	assert.Equal(t, "Speichern", Text("Save"))
	SetLanguage("en")
	SetLanguage("de")
	assert.Equal(t, "Speichern", Text("Save"))
	assert.Empty(t, fetched, "it is there")

	// another run of the app uses the copy right away, and an app has
	// priority over the packages that it imports, in the order added
	restart := func() {
		mu.Lock()
		sources = nil
		mu.Unlock()
		SetLanguage("en")
		AddURL(url, "de", "fr")
	}
	restart()
	AddCatalog("de", &Catalog{Messages: []*Message{{Source: "Open", Text: "Öffnen"}}})
	SetLanguage("de")
	assert.Equal(t, "Speichern", Text("Save"))
	assert.Equal(t, "Öffnen", Text("Open"))
	assert.Empty(t, fetched)

	// it is tried again when it could not be downloaded
	fetch.URL = func(url string) ([]byte, error) {
		fetched <- url
		return nil, errors.New("offline")
	}
	SetLanguage("fr")
	assert.Equal(t, url+"/fr.json", <-fetched)
	assert.Equal(t, "Save", Text("Save"))
	assert.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return !sources[0].loading["fr"]
	}, 10*time.Second, time.Millisecond)
	fetch.URL = func(string) ([]byte, error) {
		return []byte(`{"Messages": [{"Source": "Save", "Text": "Enregistrer"}]}`), nil
	}
	SetLanguage("fr")
	wait(loaded)
	assert.Equal(t, "Enregistrer", Text("Save"))
}

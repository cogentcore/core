// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fetch gets files from the web that apps do not include, such as
// all of the standard icons, and translations, and keeps a copy of
// them in the cache directory of the user (see [File]). It does not add
// an HTTP client to apps, which is several megabytes (see [URL]).
package fetch

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// URL returns the content at the given URL. On web, it uses the fetch of the
// browser, and on desktop, curl (or wget). On mobile, it is nil unless the
// app imports cogentcore.org/core/base/fetch/httpfetch, which uses the HTTP
// client of Go. It takes time, so call it in a goroutine.
var URL func(url string) ([]byte, error)

// File is a file on the web, with a copy of it
// in the cache directory of the user.
type File struct {

	// URL is the URL of the file.
	URL string

	// Cache is the path of the copy of the file, relative to the cache
	// directory of the user, with slashes, such as "My App/data.json".
	// There is no copy on platforms that have no such directory, such as
	// web, where the browser has its own cache.
	Cache string

	// MaxAge is how old the copy can be before the file is fetched again.
	MaxAge time.Duration
}

// Get returns the content of the file: that of the copy, unless there is
// none or it is older than [File.MaxAge], in which case it fetches the file,
// and saves the copy. If the file cannot be fetched, it returns the content
// of the old copy, if there is one. Call it in a goroutine, as fetching a
// file takes time.
func (f *File) Get() ([]byte, error) {
	b, current := f.Cached()
	if current {
		return b, nil
	}
	fb, err := f.Fetch()
	if err != nil && b != nil {
		return b, nil
	}
	return fb, err
}

// Cached returns the content of the copy of the file, or nil if there is
// none, and whether it is not older than [File.MaxAge]. It does not fetch
// the file.
func (f *File) Cached() (b []byte, current bool) {
	file := f.CacheFile()
	if file == "" {
		return nil, false
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	fi, err := os.Stat(file)
	return b, err == nil && time.Since(fi.ModTime()) <= f.MaxAge
}

// Fetch fetches the file from its URL,
// returns its content, and saves the copy of it.
func (f *File) Fetch() ([]byte, error) {
	if URL == nil {
		return nil, errors.New("fetch: " + f.URL + " cannot be fetched on this platform without importing cogentcore.org/core/base/fetch/httpfetch")
	}
	b, err := URL(f.URL)
	if err != nil {
		return nil, err
	}
	if file := f.CacheFile(); file != "" {
		f.save(file, b) // (it is only fetched again if this fails)
	}
	return b, nil
}

// save saves the given content of the file to the given path, all at once,
// so that another app that reads it at that time does not get a part of it.
func (f *File) save(file string, b []byte) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(file)+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	err = errors.Join(werr, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// CacheFile returns the full path of the copy
// of the file, or "" if there is no cache directory.
func (f *File) CacheFile() string {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" || f.Cache == "" {
		return ""
	}
	return filepath.Join(dir, filepath.FromSlash(f.Cache))
}

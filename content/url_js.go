// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package content

import (
	"net/url"
	"strings"
	"syscall/js"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/content/pagesearch"
)

var (
	// firstContent is the first [Content] used for [Content.getWebURL] or [Content.saveWebURL],
	// which is used to prevent nested [Content] widgets from incorrectly affecting the URL.
	firstContent *Content

	documentData = js.Global().Get("document").Get("documentElement").Get("dataset")

	// OfflineURL is the non-web base url, which can be set to allow
	// docs to refer to this in frontmatter.
	OfflineURL = ""
)

func (ct *Content) getPrintURL() string {
	p := originalBase.String()
	return strings.TrimSuffix(p, "/")
}

// getWebURL returns the current relative web URL that should be passed to [Content.Open]
// on startup and in [Content.handleWebPopState].
func (ct *Content) getWebURL() string {
	if ct.noWebURL {
		return ""
	}
	if firstContent == nil {
		firstContent = ct
	}
	if firstContent != ct {
		return ""
	}
	full, base, err := getURL()
	if errors.Log(err) != nil {
		return ""
	}
	ur := strings.Trim(strings.TrimPrefix(full.String(), base.String()), "/")
	// fmt.Println("url is:", ur)
	OfflineURL = ur
	return ur
}

// saveWebURL saves the current page URL to the user's address bar and history.
func (ct *Content) saveWebURL(lc *Location) {
	nhead := strcase.ToKebab(lc.Heading)
	current, nw, err := ct.pageURL(lc.Page, nhead)
	if err != nil || nw == nil {
		return
	}
	if nw.String() == current.String() {
		return // We are already at this URL, so don't push it again
	}
	js.Global().Get("history").Call("pushState", "", "", nw.String())
}

// pageURL returns the full URL for the given page, with the heading
// if non-empty.
func (ct *Content) pageURL(pg *bcontent.Page, heading string) (current, nw *url.URL, err error) {
	if ct.noWebURL {
		return
	}
	if firstContent == nil {
		firstContent = ct
	}
	if firstContent != ct {
		return
	}
	current, base, err := getURL()
	if errors.Log(err) != nil || pg == nil {
		return
	}
	cur, err := url.Parse(pg.URL)
	if errors.Log(err) != nil {
		return
	}
	cur.Fragment = heading
	nw = base.ResolveReference(cur)
	return
}

// searchIndexURL returns the URL of the search index of the website (see
// [pagesearch.Filename]), or "" if the content is not that of the website.
func (ct *Content) searchIndexURL() string {
	if ct.noWebURL || firstContent != ct {
		return ""
	}
	_, base, err := getURL()
	if errors.Log(err) != nil {
		return ""
	}
	return base.JoinPath(pagesearch.Filename).String()
}

// handleWebPopState adds a JS event listener to handle user navigation in the browser.
func (ct *Content) handleWebPopState() {
	js.Global().Get("window").Call("addEventListener", "popstate", js.FuncOf(func(this js.Value, args []js.Value) any {
		// The page is opened outside of the event callback, which must not
		// block (opening a page can wait on files), with the render lock, as
		// in the handling of other events.
		if ct.noWebURL {
			return nil
		}
		go func() {
			ct.AsyncLock()
			defer ct.AsyncUnlock()
			ct.open(ct.getWebURL(), false) // do not add to history while navigating history
		}()
		return nil
	}))
}

// originalBase is used to cache the first website base URL to prevent
// issues with invalidation of the base URL caused by the data-base-path
// attribute not updating when a new page is loaded (because it is a
// Single-Page Application (SPA) so it doesn't load anything new).
var originalBase *url.URL

// getURL returns the full current URL and website base URL.
func getURL() (full, base *url.URL, err error) {
	full, err = url.Parse(js.Global().Get("location").Get("href").String())
	if err != nil {
		return
	}
	if originalBase != nil {
		base = originalBase
		return
	}
	basePath, err := url.Parse(documentData.Get("basePath").String())
	if err != nil {
		return
	}
	base = full.ResolveReference(basePath)
	originalBase = base

	// We must apply our new absolute base path to all of the links so
	// that the favicon updates correctly on future page changes.
	documentData.Set("basePath", base.String())
	links := js.Global().Get("document").Get("head").Call("getElementsByTagName", "link")
	for i := range links.Length() {
		link := links.Index(i)
		// Get returns the absolute version, so we can just call Set with it
		// to update the href to actually be the absolute version.
		link.Set("href", link.Get("href").String())
	}
	return
}

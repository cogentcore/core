// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/content/pagesearch"
	"cogentcore.org/core/htmlcore"
)

// searchLoader returns the function that returns the full-text search index of
// the pages, loading it the first time that it is called, which can take a
// while, so it must not be called while holding the lock of the scene. On the
// web, the index is downloaded from the website, of which the core tool makes
// it (see [pagesearch.Filename]), because making it takes about 10 times longer
// there than on other platforms, during which the page does not respond. On other
// platforms, or if there is none, it is made from the pages.
func (ct *Content) searchLoader() func() *pagesearch.Index {
	if ct.loadSearch != nil {
		return ct.loadSearch
	}
	pages, url := slices.Clone(ct.pages), ct.searchIndexURL()
	ct.loadSearch = sync.OnceValue(func() *pagesearch.Index {
		if url != "" {
			ix, err := getSearchIndex(url)
			if err == nil {
				return ix
			}
			errors.Log(err)
		}
		return newSearchIndex(pages)
	})
	return ct.loadSearch
}

// getSearchIndex returns the search index at the given URL.
func getSearchIndex(url string) (*pagesearch.Index, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("content: getting the search index %s: %s", url, resp.Status)
	}
	ix := &pagesearch.Index{}
	if err := json.NewDecoder(resp.Body).Decode(ix); err != nil {
		return nil, fmt.Errorf("content: reading the search index %s: %w", url, err)
	}
	return ix, nil
}

// newSearchIndex returns a new full-text search index of the given pages.
func newSearchIndex(pages []*bcontent.Page) *pagesearch.Index {
	// The context only has a handler for the text of wikilinks, so that this
	// does not depend on the page being shown.
	ctx := htmlcore.NewContext()
	ctx.AddWikilinkHandler(func(text string) (url, label string) {
		return "#", wikilinkText(text)
	})
	ix := pagesearch.NewIndex()
	for _, pg := range pages {
		b, err := pg.ReadContent(nil)
		if errors.Log(err) != nil {
			continue
		}
		if path.Ext(pg.Filename) == ".md" {
			b = htmlcore.MDToHTML(ctx, b)
		}
		secs := pagesearch.HTMLSections(b)
		if front := strings.TrimSpace(pg.Authors + " " + pg.Abstract); front != "" {
			secs = append([]pagesearch.Section{{Text: front}}, secs...)
		}
		ix.AddPage(pg.Name, pg.URL, secs)
	}
	ix.Finish()
	return ix
}

// wikilinkText returns the text to search for the given wikilink: its
// label, or else its heading or page, or the name of a Go symbol in it, or
// the key of a citation.
func wikilinkText(text string) string {
	name, label, _ := strings.Cut(text, "|")
	if label != "" {
		return label
	}
	name = strings.TrimLeft(strings.TrimPrefix(name, "doc:"), "@^")
	page, heading, _ := strings.Cut(name, "#")
	if heading != "" {
		return heading
	}
	return page
}

// resultURL returns the URL that opens the given result of a search.
func resultURL(r *pagesearch.Result) string {
	if r.Section.Heading == "" {
		return r.Page.URL
	}
	return r.Page.URL + "#" + r.Section.Heading
}

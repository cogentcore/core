// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/tree"
)

// TestPages opens each of the pages of the given content, which is in the
// given body, in an offscreen window, and renders all of it, scrolling
// through it, as a test of the docs of a project. The errors of the code
// blocks, which run as they do in the app, are errors of the test, with their
// page. A panic of rendering a page, or of an updater or styler made by a
// compiled code block, ends the test: the page is the last one in its log,
// which go test -v shows.
func TestPages(t *testing.T, b *core.Body, ct *Content) {
	core.RenderImage(b, func() {
		ct.AsyncLock()
		ct.renderChan = make(chan struct{}, 1)
		pages := slices.Clone(ct.pages)
		ct.AsyncUnlock()
		for _, pg := range pages {
			fmt.Println("page:", pg.URL) // not t.Log, which a panic loses
			errs, ok := ct.testPage(pg.URL)
			for _, err := range errs {
				t.Errorf("page %q: %s", pg.URL, err)
			}
			if !ok {
				return
			}
		}
	})
}

// testPage opens and renders the page with the given URL, for [TestPages],
// and returns its errors. ok is false if the page does not render, so that
// the test must end.
func (ct *Content) testPage(url string) (errs []string, ok bool) {
	// update runs the function, and waits for the render after it if it
	// returns true.
	update := func(fun func() bool) bool {
		ct.AsyncLock()
		select {
		case <-ct.renderChan: // of an earlier render
		default:
		}
		wait := fun()
		ct.AsyncUnlock()
		if !wait {
			return true
		}
		select {
		case <-ct.renderChan:
			return true
		case <-time.After(time.Minute):
			errs = append(errs, "not rendered after a minute")
			return false
		}
	}
	if !update(func() bool {
		ct.Open(url)
		ct.NeedsRender() // also if it is the current page
		return true
	}) {
		return errs, false
	}
	for more := true; more; {
		if !update(func() bool {
			fr := ct.pageFrame()
			more = !fr.IsDimAtContentEnd(math32.Y) && fr.ScrollDimToStart(math32.Y, fr.Geom.ContentBBox.Max.Y)
			if more {
				ct.NeedsRender()
			}
			return more
		}) {
			return errs, false
		}
	}
	update(func() bool {
		for _, msg := range ct.codeErrorTexts() {
			errs = append(errs, "code block: "+msg)
		}
		return false
	})
	return errs, true
}

// codeErrorTexts returns the messages of the errors of the code blocks of
// the current page (see [ShowCodeErrors]).
func (ct *Content) codeErrorTexts() []string {
	var msgs []string
	ct.pageFrame().WalkDown(func(n tree.Node) bool {
		if !strings.HasPrefix(n.AsTree().Name, codeErrorsName) {
			return tree.Continue
		}
		for _, c := range n.AsTree().Children {
			if tx, ok := c.(*core.Text); ok {
				msgs = append(msgs, tx.Text)
			}
		}
		return tree.Break
	})
	return msgs
}

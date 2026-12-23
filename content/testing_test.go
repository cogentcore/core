// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"cogentcore.org/core/core"
	"github.com/stretchr/testify/assert"
)

// renderedText is a text that records that it was rendered.
type renderedText struct {
	core.Text
	rendered bool
}

func (rt *renderedText) Render() {
	rt.rendered = true
	rt.Text.Render()
}

// TestTestPages tests that [TestPages] renders all of a long page, and
// that it has the errors of the code blocks of the pages that have them.
func TestTestPages(t *testing.T) {
	defer func(c map[string]CodeFunc) { CompiledCode = c }(CompiledCode)
	var last *renderedText
	CompiledCode = map[string]CodeFunc{
		CodeKey("bad()"): func(b *core.Frame, out io.Writer) { panic("bad code") },
		CodeKey("last()"): func(b *core.Frame, out io.Writer) {
			last = &renderedText{}
			b.AddChild(last)
			last.SetText("last")
		},
	}
	src := fstest.MapFS{
		"home.md": {Data: []byte("Home\n")},
		"bad.md":  {Data: []byte("Code:\n\n```Go\nbad()\n```\n")},
		"long.md": {Data: []byte(strings.Repeat("A paragraph.\n\n", 300) + "```Go\nlast()\n```\n")},
	}
	b := core.NewBody("content-test-pages")
	ct := NewContent(b).SetSource(src)
	core.RenderImage(b, func() {
		ct.AsyncLock()
		ct.renderChan = make(chan struct{}, 1)
		ct.AsyncUnlock()
		for _, pg := range ct.pages {
			errs, ok := ct.testPage(pg.URL)
			assert.True(t, ok)
			if pg.URL == "bad" {
				assert.Equal(t, []string{"code block: panic: bad code"}, errs)
			} else {
				assert.Empty(t, errs)
			}
		}
	})
	if assert.NotNil(t, last) {
		assert.True(t, last.rendered, "the end of the long page is rendered")
	}
}

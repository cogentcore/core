// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tohtml

import (
	"fmt"
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"

	"github.com/stretchr/testify/assert"
)

func TestWidget(t *testing.T) {
	b := core.NewBody()
	core.NewButton(b).SetText("Hello!")
	h, err := Widget(b)
	assert.NoError(t, err)
	fmt.Println(string(h))
}

func TestWidgetTable(t *testing.T) {
	b := core.NewBody()
	tb := core.NewFrame(b)
	tb.SetProperty("tag", "table")
	tb.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
	})
	for i, tag := range []string{"th", "th", "td", "td"} {
		core.NewText(tb).SetText(fmt.Sprint(i)).SetProperty("tag", tag)
	}
	h := Generate(tb)
	assert.Equal(t, 2, strings.Count(h, "<tr>"))
	assert.Equal(t, 2, strings.Count(h, "</tr>"))
	assert.True(t, strings.HasPrefix(h, "<table><tr><th "), h)
}

// An empty cell (a frame, not a text) is a cell of its row, not a flex box.
func TestWidgetTableEmptyCell(t *testing.T) {
	b := core.NewBody()
	tb := core.NewFrame(b)
	tb.SetProperty("tag", "table")
	tb.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
	})
	core.NewText(tb).SetText("a").SetProperty("tag", "td")
	core.NewFrame(tb).SetProperty("tag", "td")
	h := Generate(tb)
	assert.Equal(t, 2, strings.Count(h, "<td "), h)
	assert.NotContains(t, h, "display:", h)
}

func TestWidgetProperties(t *testing.T) {
	b := core.NewBody()
	fr := core.NewFrame(b)
	fr.SetProperty("class", "my-class")
	core.NewText(fr).SetText("caption: <p>text</p>").SetProperty("tag", "p")
	core.NewText(fr).SetText("heading").SetProperty("tag", "h2")
	core.NewText(fr).SetText("custom").SetProperty("html", "<pre>custom</pre>")
	h := Generate(fr)
	assert.Contains(t, h, `class="my-class"`)
	assert.Contains(t, h, ">caption: text</p>")
	assert.Contains(t, h, `<h2 id="text-1"`)
	assert.Contains(t, h, "<pre>custom</pre>")
	assert.NotContains(t, h, `id="text-0"`) // automatic names are not ids
	assert.NotContains(t, h, ">custom</p>")
}

// TestLinkButton tests that a button that is a link keeps its icon and its
// text in a row, in an inline element.
func TestLinkButton(t *testing.T) {
	b := core.NewBody()
	bt := core.NewButton(b).SetText("Next").SetIcon(icons.ArrowForward)
	bt.SetProperty("tag", "a")
	bt.SetProperty("href", "next")
	h := Generate(bt)
	assert.Contains(t, h, `display:inline-flex" href="next"`)
	assert.NotContains(t, h, "display:inline-block")
}

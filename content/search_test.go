// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"testing"
	"testing/fstest"
	"time"

	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/textcore"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWikilinkText(t *testing.T) {
	for text, want := range map[string]string{
		"text fields": "text fields", "text fields#Styles": "Styles", "page#x|label": "label", "#heading": "heading",
		"doc:core.Button": "core.Button", "@Smith20": "Smith20", "@^Smith20": "Smith20",
	} {
		assert.Equal(t, want, wikilinkText(text), text)
	}
}

// TestSearchIndex tests searches of the pages of [openFS], and of those of a
// mount, which have the URLs of the mounted pages.
func TestSearchIndex(t *testing.T) {
	b := core.NewBody()
	ct := NewContent(b)
	ct.SetSource(NewMountFS(openFS).Mount("docs/app", fstest.MapFS{
		"home.md":  {Data: []byte("+++\nURL = \"\"\nTitle = \"My app\"\n+++\n\nAn application.\n")},
		"setup.md": {Data: []byte("+++\nAuthors = \"Jane Doe\"\n+++\n## Installing\n\nInstall it with `core install`.\n")},
	}))
	search := func(s string) []string {
		var res []string
		for _, r := range ct.searchLoader()().Search(s, 10, false) {
			res = append(res, resultURL(&r)+" "+r.Doc.Name+": "+r.Snippet)
		}
		return res
	}
	assert.Equal(t, []string{"alpha Alpha: The lead of <b>alpha</b>, citing Smith20.", "alpha#Second Alpha: ", "alpha#First Alpha: Text of the first. A B 1 2", " Home: Welcome to <b>Alpha</b>."}, search("alpha"), "the page by its name first")
	assert.Equal(t, []string{"docs/app/setup#Installing Setup: <b>Install</b> it with core <b>install</b>."}, search("installed"))
	assert.Equal(t, []string{"docs/app/setup Setup: <b>Jane</b> Doe"}, search("jane"), "of the front matter")
	assert.Equal(t, []string{"docs/app My app: An <b>application</b>."}, search("applications"))
	assert.Empty(t, search(" "))

	ct.SetSource(openFS)
	assert.Empty(t, search("installed"), "the index of the new source")
}

// foundText returns the results shown in the table of [Content.OpenFind],
// indented by their depth.
func foundText(items []*findItem, indent string) []string {
	var res []string
	for _, it := range items {
		res = append(res, indent+it.Page)
		res = append(res, foundText(it.Children, indent+"  ")...)
	}
	return res
}

// highlighted returns the texts highlighted in the current page.
func highlighted(ct *Content) []string {
	var res []string
	ct.pageFrame().WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		if ed, ok := cw.(*textcore.Editor); ok {
			for _, r := range ed.Highlights {
				res = append(res, string(ed.Lines.Line(r.Start.Line)[r.Start.Char:r.End.Char]))
			}
		}
		return tree.Continue
	})
	return res
}

// TestFind tests finding text in the pages with the panel that the find key
// opens instead of the default search, with and without the case, opening a
// result with the keyboard, and closing the panel.
func TestFind(t *testing.T) {
	core.LastSearch = ""
	defer func() { core.LastSearch, core.LastUseCase = "", core.IgnoreCase }()
	b := core.NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(1200), units.Dp(700))
	})
	ct := NewContent(b).SetSource(exampleContent)
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(ct.MakeToolbar)
	})
	// held returns the given function with the lock of the content.
	held := func(f func()) func() {
		return func() {
			ct.AsyncLock()
			defer ct.AsyncUnlock()
			f()
		}
	}
	find := func(text string) []string {
		ct.find.field.SetText(text)
		ct.find.field.Send(events.Input)
		return foundText(ct.find.items, "")
	}
	core.AssertRender(t, b, "find", func() {
		r, code, mods, err := keymap.Find.Chord().PlatformChord().Decode()
		require.NoError(t, err)
		b.Scene.RenderWindow().SystemWindow.Events().KeyChord(r, code, mods)
		require.Eventually(t, func() bool { // the index is loaded
			ct.AsyncLock()
			defer ct.AsyncUnlock()
			return ct.find.index != nil
		}, 10*time.Second, 10*time.Millisecond)
	}, held(func() {
		assert.True(t, ct.find.open)
		assert.Equal(t, 1, ct.leftStack.StackTop)
		assert.True(t, ct.find.field.StateIs(states.Focused))
		assert.Empty(t, ct.find.items)

		assert.Equal(t, []string{"Widgets", "  Button"}, find("BUTTON")[:2])
		assert.Equal(t, "BUTTON", core.LastSearch)
		ct.find.matchCase.SetChecked(true)
		ct.find.matchCase.SendChange()
		assert.Empty(t, ct.find.items, "match case")
		ct.find.matchCase.SetChecked(false)
		ct.find.matchCase.SendChange()
		assert.NotEmpty(t, ct.find.items)
		assert.Empty(t, find("no such words"))
		assert.NotEmpty(t, find("button"))
		var clear *core.Button
		ct.find.field.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
			if bt, ok := cw.(*core.Button); ok && bt.Icon == icons.Close {
				clear = bt
			}
			return tree.Continue
		})
		require.NotNil(t, clear)
		clear.Send(events.Click)
		assert.Empty(t, ct.find.field.Text())
		assert.Empty(t, ct.find.items, "cleared")
		assert.True(t, ct.find.open)
		assert.Contains(t, find("click button"), "    Events")
	}), held(func() {
		ct.find.field.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
	}), held(func() {
		assert.Equal(t, "button", ct.current.Page.URL, "the first page")
		assert.NotNil(t, ct.find.table)
	}), func() {
		time.Sleep(100 * time.Millisecond) // the page is scrolled and highlighted
		held(func() {
			assert.Contains(t, highlighted(ct), "ButtonFilled", "the start of the last word")
		})()
	})
}

// TestPageSearchField tests opening pages by typing their names in the
// field in the toolbar, with the list of matches, and with the return key.
func TestPageSearchField(t *testing.T) {
	b := core.NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(900), units.Dp(500))
	})
	ct := NewContent(b).SetSource(exampleContent)
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(ct.MakeToolbar)
	})
	assert.Empty(t, ct.matchPages(" "))
	assert.Empty(t, ct.matchPages("no such page"))
	assert.Equal(t, "Button", ct.matchPages("butt")[0].Text)

	pages := ct.pages
	ct.pages = []*bcontent.Page{{Name: "Tree table"}, {Name: "File tree"}, {Name: "Tree"}}
	ms := ct.matchPages("tree")
	assert.Equal(t, []string{"Tree", "Tree table", "File tree"}, []string{ms[0].Text, ms[1].Text, ms[2].Text})
	ct.pages = pages

	var tf *core.TextField
	keys := func(text string) func() {
		return func() {
			ev := b.Scene.RenderWindow().SystemWindow.Events()
			for _, r := range text {
				ev.KeyChord(r, 0, 0)
			}
		}
	}
	enter := func() {
		b.Scene.RenderWindow().SystemWindow.Events().KeyChord(0, key.CodeReturnEnter, 0)
	}
	core.AssertRender(t, b, "page-search", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		b.Scene.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
			if w, ok := cw.(*core.TextField); ok && tf == nil {
				tf = w
			}
			return tree.Continue
		})
		require.NotNil(t, tf)
		tf.SetFocus()
	}, keys("butt"), enter, func() {
		assert.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return ct.current.Page.URL == "button" && tf.Text() == ""
		}, 5*time.Second, 10*time.Millisecond)
	}, func() {
		b.AsyncLock()
		tf.SetFocus()
		b.AsyncUnlock()
	}, keys("w"), keys("i"), keys("d")) // one at a time, as each moves the list of matches
}

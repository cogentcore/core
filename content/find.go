// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"html"
	"strings"

	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/textcore"
	"cogentcore.org/core/text/textindex"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/tree"
)

// maxFindResults is the maximum number of sections in the results of [Content.OpenFind].
const maxFindResults = 100

// finder is the state of finding text in all of the pages of a [Content],
// in a panel that is shown in place of its trees (see [Content.OpenFind]).
type finder struct {

	// open is whether the panel is shown.
	open bool

	// index is the search index, which is nil while it is loaded.
	index *textindex.Index

	// items are the results, which are shown in the table.
	items []*findItem

	// field has the text to find.
	field *core.TextField

	// matchCase is whether to only find words exactly as they are typed.
	matchCase *core.Switch

	// status is the text shown when there are no results.
	status *core.Text

	// table shows the items.
	table *core.TreeTable
}

// findItem is an item in the tree of the results of [Content.OpenFind]:
// a category, a page in it, or a section of the page.
type findItem struct {

	// the category, page, or heading of the section
	Page string

	// the text that was found
	Text string

	Children []*findItem `display:"-"`

	// url opens the page or section; a category has none.
	url string

	// isCategory is whether this is a category.
	isCategory bool
}

// OpenFind shows the panel for finding text in all of the pages, in place of
// the table of contents and the categories. It lists the sections with
// the words in them (see [textindex.Index.Search]) under their pages and
// categories, as the words are typed. Selecting one opens it, with the
// words highlighted in the page. The search index is loaded when the panel
// is first opened.
func (ct *Content) OpenFind() {
	if ct.leftStack == nil {
		return
	}
	if ct.ChildIsCollapsed(0) {
		ct.SetSplits(0.2, 0.8)
		ct.Update()
	}
	ct.find.open = true
	ct.leftStack.Update()
	ct.find.field.SetFocus()
	ct.find.field.SelectAll()
	if ct.find.index != nil {
		ct.updateFind()
		return
	}
	load := ct.searchLoader()
	go func() {
		ix := load()
		ct.AsyncLock()
		defer ct.AsyncUnlock()
		if ct.This == nil || !ct.find.open {
			return
		}
		ct.find.index = ix
		ct.updateFind()
	}()
}

// CloseFind closes the panel of [Content.OpenFind], showing the table of
// contents and the categories again, without the highlights in the page.
func (ct *Content) CloseFind() {
	if !ct.find.open {
		return
	}
	ct.find.open = false
	ct.leftStack.Update()
	ct.highlightFound(false)
}

// makeFind makes the panel of [Content.OpenFind] in the given frame.
func (ct *Content) makeFind(fr *core.Frame) {
	fd := &ct.find
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
		s.Padding.Set(units.Dp(4))
	})
	fr.OnFirst(events.KeyChord, func(e events.Event) {
		if keymap.Of(e.KeyChord()) == keymap.Abort {
			e.SetHandled()
			ct.CloseFind()
		}
	})
	top := core.NewFrame(fr)
	top.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
		s.Align.Items = styles.Center
	})
	fd.field = core.NewTextField(top).SetPlaceholder("Find in all pages").SetLeadingIcon(icons.Search).AddClearButton()
	fd.field.SetText(core.LastSearch)
	fd.field.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
		s.Min.X.Em(5)
		s.Max.X.Zero()
	})
	fd.field.OnInput(func(e events.Event) { ct.updateFind() })
	fd.field.OnFirst(events.KeyChord, func(e events.Event) {
		switch keymap.Of(e.KeyChord()) {
		case keymap.Enter, keymap.MoveDown:
			e.SetHandled()
			ct.selectFirstFound()
		}
	})
	core.NewButton(top).SetType(core.ButtonAction).SetIcon(icons.Close).
		SetTooltip("Close find, and show the contents again").
		OnClick(func(e events.Event) {
			e.SetHandled()
			ct.CloseFind()
		})

	fd.matchCase = core.NewSwitch(fr).SetText("Match case")
	fd.matchCase.SetTooltip("Only find words exactly as they are typed, with the same uppercase and lowercase letters, and not other forms of them")
	fd.matchCase.SetChecked(bool(core.LastUseCase))
	fd.matchCase.OnChange(func(e events.Event) { ct.updateFind() })

	fd.status = core.NewText(fr).SetType(core.TextSupporting)
	fd.status.Styler(func(s *styles.Style) {
		s.SetState(len(fd.items) == 0, states.Displayable)
	})
	fd.status.Updater(func() {
		switch {
		case strings.TrimSpace(fd.field.Text()) == "":
			fd.status.SetText(`Type words to find the sections with all of them, a phrase in "quotes", or a -word to leave out`)
		case fd.index == nil:
			fd.status.SetText("Loading the text of the pages…")
		default:
			fd.status.SetText("Not found in any page")
		}
	})

	fd.table = core.NewTreeTable(fr).SetItems(&fd.items)
	fd.table.SetReadOnly(true)
	fd.table.SetShowIndexes(false)
	fd.table.Styler(func(s *styles.Style) {
		s.SetState(len(fd.items) > 0, states.Displayable)
	})
	fd.table.OnSelect(func(e events.Event) {
		if it := ct.findSelected(); it != nil && !it.isCategory {
			ct.Open(it.url)
			// after opening it has scrolled to the heading
			ct.Defer(func() {
				ct.Defer(func() { ct.highlightFound(true) })
			})
		}
	})
}

// findSelected returns the selected item in the table of the results, if any.
func (ct *Content) findSelected() *findItem {
	items := ct.find.visible()
	if i := ct.find.table.SelectedIndex(); i >= 0 && i < len(items) {
		return items[i]
	}
	return nil
}

// visible returns the items in the rows of the table, in order.
func (fd *finder) visible() []*findItem {
	if rows, ok := fd.table.Slice.(*[]*findItem); ok {
		return *rows
	}
	return nil
}

// selectFirstFound selects the first page in the results, which opens it.
func (ct *Content) selectFirstFound() {
	for i, it := range ct.find.visible() {
		if !it.isCategory {
			ct.find.table.SetFocus()
			ct.find.table.SelectIndexEvent(i, events.SelectOne)
			return
		}
	}
}

// updateFind finds the current text and updates the results.
func (ct *Content) updateFind() {
	fd := &ct.find
	core.LastSearch = fd.field.Text()
	core.LastUseCase = core.CaseSensitive(fd.matchCase.IsChecked())
	fd.items = nil
	if fd.index != nil {
		fd.items = ct.findItems(fd.index.Search(core.LastSearch, maxFindResults, bool(core.LastUseCase)))
	}
	fd.table.ResetSelection()
	fd.table.SetItems(&fd.items)
	fd.table.ScrollToIndexNoUpdate(0)
	fd.table.Parent.(core.Widget).AsWidget().Update()
	ct.highlightFound(false)
}

// findItems returns the tree of the given results: their pages and
// categories are in the order of their best results.
func (ct *Content) findItems(results []textindex.Result) []*findItem {
	var items []*findItem
	categories := map[string]*findItem{}
	pages := map[*bcontent.Page]*findItem{}
	for i := range results {
		r := &results[i]
		pg := ct.pagesByURL[r.Doc.URL]
		if pg == nil {
			continue
		}
		page := pages[pg]
		if page == nil {
			page = &findItem{Page: html.EscapeString(pg.Name), url: pg.URL}
			pages[pg] = page
			if ct.noCategories() {
				items = append(items, page)
			} else {
				name := "Other"
				if len(pg.Categories) > 0 {
					name = pg.Categories[0]
				}
				cat := categories[name]
				if cat == nil {
					cat = &findItem{Page: html.EscapeString(name), isCategory: true}
					categories[name] = cat
					items = append(items, cat)
				}
				cat.Children = append(cat.Children, page)
			}
		}
		if r.Section.Heading == "" { // the start of the page
			page.Text = r.Snippet
			continue
		}
		page.Children = append(page.Children, &findItem{Page: html.EscapeString(r.Section.Heading), Text: r.Snippet, url: resultURL(r)})
	}
	return items
}

// highlightFound highlights the words of [Content.OpenFind] in the current
// page, or none if it is not open. If scroll is true, it scrolls to the first
// of them after the current heading, if it is not visible.
func (ct *Content) highlightFound(scroll bool) {
	fr := ct.pageFrame()
	if fr == nil {
		return
	}
	search := ""
	if ct.find.open {
		search = core.LastSearch
	}
	matches := func(text []rune) []textindex.Match {
		if search == "" || ct.find.index == nil {
			return nil
		}
		return ct.find.index.Matches(string(text), search, bool(core.LastUseCase))
	}

	// heading is the widget of the current heading, which is nil after it.
	var heading tree.Node
	if tr := ct.tocNodes[strcase.ToKebab(ct.current.Heading)]; tr != nil {
		heading, _ = tr.Property("page-text").(tree.Node)
	}
	found := func(w *core.WidgetBase, n int) {
		if n > 0 && scroll && heading == nil {
			scroll = false
			w.ScrollToThis()
		}
	}
	fr.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		if cw == heading {
			heading = nil
		}
		switch w := cw.(type) {
		case *core.Text:
			var ms []textpos.Match
			text := w.TextRunes()
			for _, m := range matches(text) {
				ms = append(ms, textpos.NewMatch(text, m.Start, m.End, 0))
			}
			w.HighlightMatches(ms)
			found(cwb, len(ms))
			return tree.Break
		case *textcore.Editor:
			w.Highlights = nil
			if w.Lines != nil {
				for ln := range w.Lines.NumLines() {
					for _, m := range matches(w.Lines.Line(ln)) {
						w.Highlights = append(w.Highlights, textpos.NewRegion(ln, m.Start, ln, m.End))
					}
				}
			}
			w.NeedsRender()
			found(cwb, len(w.Highlights))
			return tree.Break
		}
		return tree.Continue
	})
}

// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"slices"
	"strings"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/parse/complete"
	"cogentcore.org/core/tree"
)

// MakeToolbar adds the standard toolbar buttons for the content.
// See [Content.MakeToolbarPDF] for the optional PDF button.
func (ct *Content) MakeToolbar(p *tree.Plan) {
	if false && ct.SizeClass() == core.SizeCompact { // TODO: implement hamburger menu for compact
		tree.Add(p, func(w *core.Button) {
			w.SetIcon(icons.Menu)
			w.SetTooltip("Navigate pages and headings")
			w.OnClick(func(e events.Event) {
				d := core.NewBody("Navigate")
				// tree.MoveToParent(ct.leftFrame, d)
				d.AddBottomBar(func(bar *core.Frame) {
					d.AddCancel(bar)
				})
				d.RunDialog(w)
			})
		})
	}
	tree.Add(p, func(w *core.Button) {
		w.SetIcon(icons.Icon(core.AppIcon))
		w.SetTooltip("Home")
		w.OnClick(func(e events.Event) {
			ct.OpenEvent("", e)
		})
	})
	// Superseded by browser navigation on web.
	if core.TheApp.Platform() != system.Web {
		tree.Add(p, func(w *core.Button) {
			ct.toolbar = w.Parent.(*core.Toolbar)
			w.SetIcon(icons.ArrowBack).SetKey(keymap.HistPrev)
			w.SetTooltip("Back")
			w.Updater(func() {
				w.SetEnabled(ct.historyHasBack())
			})
			w.OnClick(func(e events.Event) {
				ct.historyBack()
				if ct.toolbar != nil {
					ct.toolbar.Update()
				}
			})
		})
		tree.Add(p, func(w *core.Button) {
			w.SetIcon(icons.ArrowForward).SetKey(keymap.HistNext)
			w.SetTooltip("Forward")
			w.Updater(func() {
				w.SetEnabled(ct.historyHasForward())
			})
			w.OnClick(func(e events.Event) {
				ct.historyForward()
				if ct.toolbar != nil {
					ct.toolbar.Update()
				}
			})
		})
	}
	tree.Add(p, ct.pageSearchField)
	tree.Add(p, func(w *core.Button) {
		w.SetText("Find").SetIcon(icons.FindInPage).SetKey(keymap.Find).
			SetTooltip("Find text in all of the pages")
		w.OnClick(func(e events.Event) {
			e.SetHandled()
			ct.OpenFind()
		})
	})
}

// pageSearchField configures the given text field to search for pages by
// name, offering those that match as the user types, and opening the one
// that is chosen, or the best match for the return key.
func (ct *Content) pageSearchField(w *core.TextField) {
	w.SetPlaceholder("Page").SetLeadingIcon(icons.Search)
	w.SetTooltip("Search for pages by name (use Find to search the text of all of the pages)")
	w.Styler(func(s *styles.Style) {
		s.Min.X.Em(10)
		s.Max.X.Em(10)
		s.Background = colors.Scheme.SurfaceVariant
		s.Border.Style.Set(styles.BorderSolid)
		s.Border.Radius = styles.BorderRadiusFull
		s.Border.Width.Zero()
		s.MaxBorder = s.Border
		s.MaxBorder.Width.Set(units.Dp(2))
		s.MaxBorder.Color.Set(colors.Scheme.Primary.Base)
	})
	// open opens the page after the current event, which clears the text.
	open := func(name string) {
		i := slices.IndexFunc(ct.pages, func(pg *bcontent.Page) bool { return pg.Name == name })
		if i >= 0 {
			url := ct.pages[i].URL
			w.Defer(func() { ct.Open(url) })
			w.NeedsRender()
		}
	}
	w.SetCompleter(nil, func(data any, text string, posLine, posChar int) complete.Matches {
		return complete.Matches{Matches: ct.matchPages(text), Seed: text}
	}, func(data any, text string, cursorPos int, c complete.Completion, seed string) complete.Edit {
		open(c.Text)
		return complete.Edit{ForwardDelete: len([]rune(text))}
	})
	// The list of matches gets the return key while it is shown.
	w.OnFirst(events.KeyChord, func(e events.Event) {
		if keymap.Of(e.KeyChord()) != keymap.Enter {
			return
		}
		e.SetHandled()
		if ms := ct.matchPages(w.Text()); len(ms) > 0 {
			open(ms[0].Text)
			w.SetText("")
		}
	})
}

// matchPages returns the completions for the pages with names that match
// the given text, the best matches first, and none if it is empty.
func (ct *Content) matchPages(text string) complete.Completions {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	comps := make(complete.Completions, len(ct.pages))
	for i, pg := range ct.pages {
		comps[i] = complete.Completion{Text: pg.Name, Icon: icons.Article}
	}
	comps = complete.MatchSeedCompletion(comps, text)
	// the page with exactly this name is before those that start with it
	if i := slices.IndexFunc(comps, func(c complete.Completion) bool { return strings.EqualFold(c.Text, text) }); i > 0 {
		c := comps[i]
		comps = slices.Insert(slices.Delete(comps, i, i+1), 0, c)
	}
	return comps
}

// MakeToolbarPDF adds the PDF button to the toolbar. This is optional.
func (ct *Content) MakeToolbarPDF(p *tree.Plan) {
	tree.Add(p, func(w *core.Button) {
		w.SetText("PDF").SetIcon(icons.PictureAsPdf).SetTooltip("PDF generates and opens / downloads the current page as a printable PDF file. See the Settings/Printer panel (Command+,) for settings.")
		w.OnClick(func(e events.Event) {
			ct.PagePDF("pdfs")
		})
	})
}

// MakeToolbarSearch adds a within-page search button to the toolbar.
// This is optional: the Find button of [Content.MakeToolbar] finds text in
// all of the pages, highlighting it in the page that is opened.
func (ct *Content) MakeToolbarSearch(p *tree.Plan) {
	tree.Add(p, func(w *core.Button) {
		w.SetText("Search in page").SetIcon(icons.Search).
			SetTooltip("Search within content of current page")
		w.Styler(func(s *styles.Style) {
			s.Background = colors.Scheme.SurfaceVariant
			s.Padding.Right.Em(5)
		})
		w.OnClick(func(e events.Event) {
			e.SetHandled()
			core.Search(ct.rightFrame, core.LastSearch, core.LastUseCase)
		})
	})
}

func (ct *Content) MenuSearch(items *[]core.ChooserItem) {
	newItems := make([]core.ChooserItem, len(ct.pages))
	for i, pg := range ct.pages {
		newItems[i] = core.ChooserItem{
			Value: pg,
			Text:  pg.Name,
			Icon:  icons.Article,
			Func: func() {
				ct.Open(pg.URL)
			},
		}
	}
	*items = append(newItems, *items...)
}

// makeBottomButtons makes the previous and next buttons if relevant.
func (ct *Content) makeBottomButtons(p *tree.Plan) {
	if len(ct.current.Page.Categories) == 0 || ct.current.Page.URL == "" {
		return
	}
	cat := ct.current.Page.Categories[0]
	pages := ct.pagesByCategory[cat]
	idx := slices.Index(pages, ct.current.Page)

	ct.prevPage, ct.nextPage = nil, nil

	if idx > 0 {
		ct.prevPage = pages[idx-1]
	}
	if idx < len(pages)-1 {
		ct.nextPage = pages[idx+1]
	}

	if ct.prevPage == nil && ct.nextPage == nil {
		return
	}

	tree.Add(p, func(w *core.Frame) {
		w.Styles.SetInherited(false, abilities.Translate) // not part of the content
		w.Styler(func(s *styles.Style) {
			s.Align.Items = styles.Center
			s.Grow.Set(1, 0)
		})
		w.Maker(func(p *tree.Plan) {
			if ct.prevPage != nil {
				tree.Add(p, func(w *core.Button) {
					w.SetText("Previous").SetIcon(icons.ArrowBack).SetType(core.ButtonTonal)
					ct.Context.LinkButtonUpdating(w, func() string { // needed to prevent stale URL variable
						return ct.prevPage.URL
					})
				})
			}
			if ct.nextPage != nil {
				tree.Add(p, func(w *core.Stretch) {})
				tree.Add(p, func(w *core.Button) {
					w.SetText("Next").SetIcon(icons.ArrowForward).SetType(core.ButtonTonal)
					ct.Context.LinkButtonUpdating(w, func() string { // needed to prevent stale URL variable
						return ct.nextPage.URL
					})
				})
			}
		})
	})
}

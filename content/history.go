// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"fmt"

	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/tree"
)

func (ct *Content) nearestHeading() string {
	fr := ct.pageFrame()
	if fr == nil {
		return ""
	}
	d := math32.Y
	if !fr.HasScroll[d] || fr.Scrolls[d] == nil {
		return ""
	}
	// go through the lines and find one at pos
	var lastHead string
	fr.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		wpos := cwb.Geom.Pos.Total.Y - fr.Geom.Pos.Content.Y
		if wpos > 100 {
			return tree.Break
		}
		if _, text, ok := headingOf(cw); ok {
			lastHead = text
		}
		return tree.Continue
	})
	return lastHead
}

// saveUpdatedPos saves an updated history record of the current position
// (the nearest heading) on the given current page, before another page is
// opened.
func (ct *Content) saveUpdatedPos(curPg Location) {
	nhead := ct.nearestHeading()
	if nhead == "" {
		return
	}
	var url string
	_, nw, _ := ct.pageURL(curPg.Page, strcase.ToKebab(nhead))
	if nw != nil {
		url = nw.String()
	} else {
		url = curPg.Page.URL + "#" + strcase.ToKebab(nhead)
	}
	ct.historyAdd(curPg.Page, nhead, url)
}

func (ct *Content) historyAdd(pg *bcontent.Page, heading, url string) {
	if ct.tabs == nil {
		ct.saveWebURL(&Location{Page: pg, Heading: heading, URL: url})
		return
	}
	_, ci := ct.tabs.CurrentTab()
	ct.history[ci].Save(&Location{Page: pg, Heading: heading, URL: url})
}

func (ct *Content) historyHasBack() bool {
	if ct.tabs == nil { // shouldn't happen
		return false
	}
	_, ci := ct.tabs.CurrentTab()
	h := ct.history[ci]
	return h.Index > 0
}

func (ct *Content) historyBack() {
	if ct.tabs == nil { // shouldn't happen
		return
	}
	_, ci := ct.tabs.CurrentTab()
	lc, _ := ct.history[ci].Back()
	ct.open(lc.URL, false) // no add more history
}

func (ct *Content) historyHasForward() bool {
	if ct.tabs == nil { // shouldn't happen
		return false
	}
	_, ci := ct.tabs.CurrentTab()
	h := ct.history[ci]
	return h.Index < len(h.Records)-1
}

func (ct *Content) historyForward() {
	if ct.tabs == nil { // shouldn't happen
		return
	}
	_, ci := ct.tabs.CurrentTab()
	lc, _ := ct.history[ci].Forward()
	ct.open(lc.URL, false) // no add more history
}

// setSwipe sets the given frame of a tab to go back and forward in the
// history of the tab with a horizontal swipe (see [core.Swipe]), as in a
// browser: by a slide of a touch to the right or left on mobile, or a
// swipe of two fingers on a trackpad.
func (ct *Content) setSwipe(fr *core.Frame) {
	fr.SetSwipe(&core.Swipe{
		Dim: math32.X,
		Can: func(dir int) bool {
			if dir < 0 {
				return ct.historyHasBack()
			}
			return ct.historyHasForward()
		},
		Swiped: func(dir int) {
			if dir < 0 {
				ct.historyBack()
			} else {
				ct.historyForward()
			}
			if ct.toolbar != nil {
				ct.toolbar.Update()
			}
		},
	})
}

///////// History

// Location holds one location of browsing history.
type Location struct {
	Page    *bcontent.Page
	Heading string
	URL     string
}

func (lc *Location) Reset() {
	lc.Page = nil
	lc.Heading = ""
	lc.URL = ""
}

func (lc *Location) String() string {
	if lc.Page != nil {
		return fmt.Sprintf("%q (page: %q head: %q)", lc.URL, lc.Page.URL, lc.Heading)
	}
	return fmt.Sprintf("%q", lc.URL)
}

func (lc *Location) Clone() *Location {
	nc := &Location{}
	*nc = *lc
	return nc
}

// History records the history of browsing locations, for back arrow
// navigation.
type History struct {
	// Index is the current index in the Records, which is typically the
	// current page as saved. Back decrements then returns that.
	Index int

	// Records is the list of saved locations.
	Records []*Location
}

// Save adds the given location after the current one, removing any
// locations after the current one, unless it is the same as the current
// one, in which case nothing changes and Index stays valid.
func (hs *History) Save(lc *Location) {
	if hs.Records == nil {
		hs.Records = make([]*Location, 1)
		hs.Index = 0
		hs.Records[0] = lc
		return
	}
	if *(hs.Records[hs.Index]) == *lc { // no repeats
		return
	}
	hs.Records = append(hs.Records[:hs.Index+1], lc)
	hs.Index++
}

// Back decrements Index and returns that location.
// If already at the start, returns false.
func (hs *History) Back() (*Location, bool) {
	if hs.Index <= 0 {
		return hs.Records[0], false
	}
	hs.Index--
	lc := hs.Records[hs.Index]
	return lc, true
}

// Forward returns next location and increments Index.
// returns false if already at end (returns end location).
func (hs *History) Forward() (*Location, bool) {
	if hs.Index == len(hs.Records)-1 {
		return hs.Records[hs.Index], false
	}
	hs.Index++
	return hs.Records[hs.Index], true
}

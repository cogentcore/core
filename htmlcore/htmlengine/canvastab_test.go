// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js

package htmlengine

import (
	"image"
	"image/draw"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCanvasHiddenTab tests that the GPU does not draw the canvas of a page
// in a tab that is not the current one, over the page of the tab that is, as
// a canvas that covers its page: the tabs seemed not to work.
func TestCanvasHiddenTab(t *testing.T) {
	b := core.NewBody()
	ts := core.NewTabs(b)
	other, _ := ts.NewTab("Other")
	core.NewText(other).SetText("other")
	page, _ := ts.NewTab("Page")
	require.NoError(t, ReadHTMLString(NewContext(), page, `<canvas id="c" width="100" height="80" style="position: fixed; left: 0; top: 0; width: 200px; height: 160px"></canvas>`))
	var cb *CanvasBox
	page.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		if c, ok := cw.(*CanvasBox); ok {
			cb = c
		}
		return tree.Continue
	})
	require.NotNil(t, cb)
	ts.SelectTabIndex(1)
	drawn := func() bool {
		src, _ := cb.RenderSource(draw.Over).(*frameSource)
		return src != nil
	}
	core.RenderImage(b, core.Locked(b, func() {
		cb.SetFrame(image.NewRGBA(image.Rect(0, 0, 100, 80)))
		cb.NeedsRender()
	}), core.Locked(b, func() {
		assert.True(t, drawn(), "in the current tab")
		ts.SelectTabIndex(0)
	}), core.Locked(b, func() {
		assert.False(t, drawn(), "in a hidden tab")
		cb.SetFrame(image.NewRGBA(image.Rect(0, 0, 100, 80)))
		assert.False(t, drawn(), "in a hidden tab, with another frame")
		ts.SelectTabIndex(1)
	}), core.Locked(b, func() {
		assert.True(t, drawn(), "in the current tab again")
	}))
}

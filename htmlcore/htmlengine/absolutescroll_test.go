// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAbsoluteScrolls tests that a page of absolute boxes (as an email from
// SAP, all of whose parts are absolute) in a frame without static content,
// in a frame that scrolls, is shown, not clipped by the frames between it
// and its containing block, and that the frame scrolls to all of it, as in
// CSS. Without them, nothing of the email was shown but a sliver. The
// frame of the content is either static, as the page is then in the frame
// that scrolls, or relative, as the containing block of the page, below a
// header in the frame that scrolls, which it overflows.
func TestAbsoluteScrolls(t *testing.T) {
	for _, relative := range []bool{false, true} {
		bd := core.NewBody()
		sc := core.NewFrame(bd)
		sc.Styler(func(s *styles.Style) {
			s.Direction = styles.Column
			s.Min.Set(units.Dp(600), units.Dp(400))
			s.Max.Set(units.Dp(600), units.Dp(400))
			s.Overflow.Set(styles.OverflowAuto)
		})
		header := core.NewText(sc).SetText("Header")
		fr := core.NewFrame(sc)
		fr.Styler(func(s *styles.Style) {
			s.Direction = styles.Column
			s.Grow.Set(1, 0)
			if relative {
				s.Position = styles.PositionRelative
				s.NoClip = true
			}
		})
		src := `<div><div id="page" style="position: absolute; top: 0; width: 500px; height: 800px; border: 2px solid black">
<div style="position: absolute; left: 20px; top: 50px; width: 400px"><p id="near">near text</p></div>
<div style="position: absolute; left: 20px; top: 600px; width: 400px"><p id="far">far text</p></div></div></div>`
		require.NoError(t, ReadHTMLString(NewContext(), fr, src))
		byID := map[string]*core.WidgetBase{}
		bd.WalkDown(func(k tree.Node) bool {
			if wb := core.AsWidget(k); wb != nil {
				if id, ok := wb.Property("id").(string); ok {
					byID[id] = wb
				}
			}
			return tree.Continue
		})
		page, near, far := byID["page"], byID["near"], byID["far"]
		require.NotNil(t, page)
		require.NotNil(t, near)
		require.NotNil(t, far)
		core.RenderImage(bd, func() {}, func() {
			bd.AsyncLock()
			defer bd.AsyncUnlock()
			dp := bd.Styles.UnitContext.Dots(units.UnitDp)
			assert.Greater(t, fr.Geom.Size.Actual.Total.X, 500*dp, "the frame of the content as wide as the frame that scrolls")
			assert.True(t, sc.HasScroll[1], "scrolls to the page")
			mx, vis, _ := sc.ScrollValues(1)
			assert.Greater(t, mx, 800*dp, "to all of it")
			assert.Less(t, vis, mx)
			assert.Greater(t, page.Geom.TotalBBox.Dy(), int(300*dp), "the page shown, to the bottom of the frame that scrolls")
			assert.False(t, near.Geom.TotalBBox.Empty(), "its text shown")
			assert.True(t, far.Geom.TotalBBox.Empty(), "not that out of view")
			if relative {
				assert.GreaterOrEqual(t, page.Geom.Pos.Total.Y, header.Geom.Pos.Total.Y+header.Geom.Size.Actual.Total.Y-1, "below the header")
			}
			sc.ScrollDimToContentEnd(1)
			bd.Scene.LayoutScene()
			assert.False(t, far.Geom.TotalBBox.Empty(), "that scrolled to")
		})
	}
}

// TestSizesAbsolute tests that the frame that a document is read into, its
// root ([core.Frame.SizesAbsolute]), the containing block of a page of
// absolute boxes, is sized to contain it, as
// the frame of an email in a frame of a message (which clips) with a
// header, followed by another message, in a frame that scrolls: the page
// was cut off at the height of the frame without static content.
func TestSizesAbsolute(t *testing.T) {
	bd := core.NewBody()
	sc := core.NewFrame(bd)
	sc.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.Set(units.Dp(600), units.Dp(400))
		s.Max.Set(units.Dp(600), units.Dp(400))
		s.Overflow.Set(styles.OverflowAuto)
	})
	msg := core.NewFrame(sc)
	msg.Styler(func(s *styles.Style) { s.Direction = styles.Column; s.Grow.Set(1, 0) })
	core.NewText(msg).SetText("Header")
	fr := core.NewFrame(msg) // the root of the document, set by reading it
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 0)
	})
	after := core.NewText(sc).SetText("Next message")
	src := `<div><div id="page" style="position: absolute; top: 0; width: 500px; height: 800px; border: 2px solid black">
<div style="position: absolute; left: 20px; top: 50px; width: 400px"><p id="near">near text</p></div></div></div>`
	require.NoError(t, ReadHTMLString(NewContext(), fr, src))
	assert.True(t, fr.SizesAbsolute, "the root of the document")
	var page, near *core.WidgetBase
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			switch wb.Property("id") {
			case "page":
				page = wb
			case "near":
				near = wb
			}
		}
		return tree.Continue
	})
	require.NotNil(t, page)
	require.NotNil(t, near)
	core.RenderImage(bd, func() {}, func() {
		bd.AsyncLock()
		defer bd.AsyncUnlock()
		dp := bd.Styles.UnitContext.Dots(units.UnitDp)
		psz := page.Geom.Size.Actual.Total
		assert.Greater(t, psz.Y, 800*dp)
		assert.GreaterOrEqual(t, fr.Geom.Size.Actual.Total.Y, psz.Y, "as tall as its page")
		assert.Greater(t, fr.Geom.Size.Actual.Total.X, 500*dp, "and as wide")
		assert.GreaterOrEqual(t, page.Geom.Pos.Total.Y, fr.Geom.Pos.Total.Y, "in it")
		assert.GreaterOrEqual(t, after.Geom.Pos.Total.Y, page.Geom.Pos.Total.Y+psz.Y-1, "what is after it below the page")
		assert.Greater(t, page.Geom.TotalBBox.Dy(), int(300*dp), "the page shown, to the bottom of the frame that scrolls")
		assert.False(t, near.Geom.TotalBBox.Empty(), "its text shown")
		mx, _, _ := sc.ScrollValues(1)
		assert.Greater(t, mx, 800*dp, "scrolls to all of it")
	})
}

// TestColumnsRoundingNoScroll tests that a box as wide as a table of
// columns in mm that add up to its width does not scroll in width, as the
// sizes of the columns are each rounded up to whole dots, which added a
// few dots to the width of the table (a scrollbar of an email from SAP).
func TestColumnsRoundingNoScroll(t *testing.T) {
	bd := core.NewBody()
	src := `<style>td { padding: 0 } td#C1 { width: 23mm } td#C2 { width: 10mm } td#C3 { width: 43mm } td#C4 { width: 10mm } td#C5 { width: 114mm }</style>
<div id="box" style="overflow: auto; width: 200mm; height: 50mm"><table style="table-layout: fixed; width: 200mm; border-spacing: 0">
<tr><td id="C1">a</td><td id="C2">b</td><td id="C3">c</td><td id="C4">d</td><td id="C5">e</td></tr></table></div>`
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	var box *core.Frame
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "box" {
			box = core.AsFrame(k)
		}
		return tree.Continue
	})
	require.NotNil(t, box)
	core.RenderImage(bd, func() {}, func() {
		bd.AsyncLock()
		defer bd.AsyncUnlock()
		assert.False(t, box.HasScroll[0], "no scrolling in width")
	})
}

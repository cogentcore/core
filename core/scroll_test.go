// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestScrollNoScrollbarWidth tests that a frame whose scrollbars have no
// width (and are not shown) still scrolls by the wheel, as with
// scrollbar-width: none in CSS.
func TestScrollNoScrollbarWidth(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Y = styles.OverflowAuto
		s.Max.Y.Dp(100)
		s.Min.X.Dp(100)
		s.ScrollbarWidth.Zero()
	})
	tall := NewFrame(fr)
	tall.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(50), units.Dp(1000)) })
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sb := fr.Scrolls[math32.Y]
		if !assert.True(t, fr.HasScroll[math32.Y]) || !assert.NotNil(t, sb) {
			return
		}
		assert.Greater(t, sb.Max, float32(500), "its scroll range")
		assert.True(t, fr.scrollActionDelta(math32.Y, 50), "it scrolls")
		assert.Greater(t, sb.Value, float32(0))

		// positioning it again does not render its scrollbar, which is
		// not shown (it rendered the whole scene for it, as it is
		// transparent over the content of the frame, at each position)
		b.Scene.setFlag(false, sceneNeedsRender)
		sb.setFlag(false, widgetNeedsRender)
		fr.ApplyScenePos()
		assert.False(t, sb.hasFlag(widgetNeedsRender), "not rendered")
		assert.False(t, b.Scene.hasFlag(sceneNeedsRender), "nothing rendered")
		assert.Nil(t, sb.seeThroughRoot(), "it renders nothing over its frame")
	})
}

// TestRestoreScroll tests that a new frame that has its scroll position
// restored before it is laid out is rendered first at that position (it
// has no scrollbars before its layout, and was rendered at its top first,
// as the playlists of web pages that their scripts make new, which
// flickered), and that its position is kept in range.
func TestRestoreScroll(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Y = styles.OverflowAuto
		s.Max.Y.Dp(100)
		s.Min.X.Dp(100)
	})
	tall := NewFrame(fr)
	tall.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(50), units.Dp(1000)) })
	fr.RestoreScroll(math32.Vec2(0, -300))
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sb := fr.Scrolls[math32.Y]
		if !assert.True(t, fr.HasScroll[math32.Y]) || !assert.NotNil(t, sb) {
			return
		}
		assert.Equal(t, float32(-300), fr.Geom.Scroll.Y)
		assert.Equal(t, float32(300), sb.Value)
		assert.Equal(t, fr.Geom.Pos.Content.Y-300, tall.Geom.Pos.Total.Y, "its content is scrolled")
		assert.Nil(t, fr.pendingScroll)

		fr.RestoreScroll(math32.Vec2(0, -5000)) // (past its end)
		fr.applyPendingScroll()
		maxSize, visSize, _ := fr.ScrollValues(math32.Y)
		assert.Equal(t, visSize-maxSize, fr.Geom.Scroll.Y, "in range")
	})
}

// TestScrollbarsMovedScene tests that the scrollbars of a frame that is
// moved into another scene (as the content of a web page, read in one and
// shown in another) are in that scene, in which they are rendered (they
// were not shown).
func TestScrollbarsMovedScene(t *testing.T) {
	b1 := NewBody()
	fr := NewFrame(b1)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowAuto)
		s.Min.Set(units.Dp(100), units.Dp(100))
		s.Max.Set(units.Dp(100), units.Dp(100))
	})
	tall := NewFrame(fr)
	tall.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(50), units.Dp(500)) })
	RenderImage(b1, func() {
		b1.AsyncLock()
		defer b1.AsyncUnlock()
		require.NotNil(t, fr.Scrolls[1])
		b2 := NewBody()
		tree.MoveToParent(fr, b2)
		assert.Same(t, b2.Scene, fr.Scene)
		assert.Same(t, b2.Scene, fr.Scrolls[1].Scene, "the scrollbar is in the scene of its frame")
	})
}

// TestScrollKeys tests that a frame that has the focus itself, as a panel
// of text to read, scrolls with the arrow keys, PageUp and PageDown, and
// Home and End, and that it does not when it does not have the focus,
// or with Shift.
func TestScrollKeys(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Y = styles.OverflowAuto
		s.Max.Y.Dp(100)
		s.Min.X.Dp(100)
		s.SetAbilities(true, abilities.Focusable)
	})
	tall := NewFrame(fr)
	tall.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(50), units.Dp(1000)) })
	press := func(code key.Codes) {
		b.Scene.Events.handleEvent(events.NewKey(events.KeyChord, 0, code, 0))
	}
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sb := fr.Scrolls[math32.Y]
		require.NotNil(t, sb)
		sb.SetValue(0)
		press(key.CodeDownArrow)
		assert.Zero(t, sb.Value, "not without the focus")
		fr.SetFocusQuiet()
		press(key.CodeDownArrow)
		line := sb.Value
		assert.Greater(t, line, float32(0), "a line")
		press(key.CodePageDown)
		assert.Greater(t, sb.Value-line, line, "a page, more than a line")
		press(key.CodeUpArrow)
		press(key.CodeEnd)
		end := sb.Value
		assert.Greater(t, end, 5*line, "the end")
		press(key.CodePageDown)
		assert.Equal(t, end, sb.Value, "no further than the end")
		press(key.CodeHome)
		assert.Zero(t, sb.Value, "the start")
		var shift key.Modifiers
		shift.SetFlag(true, key.Shift)
		b.Scene.Events.handleEvent(events.NewKey(events.KeyChord, 0, key.CodeDownArrow, shift))
		assert.Zero(t, sb.Value, "not with Shift, which selects or goes to another tab")
	})
}

// TestScrollToLargeWidget tests that focusing a widget that is larger than
// its scrolling frame, and fills its view, does not scroll the frame to its
// start, as clicking on a large grid of photos far down does.
func TestScrollToLargeWidget(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto)
		s.Min.Set(units.Dp(200), units.Dp(200))
		s.Max.Set(units.Dp(200), units.Dp(200))
	})
	NewText(fr).SetText("Above")
	big := NewFrame(fr)
	big.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Focusable)
		s.Min.Set(units.Dp(100), units.Dp(5000))
	})
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		fr.ScrollDimToStart(math32.Y, int(big.Geom.Pos.Total.Y)+2000)
		scroll := fr.Geom.Scroll.Y
		require.Less(t, scroll, float32(-1000))
		big.SetFocus()
		assert.Equal(t, scroll, fr.Geom.Scroll.Y, "focusing it kept the place")
		fr.ScrollDimToStart(math32.Y, int(big.Geom.Pos.Total.Y)-50) // part of the text above
		scroll = fr.Geom.Scroll.Y
		big.ScrollToThis()
		assert.Equal(t, scroll, fr.Geom.Scroll.Y, "already filling the view")
	})
}

// TestScrollHorizontalInVertical tests that a mostly vertical scroll of the
// wheel or trackpad over a frame that only scrolls horizontally (as a wide
// table in a page, as tall as the page, whose scrollbar was out of view)
// goes on to the frame around it that scrolls vertically, as in browsers,
// while a horizontal one scrolls it, and that a frame that only scrolls
// horizontally with no frame around it that scrolls vertically (as a row of
// tabs) scrolls horizontally for a vertical scroll.
func TestScrollHorizontalInVertical(t *testing.T) {
	b := NewBody()
	page := NewFrame(b)
	page.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto)
		s.Min.Set(units.Dp(300), units.Dp(200))
		s.Max.Set(units.Dp(300), units.Dp(200))
	})
	wide := NewFrame(page)
	wide.Styler(func(s *styles.Style) {
		s.Overflow.X = styles.OverflowAuto
		s.Grow.Set(1, 0)
	})
	NewFrame(wide).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1000), units.Dp(1000)) })

	row := NewFrame(b) // no frame around it scrolls vertically
	row.Styler(func(s *styles.Style) {
		s.Overflow.X = styles.OverflowAuto
		s.Max.X.Dp(300)
	})
	NewFrame(row).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1000), units.Dp(20)) })

	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		require.True(t, page.HasScroll[math32.Y])
		require.Equal(t, [2]bool{true, false}, wide.HasScroll, "only horizontally")
		require.Equal(t, [2]bool{true, false}, row.HasScroll)

		x0 := wide.Scrolls[math32.X].Value
		down := events.NewScroll(image.Point{}, math32.Vec2(1, 20), 0)
		wide.scrollDelta(down)
		assert.False(t, down.IsHandled(), "goes on to the page")
		assert.Equal(t, x0, wide.Scrolls[math32.X].Value, "not sideways")
		page.scrollDelta(down)
		assert.True(t, down.IsHandled())
		assert.Greater(t, page.Scrolls[math32.Y].Value, float32(0), "the page scrolls")

		right := events.NewScroll(image.Point{}, math32.Vec2(20, 1), 0)
		wide.scrollDelta(right)
		assert.True(t, right.IsHandled())
		assert.Greater(t, wide.Scrolls[math32.X].Value, x0, "sideways")

		r0 := row.Scrolls[math32.X].Value
		down = events.NewScroll(image.Point{}, math32.Vec2(0, 20), 0)
		row.scrollDelta(down)
		assert.True(t, down.IsHandled())
		assert.Greater(t, row.Scrolls[math32.X].Value, r0, "the row scrolls sideways")
	})
}

// TestScrollKeysUnfocused tests that with nothing focused, as when reading
// a page, PageUp, PageDown, Home, and End scroll the scrolling frame under
// the mouse pointer, or else the first one in the body (#1046), and that
// the frame of a focused widget still moves its focus with them.
func TestScrollKeysUnfocused(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Max.Y.Dp(300) })
	NewText(b).SetText("A header")
	page := NewFrame(b)
	page.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Y = styles.OverflowAuto
		s.Grow.Set(1, 1)
	})
	for i := range 60 {
		NewText(page).SetText(fmt.Sprintf("Line %d of the text of the page", i))
	}
	NewButton(page).SetText("A button")
	var ev *events.Source
	press := func(code key.Codes) {
		ev.Key(events.KeyDown, 0, code, 0)
		ev.Key(events.KeyUp, 0, code, 0)
		time.Sleep(100 * time.Millisecond)
	}
	value := func() float32 {
		b.AsyncLock()
		defer b.AsyncUnlock()
		require.NotNil(t, page.Scrolls[math32.Y], "the page scrolls")
		return page.Scrolls[math32.Y].Value
	}
	RenderImage(b, func() {
		ev = b.Scene.RenderWindow().SystemWindow.Events()
		press(key.CodePageDown) // with the pointer outside: the first one
		first := value()
		assert.Greater(t, first, float32(100), "a page")
		b.AsyncLock()
		pt := page.Geom.TotalBBox.Min.Add(image.Pt(20, 20))
		b.AsyncUnlock()
		ev.MouseMove(pt)
		time.Sleep(100 * time.Millisecond)
		press(key.CodePageDown)
		assert.Greater(t, value(), first+100, "another page, under the pointer")
		press(key.CodeEnd)
		end := value()
		press(key.CodePageUp)
		assert.Less(t, value(), end, "a page up")
		press(key.CodeHome)
		assert.Zero(t, value(), "the start")
	})
}

// TestScrollbarStart tests that the scrollbar of a frame starts at the
// position of its content, at the top, instead of at the default value of a
// slider, which drew it half a pixel down until its next layout.
func TestScrollbarStart(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto)
		s.Max.Y.Dp(100)
	})
	for range 20 {
		NewText(fr).SetText("Text")
	}
	RenderImage(b, func() {
		require.True(t, fr.HasScroll[math32.Y])
		assert.Zero(t, fr.Geom.Scroll.Y)
		assert.Zero(t, fr.Scrolls[math32.Y].Value)
	})
}

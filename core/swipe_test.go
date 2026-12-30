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
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withTouchScrolls runs the given test as on mobile, where a slide of a
// frame (as of a touch) scrolls it, and swipes it.
func withTouchScrolls(t *testing.T) {
	prev := touchScrolls
	touchScrolls = func() bool { return true }
	t.Cleanup(func() { touchScrolls = prev })
}

// swipeTestTabs returns tabs with SwipeTabs, of three tabs whose content
// scrolls vertically, the first of which has a row that scrolls
// horizontally.
func swipeTestTabs() (*Body, *Tabs, *Frame) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(300))
		s.Max.Set(units.Dp(300), units.Dp(300))
	})
	ts := NewTabs(b).SetSwipeTabs(true)
	var row *Frame
	for i := range 3 {
		tab, _ := ts.NewTab(fmt.Sprintf("Tab %d", i))
		if i == 0 {
			row = NewFrame(tab)
			row.Styler(func(s *styles.Style) {
				s.Overflow.X = styles.OverflowAuto
				s.Max.X.Dp(200)
			})
			NewFrame(row).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1000), units.Dp(40)) })
		}
		NewFrame(tab).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(100), units.Dp(1000)) })
	}
	return b, ts, row
}

// currentTab returns the index of the current tab of the given tabs.
func currentTab(b *Body, ts *Tabs) int {
	b.AsyncLock()
	defer b.AsyncUnlock()
	_, idx := ts.CurrentTab()
	return idx
}

// sendScrolls sends the given number of scroll events of the given
// delta at the given point, as those of a swipe on a trackpad.
func sendScrolls(src *events.Source, pt image.Point, delta math32.Vector2, n int) {
	for range n {
		src.Scroll(pt, delta, 0)
		time.Sleep(15 * time.Millisecond)
	}
}

// sendSlide sends a press at the given point, moves of it by the given
// delta in the given number of steps, and its release, as those of a touch.
func sendSlide(src *events.Source, pt image.Point, delta image.Point, n int) {
	src.MouseButton(events.MouseDown, events.Left, pt, 0)
	for i := 1; i <= n; i++ {
		time.Sleep(20 * time.Millisecond)
		src.MouseMove(pt.Add(delta.Mul(i).Div(n)))
	}
	time.Sleep(20 * time.Millisecond)
	src.MouseButton(events.MouseUp, events.Left, pt.Add(delta), 0)
}

// TestSwipeTabsScroll tests that tabs with SwipeTabs go to the next and
// previous tab with a horizontal swipe of scroll events (as of two fingers
// on a trackpad) in their content (#1399), which scrolls vertically, that
// a short one does not, that vertical scrolling still scrolls the tab,
// and that a row in the tab that scrolls horizontally keeps its scrolling.
func TestSwipeTabsScroll(t *testing.T) {
	b, ts, row := swipeTestTabs()
	RenderImage(b, func() {}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		b.AsyncLock()
		bb := ts.getFrame().Geom.TotalBBox
		tab0 := ts.getFrame().Child(0).(*Frame)
		rbb := row.Geom.TotalBBox
		b.AsyncUnlock()
		pt := image.Pt(bb.Min.X+20, bb.Max.Y-20) // (below the row)
		require.Equal(t, 0, currentTab(b, ts))
		wait := func() { time.Sleep(DynamicsSettings.ScrollFocusTime + 100*time.Millisecond) }

		sendScrolls(src, pt, math32.Vec2(5, 0), 3) // short
		wait()
		assert.Equal(t, 0, currentTab(b, ts), "a short swipe does not change the tab")
		b.AsyncLock()
		assert.Zero(t, ts.getFrame().Geom.Swipe.X, "the content is back in place")
		b.AsyncUnlock()

		sendScrolls(src, pt, math32.Vec2(20, 0), 2)
		b.AsyncLock()
		assert.Zero(t, ts.getFrame().Geom.Swipe.X, "the content resists at first")
		b.AsyncUnlock()
		wait()
		assert.Equal(t, 0, currentTab(b, ts))

		sendScrolls(src, pt, math32.Vec2(30, 1), 8)
		wait()
		assert.Equal(t, 1, currentTab(b, ts), "the next tab")
		b.AsyncLock()
		assert.Zero(t, ts.getFrame().Geom.Swipe.X, "the content is back in place")
		b.AsyncUnlock()

		sendScrolls(src, pt, math32.Vec2(-30, 0), 8)
		wait()
		assert.Equal(t, 0, currentTab(b, ts), "the previous tab")

		sendScrolls(src, pt, math32.Vec2(-30, 0), 6)
		wait()
		assert.Equal(t, 0, currentTab(b, ts), "no tab before the first")

		sendScrolls(src, image.Pt(rbb.Min.X+20, rbb.Min.Y+10), math32.Vec2(30, 0), 6)
		wait()
		assert.Equal(t, 0, currentTab(b, ts), "the row takes it")
		b.AsyncLock()
		assert.Greater(t, row.Scrolls[math32.X].Value, float32(0), "the row scrolls horizontally")
		b.AsyncUnlock()

		sendScrolls(src, pt, math32.Vec2(0, 20), 3)
		wait()
		assert.Equal(t, 0, currentTab(b, ts))
		b.AsyncLock()
		assert.Greater(t, tab0.Scrolls[math32.Y].Value, float32(0), "the tab scrolls vertically")
		b.AsyncUnlock()
	})
}

// TestSwipeTabsSlide tests that tabs with SwipeTabs go to the next and
// previous tab with a horizontal slide of a touch in their content on
// mobile (#1399), that a vertical slide still scrolls the tab, and that a
// row in the tab that scrolls horizontally keeps its slides.
func TestSwipeTabsSlide(t *testing.T) {
	withTouchScrolls(t)
	b, ts, row := swipeTestTabs()
	RenderImage(b, func() {}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		b.AsyncLock()
		bb := ts.getFrame().Geom.TotalBBox
		tab0 := ts.getFrame().Child(0).(*Frame)
		rbb := row.Geom.TotalBBox
		b.AsyncUnlock()
		pt := image.Pt(bb.Max.X-20, bb.Max.Y-40) // (below the row)
		wait := func() { time.Sleep(500 * time.Millisecond) }

		sendSlide(src, pt, image.Pt(-200, 5), 8)
		wait()
		assert.Equal(t, 1, currentTab(b, ts), "the next tab")
		b.AsyncLock()
		assert.Zero(t, ts.getFrame().Geom.Swipe.X, "the content is back in place")
		b.AsyncUnlock()

		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		for x := 10; x <= 40; x += 10 {
			time.Sleep(20 * time.Millisecond)
			src.MouseMove(pt.Add(image.Pt(x, 0)))
		}
		time.Sleep(50 * time.Millisecond)
		b.AsyncLock()
		assert.NotNil(t, ts.getFrame().slideSwipe)
		assert.Zero(t, ts.getFrame().Geom.Swipe.X, "the content resists at first")
		b.AsyncUnlock()
		src.MouseButton(events.MouseUp, events.Left, pt.Add(image.Pt(40, 0)), 0)
		wait()
		assert.Equal(t, 1, currentTab(b, ts), "a short slide does not change the tab")

		sendSlide(src, image.Pt(bb.Min.X+20, pt.Y), image.Pt(200, 0), 8)
		wait()
		assert.Equal(t, 0, currentTab(b, ts), "the previous tab")

		sendSlide(src, image.Pt(rbb.Max.X-20, rbb.Min.Y+10), image.Pt(-150, 0), 6)
		wait()
		assert.Equal(t, 0, currentTab(b, ts), "the row takes it")
		b.AsyncLock()
		assert.Greater(t, row.Scrolls[math32.X].Value, float32(0), "the row scrolls horizontally")
		b.AsyncUnlock()

		sendSlide(src, pt, image.Pt(5, -100), 5)
		wait()
		assert.Equal(t, 0, currentTab(b, ts))
		b.AsyncLock()
		assert.Greater(t, tab0.Scrolls[math32.Y].Value, float32(0), "the tab scrolls vertically")
		b.AsyncUnlock()
	})
}

// refreshTestFrame returns a frame with OnRefresh that scrolls vertically
// if tall, counting its refreshes in the given count.
func refreshTestFrame(tall bool, count *int) (*Body, *Frame) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(300))
		s.Max.Set(units.Dp(300), units.Dp(300))
	})
	fr := NewFrame(b).OnRefresh(func() { *count++ })
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Y = styles.OverflowAuto
		s.Grow.Set(1, 1)
	})
	h := float32(100)
	if tall {
		h = 1000
	}
	NewFrame(fr).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(100), units.Dp(h)) })
	return b, fr
}

// TestRefreshScroll tests that a frame with OnRefresh is refreshed by a
// pull down of scroll events (as of two fingers on a trackpad) at its top
// (#1522), even without scrollbars, with its content moving down with the
// pull and back up after it, and that a short pull, or one of a frame not
// at its top, does not refresh it.
func TestRefreshScroll(t *testing.T) {
	for _, tall := range []bool{false, true} {
		count := 0
		b, fr := refreshTestFrame(tall, &count)
		RenderImage(b, func() {}, func() {
			src := b.Scene.RenderWindow().SystemWindow.Events()
			b.AsyncLock()
			bb := fr.Geom.TotalBBox
			b.AsyncUnlock()
			pt := bb.Min.Add(image.Pt(20, 20))
			wait := func() { time.Sleep(DynamicsSettings.ScrollFocusTime + 100*time.Millisecond) }
			offset := func() float32 {
				b.AsyncLock()
				defer b.AsyncUnlock()
				return fr.Geom.Swipe.Y
			}

			sendScrolls(src, pt, math32.Vec2(0, -5), 3)
			wait()
			assert.Equal(t, 0, count, "a short pull does not refresh it")

			sendScrolls(src, pt, math32.Vec2(0, -20), 2)
			assert.Zero(t, offset(), "the content resists at first")
			wait()

			sendScrolls(src, pt, math32.Vec2(0, -30), 8)
			assert.Greater(t, offset(), float32(10), "the content moves down")
			wait()
			assert.Equal(t, 1, count, "a pull refreshes it")
			assert.Zero(t, offset(), "the content is back in place")
			if !tall {
				return
			}
			sendScrolls(src, pt, math32.Vec2(0, 30), 4)
			wait()
			sendScrolls(src, pt, math32.Vec2(0, -20), 2)
			wait()
			assert.Equal(t, 1, count, "not at its top: it scrolls up")
			b.AsyncLock()
			assert.Greater(t, fr.Scrolls[math32.Y].Value, float32(0), "only partly")
			b.AsyncUnlock()

			sendScrolls(src, pt, math32.Vec2(0, -30), 12)
			assert.Zero(t, offset(), "scrolling to the top does not pull it down")
			wait()
			assert.Equal(t, 1, count)
			b.AsyncLock()
			assert.Zero(t, fr.Scrolls[math32.Y].Value, "at the top")
			b.AsyncUnlock()
		})
	}
}

// TestRefreshSlide tests that a frame with OnRefresh is refreshed by a
// pull down of a slide of a touch on mobile at its top (#1522), even
// without scrollbars, and that a pull up of it scrolls it as before.
func TestRefreshSlide(t *testing.T) {
	withTouchScrolls(t)
	for _, tall := range []bool{false, true} {
		count := 0
		b, fr := refreshTestFrame(tall, &count)
		RenderImage(b, func() {}, func() {
			src := b.Scene.RenderWindow().SystemWindow.Events()
			b.AsyncLock()
			bb := fr.Geom.TotalBBox
			b.AsyncUnlock()
			pt := bb.Min.Add(image.Pt(20, 20))
			wait := func() { time.Sleep(500 * time.Millisecond) }

			sendSlide(src, pt, image.Pt(0, 20), 3)
			wait()
			assert.Equal(t, 0, count, "a short pull does not refresh it")

			sendSlide(src, pt, image.Pt(2, 250), 8)
			wait()
			assert.Equal(t, 1, count, "a pull refreshes it")
			b.AsyncLock()
			assert.Zero(t, fr.Geom.Swipe.Y, "the content is back in place")
			b.AsyncUnlock()
			if !tall {
				return
			}
			sendSlide(src, image.Pt(pt.X, bb.Max.Y-20), image.Pt(0, -150), 6)
			wait()
			assert.Equal(t, 1, count)
			b.AsyncLock()
			assert.Greater(t, fr.Scrolls[math32.Y].Value, float32(0), "a pull up scrolls it")
			b.AsyncUnlock()
		})
	}
}

// TestRefreshList tests that a list with OnRefresh (a read-only table,
// whose rows scroll by item) is refreshed by a pull down of a touch at the top of its
// rows, and that a slide down after its rows are scrolled down by whole
// rows scrolls them up, as their scroll offset is then that of the top of
// a row.
func TestRefreshList(t *testing.T) {
	withTouchScrolls(t)
	type item struct{ Name string }
	items := make([]item, 100)
	for i := range items {
		items[i].Name = fmt.Sprintf("Item %d", i)
	}
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(300))
		s.Max.Set(units.Dp(300), units.Dp(300))
	})
	count := 0
	tb := NewTable(b).SetSlice(&items)
	tb.SetReadOnly(true) // (whose rows are not dragged)
	tb.OnRefresh(func() { count++ })
	RenderImage(b, func() {}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		b.AsyncLock()
		bb := tb.ListGrid.Geom.TotalBBox
		b.AsyncUnlock()
		pt := bb.Min.Add(image.Pt(20, 40))
		wait := func() { time.Sleep(500 * time.Millisecond) }

		sendSlide(src, pt, image.Pt(0, 250), 8)
		wait()
		assert.Equal(t, 1, count, "a pull refreshes it")

		b.AsyncLock()
		tb.ListGrid.scrollActionDelta(math32.Y, 5*tb.ListGrid.rowHeight)
		require.Equal(t, 5, tb.StartSliceRow)
		require.InDelta(t, 0, tb.ListGrid.Geom.Scroll.Y, 1, "at the top of a row")
		b.AsyncUnlock()
		sendSlide(src, pt, image.Pt(0, 250), 8)
		wait()
		assert.Equal(t, 1, count, "not at its top")
		b.AsyncLock()
		assert.Less(t, tb.StartSliceRow, 5, "it scrolls up")
		b.AsyncUnlock()
	})
}

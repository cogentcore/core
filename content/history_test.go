// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"testing"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHistorySaveRepeat tests that saving the current location again,
// as opening the current page does, keeps the index on the current location.
func TestHistorySaveRepeat(t *testing.T) {
	a := &Location{URL: "a"}
	b := &Location{URL: "b"}
	c := &Location{URL: "c"}
	hs := &History{}
	hs.Save(a)
	hs.Save(&Location{URL: "a"})
	assert.Equal(t, 0, hs.Index)
	assert.Len(t, hs.Records, 1)
	hs.Save(b)
	hs.Save(&Location{URL: "b"})
	assert.Equal(t, 1, hs.Index)
	assert.Len(t, hs.Records, 2)
	hs.Back()
	hs.Save(&Location{URL: "a"})
	assert.Equal(t, 0, hs.Index)
	assert.Len(t, hs.Records, 2, "a repeat keeps the forward history")
	hs.Save(c)
	assert.Equal(t, 1, hs.Index)
	assert.Equal(t, []*Location{a, c}, hs.Records)
}

// TestSwipeHistory tests that a horizontal swipe of scroll events (as of
// two fingers on a trackpad) in the page goes back and forward in the
// history (#1532), only where there is one.
func TestSwipeHistory(t *testing.T) {
	b := core.NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(500), units.Dp(400))
		s.Max.Set(units.Dp(500), units.Dp(400))
	})
	ct := NewContent(b).SetSource(openFS)
	url := func() string {
		ct.AsyncLock()
		defer ct.AsyncUnlock()
		return ct.current.Page.URL
	}
	swipe := func(dx float32) {
		ct.AsyncLock()
		bb := ct.pageFrame().Geom.TotalBBox
		ct.AsyncUnlock()
		pt := bb.Min.Add(bb.Size().Div(2))
		src := b.Scene.RenderWindow().SystemWindow.Events()
		for range 8 {
			src.Scroll(pt, math32.Vec2(dx, 0), 0)
			time.Sleep(15 * time.Millisecond)
		}
		time.Sleep(core.DynamicsSettings.ScrollFocusTime + 200*time.Millisecond)
	}
	core.RenderImage(b, func() {}, func() {
		swipe(-30)
		assert.Equal(t, "", url(), "no history: the home page")
		ct.AsyncLock()
		ct.Open("alpha")
		ct.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
		require.Equal(t, "alpha", url())
		swipe(-30)
		assert.Equal(t, "", url(), "back")
		swipe(-30)
		assert.Equal(t, "", url(), "nothing before it")
		swipe(30)
		assert.Equal(t, "alpha", url(), "forward")
	})
}

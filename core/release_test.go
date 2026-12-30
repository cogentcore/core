// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"runtime"
	"testing"
	"time"
	"weak"

	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

// collected returns whether the value of the given weak pointer is garbage
// collected soon.
func collected[T any](w weak.Pointer[T]) bool {
	for range 100 {
		runtime.GC()
		if w.Value() == nil {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// TestReleaseDeleted tests that a widget that got events, with what its
// event handlers use (as all of a page of a web browser), and its background
// image are garbage collected once it is deleted, while its scene stays.
func TestReleaseDeleted(t *testing.T) {
	type page struct{ data [1 << 20]byte }
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300)) })
	NewText(b).SetText("stays")
	fr := NewFrame(b)

	// The parts of the page are made in a function, so that no variable of
	// the test holds them.
	add := func() (weak.Pointer[page], weak.Pointer[image.RGBA]) {
		pg := &page{}
		bg := image.NewRGBA(image.Rect(0, 0, 20, 20))
		w := NewFrame(fr)
		w.Styler(func(s *styles.Style) {
			s.SetAbilities(true, abilities.Clickable, abilities.DoubleClickable, abilities.Hoverable, abilities.LongHoverable, abilities.Focusable, abilities.Slideable, abilities.Scrollable)
			s.Min.Set(units.Dp(100))
			s.Background = bg
		})
		w.OnClick(func(e events.Event) { pg.data[0]++ })
		tx := NewText(w).SetText("selected")
		tx.OnClick(func(e events.Event) { pg.data[1]++ })
		return weak.Make(pg), weak.Make(bg)
	}
	wp, wbg := add()

	RenderImage(b, func() {
		b.AsyncLock()
		w := fr.Child(0).(*Frame)
		at := w.Geom.TotalBBox.Max.Sub(image.Pt(10, 10))
		b.AsyncUnlock()
		w = nil
		em := b.Scene.RenderWindow().SystemWindow.Events()
		em.MouseMove(at)
		for range 2 {
			em.MouseButton(events.MouseDown, events.Left, at, 0)
			em.MouseButton(events.MouseUp, events.Left, at, 0)
		}
		em.Scroll(at, math32.Vec2(0, 10), 0)
		time.Sleep(200 * time.Millisecond)

		b.AsyncLock()
		w = fr.Child(0).(*Frame)
		b.Scene.Events.setFocus(w)
		b.Scene.Events.setAttend(w)
		b.Scene.Events.focusClear()
		w.Child(0).(*Text).selectAll()
		w = nil
		assert.NotNil(t, b.Scene.Events.lastClickWidget)
		assert.NotNil(t, wp.Value())
		fr.DeleteChildren()
		fr.Update()
		b.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
		// (another event, as what is rendered is also kept until the next)
		em.MouseMove(at.Add(image.Pt(3, 3)))
		time.Sleep(100 * time.Millisecond)

		assert.True(t, collected(wp), "what the event handlers use")
		assert.True(t, collected(wbg), "the background image")
	})
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/driver/offscreen"
	"github.com/stretchr/testify/assert"
)

// TestWindowDragTitle tests that a widget with [abilities.WindowDrag], as a
// custom title bar, gets the slides and double clicks over its title text,
// which would otherwise select the text, while a button in it still gets
// its clicks.
func TestWindowDragTitle(t *testing.T) {
	b := NewBody()
	bar := NewFrame(b)
	bar.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.WindowDrag)
	})
	title := NewText(bar).SetText("A custom title bar")
	bt := NewButton(bar).SetText("Close")
	slides, doubles, clicks := 0, 0, 0
	bar.On(events.SlideStart, func(e events.Event) { slides++ })
	bar.On(events.DoubleClick, func(e events.Event) { doubles++ })
	bt.OnClick(func(e events.Event) { clicks++ })
	var tp, bp image.Point
	center := func(w Widget) image.Point {
		bb := w.AsWidget().Geom.TotalBBox
		return bb.Min.Add(bb.Max).Div(2)
	}
	RenderImage(b, Locked(b, func() {
		assert.True(t, bar.AbilityIs(abilities.Slideable), "window drag widgets are slideable")
		tp, bp = center(title), center(bt)
	}), func() {
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Left, tp, 0)
		for i := 1; i <= 10; i++ {
			time.Sleep(20 * time.Millisecond)
			ev.MouseMove(tp.Add(image.Pt(5*i, 0)))
		}
		ev.MouseButton(events.MouseUp, events.Left, tp.Add(image.Pt(50, 0)), 0)
		time.Sleep(TimingSettings.DoubleClickInterval + 50*time.Millisecond)
		for range 2 {
			ev.MouseButton(events.MouseDown, events.Left, tp, 0)
			ev.MouseButton(events.MouseUp, events.Left, tp, 0)
		}
		time.Sleep(TimingSettings.DoubleClickInterval + 50*time.Millisecond)
		ev.MouseButton(events.MouseDown, events.Left, bp, 0)
		ev.MouseButton(events.MouseUp, events.Left, bp, 0)
		time.Sleep(100 * time.Millisecond)
	}, Locked(b, func() {
		assert.Equal(t, 1, slides, "the drag over the title slides the bar")
		assert.Equal(t, 1, doubles, "the double click on the title goes to the bar")
		assert.Equal(t, 1, clicks, "the button gets its click")
	}))
}

// TestBorderlessEdges tests the edges of a resizable [Stage.Borderless]
// window, which resize it, and the cursors for them.
func TestBorderlessEdges(t *testing.T) {
	movablePlatforms[system.Offscreen] = true
	defer delete(movablePlatforms, system.Offscreen)
	b := NewBody()
	NewText(b).SetText("Borderless")
	b.Scene.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(200))
	})
	RenderImage(b, Locked(b, func() {
		w := b.Scene.RenderWindow()
		sw := w.SystemWindow
		assert.Equal(t, windowEdges(0), w.borderlessEdges(image.Pt(0, 0)), "not borderless")
		flags := &sw.(*offscreen.Window).Flgs
		flags.SetFlag(true, system.Borderless)
		sz := sw.Size()
		m := sz.Div(2)
		assert.Equal(t, windowEdges(0), w.borderlessEdges(m))
		assert.Equal(t, edgeLeft, w.borderlessEdges(image.Pt(1, m.Y)))
		assert.Equal(t, edgeRight, w.borderlessEdges(image.Pt(sz.X-1, m.Y)))
		assert.Equal(t, edgeTop|edgeLeft, w.borderlessEdges(image.Pt(0, 0)))
		assert.Equal(t, edgeBottom|edgeRight, w.borderlessEdges(sz.Sub(image.Pt(1, 1))))
		assert.Equal(t, cursors.ResizeNWSE, edgesCursor(edgeTop|edgeLeft))
		assert.Equal(t, cursors.ResizeNESW, edgesCursor(edgeTop|edgeRight))
		assert.Equal(t, cursors.ResizeEW, edgesCursor(edgeRight))
		flags.SetFlag(true, system.FixedSize)
		assert.Equal(t, windowEdges(0), w.borderlessEdges(image.Pt(0, 0)), "not resizable")
	}))
}

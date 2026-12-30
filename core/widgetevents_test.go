// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleWidgetState(t *testing.T) {
	b := NewBody()

	test := func(ability abilities.Abilities, state states.States, event events.Types, endEvent events.Types) {
		w := NewWidgetBase(b)
		expect := states.States(1 << states.Displayable)
		assert.Equal(t, expect, w.Styles.State)

		w.Send(event)
		assert.Equal(t, expect, w.Styles.State)

		w.Styler(func(s *styles.Style) {
			s.SetAbilities(true, ability)
		})
		w.Style()

		w.Send(event)
		expect.SetFlag(true, state)
		assert.Equal(t, expect, w.Styles.State)

		w.Send(endEvent)
		expect.SetFlag(false, state)
		assert.Equal(t, expect, w.Styles.State)
	}

	test(abilities.Activatable, states.Active, events.MouseDown, events.MouseUp)
	test(abilities.LongPressable, states.LongPressed, events.LongPressStart, events.LongPressEnd)
	test(abilities.Hoverable, states.Hovered, events.MouseEnter, events.MouseLeave)
	test(abilities.LongHoverable, states.LongHovered, events.LongHoverStart, events.LongHoverEnd)
	test(abilities.Slideable, states.Sliding, events.SlideStart, events.SlideStop)
	// test(abilities.Draggable, states.Dragging, events.DragStart, events.Drop)
	test(abilities.Focusable, states.Focused, events.Focus, events.FocusLost)
	test(abilities.Checkable, states.Checked, events.Click, events.Click)
}

func TestWidgetEventManager(t *testing.T) {
	b := NewBody()
	w := NewWidgetBase(b)

	assert.Equal(t, &w.Scene.Events, w.Events())

	AssertRender(t, b, "events/event-manager", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, w.Scene.RenderWindow().SystemWindow.Events(), w.SystemEvents())
		assert.Equal(t, w.Events().Clipboard(), w.Clipboard())
	})
}

func TestSystemEvents(t *testing.T) {
	b := NewBody()
	bt := NewButton(b).SetText("Button")

	AssertRender(t, b, "events/system-events", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		bt.SystemEvents().MouseButton(events.MouseDown, events.Left, image.Pt(20, 20), 0)
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		expect := states.States(1 << states.Displayable)
		expect.SetFlag(true, states.Active, states.Attended)
		assert.Equal(t, expect, bt.Styles.State)
	})
}

func TestWidgetPrev(t *testing.T) {
	b := NewBody()
	NewTextField(b).AddClearButton()
	NewTextField(b).SetLeadingIcon(icons.Search)
	lt := NewTextField(b)
	b.UpdateTree()

	paths := []string{
		"/body scene/body/text-field-1/lead-icon/icon",
		"/body scene/body/text-field-1/lead-icon",
		"/body scene/body/text-field-1",
		"/body scene/body/text-field-0/trail-icon/icon",
		"/body scene/body/text-field-0/trail-icon",
		"/body scene/body/text-field-0/trail-icon-stretch",
		"/body scene/body/text-field-0",
		"/body scene/body",
		"/body scene",
	}
	i := 0
	widgetPrevFunc(lt, func(w Widget) bool {
		have := w.AsTree().Path()
		want := paths[i]
		if have != want {
			t.Errorf("expected\n%s\n\tbut got\n%s", want, have)
		}
		i++
		return false
	})
}

func TestWidgetNext(t *testing.T) {
	b := NewBody()
	ft := NewTextField(b).AddClearButton()
	NewTextField(b).SetLeadingIcon(icons.Search)
	NewTextField(b)
	b.UpdateTree()

	paths := []string{
		"/body scene/body/text-field-0/trail-icon-stretch",
		"/body scene/body/text-field-0/trail-icon",
		"/body scene/body/text-field-0/trail-icon/icon",
		"/body scene/body/text-field-1",
		"/body scene/body/text-field-1/lead-icon",
		"/body scene/body/text-field-1/lead-icon/icon",
		"/body scene/body/text-field-2",
	}
	i := 0
	widgetNextFunc(ft, func(w Widget) bool {
		have := w.AsTree().Path()
		want := paths[i]
		if have != want {
			t.Errorf("expected\n%s\n\tbut got\n%s", want, have)
		}
		i++
		return false
	})
}

func ExampleWidgetBase_AddCloseDialog() {
	b := NewBody()
	b.AddCloseDialog(func(d *Body) bool {
		d.SetTitle("Are you sure?")
		NewText(d).SetType(TextSupporting).SetText("Are you sure you want to close the Cogent Core Demo?")
		d.AddBottomBar(func(bar *Frame) {
			d.AddOK(bar).SetText("Close").OnClick(func(e events.Event) {
				b.Scene.Close()
			})
		})
		return true
	})
	b.RunMainWindow()
}

// TestLongPressMenuThenClick tests that a click on a widget counts after a
// long press of it opened a menu under the pointer, as on mobile, which
// got the release. The long press was not ended, and the next press of
// the widget continued it, so that its click was lost.
func TestLongPressMenuThenClick(t *testing.T) {
	lpt := DynamicsSettings.LongPressTime
	DynamicsSettings.LongPressTime = 50 * time.Millisecond
	defer func() { DynamicsSettings.LongPressTime = lpt }()
	b := NewBody()
	bt := NewButton(b).SetText("Button")
	clicks := 0
	bt.OnClick(func(e events.Event) { clicks++ })
	var menu *Stage
	bt.On(events.LongPressStart, func(e events.Event) {
		menu = NewMenu(func(m *Scene, _ image.Point) {
			NewButton(m).SetText("Item")
		}, bt, bt.ContextMenuPos(e))
		menu.Run()
	})
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		bb := bt.Geom.TotalBBox
		b.AsyncUnlock()
		pt := bb.Min.Add(bb.Size().Div(2))
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		require.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return menu != nil
		}, 2*time.Second, 10*time.Millisecond, "the long press opens the menu")
		time.Sleep(100 * time.Millisecond)
		src.MouseButton(events.MouseUp, events.Left, pt, 0) // (to the menu)
		time.Sleep(100 * time.Millisecond)
		b.AsyncLock()
		menu.ClosePopup()
		b.AsyncUnlock()
		time.Sleep(100 * time.Millisecond)
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		src.MouseButton(events.MouseUp, events.Left, pt, 0)
		assert.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return clicks == 1
		}, 2*time.Second, 10*time.Millisecond, "the click counts")
	})
}

// TestLongPressMenuNotActive tests that a button is not left styled as
// pressed (active) after a long press of it opens a menu, which is then
// closed by clicking off of it (#1514).
func TestLongPressMenuNotActive(t *testing.T) {
	lpt := DynamicsSettings.LongPressTime
	DynamicsSettings.LongPressTime = 50 * time.Millisecond
	defer func() { DynamicsSettings.LongPressTime = lpt }()
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300)) })
	bt := NewButton(b).SetText("Button")
	var menu *Stage
	bt.On(events.LongPressStart, func(e events.Event) {
		menu = NewMenu(func(m *Scene, _ image.Point) {
			NewButton(m).SetText("Item")
		}, bt, bt.ContextMenuPos(e))
		menu.Run()
	})
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		bb := bt.Geom.TotalBBox
		b.AsyncUnlock()
		pt := bb.Min.Add(bb.Size().Div(2))
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		require.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return menu != nil
		}, 2*time.Second, 10*time.Millisecond, "the long press opens the menu")
		time.Sleep(100 * time.Millisecond)
		src.MouseButton(events.MouseUp, events.Left, pt, 0) // (to the menu)
		time.Sleep(100 * time.Millisecond)
		off := image.Pt(280, 280) // (off of the menu)
		src.MouseButton(events.MouseDown, events.Left, off, 0)
		src.MouseButton(events.MouseUp, events.Left, off, 0)
		time.Sleep(200 * time.Millisecond)
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, bt.StateIs(states.Active), "not active")
	})
}

// TestLongPressMenuHeader tests that the context menu that a long press
// opens on mobile has the tooltip of the widget as its header, at its top
// and not focused, and that no tooltip is shown as well (#1386).
func TestLongPressMenuHeader(t *testing.T) {
	b := NewBody()
	bt := NewButton(b).SetText("Button").SetTooltip("The tooltip of the button")
	bt.AddContextMenu(func(m *Scene, _ image.Point) {
		NewButton(m).SetText("Item")
	})
	RenderImage(b, Locked(b, func() {
		e := events.NewMouse(events.LongPressStart, 0, bt.Geom.TotalBBox.Min.Add(image.Pt(2, 2)), 0)
		bt.longPressContextMenu(e)
		pops := b.Scene.Stage.popups
		top := pops.top()
		require.NotNil(t, top)
		require.Equal(t, MenuStage, top.Type, "the context menu is open, not a tooltip")
		hd, ok := top.Scene.Child(0).(*Text)
		require.True(t, ok, "the header is the first child")
		assert.Equal(t, "The tooltip of the button", hd.Text)
		assert.IsType(t, &Separator{}, top.Scene.Child(1))
		assert.NotEqual(t, Widget(hd), top.Scene.Events.startFocus, "the header is not focused")
		assert.Equal(t, "", menuHeader)

		// without a tooltip, there is no header
		top.ClosePopup()
		bt.SetTooltip("")
		bt.longPressContextMenu(e)
		top = pops.top()
		require.NotNil(t, top)
		_, ok = top.Scene.Child(0).(*Text)
		assert.False(t, ok, "no header")
	}))
}

// TestUnderMouse tests that a widget is under the mouse when the last mouse
// event of its scene is over it or a widget in it, and not otherwise.
func TestUnderMouse(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Direction = styles.Row })
	left := NewFrame(b)
	right := NewFrame(b)
	inner := NewFrame(left)
	for _, fr := range []*Frame{right, inner} {
		fr.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(50)) })
	}
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, left.UnderMouse(), "before any mouse event")
		move := func(w Widget) {
			bb := w.AsWidget().Geom.TotalBBox
			e := events.NewMouse(events.MouseMove, events.NoButton, bb.Min.Add(bb.Size().Div(2)), 0)
			e.SetLocalOff(image.Point{})
			b.Scene.Events.handleEvent(e)
		}
		move(inner)
		assert.True(t, inner.UnderMouse())
		assert.True(t, left.UnderMouse(), "the widget that it is in")
		assert.False(t, right.UnderMouse())
		move(right)
		assert.False(t, left.UnderMouse())
		assert.True(t, right.UnderMouse())
	})
}

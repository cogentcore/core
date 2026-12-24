// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInheritEnabled tests that the widgets in a widget that is not enabled
// are not either, at any depth, and that their own setting applies again
// when it is.
func TestInheritEnabled(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	in := NewFrame(fr)
	bt := NewButton(in).SetText("On")
	off := NewButton(in).SetText("Off")
	off.SetEnabled(false)
	out := NewButton(b).SetText("Out")
	clicked := 0
	bt.OnClick(func(e events.Event) { clicked++ })
	lock := func(f func()) {
		b.AsyncLock()
		defer b.AsyncUnlock()
		f()
	}
	// click clicks on the button with the mouse, and tests how many clicks
	// it got in all.
	click := func(want int) {
		var p image.Point
		lock(func() { p = bt.winBBox().Min.Add(bt.winBBox().Max).Div(2) })
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, events.Left, p, 0)
		src.MouseButton(events.MouseUp, events.Left, p, 0)
		time.Sleep(100 * time.Millisecond)
		lock(func() { assert.Equal(t, want, clicked) })
	}
	RenderImage(b, func() {}, func() {
		click(1)
		lock(func() {
			fr.SetEnabled(false).Restyle()
			assert.True(t, in.IsDisabled())
			assert.True(t, bt.IsDisabled())
			assert.True(t, off.IsDisabled())
			assert.False(t, out.IsDisabled())
			assert.Equal(t, float32(0.38), bt.Styles.Opacity)
			assert.False(t, tabFocusable(bt))
		})
		click(1)
		lock(func() {
			bt.SetEnabled(true).Update() // still in one that is not
			assert.True(t, bt.IsDisabled())

			fr.SetEnabled(true).Restyle()
			assert.False(t, bt.IsDisabled())
			assert.True(t, off.IsDisabled())
			assert.Equal(t, float32(1), bt.Styles.Opacity)
		})
		click(2)
	})
}

// TestInheritEnabledStyler tests that being enabled is inherited
// when it is set in a styler of the parent.
func TestInheritEnabledStyler(t *testing.T) {
	b := NewBody()
	on := false
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) { s.SetEnabled(on) })
	bt := NewButton(fr).SetText("Button")
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, bt.IsDisabled())
		on = true
		fr.Restyle()
		assert.False(t, bt.IsDisabled())
	})
}

// TestDisabledSelected tests that what is selected in a disabled widget is
// still shown, as the current one of disabled tabs.
func TestDisabledSelected(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	ts.NewTab("First")
	ts.NewTab("Second")
	ts.SetEnabled(false)
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		for i, sel := range []bool{true, false} {
			_, tb := ts.TabAtIndex(i)
			assert.True(t, tb.IsDisabled())
			assert.Equal(t, sel, tb.Styles.Background == colors.Scheme.Select.Container)
		}
	})
}

// TestInheritReadOnly tests that the widgets in a read-only widget are
// read-only, including those that make widgets, as a [Form], from the
// first time that they do.
func TestInheritReadOnly(t *testing.T) {
	type data struct {
		Name  string
		On    bool
		Items []string
	}
	b := NewBody()
	fr := NewFrame(b)
	fr.SetReadOnly(true)
	tf := NewTextField(fr).SetText("text")
	fm := NewForm(fr).SetStruct(&data{Name: "name", Items: []string{"a", "b"}})
	list := NewInlineList(fr).SetSlice(&[]int{1, 2})
	bt := NewButton(fr).SetText("Button")
	clicked := false
	bt.OnClick(func(e events.Event) { clicked = true })
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, tf.IsReadOnly())
		assert.False(t, tf.IsDisabled())
		assert.False(t, tf.AbilityIs(abilities.Focusable))
		n := 0
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			n++
			assert.True(t, cwb.IsReadOnly(), cwb.Path())
			return true
		})
		assert.Greater(t, n, 6)
		assert.Equal(t, 2, list.NumChildren(), "no button for adding items")
		bt.Send(events.Click) // a button can still be pressed
		assert.True(t, clicked)

		fr.SetReadOnly(false).Update()
		assert.False(t, tf.IsReadOnly())
		assert.True(t, tf.AbilityIs(abilities.Focusable))
		values := 0
		for _, kid := range fm.Children {
			if strings.HasPrefix(kid.AsTree().Name, "value-") {
				values++
				assert.False(t, AsWidget(kid).IsReadOnly(), kid.AsTree().Name)
			}
		}
		assert.Equal(t, 3, values)
		assert.Greater(t, list.NumChildren(), 2)
	})
}

// TestReadOnlyControls tests that the controls that do not change the content
// of a read-only widget still work: its scrollbars, its handles, and the
// branches of the trees.
func TestReadOnlyControls(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.SetReadOnly(true)
	sc := NewFrame(fr)
	sc.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Y = styles.OverflowAuto
		s.Max.Y.Dp(100)
	})
	NewFrame(sc).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(100), units.Dp(400)) })
	sp := NewSplits(fr)
	NewText(sp).SetText("A")
	NewText(sp).SetText("B")
	tr := NewTree(fr)
	NewTree(tr)
	items := []*readOnlyItem{{Name: "a", Kids: []*readOnlyItem{{Name: "b"}}}}
	tt := NewTreeTable(fr).SetItems(&items)
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sb := sc.Scrolls[math32.Y]
		require.NotNil(t, sb)
		assert.False(t, sb.IsReadOnly())
		sc.SetEnabled(false).Restyle()
		sb.Style()
		assert.False(t, sb.IsDisabled())
		sp.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if h, ok := cw.(*Handle); ok {
				assert.False(t, h.IsReadOnly())
			}
			return true
		})
		assert.True(t, tr.IsReadOnly())
		assert.False(t, tr.Closed)
		require.NotNil(t, tr.Branch)
		assert.True(t, tr.Branch.AbilityIs(abilities.Activatable))

		var branch *Switch
		tt.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if sw, ok := cw.(*Switch); ok && cwb.Name == "branch" && branch == nil {
				branch = sw
			}
			return true
		})
		if assert.NotNil(t, branch) {
			assert.False(t, branch.IsReadOnly())
			assert.True(t, tt.IsReadOnly())
		}
	}, func() {
		// the branch opens and closes with the mouse
		src := b.Scene.RenderWindow().SystemWindow.Events()
		for _, closed := range []bool{true, false} {
			b.AsyncLock()
			bb := tr.Branch.winBBox()
			b.AsyncUnlock()
			p := bb.Min.Add(bb.Max).Div(2)
			src.MouseButton(events.MouseDown, events.Left, p, 0)
			src.MouseButton(events.MouseUp, events.Left, p, 0)
			time.Sleep(700 * time.Millisecond) // (not a double click)
			b.AsyncLock()
			assert.Equal(t, closed, tr.Closed)
			assert.Equal(t, !closed, tr.Branch.StateIs(states.Checked))
			b.AsyncUnlock()
		}
	})
}

// readOnlyItem is an item of the tree table of [TestReadOnlyControls].
type readOnlyItem struct {
	Name string
	Kids []*readOnlyItem `treetable:"children"`
}

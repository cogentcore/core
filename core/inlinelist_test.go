// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"strconv"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInlineList(t *testing.T) {
	b := NewBody()
	NewInlineList(b).SetSlice(&[]int{1, 3, 5})
	AssertRender(t, b, "inline-list/basic")
}

func TestInlineListUpdate(t *testing.T) {
	b := NewBody()
	il := NewInlineList(b).SetSlice(&[]int{1, 2, 3})
	il.Update()
	il.SetSlice(&[]int{4, 5, 6})
	il.Update()
	AssertRender(t, b, "inline-list/update")
}

// TestInlineListItemMenu tests that the widgets in an item of an inline
// list, as the fields of a struct, have the context menu of the item, as
// for deleting it, once, also after updates.
func TestInlineListItemMenu(t *testing.T) {
	type labeled struct{ Label, Value string }
	items := []labeled{{"work", "a@x.test"}, {"home", "b@x.test"}}
	b := NewBody()
	il := NewInlineList(b).SetSlice(&items)
	RenderImage(b, Locked(b, func() {
		il.Update()
		il.Update()
		var tf *TextField
		for w := range il.Child(0).(Widget).AsWidget().AllWidgets() {
			if t, ok := w.(*TextField); ok && tf == nil {
				tf = t
			}
		}
		require.NotNil(t, tf, "a field of the first item")
		m := NewScene()
		tf.AsWidget().applyContextMenus(m, image.Point{})
		n := 0
		for w := range m.AllWidgets() {
			if bt, ok := w.(*Button); ok && bt.Text == "Delete" {
				n++
			}
		}
		assert.Equal(t, 1, n, "Delete, once")
		ButtonByText(m, "Delete").Send(events.Click)
		assert.Equal(t, []labeled{{"home", "b@x.test"}}, items, "the item deleted")
	}))
}

// TestInlineListWrapInForm tests that an inline list of text fields that
// wraps in a form fits in the width of its column: the text fields of each
// line grow only into the width left in their line (they grew to their
// max, wider than the form, with the width that the field of another line
// could not use, as the accounts in the settings of Cogent Mail).
func TestInlineListWrapInForm(t *testing.T) {
	type st struct {
		Accounts            []string
		LongerLabelOfAField string
	}
	v := &st{Accounts: []string{"someone8@gmail.com", "someone5@gmail.com", "someone.else@example.org"}}
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(600)
		s.Max.X.Dp(600)
	})
	tb := NewTabs(b)
	fr, _ := tb.NewTab("Tab")
	fm := NewForm(fr).SetStruct(v)
	RenderImage(b, Locked(b, func() {
		var il *InlineList
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if l, ok := cw.(*InlineList); ok {
				il = l
			}
			return il == nil
		})
		require.NotNil(t, il)
		assert.Greater(t, il.Geom.Size.Actual.Total.Y, float32(60), "wrapped")
		right := fr.Geom.Pos.Content.X + fr.Geom.Size.Actual.Content.X
		assert.LessOrEqual(t, fm.Geom.Pos.Total.X+fm.Geom.Size.Actual.Total.X, right+0.5, "the form fits")
		assert.LessOrEqual(t, il.Geom.Pos.Total.X+il.Geom.Size.Actual.Total.X, right+0.5, "the list fits")
	}))
}

// TestInlineListAddOpensDialog tests that adding an element to an inline
// list beyond the inline length, which would not be shown, opens the
// list in a dialog with the new element selected, and that adding one
// within the inline length does not.
func TestInlineListAddOpensDialog(t *testing.T) {
	n := 4 // (the default, which is not set when this test runs first)
	defer func(prev int) { AppearanceSettings.InlineLengths.Slice = prev }(AppearanceSettings.InlineLengths.Slice)
	AppearanceSettings.InlineLengths.Slice = n
	sl := make([]int, n-1)
	b := NewBody()
	il := NewInlineList(b).SetSlice(&sl)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	add := func() {
		b.AsyncLock()
		il.ChildByName("add-button").(*Button).Send(events.Click)
		b.AsyncUnlock()
		b.waitNoEvents(rw)
	}

	// up to the inline length: still shown inline, and focused
	add()
	b.AsyncLock()
	assert.Len(t, sl, n)
	assert.Equal(t, b.Scene, rw.mains.top().Scene, "no dialog")
	assert.Equal(t, il.ChildByName("value-"+strconv.Itoa(n-1)), b.Scene.Events.focus, "the new element is focused")
	b.AsyncUnlock()

	// beyond it: a dialog with the new element selected
	add()
	b.AsyncLock()
	assert.Len(t, sl, n+1)
	d := rw.mains.top().Scene
	require.NotEqual(t, b.Scene, d, "the dialog is open")
	ls := tree.ChildByType[*List](d.Body)
	require.NotNil(t, ls)
	assert.Equal(t, n, ls.selectedSliceRow)
	d.Close()
	b.AsyncUnlock()
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// TestInlineListFormSwitch tests that a slice field of a form that becomes
// longer than the inline length, by adding to its inline list, is shown with
// a list button once the dialog of the new element is closed, and with an
// inline list again once it is short enough.
func TestInlineListFormSwitch(t *testing.T) {
	type st struct{ Items []int }
	n := 4 // (the default, which is not set when this test runs first)
	defer func(prev int) { AppearanceSettings.InlineLengths.Slice = prev }(AppearanceSettings.InlineLengths.Slice)
	AppearanceSettings.InlineLengths.Slice = n
	v := &st{Items: make([]int, n)}
	b := NewBody()
	fm := NewForm(b).SetStruct(v)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	field := func() Widget {
		var w Widget
		for c := range fm.AllWidgets() {
			switch c.(type) {
			case *InlineList, *ListButton:
				if w == nil {
					w = c
				}
			}
		}
		return w
	}

	b.AsyncLock()
	il, ok := field().(*InlineList)
	require.True(t, ok, "an inline list at the inline length")
	il.ChildByName("add-button").(*Button).Send(events.Click)
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	b.AsyncLock()
	assert.Len(t, v.Items, n+1)
	d := rw.mains.top().Scene
	require.NotEqual(t, b.Scene, d, "the dialog is open")
	d.Close()
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	b.AsyncLock()
	lb, ok := field().(*ListButton)
	require.True(t, ok, "a list button beyond the inline length")
	v.Items = v.Items[:n]
	lb.SendChange()
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	b.AsyncLock()
	_, ok = field().(*InlineList)
	assert.True(t, ok, "an inline list again")
	b.AsyncUnlock()
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// TestInlineListInsertKeys tests that the Insert and InsertAfter keys
// (Control+I and Control+O) add an element before or after the one being
// edited, as in a [List], and focus it.
func TestInlineListInsertKeys(t *testing.T) {
	defer func(prev int) { AppearanceSettings.InlineLengths.Slice = prev }(AppearanceSettings.InlineLengths.Slice)
	AppearanceSettings.InlineLengths.Slice = 6
	sl := []string{"a", "b"}
	b := NewBody()
	il := NewInlineList(b).SetSlice(&sl)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	focused := func(idx int) bool { // once it is rendered
		return assert.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			w := il.ChildByName("value-" + strconv.Itoa(idx))
			return w != nil && b.Scene.Events.focus == w
		}, 5*time.Second, 10*time.Millisecond)
	}
	press := func(kf keymap.Functions) {
		rn, code, mods, err := kf.Chord().Decode()
		require.NoError(t, err)
		rw.SystemWindow.Events().KeyChord(rn, code, mods)
		b.waitNoEvents(rw)
	}
	b.AsyncLock()
	il.ChildByName("value-0").(Widget).AsWidget().SetFocus()
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	press(keymap.InsertAfter) // after a
	b.AsyncLock()
	assert.Equal(t, []string{"a", "", "b"}, sl)
	b.AsyncUnlock()
	assert.True(t, focused(1), "the new element after it")

	press(keymap.Insert) // before the new one
	b.AsyncLock()
	assert.Equal(t, []string{"a", "", "", "b"}, sl)
	b.AsyncUnlock()
	assert.True(t, focused(1), "the new element before it")

	il.SetReadOnly(true)
	press(keymap.InsertAfter)
	b.AsyncLock()
	assert.Len(t, sl, 4, "not when read-only")
	b.AsyncUnlock()

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"strconv"
	"testing"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChooser(t *testing.T) {
	b := NewBody()
	NewChooser(b).SetStrings("macOS", "Windows", "Linux")
	AssertRender(t, b, "chooser/basic")
}

func TestChooserClick(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(20), units.Em(10))
	})
	ch := NewChooser(b).SetStrings("macOS", "Windows", "Linux")
	AssertRender(t, b, "chooser/click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.Send(events.Click)
	})
}

func TestChooserItems(t *testing.T) {
	b := NewBody()
	ch := NewChooser(b).SetItems(
		ChooserItem{Value: "Computer", Icon: icons.Computer, Tooltip: "Use a computer"},
		ChooserItem{Value: "Phone", Icon: icons.Smartphone, Tooltip: "Use a phone"},
	)
	AssertRender(t, b, "chooser/items", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, "", ch.Tooltip)
		tt, _ := ch.WidgetTooltip(image.Point{})
		assert.Equal(t, "Use a computer", tt)
	})
}

func TestChooserPlaceholder(t *testing.T) {
	b := NewBody()
	NewChooser(b).SetPlaceholder("Choose a platform").SetStrings("macOS", "Windows", "Linux")
	AssertRender(t, b, "chooser/placeholder")
}

func TestChooserCurrentValue(t *testing.T) {
	b := NewBody()
	ch := NewChooser(b).SetStrings("Apple", "Orange", "Strawberry").SetCurrentValue("Orange")
	assert.Equal(t, 1, ch.CurrentIndex)
	assert.Equal(t, ChooserItem{Value: "Orange"}, ch.CurrentItem)
	AssertRender(t, b, "chooser/current-value")
}

func TestChooserOutlined(t *testing.T) {
	b := NewBody()
	NewChooser(b).SetType(ChooserOutlined).SetStrings("Apple", "Orange", "Strawberry")
	AssertRender(t, b, "chooser/outlined")
}

func TestChooserIcon(t *testing.T) {
	b := NewBody()
	NewChooser(b).SetIcon(icons.Sort).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/icon")
}

func TestChooserEditable(t *testing.T) {
	b := NewBody()
	NewChooser(b).SetEditable(true).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/editable")
}

func TestChooserEditableClick(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(20), units.Em(10))
	})
	ch := NewChooser(b).SetEditable(true).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/editable-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.Send(events.Click)
	})
}

func TestChooserEditableTextFieldClick(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(20), units.Em(10))
	})
	ch := NewChooser(b).SetEditable(true).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/editable-text-field-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.textField.Send(events.Click)
	})
}

func TestChooserAllowNewClick(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(20), units.Em(10))
	})
	ch := NewChooser(b).SetAllowNew(true).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/allow-new-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.Send(events.Click)
	})
}

func TestChooserEditableAllowNewClick(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(20), units.Em(10))
	})
	ch := NewChooser(b).SetEditable(true).SetAllowNew(true).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/editable-allow-new-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.Send(events.Click)
	})
}

func TestChooserEditableAllowNewTextFieldClick(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(20), units.Em(10))
	})
	ch := NewChooser(b).SetEditable(true).SetAllowNew(true).SetStrings("Newest", "Oldest", "Popular")
	AssertRender(t, b, "chooser/editable-allow-new-text-field-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.textField.HandleEvent(events.NewKey(events.KeyChord, 'O', 0, 0))
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.textField.Send(events.Click)
	})
}

func TestChooserChange(t *testing.T) {
	b := NewBody()
	ch := NewChooser(b).SetStrings("Newest", "Oldest", "Popular")
	index := -1
	item := ChooserItem{}
	ch.OnChange(func(e events.Event) {
		index = ch.CurrentIndex
		item = ch.CurrentItem
	})
	AssertRender(t, b, "chooser/change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch.selectItemEvent(1)
		assert.Equal(t, 1, index)
		assert.Equal(t, ChooserItem{Value: "Oldest"}, item)
	})
}

// TestChooserKeyFunctions tests that a chooser of key functions, as in the
// key map editor, shows the names of the functions, not their key chords
// (#1840).
func TestChooserKeyFunctions(t *testing.T) {
	ch := NewChooser(NewBody()).SetEnum(keymap.MoveUp)
	assert.Equal(t, "Move up", ch.Items[keymap.MoveUp].Text)
	assert.Equal(t, "Copy", ch.Items[keymap.Copy].Text)
}

// TestChooserMenuScroll tests that the menu of a chooser with more items
// than it shows opens scrolled to the current item.
func TestChooserMenuScroll(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(300))
	})
	items := make([]string, 40)
	for i := range items {
		items[i] = "Item " + strconv.Itoa(i)
	}
	ch := NewChooser(b).SetStrings(items...)
	ch.SetCurrentIndex(35)
	RenderImage(b, Locked(b, func() {
		ch.Send(events.Click)
	}), func() {}, Locked(b, func() {
		menu := TopScene(b)
		require.NotEqual(t, b.Scene, menu, "the menu")
		for i, visible := range map[int]bool{0: false, 35: true} {
			bt := menu.Child(i).(*Button)
			assert.Equal(t, items[i], bt.Text)
			assert.Equal(t, visible, !bt.Geom.TotalBBox.Empty(), bt.Text)
		}
	}))
}

// TestChooserEditableUpdate tests that an update of an editable chooser
// keeps the text being typed, as when the window of the menu search is
// updated just after it is shown, and that a change of its value is shown.
func TestChooserEditableUpdate(t *testing.T) {
	b := NewBody()
	ch := NewChooser(b).SetEditable(true).SetStrings("Newest", "Oldest", "Popular")
	RenderImage(b, Locked(b, func() {
		tf := ch.textField
		tf.SetFocus()
		TypeText(tf, "Old")
		ch.Update()
		assert.Equal(t, "Old", string(tf.editText))
		assert.Equal(t, 3, tf.CursorPos())
		assert.True(t, tf.Edited())

		ch.selectItemEvent(2)
		assert.Equal(t, "Popular", string(tf.editText), "chosen")
		TypeText(tf, "x")
		ch.selectItemEvent(2)
		assert.Equal(t, "Popular", string(tf.editText), "the same one chosen again")
	}))
}

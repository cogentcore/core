// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSwitches(t *testing.T) {
	b := NewBody()
	NewSwitches(b).SetStrings("Go", "Python", "C++")
	AssertRender(t, b, "switches/basic")
}

func TestSwitchesItems(t *testing.T) {
	b := NewBody()
	sw := NewSwitches(b).SetItems(
		SwitchItem{Value: "Go", Tooltip: "Elegant, fast, and easy-to-use"},
		SwitchItem{Value: "Python", Tooltip: "Slow and duck-typed"},
		SwitchItem{Value: "C++", Tooltip: "Hard to use and slow to compile"},
	)
	AssertRender(t, b, "switches/items", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, "Slow and duck-typed", sw.Child(1).(Widget).AsWidget().Tooltip)
	})
}

func TestSwitchesMutex(t *testing.T) {
	b := NewBody()
	sw := NewSwitches(b).SetMutex(true).SetStrings("Go", "Python", "C++")
	AssertRender(t, b, "switches/mutex", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sw.Child(0).(Widget).AsWidget().Send(events.Click)
		sw.Child(1).(Widget).AsWidget().Send(events.Click)
		assert.Equal(t, "Python", sw.SelectedItem().Value)
		assert.Equal(t, "Python", sw.SelectedItem().getText())
		assert.Equal(t, []SwitchItem{{Value: "Python"}}, sw.SelectedItems())
	})
}

func TestSwitchesChips(t *testing.T) {
	b := NewBody()
	NewSwitches(b).SetType(SwitchChip).SetStrings("Go", "Python", "C++")
	AssertRender(t, b, "switches/chips")
}

func TestSwitchesCheckboxes(t *testing.T) {
	b := NewBody()
	NewSwitches(b).SetType(SwitchCheckbox).SetStrings("Go", "Python", "C++")
	AssertRender(t, b, "switches/checkboxes")
}

func TestSwitchesRadioButtons(t *testing.T) {
	b := NewBody()
	NewSwitches(b).SetType(SwitchRadioButton).SetStrings("Go", "Python", "C++")
	AssertRender(t, b, "switches/radio-buttons")
}

func TestSwitchesSegmentedButtons(t *testing.T) {
	b := NewBody()
	NewSwitches(b).SetType(SwitchSegmentedButton).SetStrings("Go", "Python", "C++")
	AssertRender(t, b, "switches/segmented-buttons")
}

func TestSwitchesChange(t *testing.T) {
	b := NewBody()
	sw := NewSwitches(b).SetStrings("Go", "Python", "C++")
	selected := []SwitchItem{}
	sw.OnChange(func(e events.Event) {
		selected = sw.SelectedItems()
	})
	AssertRender(t, b, "switches/change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sw.Child(0).(Widget).AsWidget().Send(events.Click)
		sw.Child(2).(Widget).AsWidget().Send(events.Click)
		assert.Equal(t, []SwitchItem{{Value: "Go"}, {Value: "C++"}}, selected)
	})
}

// TestSwitchesMutexDeselect tests that clicking the selected item of a
// Mutex Switches keeps it selected, so that SelectedItem is never nil
// in OnChange (#1291).
func TestSwitchesMutexDeselect(t *testing.T) {
	b := NewBody()
	sw := NewSwitches(b).SetType(SwitchSegmentedButton).SetStrings("Go", "Python", "C++")
	sw.Mutex = true
	sw.SelectValue("Go")
	var selected *SwitchItem
	sw.OnChange(func(e events.Event) {
		selected = sw.SelectedItem()
	})
	RenderImage(b, Locked(b, func() {
		sw.Child(0).(Widget).AsWidget().Send(events.Click)
		if assert.NotNil(t, selected) {
			assert.Equal(t, "Go", selected.Value)
		}
		assert.True(t, sw.Child(0).(*Switch).IsChecked(), "still shown as selected")
	}))
}

// TestSwitchesSegmentedColumn tests that the buttons of a column of
// segmented buttons have a blank icon when off, so that they are all of the
// same width, from their first update.
func TestSwitchesSegmentedColumn(t *testing.T) {
	b := NewBody()
	sw := NewSwitches(b).SetType(SwitchSegmentedButton).SetStrings("AM", "PM")
	sw.Styler(func(s *styles.Style) { s.Direction = styles.Column })
	b.UpdateTree()
	require.Equal(t, 2, sw.NumChildren())
	for i := range 2 {
		assert.Equal(t, icons.Blank, sw.Child(i).(*Switch).IconOff)
	}
}

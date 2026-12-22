// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package systray

import (
	"image"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
)

// TestMenuItems tests the items made from the buttons and separators of
// a menu, with their states and submenus, and that choosing one runs the
// OnClick handlers of its button.
func TestMenuItems(t *testing.T) {
	shown := 0
	its := menuItems(func(m *core.Scene) {
		core.NewButton(m).SetText("Show").SetTooltip("Shows the window").
			OnClick(func(e events.Event) { shown++ })
		core.NewSeparator(m)
		core.NewButton(m).SetText("Disabled").SetEnabled(false)
		cb := core.NewButton(m).SetText("Option")
		cb.Styler(func(s *styles.Style) { s.SetAbilities(true, checkable) })
		cb.SetState(true, checked)
		core.NewButton(m).SetText("More").SetMenu(func(m *core.Scene, pos image.Point) {
			core.NewButton(m).SetText("Inner")
		})
		core.NewText(m).SetText("not an item")
	})
	if assert.Len(t, its, 5) {
		assert.Equal(t, "Show", its[0].text)
		assert.Equal(t, "Shows the window", its[0].tooltip)
		assert.True(t, its[1].separator)
		assert.True(t, its[2].disabled)
		assert.True(t, its[3].checkable)
		assert.True(t, its[3].checked)
		assert.False(t, its[0].checkable)
		if assert.Len(t, its[4].items, 1) {
			assert.Equal(t, "Inner", its[4].items[0].text)
		}
		its[0].button.Send(events.Click)
		assert.Equal(t, 1, shown)
		its[3].button.Send(events.Click)
		assert.False(t, its[3].button.StateIs(checked), "clicking a checkable item toggles it")
	}
	assert.Nil(t, menuItems(nil))
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package styles

import (
	"testing"

	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"github.com/stretchr/testify/assert"
)

// TestInheritAbilities tests that an element is only enabled and editable
// if its parent is, keeping its own setting, including when it is reset.
func TestInheritAbilities(t *testing.T) {
	p, s := NewStyle(), NewStyle()
	s.SetAbilities(true, abilities.Focusable)
	p.SetEnabled(false)
	s.InheritAbilities(p)
	assert.False(t, s.IsEnabled())
	assert.True(t, s.IsEditable())
	assert.True(t, s.IsReadOnly())
	assert.True(t, s.AbilityIs(abilities.Focusable), "not inherited")

	s.SetEnabled(true) // not if the parent is not
	assert.False(t, s.IsEnabled())
	s.SetAbilities(true, abilities.Enabled, abilities.Hoverable)
	assert.False(t, s.IsEnabled())
	assert.True(t, s.AbilityIs(abilities.Hoverable))
	s.Reset()
	assert.False(t, s.IsEnabled())
	p.SetEnabled(true)
	s.InheritAbilities(p)
	assert.True(t, s.IsEnabled())

	// its own setting is kept
	s.SetReadOnly(true)
	p.SetReadOnly(true)
	s.InheritAbilities(p)
	p.SetReadOnly(false)
	s.InheritAbilities(p)
	assert.False(t, s.IsEditable())
	s.SetState(true, states.Selected)
	s.Reset()
	assert.False(t, s.IsEditable())
	assert.True(t, s.Is(states.Selected))
	assert.Equal(t, abilities.Defaults&^(1<<abilities.Editable), s.Abilities)
	s.SetReadOnly(false)
	assert.True(t, s.IsEditable())

	// one that does not inherit it
	s.SetInherited(false, abilities.Editable)
	p.SetReadOnly(true)
	p.SetEnabled(false)
	s.InheritAbilities(p)
	assert.True(t, s.IsEditable())
	assert.False(t, s.IsEnabled())
	s.SetInherited(true, abilities.Editable)
	s.InheritAbilities(p)
	assert.False(t, s.IsEditable())
	s.InheritAbilities(nil) // no parent
	assert.Equal(t, abilities.Defaults, s.Abilities)
}

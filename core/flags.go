// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cogentcore.org/core/enums"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
)

// StateIs returns whether the widget has the given [states.States] flag set.
func (wb *WidgetBase) StateIs(state states.States) bool {
	// This is equivalent to [states.States.HasFlag] without converting the
	// flag to an [enums.BitFlag], since it is called very frequently.
	return wb.Styles.State&(1<<uint32(state)) != 0
}

// AbilityIs returns whether the widget has the given [abilities.Abilities] flag set.
func (wb *WidgetBase) AbilityIs(able abilities.Abilities) bool {
	return wb.Styles.Abilities.HasFlag(able)
}

// SetState sets the given [states.State] flags to the given value.
func (wb *WidgetBase) SetState(on bool, state ...states.States) *WidgetBase {
	bfs := make([]enums.BitFlag, len(state))
	for i, st := range state {
		bfs[i] = st
	}
	wb.Styles.State.SetFlag(on, bfs...)
	return wb
}

// SetSelected sets the [states.Selected] flag to given value for the entire Widget
// and calls [WidgetBase.Restyle] to apply any resultant style changes.
func (wb *WidgetBase) SetSelected(sel bool) *WidgetBase {
	wb.SetState(sel, states.Selected)
	wb.Restyle()
	return wb
}

// CanFocus returns whether this node can receive keyboard focus.
func (wb *WidgetBase) CanFocus() bool {
	return wb.Styles.Abilities.HasFlag(abilities.Focusable)
}

// SetEnabled sets the [abilities.Enabled] ability to the given value:
// a widget that is not enabled (disabled) displays grayed out, and the
// user cannot interact with it. It is kept as the widget is styled again.
// The widgets in it are not enabled either, whatever their own setting is,
// once they are styled, as with [WidgetBase.Update] or [WidgetBase.Restyle].
func (wb *WidgetBase) SetEnabled(enabled bool) *WidgetBase {
	wb.Styles.SetEnabled(enabled)
	return wb
}

// IsDisabled returns whether this widget does not have the
// [abilities.Enabled] ability, itself or because a widget that it is in
// does not. If so, behave and style appropriately.
func (wb *WidgetBase) IsDisabled() bool {
	return !wb.Styles.IsEnabled()
}

// IsReadOnly returns whether the user cannot edit this widget: it does
// not have the [abilities.Editable] ability, or is disabled
// (see [WidgetBase.IsDisabled]).
func (wb *WidgetBase) IsReadOnly() bool {
	return wb.Styles.IsReadOnly()
}

// SetReadOnly turns off the [abilities.Editable] ability if the given
// value is true, and on otherwise. It is kept as the widget is styled again.
// The widgets in it are read-only too, whatever their own setting is,
// once they are styled, as with [WidgetBase.Update] or [WidgetBase.Restyle],
// except for those that do not inherit it (see [styles.Style.SetInherited]).
func (wb *WidgetBase) SetReadOnly(ro bool) *WidgetBase {
	wb.Styles.SetReadOnly(ro)
	return wb
}

// HasStateWithin returns whether this widget or any
// of its children have the given state flag.
func (wb *WidgetBase) HasStateWithin(state states.States) bool {
	got := false
	for _, cwb := range wb.AllWidgets() {
		if cwb.StateIs(state) {
			got = true
			break
		}
	}
	return got
}

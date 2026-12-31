// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package abilities provides the abilities of widgets: what they can do,
// as be pressed, focused, or scrolled.
package abilities

//go:generate core generate

import "cogentcore.org/core/enums"

// Abilities represent abilities of GUI elements to take on different States,
// and are aligned with the States flags.  All elements can be disabled.
// These correspond to some of the global attributes in CSS:
// https://developer.mozilla.org/en-US/docs/Web/HTML/Global_attributes
type Abilities int32 //enums:bitflag

const (
	// Selectable means it can be Selected
	Selectable Abilities = iota

	// Activatable means it can be made Active by pressing down on it,
	// which gives it a visible state layer color change.
	// This also implies Clickable, receiving Click events when
	// the user executes a mouse down and up event on the same element.
	Activatable

	// Clickable means it can be Clicked, receiving Click events when
	// the user executes a mouse down and up event on the same element,
	// but otherwise does not change its rendering when pressed
	// (as Activatable does).  Use this for items that are more passively
	// clickable, such as frames or tables, whereas e.g., a Button is
	// Activatable.
	Clickable

	// DoubleClickable indicates that an element does something different
	// when it is clicked on twice in a row.
	DoubleClickable

	// TripleClickable indicates that an element does something different
	// when it is clicked on three times in a row.
	TripleClickable

	// RepeatClickable indicates that an element should receive repeated
	// click events when the pointer is held down on it.
	RepeatClickable

	// LongPressable indicates that an element can be LongPressed.
	LongPressable

	// Draggable means it can be Dragged
	Draggable

	// Droppable means it can receive DragEnter, DragLeave, and Drop events
	// (not specific to current Drag item, just generally).
	Droppable

	// Slideable means it has a slider element that can be dragged
	// to change value.  Cannot be both Draggable and Slideable.
	Slideable

	// Checkable means it can be Checked.
	Checkable

	// Scrollable means it can be Scrolled.
	Scrollable

	// Focusable means it can be Focused: capable of receiving and
	// processing key events directly and typically changing the
	// style when focused to indicate this property to the user.
	Focusable

	// Hoverable means it can be Hovered.
	Hoverable

	// LongHoverable means it can be LongHovered.
	LongHoverable

	// ScrollableUnattended means it can be Scrolled and Slided without
	// Focused or Attended state. This is true by default only for Frames.
	ScrollableUnattended

	// SlidePriority means that sliding it has priority over other actions
	// of the mouse, such as the dragging of the widgets around it, however
	// long the mouse is pressed before it moves. It is for controls for
	// sliding, such as [core.Handle] and [core.Slider], unlike other
	// sliding, such as the selection of text, which gives way to dragging,
	// except in a widget that has the focus, as a text field being edited.
	SlidePriority

	// NoPointerEvents means that it does not get the events of the mouse,
	// which go to the widgets under it, as for pointer-events: none in CSS
	// (as transparent overlays over buttons). The widgets in it still get them, unless they have it too.
	NoPointerEvents

	// SkipTab means that it and the widgets in it are skipped when moving
	// the focus with Tab and Shift+Tab, but can still be focused by
	// clicking them (or by code), as for the less used fields of a form
	// (see the tab:"-" tag of [core.Form]).
	SkipTab

	// Enabled means that the user can interact with it at all: a widget that
	// is not Enabled (disabled) displays (grayed out), but does not get
	// events and cannot be focused or selected. It is set by default
	// (see [Defaults]), and kept as the widget is styled again, so it can be
	// set by code (as with core.WidgetBase.SetEnabled) or in a styler.
	// It is inherited: a widget is not Enabled if one that it is in is not.
	Enabled

	// Editable means that the user can change the value or the content of
	// it, as typing in a text field. A widget that is not Editable
	// (read-only) can still be selected, and a button that is not Editable
	// can still be pressed. It is set by default (see [Defaults]), and kept
	// as the widget is styled again, so it can be set by code (as with
	// core.WidgetBase.SetReadOnly) or in a styler. It is inherited: a widget
	// is not Editable if one that it is in is not, except for controls that
	// do not change its content, as those for scrolling it.
	Editable

	// WindowDrag means that dragging it moves its window, on desktop
	// platforms, as with the title bar of a window, such as for a custom
	// title bar of a [core.Stage.Borderless] window. A double click on it
	// maximizes the window, or restores it if it is maximized.
	WindowDrag

	// Translate means that the text that it displays is translated to the
	// language of the user, if there is a translation of it (see
	// [cogentcore.org/core/base/translate]). It is set by default (see
	// [Defaults]), and it is inherited: the text of a widget is not translated
	// if that of one that it is in is not. It is turned off for widgets that
	// display data, as the rows of lists and tables, trees, and content, as a
	// file named Open is not to be translated.
	Translate
)

// Defaults are the abilities that all widgets have unless they are turned
// off, that are kept as a widget is styled again, and that are inherited:
// [Enabled], [Editable] and [Translate].
const Defaults = Abilities(1<<Enabled | 1<<Editable | 1<<Translate)

var (
	// Pressable is the list of abilities that makes something Pressable
	Pressable = []Abilities{Selectable, Activatable, DoubleClickable, TripleClickable, Draggable, Slideable, Checkable, Clickable}

	// pressableMask has the bits of all of the Pressable abilities set.
	pressableMask = func() Abilities {
		var m Abilities
		for _, ab := range Pressable {
			m |= 1 << ab
		}
		return m
	}()
)

// Is is a shortcut for HasFlag for Abilities
func (ab *Abilities) Is(flag enums.BitFlag) bool {
	return ab.HasFlag(flag)
}

// IsPressable returns true when an element is Selectable, Activatable,
// DoubleClickable, Draggable, Slideable, or Checkable
func (ab *Abilities) IsPressable() bool {
	return *ab&pressableMask != 0
}

// IsHoverable is true for both Hoverable and LongHoverable
func (ab *Abilities) IsHoverable() bool {
	return ab.HasFlag(Hoverable) || ab.HasFlag(LongHoverable)
}

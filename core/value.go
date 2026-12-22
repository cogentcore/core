// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"reflect"
	"strings"

	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
)

// Value is a widget that has an associated value representation.
// It can be bound to a value using [Bind].
type Value interface {
	Widget

	// WidgetValue returns the pointer to the associated value of the widget.
	WidgetValue() any
}

// ValueSetter is an optional interface that [Value]s can implement
// to customize how the associated widget value is set from the given value.
type ValueSetter interface {

	// SetWidgetValue sets the associated widget value from the given value.
	SetWidgetValue(value any) error
}

// OnBinder is an optional interface that [Value]s can implement to
// do something when the widget is bound to the given value.
type OnBinder interface {

	// OnBind is called when the widget is bound to the given value
	// with the given optional struct tags.
	OnBind(value any, tags reflect.StructTag)
}

// Bind binds the given value to the given [Value] such that the values of
// the two will be linked and updated appropriately after [events.Change] events
// and during [WidgetBase.UpdateWidget]. It returns the widget to enable method chaining.
// It also accepts an optional [reflect.StructTag], which is used to set properties
// of certain value widgets.
func Bind[T Value](value any, vw T, tags ...string) T {
	// TODO: make tags be reflect.StructTag (yaegi did not support that)
	wb := vw.AsWidget()
	alreadyBound := wb.ValueUpdate != nil
	wb.ValueUpdate = func() {
		if vws, ok := any(vw).(ValueSetter); ok {
			ErrorSnackbar(vw, vws.SetWidgetValue(value))
		} else {
			ErrorSnackbar(vw, reflectx.SetRobust(vw.WidgetValue(), value))
		}
	}
	wb.ValueOnChange = func() {
		ErrorSnackbar(vw, reflectx.SetRobust(value, vw.WidgetValue()))
	}
	if alreadyBound {
		ResetWidgetValue(vw)
	}
	wb.ValueTitle = labels.FriendlyTypeName(reflectx.NonPointerType(reflect.TypeOf(value)))
	if ob, ok := any(vw).(OnBinder); ok {
		tag := reflect.StructTag("")
		if len(tags) > 0 {
			tag = reflect.StructTag(tags[0])
		}
		ob.OnBind(value, tag)
	}
	wb.ValueUpdate() // we update it with the initial value immediately
	return vw
}

// ResetWidgetValue resets the [Value] if it was already bound to another value previously.
// We first need to reset the widget value to zero to avoid any issues with the pointer
// from the old value persisting and being updated. For example, that issue happened
// with slice and map pointers persisting in forms when a new struct was set.
// It should not be called by end-user code; it must be exported since it is referenced
// in a generic function that interpreters run from source ([Bind]).
func ResetWidgetValue(vw Value) {
	rv := reflect.ValueOf(vw.WidgetValue())
	if rv.IsValid() && rv.Type().Kind() == reflect.Pointer && !rv.IsNil() {
		rv.Elem().SetZero()
	}
}

// joinValueTitle returns a [WidgetBase.ValueTitle] string composed
// of two elements, with a • separator, handling the cases where
// either or both can be empty.
func joinValueTitle(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + " • " + b
	}
}

const shiftNewWindow = "[Shift: new window]"

// valueDialogProperty is the property of a [Value] whose click opens a
// dialog (see [InitValueButton]): a [List] or [Table] leaves a Shift-click
// on it to the value, to open the dialog in a new window, instead of
// extending the selection of rows with it.
const valueDialogProperty = "value-dialog"

// InitValueButton configures the given [Value] to open a dialog representing
// its value in accordance with the given dialog construction function when clicked.
// It also sets the tooltip of the widget appropriately. If allowReadOnly is false,
// the dialog will not be opened if the widget is read only. It also takes an optional
// function to call after the dialog is accepted.
func InitValueButton(v Value, allowReadOnly bool, mkfun func(d *Body), after ...func()) {
	wb := v.AsWidget()
	wb.SetProperty(valueDialogProperty, true)
	// windows are never new on mobile
	if !TheApp.Platform().IsMobile() {
		wb.SetTooltip(shiftNewWindow)
	}
	wb.OnClick(func(e events.Event) {
		if allowReadOnly || !wb.IsReadOnly() {
			// the dialog opens where the user last chose to open it, with
			// Shift-click, which is saved with the window geometries by its
			// title (#1554), or else as set for the value
			if newWindow, ok := theWindowGeometrySaver.dialogNewWindow(wb.ValueTitle); ok {
				wb.setFlag(newWindow, widgetValueNewWindow)
			}
			if e.HasAnyModifier(key.Shift) {
				wb.setFlag(!wb.hasFlag(widgetValueNewWindow), widgetValueNewWindow)
				theWindowGeometrySaver.setDialogNewWindow(wb.ValueTitle, wb.hasFlag(widgetValueNewWindow))
			}
			openValueDialog(v, mkfun, after...)
		}
	})
}

// valueDialogConfirmer is a [Value] whose dialog can only be accepted
// after a confirmation, such as a [FileButton] asking whether to
// overwrite a file.
type valueDialogConfirmer interface {

	// confirmValueDialog returns whether the dialog can be accepted now.
	// If not, it can call the given function to accept it later, such as
	// after asking the user.
	confirmValueDialog(accept func()) bool
}

// openValueDialog opens a new value dialog for the given [Value] using the
// given function for constructing the dialog and the optional given function
// to call after the dialog is accepted.
func openValueDialog(v Value, mkfun func(d *Body), after ...func()) {
	opv := reflectx.UnderlyingPointer(reflect.ValueOf(v.WidgetValue()))
	if !opv.IsValid() {
		return
	}
	obj := opv.Interface()
	if RecycleDialog(obj) {
		return
	}
	wb := v.AsWidget()
	d := NewBody(wb.ValueTitle)
	if text := strings.ReplaceAll(wb.Tooltip, shiftNewWindow, ""); text != "" {
		NewText(d).SetType(TextSupporting).SetText(text)
	}
	mkfun(d)

	// if we don't have anything specific for ok events,
	// we just register an OnClose event and skip the
	// OK and Cancel buttons
	if len(after) == 0 {
		d.OnClose(func(e events.Event) {
			wb.runInWindow(d.AsWidget(), func() { wb.UpdateChange() })
		})
	} else {
		// otherwise, we have to make the bottom bar
		d.AddBottomBar(func(bar *Frame) {
			d.AddCancel(bar)
			ok := d.AddOK(bar)
			if c, isC := v.(valueDialogConfirmer); isC {
				confirmed := false
				ok.OnFirst(events.Click, func(e events.Event) {
					if confirmed {
						return
					}
					if !c.confirmValueDialog(func() {
						confirmed = true
						ok.Send(events.Click)
					}) {
						e.SetHandled() // (the dialog stays open)
					}
				})
			}
			ok.OnClick(func(e events.Event) {
				wb.runInWindow(d.AsWidget(), func() {
					after[0]()
					wb.UpdateChange()
				})
			})
		})
	}

	if wb.hasFlag(widgetValueNewWindow) {
		d.RunWindowDialog(v)
	} else {
		d.RunFullDialog(v)
	}
}

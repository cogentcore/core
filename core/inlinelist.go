// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"reflect"
	"strconv"

	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
)

// InlineList represents a slice within a single line of value widgets.
// This is typically used for smaller slices.
type InlineList struct {
	Frame

	// Slice is the slice that we are viewing.
	Slice any `set:"-"`

	// isArray is whether the slice is actually an array.
	isArray bool
}

func (il *InlineList) WidgetValue() any { return &il.Slice }

func (il *InlineList) Init() {
	il.Frame.Init()
	il.Styler(func(s *styles.Style) {
		// the items flow onto the next lines when there is not room for
		// all of them on one, which they are on otherwise (as it shrinks),
		// instead of needing a horizontal scrollbar
		s.Wrap = true
		s.Shrink.X = 1
	})
	il.Maker(func(p *tree.Plan) {
		sl := reflectx.Underlying(reflect.ValueOf(il.Slice))

		sz := min(sl.Len(), AppearanceSettings.InlineLengths.Slice)
		for i := range sz {
			itxt := strconv.Itoa(i)
			tree.AddNew(p, "value-"+itxt, func() Value {
				val := reflectx.UnderlyingPointer(sl.Index(i))
				return NewValue(val.Interface(), "")
			}, func(w Value) {
				wb := w.AsWidget()
				wb.OnChange(func(e events.Event) { il.SendChange() })
				wb.OnInput(func(e events.Event) {
					il.Send(events.Input, e)
				})
				if il.IsReadOnly() {
					wb.SetReadOnly(true)
				} else {
					menu := func(m *Scene, pos image.Point) {
						il.contextMenu(m, i)
					}
					wb.AddContextMenu(menu)
					// also on the widgets in it, as the fields of a struct,
					// which get the clicks, and have their own menus
					wb.FinalUpdater(func() {
						wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
							if cwb == wb || cwb.Property(inlineListItemMenu) != nil {
								return tree.Continue
							}
							cwb.SetProperty(inlineListItemMenu, true)
							cwb.AddContextMenu(menu)
							return tree.Continue
						})
					})
				}
				wb.Updater(func() {
					// We need to get the current value each time:
					sl := reflectx.Underlying(reflect.ValueOf(il.Slice))
					val := reflectx.UnderlyingPointer(sl.Index(i))
					Bind(val.Interface(), w)
					wb.SetReadOnly(il.IsReadOnly())
				})
			})
		}
		if !il.isArray && !il.IsReadOnly() {
			tree.AddAt(p, "add-button", func(w *Button) {
				w.SetIcon(icons.Add).SetType(ButtonTonal)
				w.Tooltip = "Add an element to the list"
				w.OnClick(func(e events.Event) {
					il.NewAt(-1)
				})
			})
		}
	})
}

// SetSlice sets the source slice that we are viewing.
// It rebuilds the children to represent this slice.
func (il *InlineList) SetSlice(sl any) *InlineList {
	if reflectx.IsNil(reflect.ValueOf(sl)) {
		il.Slice = nil
		return il
	}
	newslc := false
	if reflect.TypeOf(sl).Kind() != reflect.Pointer { // prevent crash on non-comparable
		newslc = true
	} else {
		newslc = il.Slice != sl
	}
	if newslc {
		il.Slice = sl
		il.isArray = reflectx.NonPointerType(reflect.TypeOf(sl)).Kind() == reflect.Array
		il.Update()
	}
	return il
}

// NewAt inserts a new blank element at the given index in the slice.
// -1 indicates to insert the element at the end. When the slice is then
// longer than the inline length (see [AppearanceSettingsData.InlineLengths]),
// some of its elements are not shown, so it opens the slice in a dialog,
// with the new element selected, and sends the change when the dialog is
// closed, as a [Form] then shows the slice with a [ListButton].
func (il *InlineList) NewAt(idx int) {
	if il.isArray {
		return
	}
	reflectx.SliceNewAt(il.Slice, idx)
	n := reflectx.Underlying(reflect.ValueOf(il.Slice)).Len()
	if n <= AppearanceSettings.InlineLengths.Slice {
		il.UpdateChange()
		return
	}
	if idx < 0 || idx >= n {
		idx = n - 1
	}
	il.OpenDialog(idx)
}

// OpenDialog opens the slice in a [List] in a full dialog, with the element
// at the given index selected (none if it is -1). The list is updated when
// the dialog is closed.
func (il *InlineList) OpenDialog(selected int) {
	d := NewBody(il.ValueTitle)
	NewText(d).SetType(TextSupporting).SetText(il.Tooltip)
	ls := NewList(d).SetSlice(il.Slice)
	ls.SetValueTitle(il.ValueTitle).SetReadOnly(il.IsReadOnly())
	ls.InitSelectedIndex = selected
	d.OnClose(func(e events.Event) {
		il.UpdateChange()
	})
	d.RunFullDialog(il)
}

// DeleteAt deletes the element at the given index from the slice.
func (il *InlineList) DeleteAt(idx int) {
	if il.isArray {
		return
	}
	reflectx.SliceDeleteAt(il.Slice, idx)
	il.UpdateChange()
}

// inlineListItemMenu is the property of the widgets in an item of an
// [InlineList] that have the context menu of the item.
const inlineListItemMenu = "inline-list-item-menu"

func (il *InlineList) contextMenu(m *Scene, idx int) {
	if il.IsReadOnly() || il.isArray {
		return
	}
	NewButton(m).SetText("Add").SetIcon(icons.Add).OnClick(func(e events.Event) {
		il.NewAt(idx)
	})
	NewButton(m).SetText("Delete").SetIcon(icons.Delete).OnClick(func(e events.Event) {
		il.DeleteAt(idx)
	})
	NewButton(m).SetText("Open in dialog").SetIcon(icons.OpenInNew).OnClick(func(e events.Event) {
		il.OpenDialog(-1)
	})
}

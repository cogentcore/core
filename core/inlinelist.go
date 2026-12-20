// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"reflect"
	"strconv"
	"strings"

	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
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

	// noNew is whether new elements are not added, as their type has
	// only nil zero values (see [newableType]).
	noNew bool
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
	// Insert and InsertAfter add an element before or after the one being
	// edited, as in a [List], which is focused
	il.OnFinal(events.KeyChord, func(e events.Event) {
		if il.isArray || il.IsReadOnly() {
			return
		}
		kf := keymap.Of(e.KeyChord())
		if kf != keymap.Insert && kf != keymap.InsertAfter {
			return
		}
		idx := il.focusedIndex()
		if idx < 0 {
			return
		}
		e.SetHandled()
		if kf == keymap.InsertAfter {
			idx++
		}
		il.NewAt(idx)
	})
	il.Maker(func(p *tree.Plan) {
		sl := reflectx.Underlying(reflect.ValueOf(il.Slice))

		sz := min(sl.Len(), AppearanceSettings.InlineLengths.Slice)
		for i := range sz {
			itxt := strconv.Itoa(i)
			// the variant re-makes the widget of an element that is no longer nil
			variant := valueVariant(sl.Index(i), "")
			tree.AddNew(p, "value-"+itxt+variant, func() Value {
				return NewValue(bindPointer(sl.Index(i)).Interface(), "")
			}, func(w Value) {
				wb := w.AsWidget()
				wb.OnChange(func(e events.Event) {
					il.SendChange()
					sl := reflectx.Underlying(reflect.ValueOf(il.Slice))
					if i < sl.Len() && valueVariant(sl.Index(i), "") != variant {
						il.Update()
					}
				})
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
					Bind(bindPointer(sl.Index(i)).Interface(), w)
					wb.SetReadOnly(il.IsReadOnly())
				})
			})
		}
		if !il.isArray && !il.noNew && !il.IsReadOnly() {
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
		il.noNew = !newableType(reflectx.SliceElementType(sl))
		il.Update()
	}
	return il
}

// NewAt inserts a new blank element at the given index in the slice, and
// focuses it. -1 indicates to insert the element at the end. When the slice is then
// longer than the inline length (see [AppearanceSettingsData.InlineLengths]),
// some of its elements are not shown, so it opens the slice in a dialog,
// with the new element selected, and sends the change when the dialog is
// closed, as a [Form] then shows the slice with a [ListButton].
func (il *InlineList) NewAt(idx int) {
	if il.isArray || il.noNew {
		return
	}
	reflectx.SliceNewAt(il.Slice, idx)
	n := reflectx.Underlying(reflect.ValueOf(il.Slice)).Len()
	if idx < 0 || idx >= n {
		idx = n - 1
	}
	if n <= AppearanceSettings.InlineLengths.Slice {
		il.UpdateChange()
		il.focusAt(idx)
		return
	}
	il.OpenDialog(idx)
}

// focusedIndex returns the index of the element whose widget has the focus,
// or a widget in it, or -1 if none does.
func (il *InlineList) focusedIndex() int {
	em := il.Events()
	if em == nil || tree.IsNil(em.focus) {
		return -1
	}
	for n := tree.Node(em.focus); n != nil; n = n.AsTree().Parent {
		if n.AsTree().Parent == il.This {
			if i, ok := strings.CutPrefix(n.AsTree().Name, "value-"); ok {
				if idx, err := strconv.Atoi(i); err == nil {
					return idx
				}
			}
			return -1
		}
	}
	return -1
}

// focusAt sets the focus on the widget of the element at the given index,
// as a new one, so that it can be typed in, once it is shown.
func (il *InlineList) focusAt(idx int) {
	w := il.ChildByName("value-" + strconv.Itoa(idx))
	if w == nil {
		return
	}
	wb := w.(Widget).AsWidget()
	wb.Defer(wb.SetFocus)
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
	if !il.noNew {
		NewButton(m).SetText("Add").SetIcon(icons.Add).OnClick(func(e events.Event) {
			il.NewAt(idx)
		})
	}
	NewButton(m).SetText("Delete").SetIcon(icons.Delete).OnClick(func(e events.Event) {
		il.DeleteAt(idx)
	})
	NewButton(m).SetText("Open in dialog").SetIcon(icons.OpenInNew).OnClick(func(e events.Event) {
		il.OpenDialog(-1)
	})
}

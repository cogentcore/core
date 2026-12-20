// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"reflect"

	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
)

// NilValue is the [Value] of a nil pointer or interface. It shows "nil",
// and for a pointer to a type that can be made, a button that sets the
// pointer to a new zero value, after which the value is shown with the
// [Value] for its type. It is bound to a pointer to the nil pointer or
// interface, such as the address of the field that has it.
type NilValue struct {
	Frame

	// value is the pointer to the nil pointer or interface.
	value any
}

func (nv *NilValue) WidgetValue() any { return nv.value }

func (nv *NilValue) SetWidgetValue(value any) error {
	nv.value = value
	return nil
}

func (nv *NilValue) Init() {
	nv.Frame.Init()
	nv.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
		s.Gap.X.Em(0.5)
	})
	nv.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "text", func(w *Text) {
			w.SetText("nil")
			w.Styler(func(s *styles.Style) {
				s.Color = colors.Scheme.OnSurfaceVariant
			})
		})
		typ := nv.newType()
		if typ == nil || nv.IsReadOnly() {
			return
		}
		tree.AddAt(p, "new", func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.Add)
			w.Updater(func() {
				if typ := nv.newType(); typ != nil {
					w.SetTooltip("New " + labels.FriendlyTypeName(typ))
				}
			})
			w.OnClick(func(e events.Event) {
				nv.New()
			})
		})
	})
}

// nilPointer returns the nil pointer or interface that the value points
// to, through any pointers and interfaces that are not nil, or an invalid
// value if there is none.
func (nv *NilValue) nilPointer() reflect.Value {
	v := reflect.ValueOf(nv.value)
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return v
		}
		v = v.Elem()
	}
	return reflect.Value{}
}

// newType returns the type of the value that [NilValue.New] makes, or
// nil if it cannot make one: the value is not a settable nil pointer, or
// it is an interface, or a pointer to an interface, function, channel or
// tree node (which has to be made by its parent).
func (nv *NilValue) newType() reflect.Type {
	v := nv.nilPointer()
	if !v.IsValid() || v.Kind() != reflect.Pointer || !v.CanSet() {
		return nil
	}
	typ := v.Type().Elem()
	if !newableType(typ) || tree.IsNode(v.Type()) {
		return nil
	}
	return typ
}

// New sets the nil pointer to a new zero value, if it can (see
// [NilValue.newType]), and sends a change event, after which the value
// is shown with the [Value] for its type.
func (nv *NilValue) New() {
	typ := nv.newType()
	if typ == nil {
		return
	}
	nv.nilPointer().Set(reflectx.NonNilNew(typ))
	nv.SendChange()
}

// newableType returns whether a useful new value of the given type can be
// made as a zero value: not an interface, function or channel, whose zero
// values are nil.
func newableType(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.Interface, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return false
	}
	return true
}

// isNilValue returns whether the given value is a nil pointer or
// interface, as [reflectx.Underlying] returns for a value that has one.
func isNilValue(v reflect.Value) bool {
	return v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil()
}

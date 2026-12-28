// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"cogentcore.org/core/styles/states"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nilFields struct {
	Ptr    *person
	IntPtr *int
	Any    any
	Err    error
	Func   func()
	Map    map[string]int
	Ptrs   []*person
}

// widgetsOf returns the widgets of type T in the given widget.
func widgetsOf[T Widget](w Widget) []T {
	var ws []T
	w.AsWidget().WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if t, ok := cw.(T); ok {
			ws = append(ws, t)
		}
		return true
	})
	return ws
}

func TestNilValueForm(t *testing.T) {
	b := NewBody()
	nf := &nilFields{}
	fm := NewForm(b).SetStruct(nf)
	AssertRender(t, b, "nil-value/form", Locked(b, func() {
		nvs := widgetsOf[*NilValue](fm)
		require.Len(t, nvs, 4) // Ptr, IntPtr, Any, Err
		// only pointers get a new button
		assert.Len(t, widgetsOf[*Button](nvs[0]), 1)
		assert.Len(t, widgetsOf[*Button](nvs[1]), 1)
		assert.Len(t, widgetsOf[*Button](nvs[2]), 0)
		assert.Len(t, widgetsOf[*Button](nvs[3]), 0)
	}))
}

func TestNilValueFormNew(t *testing.T) {
	b := NewBody()
	nf := &nilFields{}
	fm := NewForm(b).SetStruct(nf)
	AssertRender(t, b, "nil-value/form-new", Locked(b, func() {
		nvs := widgetsOf[*NilValue](fm)
		require.Len(t, nvs, 4)
		nvs[0].New()
		nvs[1].New()
		require.NotNil(t, nf.Ptr)
		require.NotNil(t, nf.IntPtr)
		// the new values have their own widgets
		assert.Len(t, widgetsOf[*NilValue](fm), 2)
		assert.Len(t, widgetsOf[*Spinner](fm), 2)

		// the nil map is made by adding to it
		kls := widgetsOf[*KeyedList](fm)
		require.Len(t, kls, 1)
		kls[0].AddItem()
		assert.Len(t, nf.Map, 1)
	}))
}

func TestNilValueReadOnly(t *testing.T) {
	b := NewBody()
	fm := NewForm(b).SetStruct(&nilFields{}).SetReadOnly(true)
	AssertRender(t, b, "nil-value/read-only", Locked(b, func() {
		for _, nv := range widgetsOf[*NilValue](fm) {
			assert.Len(t, widgetsOf[*Button](nv), 0)
		}
		assert.Len(t, widgetsOf[*KeyedList](fm)[0].Children, 0)
	}))
}

func TestNilValueList(t *testing.T) {
	b := NewBody()
	sl := []*person{nil, {Name: "Go", Age: 35}}
	ls := NewList(b).SetSlice(&sl)
	AssertRender(t, b, "nil-value/list", Locked(b, func() {
		nvs := widgetsOf[*NilValue](ls)
		require.Len(t, nvs, 1)
		nvs[0].New()
		require.NotNil(t, sl[0])
		assert.Len(t, widgetsOf[*NilValue](ls), 0)
	}))
}

func TestNilValueInlineList(t *testing.T) {
	b := NewBody()
	sl := []*int{nil}
	il := NewInlineList(b).SetSlice(&sl)
	AssertRender(t, b, "nil-value/inline-list", Locked(b, func() {
		nvs := widgetsOf[*NilValue](il)
		require.Len(t, nvs, 1)
		nvs[0].New()
		require.NotNil(t, sl[0])
		assert.Len(t, widgetsOf[*NilValue](il), 0)
		assert.Len(t, widgetsOf[*Spinner](il), 1)
	}))
}

// TestListAny tests a list of values of type any, which had panicked for
// values that are not nil (#679).
func TestListAny(t *testing.T) {
	b := NewBody()
	sl := []any{nil, 1, "a"}
	ls := NewList(b).SetSlice(&sl)
	AssertRender(t, b, "nil-value/list-any", Locked(b, func() {
		n := 0 // shown, not the blank rows after the elements
		for _, nv := range widgetsOf[*NilValue](ls) {
			if nv.StateIs(states.Displayable) {
				n++
			}
		}
		assert.Equal(t, 1, n)
		assert.Len(t, widgetsOf[*Spinner](ls), 1)
	}))
}

// TestNoNewElements tests that elements are not added to lists and maps
// of types whose zero values are nil.
func TestNoNewElements(t *testing.T) {
	b := NewBody()
	fs := []func(){nil}
	ls := NewList(b).SetSlice(&fs)
	ls.NewAt(-1)
	assert.Len(t, fs, 1)

	es := []error{nil}
	il := NewInlineList(b).SetSlice(&es)
	il.NewAt(-1)
	assert.Len(t, es, 1)

	m := map[string]func(){}
	kl := NewKeyedList(b).SetInline(true).SetMap(&m)
	kl.AddItem()
	assert.Len(t, m, 0)

	ma := map[string]any{}
	kla := NewKeyedList(b).SetInline(true).SetMap(&ma)
	kla.AddItem()
	assert.Len(t, ma, 1)

	AssertRender(t, b, "nil-value/no-new", Locked(b, func() {
		assert.Len(t, il.Children, 1) // no add button
		assert.Len(t, kl.Children, 0)
	}))
}

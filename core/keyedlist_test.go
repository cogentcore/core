// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"maps"
	"testing"

	"cogentcore.org/core/events"
	"github.com/stretchr/testify/assert"
)

func TestKeyedList(t *testing.T) {
	b := NewBody()
	NewKeyedList(b).SetMap(&map[string]int{"Go": 1, "C++": 3, "Python": 5})
	AssertRender(t, b, "keyed-list/basic")
}

func TestKeyedListInline(t *testing.T) {
	b := NewBody()
	NewKeyedList(b).SetInline(true).SetMap(&map[string]int{"Go": 1, "C++": 3, "Python": 5})
	AssertRender(t, b, "keyed-list/inline")
}

func TestKeyedListReadOnly(t *testing.T) {
	b := NewBody()
	NewKeyedList(b).SetMap(&map[string]int{"Go": 1, "C++": 3, "Python": 5}).SetReadOnly(true)
	AssertRender(t, b, "keyed-list/read-only")
}

func TestKeyedListAny(t *testing.T) {
	b := NewBody()
	NewKeyedList(b).SetMap(&map[string]any{"Go": 1, "C++": "C-like", "Python": true})
	AssertRender(t, b, "keyed-list/any")
}

func TestKeyedListChange(t *testing.T) {
	b := NewBody()
	m := map[string]int{"Go": 1, "C++": 3, "Python": 5}

	n := 0
	value := map[string]int{}
	mv := NewKeyedList(b).SetMap(&m)
	mv.OnChange(func(e events.Event) {
		n++
		maps.Copy(value, m)
	})
	AssertRender(t, b, "keyed-list/change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		// [3] is value of second row, which is "Go" since it is sorted alphabetically
		mv.Child(3).(*Spinner).trailingIconButton.Send(events.Click)
		assert.Equal(t, 1, n)
		assert.Equal(t, m, value)
		assert.Equal(t, map[string]int{"Go": 2, "C++": 3, "Python": 5}, m)
	})
}

func TestKeyedListChangeKey(t *testing.T) {
	b := NewBody()
	m := map[string]int{"Go": 1, "C++": 3, "Python": 5}

	n := 0
	value := map[string]int{}
	mv := NewKeyedList(b).SetMap(&m)
	mv.OnChange(func(e events.Event) {
		n++
		maps.Copy(value, m)
	})
	AssertRender(t, b, "keyed-list/change-key", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		// [4] is key of third row, which is "Python" since it is sorted alphabetically
		mv.Child(4).(*TextField).SetText("JavaScript").SendChange()
		assert.Equal(t, 1, n)
		assert.Equal(t, m, value)
		assert.Equal(t, map[string]int{"Go": 1, "C++": 3, "JavaScript": 5}, m)
	})
}

// TestKeyedListNewMap tests that a keyed list set to a new map with the
// same keys shows and edits the values of the new map (#1620).
func TestKeyedListNewMap(t *testing.T) {
	b := NewBody()
	m1 := map[string]string{"tag": "div"}
	m2 := map[string]string{"tag": "span"}
	kl := NewKeyedList(b).SetMap(&m1)
	value := func() *TextField {
		return kl.ChildByName("value-tag").(*TextField)
	}
	RenderImage(b, Locked(b, func() {
		assert.Equal(t, "div", value().Text())
		kl.SetMap(&m2)
		kl.Update()
		assert.Equal(t, "span", value().Text())
		value().SetText("p")
		value().AsWidget().ValueOnChange()
		assert.Equal(t, "p", m2["tag"])
		assert.Equal(t, "div", m1["tag"])
	}))
}

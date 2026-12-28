// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"encoding/json"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIconChoices tests the order and filtering of the choices of the
// dialog of an IconButton.
func TestIconChoices(t *testing.T) {
	custom := icons.Icon("<svg>custom</svg>")
	choices := iconChoices(map[string]icons.Icon{"Add": icons.Add, "Abc": icons.Abc}, []icons.Icon{custom})
	require.Len(t, choices, 3)
	assert.Equal(t, []string{"Abc", "Add", ""}, []string{choices[0].Name, choices[1].Name, choices[2].Name})
	assert.Equal(t, custom, choices[2].Icon, "the icons of the app last")

	assert.Len(t, filterIconChoices(choices, ""), 3)
	shown := filterIconChoices(choices, " ADD ")
	require.Len(t, shown, 1)
	assert.Equal(t, icons.Add, shown[0].Icon)
	assert.Empty(t, filterIconChoices(choices, "zzz"))
}

// TestIconButtonAll tests that the dialog of an IconButton offers all of
// the icons once they are gotten, which can be searched and selected.
func TestIconButtonAll(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	old := icons.Fetch
	icons.Fetch = func(url string) ([]byte, error) {
		return json.Marshal(map[string]icons.Icon{"Abc": icons.Abc, "Add": icons.Add, "AddCircle": icons.AddCircle})
	}
	defer func() { icons.Fetch = old }()

	b := NewBody()
	ib := NewIconButton(b)
	ib.SetIcon(icons.Add)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	b.AsyncLock()
	ib.Send(events.Click)
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	// The dialog gets all of the icons in a goroutine.
	var search *TextField
	var tb *Table
	var shown *[]iconChoice
	deadline := time.Now().Add(10 * time.Second)
	for {
		b.AsyncLock()
		d := rw.mains.top().Scene
		d.WalkDown(func(n tree.Node) bool {
			switch w := n.(type) {
			case *TextField:
				if search == nil { // (not those of the table)
					search = w
				}
			case *Table:
				tb = w
				return tree.Break
			}
			return tree.Continue
		})
		if tb != nil {
			shown = tb.Slice.(*[]iconChoice)
		}
		named := shown != nil && len(*shown) >= 3 && (*shown)[0].Name == "Abc"
		b.AsyncUnlock()
		if named {
			break
		}
		require.True(t, time.Now().Before(deadline), "all of the icons are not shown")
		time.Sleep(20 * time.Millisecond)
	}

	b.AsyncLock()
	assert.Equal(t, []string{"Abc", "Add", "AddCircle"}, []string{(*shown)[0].Name, (*shown)[1].Name, (*shown)[2].Name})
	assert.Equal(t, 1, tb.selectedSliceRow, "the icon of the button")
	search.SetText("circle")
	search.Send(events.Input)
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	b.AsyncLock()
	require.Len(t, *shown, 1)
	assert.Equal(t, "AddCircle", (*shown)[0].Name)
	tb.selectSliceRowEvent(0, events.SelectOne)
	assert.Equal(t, icons.AddCircle, ib.Icon)
	rw.mains.top().Scene.Close()
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

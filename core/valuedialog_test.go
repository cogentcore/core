// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"github.com/stretchr/testify/assert"
)

// TestValueDialogNewWindowSaved tests that the choice of the user to open
// the dialog of a value in a new window or not, with Shift-click, is
// saved by the title of the dialog, so that the dialogs of the values
// with that title open there after it, as in another run of the app (#1554).
func TestValueDialogNewWindowSaved(t *testing.T) {
	skipOnWeb(t, "there is one window")
	title := fmt.Sprintf("Dialog test %d", time.Now().UnixNano())
	ws := &theWindowGeometrySaver
	_, ok := ws.dialogNewWindow(title)
	assert.False(t, ok, "no choice yet")

	// click clicks a new list button with the title, with Shift or not,
	// and returns whether it opened its dialog in a new window.
	click := func(shift bool) bool {
		b := NewBody()
		sl := []int{1, 2, 3}
		lb := NewListButton(b).SetSlice(&sl)
		lb.ValueTitle = title
		var newWindow bool
		RenderImage(b, func() {
			b.AsyncLock()
			pt := lb.Geom.ContentBBox.Min.Add(image.Pt(4, 4))
			b.AsyncUnlock()
			var mods key.Modifiers
			mods.SetFlag(shift, key.Shift)
			src := b.Scene.RenderWindow().SystemWindow.Events()
			src.MouseButton(events.MouseDown, events.Left, pt, mods)
			src.MouseButton(events.MouseUp, events.Left, pt, mods)
			time.Sleep(300 * time.Millisecond)
			b.AsyncLock()
			newWindow = lb.hasFlag(widgetValueNewWindow)
			b.AsyncUnlock()
		})
		return newWindow
	}

	assert.False(t, click(false), "the same window by default")
	_, ok = ws.dialogNewWindow(title)
	assert.False(t, ok, "a click without Shift is not a choice")

	assert.True(t, click(true), "a new window with Shift")
	nw, ok := ws.dialogNewWindow(title)
	assert.True(t, ok)
	assert.True(t, nw, "saved")
	assert.True(t, click(false), "a new window, as last chosen")

	assert.False(t, click(true), "the same window with Shift again")
	nw, ok = ws.dialogNewWindow(title)
	assert.True(t, ok)
	assert.False(t, nw, "saved")
	assert.False(t, click(false), "the same window, as last chosen")
}

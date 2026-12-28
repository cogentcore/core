// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"
	"time"

	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
)

// TestCopySelectionNoFocus tests that the Copy key chord copies selected
// text that is not in the widget with the focus, which has no selection
// itself, and that a focused text field with a selection copies its
// own (#1489).
func TestCopySelectionNoFocus(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Selected text")
	focus := NewTextField(b).SetText("focused")
	other := NewTextField(b).SetText("other field")
	var meta key.Modifiers
	copyMod := key.Control             // for Copy in the keymap of the tests
	if key.SystemPlatform == "MacOS" { // as on the web in a Mac
		copyMod = key.Meta
	}
	meta.SetFlag(true, copyMod)
	copyKey := func() string {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.Key(events.KeyDown, 'c', key.CodeC, meta)
		src.Key(events.KeyUp, 'c', key.CodeC, meta)
		time.Sleep(100 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		return focus.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain)
	}
	clear := func() {
		b.AsyncLock()
		focus.Clipboard().Write(mimedata.NewText("-"))
		b.AsyncUnlock()
	}
	RenderImage(b, func() {
		clear()
		b.AsyncLock()
		tx.selectAll()
		b.Scene.selectedText = []*Text{tx}
		focus.SetFocus()
		b.AsyncUnlock()
		assert.Equal(t, "Selected text", copyKey(), "the selected text")

		clear()
		b.AsyncLock()
		other.SetSelectRange(textpos.Range{Start: 6, End: 11})
		b.AsyncUnlock()
		assert.Equal(t, "field", copyKey(), "the selection of the other field")

		clear()
		b.AsyncLock()
		other.SetSelectRange(textpos.Range{Start: 0, End: 5})
		focus.SetSelectRange(textpos.Range{Start: 0, End: 5})
		b.AsyncUnlock()
		assert.Equal(t, "focus", copyKey(), "the focused field copies its own")
	})
}

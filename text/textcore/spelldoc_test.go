// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"testing"

	"cogentcore.org/core/base/fileinfo"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/text/spell"
	"github.com/stretchr/testify/assert"
)

// TestSpellDocument tests that the whole of a document is checked after a
// pause in its changes, as the text that is set or pasted, not only the
// words typed, except for the word being typed at the cursor.
func TestSpellDocument(t *testing.T) {
	b := core.NewBody() // (which loads the settings the first time)
	old := core.DynamicsSettings.SpellCheckDelay
	core.DynamicsSettings.SpellCheckDelay = 50 * time.Millisecond
	defer func() { core.DynamicsSettings.SpellCheckDelay = old }()
	ed := NewEditor(b)
	ed.Lines.SetLanguage(fileinfo.Markdown)
	ed.Lines.SetString("this is a tset\nthe end\nand wrod")
	wait := func() { time.Sleep(300 * time.Millisecond) }
	core.RenderImage(b, core.Locked(b, func() {
		if spell.Spell == nil {
			t.Skip("no spell checker on this platform")
		}
		ed.SetFocus()
		ed.SetCursorShow(pos(1, 0))
	}), wait, core.Locked(b, func() {
		assert.True(t, hasSpellErr(ed, 0), "the text set is checked")
		assert.False(t, hasSpellErr(ed, 1))
		assert.True(t, hasSpellErr(ed, 2), "the last word, away from the cursor")

		ed.SetCursorShow(pos(1, 7))
		ed.InsertAtCursor([]byte(" plase"))
		ed.Lines.InsertText(pos(0, 0), []rune("anothr "))
	}), wait, core.Locked(b, func() {
		assert.False(t, hasSpellErr(ed, 1), "not the word being typed at the cursor")
		assert.True(t, hasSpellErr(ed, 0), "the text inserted elsewhere")
		ed.Lines.SetString("all good here\n")
	}), wait, core.Locked(b, func() {
		assert.False(t, hasSpellErr(ed, 0), "the marks of the old text are gone")
	}))
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"

	"cogentcore.org/core/text/spell"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpellWords(t *testing.T) {
	words, ranges := spellWords([]rune("Teh quick, brwon fox's file.txt x2 snake_case end. It's “quoted” a-b"))
	assert.Equal(t, []string{"Teh", "quick", "brwon", "fox's", "end", "It's", "quoted"}, words)
	assert.Equal(t, textpos.Range{Start: 0, End: 3}, ranges[0])
	assert.Equal(t, textpos.Range{Start: 11, End: 16}, ranges[2])
}

// TestTextFieldSpellCheck tests that misspelled words of a text field are
// underlined, other than the one being typed, and that the context menu
// corrects one (#711).
func TestTextFieldSpellCheck(t *testing.T) {
	InitSpell()
	if spell.Spell == nil {
		t.Skip("no spell checker")
	}
	b := NewBody()
	tf := NewTextField(b).SetSpellCheck(true).SetText("the quick brwon fox")
	NewTextField(b).SetText("no brwon check") // off by default
	RenderImage(b, Locked(b, func() {
		require.Len(t, tf.spelling.misspelled, 1)
		assert.Equal(t, textpos.Range{Start: 10, End: 15}, tf.spelling.misspelled[0])
		assert.Len(t, tf.misspelledShown(), 1)

		tf.SetFocus()
		tf.cursorPos = 15 // at the end of the word, as when typing it
		assert.Len(t, tf.misspelledShown(), 0, "the word being typed")
		tf.cursorPos = 0
		assert.Len(t, tf.misspelledShown(), 1)

		// the context menu has the corrections of the word at the position
		m := NewScene()
		pos := tf.charRenderPos(12).ToPoint().Add(image.Pt(1, 2))
		tf.spellMenu(m, pos)
		require.Greater(t, m.NumChildren(), 3, "corrections, learn, ignore, separator")
		suggest, _ := spell.Spell.CheckWord("brwon")
		require.Contains(t, suggest, "brown")
		tf.replaceWord(tf.spelling.misspelled[0], "brwon", "brown")
		assert.Equal(t, "the quick brown fox", string(tf.editText))
		assert.Len(t, tf.misspelledShown(), 0)
	}))
}

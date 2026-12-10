// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"testing"

	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/text/token"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTagsWithoutHighlighting tests that the custom tags of the lines, as
// misspelled words, are shown (with their decorations) in text without
// syntax highlighting, as plain text, or markdown without its lexer.
func TestTagsWithoutHighlighting(t *testing.T) {
	lns, vid := NewLinesFromBytes("notes.zzq", 80, []byte("a tset here\nok\n"))
	require.False(t, lns.Highlighter.Has, "no highlighting")
	dotted := func(mu rich.Text) []string {
		var words []string
		for si := range mu {
			if s, r := mu.Span(si); s.Decoration.HasFlag(rich.DottedUnderline) {
				words = append(words, string(r))
			}
		}
		return words
	}
	lns.AddTag(0, 2, 6, token.TextSpellErr)
	lns.Lock()
	assert.Equal(t, []string{"tset"}, dotted(lns.markup[0]))
	assert.Equal(t, []string{"tset"}, dotted(lns.ViewMarkupLine(vid, 0)), "as shown")
	lns.Unlock()

	// and after an edit of the line, as typing after it
	lns.InsertText(textpos.Pos{Line: 0, Char: 11}, []rune(" now"))
	lns.Lock()
	assert.Equal(t, []string{"tset"}, dotted(lns.markup[0]))
	lns.Unlock()

	lns.RemoveTag(textpos.Pos{Line: 0, Char: 3}, token.TextSpellErr)
	lns.Lock()
	assert.Empty(t, dotted(lns.markup[0]), "gone with its tag")
	lns.Unlock()
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"strings"
	"testing"
	"testing/fstest"

	"cogentcore.org/core/core"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// TestIndentParagraphs checks which texts are indented with
// [SettingsData.IndentParagraphs].
func TestIndentParagraphs(t *testing.T) {
	Settings.IndentParagraphs = true
	defer func() { Settings.IndentParagraphs = false }()
	page := "First.\n\nSecond.\n\n* Item.\n\n    Item second.\n\nAfter list.\n\n## Heading\n\nThird.\n\nFourth.\n\n## References\n\nRef one.\n\nRef two.\n"
	b := core.NewBody()
	ct := NewContent(b).SetSource(fstest.MapFS{"home.md": &fstest.MapFile{Data: []byte(page)}})
	got := map[string][2]float32{}
	core.RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ct.rightFrame.WalkDown(func(n tree.Node) bool {
			if tx, ok := n.(*core.Text); ok {
				got[strings.TrimSpace(tx.Text)] = [2]float32{tx.Styles.Text.Indent.Value, tx.Styles.Text.Hanging.Value}
			}
			return tree.Continue
		})
	})
	for text, want := range map[string][2]float32{
		"First.": {}, "Second.": {2, 0}, "Item.": {}, "Item second.": {}, "After list.": {}, "Heading": {},
		"Third.": {}, "Fourth.": {2, 0}, "Ref one.": {0, 2}, "Ref two.": {0, 2},
	} {
		have, ok := got[text]
		assert.True(t, ok, text)
		assert.Equal(t, want, have, text)
	}
}

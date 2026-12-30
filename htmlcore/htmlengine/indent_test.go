// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// TestTextIndent checks that only the first line of a block has its
// text-indent, as in browsers: not those after a line break, and not the
// text after a widget, or another block, in it.
func TestTextIndent(t *testing.T) {
	tests := map[string]struct {
		html string

		// lines are whether each line of each text is indented
		lines []bool

		// button is whether the button is indented
		button bool
	}{
		"break":        {html: `<p>One<br>two</p>`, lines: []bool{true, false}},
		"pre":          {html: "<p style='white-space:pre'>One\ntwo</p>", lines: []bool{true, false}},
		"widget":       {html: `<p>One <button></button> two<br>three</p>`, lines: []bool{true, false, false}},
		"first widget": {html: `<p><button></button> one</p>`, lines: []bool{false}, button: true},
		"block":        {html: `<div>One<p>two</p>three</div>`, lines: []bool{true, true, false}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			b := core.NewBody()
			b.Styler(func(s *styles.Style) {
				s.Min.Set(units.Dp(400), units.Dp(300))
			})
			assert.NoError(t, ReadHTMLString(NewContext(), b, `<style>p, div { text-indent: 40px }</style>`+tt.html))
			var lines []bool
			button := false
			core.RenderImage(b, func() {
				b.AsyncLock()
				defer b.AsyncUnlock()
				b.WalkDown(func(n tree.Node) bool {
					if tx, ok := n.(*core.Text); ok {
						for _, ln := range tx.PaintText().Lines {
							lines = append(lines, ln.Offset.X >= 40)
						}
					}
					if fr, ok := n.(*core.Frame); ok && fr.Property("tag") == "button" {
						button = fr.Styles.Margin.Left.Dots >= 40
					}
					return tree.Continue
				})
			})
			assert.Equal(t, tt.lines, lines)
			assert.Equal(t, tt.button, button)
		})
	}
}

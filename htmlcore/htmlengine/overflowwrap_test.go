// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOverflowWrap tests that a long word (as a long URL) in a box of a
// width is broken to fit it with overflow-wrap: anywhere (or word-wrap,
// and word-break: break-all or break-word), inherited from the parent
// element or the frame that the HTML is read into (as the messages of mail
// programs), while it widens the box without (a long link in the footer of
// a mailing list widened the message, which scrolled sideways). With
// overflow-wrap: break-word, the min-content width of text is that of its
// longest word, as in CSS (see the lobsters snapshot of TestPages).
func TestOverflowWrap(t *testing.T) {
	word := "https://example.com/" + strings.Repeat("abcdefghij", 12)
	for _, c := range []struct {
		name, style string
		frame       bool // BreakWords set on the frame
		breaks      bool
	}{
		{"normal", "", false, false},
		{"anywhere", "overflow-wrap: anywhere", false, true},
		{"word-wrap", "word-wrap: anywhere", false, true},
		{"break-all", "word-break: break-all", false, true},
		{"word-break", "word-break: break-word", false, true},
		{"frame", "", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			bd := core.NewBody()
			fr := core.NewFrame(bd)
			fr.Styler(func(s *styles.Style) {
				s.Direction = styles.Column
				s.Min.X.Dp(300)
				s.Max.X.Dp(300)
				s.Text.BreakWords = c.frame
			})
			src := `<div style="` + c.style + `"><div id="box"><p>See <a href="x">` + word + `</a> for more.</p></div></div>`
			require.NoError(t, ReadHTMLString(NewContext(), fr, src))
			var box *core.WidgetBase
			bd.WalkDown(func(k tree.Node) bool {
				if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "box" {
					box = wb
				}
				return tree.Continue
			})
			require.NotNil(t, box)
			core.RenderImage(bd, func() {}, func() {
				bd.AsyncLock()
				defer bd.AsyncUnlock()
				dp := bd.Styles.UnitContext.Dots(units.UnitDp)
				w := box.Geom.Size.Actual.Total.X
				var tx *core.Text
				box.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
					if t, ok := cw.(*core.Text); ok && tx == nil {
						tx = t
					}
					return tree.Continue
				})
				require.NotNil(t, tx)
				if c.breaks {
					assert.LessOrEqual(t, w, 300*dp+1, "the word broken to fit the box")
					assert.LessOrEqual(t, tx.Geom.Size.Actual.Total.X, w, "the text within it")
					assert.Greater(t, tx.Geom.Size.Actual.Total.Y, 3*tx.Styles.Font.Size.Dots, "on lines of its own")
				} else {
					assert.Greater(t, w, 300*dp+1, "the box as wide as the word, which overflows")
				}
			})
		})
	}
}

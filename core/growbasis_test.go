// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

// TestLayoutGrowBasisVisibility tests that frames that grow share the
// extra space on top of their content (as flex-grow with an automatic
// basis in CSS), so that showing an invisible widget in one changes its
// width, and that with the same Basis they keep equal widths (#1549).
func TestLayoutGrowBasisVisibility(t *testing.T) {
	for _, basis := range []bool{false, true} {
		b := NewBody()
		b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1100), units.Dp(600)) })
		center := NewFrame(b)
		center.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			s.Max.X = units.Dp(1000)
			s.Border.Width.Set(units.Dp(1))
		})
		half := func() *Frame {
			fr := NewFrame(center)
			fr.Styler(func(s *styles.Style) {
				s.Grow.Set(1, 1)
				s.Border.Width.Set(units.Dp(1))
				if basis {
					s.Basis.X.Dp(1000)
				}
			})
			return fr
		}
		first, second := half(), half()
		show := false
		NewButton(first).SetText("toggle")
		txt := NewText(first).SetText("unsaved changes")
		txt.Styler(func(s *styles.Style) {
			s.Font.Size.Dp(20)
			s.SetState(show, states.Displayable)
		})
		NewText(second).SetText("Example Text")
		var hidden, shown float32
		RenderImage(b, Locked(b, func() {
			hidden = first.Geom.Size.Actual.Total.X
			show = true
			txt.Update()
		}), Locked(b, func() {
			shown = first.Geom.Size.Actual.Total.X
			if basis {
				assert.Equal(t, hidden, shown, "the same width")
				assert.Equal(t, shown, second.Geom.Size.Actual.Total.X, "equal widths")
			} else {
				assert.Greater(t, shown, hidden+50, "wider for the text")
			}
		}))
	}
}

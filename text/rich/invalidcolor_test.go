// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rich

import (
	"image/color"
	"testing"

	"cogentcore.org/core/colors"
	"github.com/stretchr/testify/assert"
)

// TestInvalidColor tests that a value of a color property that is not a
// color (as the system color windowtext of the replies of Outlook) is
// ignored, keeping the color that the style inherits, rather than making
// the text transparent (as the replies from Outlook were, so that only
// their quoted messages were shown).
func TestInvalidColor(t *testing.T) {
	red := color.Color(color.RGBA{255, 0, 0, 255})
	cc := colors.BaseContext(colors.Black)
	s := NewStyle()
	s.SetFillColor(red).SetBackground(red)
	for _, key := range []string{"color", "background-color", "stroke-color"} {
		s.FromProperty(nil, key, "windowtext", cc)
	}
	assert.Equal(t, red, s.FillColor(), "the color it had")
	assert.Equal(t, red, s.Background())
	assert.Nil(t, s.StrokeColor())

	s = NewStyle()
	s.FromProperty(nil, "color", "windowtext", cc)
	assert.Nil(t, s.FillColor(), "the default color, not transparent")
}

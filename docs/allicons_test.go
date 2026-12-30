// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"image"
	"os"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

func TestIconNames(t *testing.T) {
	all := map[string]icons.Icon{"Home": "a", "HomeFill": "b", "Git": "c", "FormatColorFill": "d", "FormatColorFillFill": "e", "AddHome": "f", "AddHomeFill": "g"}
	assert.Equal(t, []string{"AddHome", "FormatColorFill", "Git", "Home"}, iconNames(all, "", false))
	assert.Equal(t, []string{"AddHomeFill", "FormatColorFillFill", "Git", "HomeFill"}, iconNames(all, "", true))
	assert.Equal(t, []string{"AddHome"}, iconNames(all, "add home", false))
}

func TestIconLabel(t *testing.T) {
	assert.Equal(t, "Home", iconLabel("Home", 15))
	assert.Equal(t, "Accessibility\nNew", iconLabel("AccessibilityNew", 15))
	assert.Equal(t, "SignalCellular\nConnectedNoInt…", iconLabel("SignalCellularConnectedNoInternet0Bar", 15))
}

// TestIconGrid checks that the grid of all of the icons has rows for all
// of them, but only renders those in view.
func TestIconGrid(t *testing.T) {
	b, err := os.ReadFile("icons.json")
	assert.NoError(t, err)
	var all map[string]icons.Icon
	assert.NoError(t, json.Unmarshal(b, &all))

	bd := core.NewBody()
	bd.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(700), units.Dp(700))
		s.Max = s.Min
	})
	fr := core.NewFrame(bd)
	fr.Styler(styleIconGrid)
	ig := makeIconGrid(fr, all)
	img := core.RenderImage(bd)
	assert.NotNil(t, img)

	assert.Greater(t, len(ig.names), 4000)
	assert.Greater(t, ig.columns, 4)
	last := ig.cellBox(len(ig.names) - 1)
	assert.LessOrEqual(t, float32(last.Max.Y), ig.Geom.Pos.Content.Y+ig.Geom.Size.Actual.Content.Y+1)
	assert.Greater(t, len(ig.pixels), 20)
	assert.Less(t, len(ig.pixels), 100)

	c := ig.cellBox(ig.columns + 1)
	assert.Equal(t, ig.columns+1, ig.indexAt(c.Min.Add(image.Pt(5, 5))))
	assert.Equal(t, -1, ig.indexAt(image.Pt(-5, -5)))
}

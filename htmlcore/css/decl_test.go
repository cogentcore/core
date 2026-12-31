// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPropertyName(t *testing.T) {
	assert.Equal(t, "color", PropertyName(" Color "))
	assert.Equal(t, "column-gap", PropertyName("grid-column-gap"))
}

func TestValidDeclaration(t *testing.T) {
	for _, tt := range []struct {
		prop, v string
		want    bool
	}{
		{"width", "10px", true}, {"width", "-moz-available", false}, {"display", "-ms-grid", false},
		{"height", "-webkit-fill-available", false}, {"display", "-webkit-box", true},
		{"--x", "-moz-available", true}, {"width", "var(--x, -moz-available)", true},
		{"background", "url(a-o-b.png)", true},
		{"height", "NaNem", false}, {"margin", "0 undefinedpx", false}, {"font-family", "Undefined", true},
	} {
		assert.Equal(t, tt.want, ValidDeclaration(tt.prop, tt.v), tt.prop+": "+tt.v)
	}
}

func TestUnitlessLength(t *testing.T) {
	for _, tt := range []struct {
		prop, v string
		want    bool
	}{
		{"width", "10", true}, {"width", "10px", false}, {"width", "0", false}, {"margin", "0 5", true},
		{"padding-left", "5", true}, {"width", "calc(2 * 5px)", false}, {"line-height", "2", false},
	} {
		assert.Equal(t, tt.want, UnitlessLength(tt.prop, tt.v), tt.prop+": "+tt.v)
	}
}

func TestLegacyDisplay(t *testing.T) {
	for v, want := range map[string]string{
		"-webkit-box": "block", "-moz-inline-box": "inline-block", "-webkit-flex": "flex",
		"-webkit-inline-flex": "inline-flex", "unset": "inline", "grid": "grid",
	} {
		assert.Equal(t, want, LegacyDisplay(v), v)
	}
}

func TestFontShorthandValid(t *testing.T) {
	for v, want := range map[string]bool{
		"14px Arial": true, "italic bold .8em/1.2 Arial, serif": true, "medium serif": true, "calc(1px + 1em) serif": true,
		"inherit": true, "caption": true, "14px": false, "Arial": false, "": false,
	} {
		assert.Equal(t, want, FontShorthandValid(v), v)
	}
}

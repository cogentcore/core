// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg

import (
	"strings"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

// TestRootStyle tests that the style attribute of the svg element applies
// to what is in it, over its other attributes, as for its fill of the current
// color (as of the icons of web pages).
func TestRootStyle(t *testing.T) {
	for _, attrs := range []string{
		`fill="currentColor"`,
		`style="fill: currentColor"`,
		`style="fill: currentColor" fill="blue"`,
		`fill="blue" style="fill: red"`,
	} {
		sv := NewSVG(math32.Vec2(10, 10))
		sv.Color = colors.Uniform(colors.Red)
		assert.NoError(t, sv.ReadXML(strings.NewReader(`<svg viewBox="0 0 10 10" `+attrs+`><path d="M0 0h10v10z"/></svg>`)))
		sv.Render(nil)
		path := sv.Root.Child(0).(*Path)
		assert.Equal(t, colors.Red, colors.AsRGBA(colors.ToUniform(path.Paint.Fill.Color)), attrs)
	}
}

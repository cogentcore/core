// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"

	"cogentcore.org/core/colors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestColorPicker(t *testing.T) {
	b := NewBody()
	NewColorPicker(b).SetColor(colors.Orange)
	AssertRender(t, b, "color-picker/basic")
}

// TestColorButtonSharedColor tests that editing an image field of a form
// with a color button, whose image is a color of the color scheme, which
// is shared, sets a new image for the field, without changing the color
// of the scheme (#1394).
func TestColorButtonSharedColor(t *testing.T) {
	scheme := colors.Scheme.Primary.Base
	orig := colors.ToUniform(scheme)
	s := &struct{ Color image.Image }{Color: scheme}
	b := NewBody()
	fm := NewForm(b).SetStruct(s)
	RenderImage(b, Locked(b, func() {
		var cb *ColorButton
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if c, ok := cw.(*ColorButton); ok {
				cb = c
			}
			return true
		})
		require.NotNil(t, cb)
		cb.Color = colors.Orange
		cb.SendChange()
	}))
	assert.Equal(t, orig, colors.ToUniform(colors.Scheme.Primary.Base), "the color of the scheme is not changed")
	assert.Equal(t, colors.Orange, colors.ToUniform(s.Color))
}

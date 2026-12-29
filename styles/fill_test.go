// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package styles

import (
	"image/color"
	"testing"

	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"github.com/stretchr/testify/assert"
)

// TestFillDefaults tests that setting the color of one fill does not change
// the default color, which all fills share.
func TestFillDefaults(t *testing.T) {
	var fs, other Fill
	fs.Defaults()
	assert.NoError(t, reflectx.SetRobust(&fs.Color, "red"))
	assert.Equal(t, colors.Red, colors.AsRGBA(colors.ToUniform(fs.Color)))
	other.Defaults()
	assert.Equal(t, color.RGBA{A: 255}, colors.AsRGBA(colors.ToUniform(other.Color)))
}

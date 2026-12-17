// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg_test

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"cogentcore.org/core/math32"
	. "cogentcore.org/core/svg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContainsPoint(t *testing.T) {
	src := `<svg width="200" height="200" viewBox="0 0 200 200">
<circle id="filled" cx="50" cy="50" r="40" fill="red" stroke="none"/>
<circle id="ring" cx="150" cy="50" r="40" fill="none" stroke="black" stroke-width="4"/>
<path id="open" d="M 10 110 L 90 110 L 90 190" fill="blue" stroke="none"/>
<line id="line" x1="110" y1="110" x2="190" y2="190" stroke="black" stroke-width="2"/>
<g id="group" transform="translate(100,100) scale(0.5)">
  <rect id="scaled" x="0" y="160" width="40" height="40" fill="green" stroke="black" stroke-width="20"/>
</g>
<rect id="hidden" x="0" y="0" width="20" height="20" fill="none" stroke="none"/>
</svg>`
	sv := NewSVG(math32.Vec2(200, 200))
	require.NoError(t, sv.ReadXML(strings.NewReader(src)))
	sv.RenderImage() // styles and bboxes
	node := func(name string) Node {
		n := sv.FindNamedElement(name)
		require.NotNil(t, n, name)
		return n
	}
	const tol = 2
	tests := []struct {
		name string
		x, y float32
		hit  bool
	}{
		{"filled", 50, 50, true},
		{"filled", 85, 50, true},
		{"filled", 87, 87, false}, // in the bbox corner, outside the circle
		{"filled", 91, 50, true},  // within tolerance of the edge
		{"filled", 95, 50, false},
		{"ring", 150, 50, false}, // no fill
		{"ring", 191, 50, true},  // on the stroke
		{"ring", 187, 50, true},  // stroke half width plus tolerance
		{"ring", 185, 50, false},
		{"open", 80, 120, true}, // filled as if closed
		{"open", 20, 180, false},
		{"line", 150, 150, true},
		{"line", 152, 151, true},
		{"line", 160, 140, false},
		{"group", 110, 190, true},  // the rect, scaled by half: 100..120, 180..200
		{"group", 125, 190, true},  // its stroke is 10 wide after scaling
		{"group", 130, 190, false}, // in the group bbox? no: outside it
		{"scaled", 116, 190, true},
		{"hidden", 10, 10, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.hit, ContainsPoint(node(tt.name), math32.Vec2(tt.x, tt.y), tol), "%s at %g,%g", tt.name, tt.x, tt.y)
	}
}

// TestStrokeContainsPoint tests that a point is on the stroke of a shape
// only near its outline, by half its stroke width, in its own scale.
func TestStrokeContainsPoint(t *testing.T) {
	src := `<svg width="200" height="200" viewBox="0 0 200 200">
<rect id="rect" x="20" y="20" width="60" height="60" fill="red" stroke="black" stroke-width="10"/>
<rect id="nostroke" x="120" y="20" width="60" height="60" fill="red" stroke="none"/>
<g id="group" transform="translate(100,100) scale(0.5)">
  <rect id="scaled" x="40" y="40" width="80" height="80" fill="green" stroke="black" stroke-width="20"/>
</g>
</svg>`
	sv := NewSVG(math32.Vec2(200, 200))
	require.NoError(t, sv.ReadXML(strings.NewReader(src)))
	sv.RenderImage() // styles and bboxes
	node := func(name string) Node {
		n := sv.FindNamedElement(name)
		require.NotNil(t, n, name)
		return n
	}
	const tol = 1
	tests := []struct {
		name string
		x, y float32
		hit  bool
	}{
		{"rect", 20, 50, true},  // on the outline
		{"rect", 16, 50, true},  // outside it, within half the width
		{"rect", 24, 50, true},  // inside it, within half the width
		{"rect", 50, 50, false}, // in the fill
		{"rect", 12, 50, false}, // beyond half the width and the tolerance
		{"nostroke", 120, 50, false},
		{"scaled", 120, 140, true},  // the left edge, at x 100+40/2
		{"scaled", 125, 140, true},  // within half of the width 20/2 scaled
		{"scaled", 140, 140, false}, // in the fill
		{"group", 120, 140, false},  // a group has no stroke of its own
	}
	for _, tt := range tests {
		assert.Equal(t, tt.hit, StrokeContainsPoint(node(tt.name), math32.Vec2(tt.x, tt.y), tol), "%s at (%g, %g)", tt.name, tt.x, tt.y)
	}
}

// TestImageColorAt tests the color of the pixel of an image at a point of
// the drawing, through the transform of its group.
func TestImageColorAt(t *testing.T) {
	sv := NewSVG(math32.Vec2(200, 200))
	sv.Root.ViewBox.Size.Set(200, 200) // the pixels of the drawing
	gp := NewGroup(sv.Root)
	gp.SetProperty("transform", "translate(100,0)")
	im := NewImage(gp)
	pix := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pix.Set(0, 0, color.RGBA{255, 0, 0, 255})
	pix.Set(1, 0, color.RGBA{0, 255, 0, 255})
	pix.Set(0, 1, color.RGBA{0, 0, 255, 255})
	pix.Set(1, 1, color.RGBA{255, 255, 255, 255})
	im.SetImage(pix, 40, 40)
	im.Pos.Set(10, 10)
	sv.RenderImage()
	at := func(x, y float32) color.Color {
		c, ok := im.ColorAt(math32.Vec2(x, y))
		if !ok {
			return nil
		}
		return color.RGBAModel.Convert(c)
	}
	assert.Equal(t, color.RGBA{255, 0, 0, 255}, at(115, 15))
	assert.Equal(t, color.RGBA{0, 255, 0, 255}, at(145, 15))
	assert.Equal(t, color.RGBA{0, 0, 255, 255}, at(115, 45))
	assert.Nil(t, at(15, 15), "the group moves the image")
	assert.Nil(t, at(155, 15), "beyond the image")
}

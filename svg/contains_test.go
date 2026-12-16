// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg_test

import (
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

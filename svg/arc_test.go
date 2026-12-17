// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	. "cogentcore.org/core/svg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEllipseArc tests making the paths of arcs of each type, and reading
// them back from their paths.
func TestEllipseArc(t *testing.T) {
	keep := ppath.ArcToCubeImmediate
	ppath.ArcToCubeImmediate = false
	defer func() { ppath.ArcToCubeImmediate = keep }()
	for _, typ := range []ArcTypes{ArcOpen, ArcSlice, ArcChord} {
		for _, ang := range [][2]float32{{0, 1.5}, {1, 5}, {5, 1}, {0.5, 0.5}} {
			a := EllipseArc{Center: math32.Vec2(50, 40), Radius: math32.Vec2(30, 20), Type: typ}
			a.SetAngles(ang[0], ang[1])
			b, ok := PathArc(a.Path())
			require.True(t, ok, "%v %v: %s", typ, ang, a.Path().ToSVG())
			assert.InDelta(t, a.Center.X, b.Center.X, 0.01)
			assert.InDelta(t, a.Center.Y, b.Center.Y, 0.01)
			assert.InDelta(t, a.Radius.X, b.Radius.X, 0.01)
			assert.InDelta(t, a.Radius.Y, b.Radius.Y, 0.01)
			assert.InDelta(t, a.Start, b.Start, 0.001, "%v %v", typ, ang)
			assert.InDelta(t, a.End, b.End, 0.001)
			if a.Whole() {
				assert.True(t, b.Whole(), "same angles: whole")
				assert.Equal(t, ArcOpen, b.Type)
			} else {
				assert.Equal(t, typ, b.Type)
			}
		}
	}
	a := EllipseArc{Center: math32.Vec2(0, 0), Radius: math32.Vec2(10, 5)}
	a.SetAngles(0, math32.Pi/2)
	assert.InDelta(t, 0, a.Point(a.End).X, 0.001)
	assert.InDelta(t, 5, a.Point(a.End).Y, 0.001, "positive angles go toward y")
	assert.InDelta(t, math32.Pi/2, a.Angle(math32.Vec2(0, 1)), 0.001)

	for _, d := range []string{
		"M 0,0 L 10,10",
		"M 0,0 A 10,10 0 0 1 20,0 M 30,0 A 10,10 0 0 1 50,0", // two
		"M 0,0 A 10,10 0 0 1 20,0 A 10,10 0 0 0 40,0",        // turns back
		"M 0,0 A 20,10 30 0 1 20,0",                          // rotated
		"M 0,0 A 10,10 0 0 1 20,0 L 5,5 Z",                   // not the center
		"M 0,0 A 10,10 0 0 1 20,0 C 1,1 2,2 3,3",             // a curve
		"M 5,0 L 0,0 A 10,10 0 0 1 20,0 Z",                   // not from the center
	} {
		p, err := ppath.ParseSVGPath(d)
		require.NoError(t, err)
		_, ok := PathArc(p)
		assert.False(t, ok, d)
	}
	p, err := ppath.ParseSVGPath("M 10,0 L 20,0 A 10,10 0 0 1 0,0 Z") // from the center
	require.NoError(t, err)
	b, ok := PathArc(p)
	require.True(t, ok)
	assert.Equal(t, ArcSlice, b.Type, "a slice")
	assert.InDelta(t, math32.Pi, b.End, 0.001)
	p, err = ppath.ParseSVGPath("M 0,0 A 10,10 0 0 0 20,0") // the other way
	require.NoError(t, err)
	b, ok = PathArc(p)
	require.True(t, ok)
	assert.InDelta(t, 0, b.Start, 0.001, "from its end")
	assert.InDelta(t, math32.Pi, b.End, 0.001)
	p, err = ppath.ParseSVGPath("M 20,0 A 10,10 45 0 1 0,0") // a circle, rotated
	require.NoError(t, err)
	b, ok = PathArc(p)
	require.True(t, ok, "a circle is never rotated")
	assert.InDelta(t, 0, b.Start, 0.001)
	assert.InDelta(t, math32.Pi, b.End, 0.001)
}

// attr returns the value of the given attribute of the element of the
// given id in the given xml, as a number.
func attr(t *testing.T, xml, id, name string) float32 {
	t.Helper()
	el := xml[strings.Index(xml, `id="`+id+`"`):]
	el = el[:strings.Index(el, ">")]
	m := regexp.MustCompile(name + `="([^"]*)"`).FindStringSubmatch(el)
	require.NotNil(t, m, "%s in %s", name, el)
	v, err := strconv.ParseFloat(m[1], 32)
	require.NoError(t, err)
	return float32(v)
}

// TestInkscapeArc tests that the attributes of an Inkscape arc are
// written from its data, and those of the Inkscape namespaces of a path
// as attributes, not in its style.
func TestInkscapeArc(t *testing.T) {
	keep := ppath.ArcToCubeImmediate
	ppath.ArcToCubeImmediate = false
	defer func() { ppath.ArcToCubeImmediate = keep }()
	sv := openString(t, `<svg viewBox="0 0 100 100" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd">
<path id="arc" sodipodi:type="arc" sodipodi:cx="50" sodipodi:cy="50" sodipodi:rx="20" sodipodi:ry="10" sodipodi:start="0" sodipodi:end="1.5707963" sodipodi:open="true" sodipodi:arc-type="arc" d="M 70,50 A 20,10 0 0 1 50,60" style="fill:none;stroke:#000000"/>
<path id="curve" sodipodi:nodetypes="cc" inkscape:connector-curvature="0" inkscape:path-effect="#pe" d="M 0,0 L 10,10" style="stroke:#000000"/>
</svg>`)
	p := sv.FindNamedElement("arc").(*Path)
	assert.Equal(t, "arc", p.Properties["sodipodi:type"])
	out := sv.XMLString()
	assert.InDelta(t, 50, attr(t, out, "arc", "sodipodi:cx"), 0.001)
	assert.InDelta(t, 1.5708, attr(t, out, "arc", "sodipodi:end"), 0.001)
	assert.Contains(t, out, `sodipodi:open="true"`)
	assert.Contains(t, out, `sodipodi:arc-type="arc"`)
	assert.Equal(t, 1, strings.Count(out, "sodipodi:cx="), "written once")
	assert.Contains(t, out, `sodipodi:nodetypes="cc"`, "an attribute")
	assert.Contains(t, out, `inkscape:connector-curvature="0"`)
	assert.NotContains(t, out, "nodetypes:", "not in a style")
	assert.NotContains(t, out, "path-effect", "a live path effect is not kept")
	assert.NotContains(t, out, "sodipodi:type:")

	p.Data.Transform(math32.Translate2D(10, 5)) // moved: written where it is
	out = sv.XMLString()
	assert.InDelta(t, 60, attr(t, out, "arc", "sodipodi:cx"), 0.001)
	assert.InDelta(t, 55, attr(t, out, "arc", "sodipodi:cy"), 0.001)

	p.Data.Transform(math32.Rotate2D(0.5)) // rotated: a path
	out = sv.XMLString()
	assert.NotContains(t, out, "sodipodi:cx")
	assert.NotContains(t, out, "sodipodi:type")
	assert.Contains(t, out, `sodipodi:nodetypes="cc"`)
}

// TestPathArcQuarterTurns tests that arcs of ellipses rotated by quarter
// turns are arcs, with their ends where the path has them: ppath stores
// an arc whose ry is larger than its rx with the radii swapped, rotated
// by π/2.
func TestPathArcQuarterTurns(t *testing.T) {
	ppath.ArcToCubeImmediate = false
	defer func() { ppath.ArcToCubeImmediate = true }()
	for _, c := range []struct {
		rx, ry, phi  float32
		large, sweep bool
		radius       math32.Vector2 // that of the arc, as it is drawn
	}{
		{222.5, 224.7, 0, true, true, math32.Vec2(222.5, 224.7)},
		{40, 80, 0, false, true, math32.Vec2(40, 80)},
		{80, 40, math32.Pi, false, false, math32.Vec2(80, 40)},
		{80, 40, math32.Pi / 2, true, false, math32.Vec2(40, 80)},
		{80, 40, -math32.Pi / 2, false, true, math32.Vec2(40, 80)},
	} {
		var p ppath.Path
		p.MoveTo(100, 200)
		p.ArcTo(c.rx, c.ry, c.phi, ppath.ArcSize(c.large), ppath.ArcSweep(c.sweep), 130, 120)
		a, ok := PathArc(p)
		if !assert.True(t, ok, "%v: %s", c, p.ToSVG()) {
			continue
		}
		// its ends, in either order (an EllipseArc runs counterclockwise)
		st, ed := a.Point(a.Start), a.Point(a.End)
		if st.DistanceTo(math32.Vec2(100, 200)) > ed.DistanceTo(math32.Vec2(100, 200)) {
			st, ed = ed, st
		}
		assert.Less(t, st.DistanceTo(math32.Vec2(100, 200)), float32(0.05), "%v start %v", c, st)
		assert.Less(t, ed.DistanceTo(math32.Vec2(130, 120)), float32(0.05), "%v end %v", c, ed)
		// its axes (its radii may be scaled up to reach)
		assert.InDelta(t, c.radius.X/c.radius.Y, a.Radius.X/a.Radius.Y, 0.001, "%v radius %v", c, a.Radius)
	}
}

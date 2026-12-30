// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/units"
)

// Gradient is a linear, radial or conic gradient of CSS, as in a background-image,
// which has no size of its own: it is placed in a box of any size.
type Gradient struct {

	// Radial is whether it is a radial-gradient.
	Radial bool

	// Conic is whether it is a conic-gradient, whose stops are in turns
	// around its center, from its Angle.
	Conic bool

	// Repeating is whether its stops repeat.
	Repeating bool

	// Angle is the direction of a linear gradient, in radians clockwise
	// from the top, unless it has a corner.
	Angle float32

	// Corner has the signs of the direction to a corner of the box (as for
	// "to top right"), or 0 for none.
	Corner math32.Vector2

	// Circle is whether a radial gradient is a circle, instead of an ellipse.
	Circle bool

	// Extent is the size of a radial gradient, as "farthest-corner".
	Extent string

	// Size is the size of a radial gradient of no extent.
	Size [2]GradientLength

	// Center is the center of a radial or conic gradient.
	Center [2]GradientLength

	// Stops are the color stops.
	Stops []GradientStop
}

// GradientLength is a length in a gradient, in px or as a fraction.
type GradientLength struct {
	Value    float32
	Fraction bool
}

// dots returns the length in pixels, for the given size that it is a
// fraction of and dots per px.
func (l GradientLength) dots(size, dp float32) float32 {
	if l.Fraction {
		return l.Value * size
	}
	return l.Value * dp
}

// GradientStop is a color stop of a [Gradient].
type GradientStop struct {
	Color color.RGBA

	// Pos is the position of the stop, if HasPos.
	Pos    GradientLength
	HasPos bool
}

// ParseGradient returns the given linear-, radial- or conic-gradient (or the
// repeating one), with its lengths by the given environment, or nil if it is
// not one that is supported.
func ParseGradient(env *LengthEnv, v string) *Gradient {
	name, args, ok := strings.Cut(strings.TrimSpace(v), "(")
	if !ok || !strings.HasSuffix(args, ")") {
		return nil
	}
	name = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "-webkit-")
	if name != strings.ToLower(strings.TrimSpace(strings.SplitN(v, "(", 2)[0])) {
		return nil // (the old syntax, of other angles)
	}
	g := &Gradient{Angle: math.Pi, Extent: "farthest-corner", Center: [2]GradientLength{{0.5, true}, {0.5, true}}}
	name, g.Repeating = strings.CutPrefix(name, "repeating-")
	switch name {
	case "linear-gradient":
	case "radial-gradient":
		g.Radial = true
	case "conic-gradient":
		g.Conic, g.Angle = true, 0
	default:
		return nil
	}
	parts := SplitTopLevel(strings.TrimSuffix(args, ")"), ',')
	for i, part := range parts {
		fs := SplitTopLevelSpaces(strings.ToLower(strings.TrimSpace(part)))
		if len(fs) == 0 {
			return nil
		}
		if i == 0 {
			// the color space that it is interpolated in
			for j, f := range fs {
				if f == "in" {
					fs = fs[:j]
					break
				}
			}
			if len(fs) == 0 || g.shape(env, fs) {
				continue
			}
		}
		if !g.stop(env, fs) {
			return nil
		}
	}
	if len(g.Stops) == 0 {
		return nil
	}
	return g
}

// IsFaint returns whether all of the colors of the gradient are mostly
// transparent.
func (g *Gradient) IsFaint() bool {
	for _, s := range g.Stops {
		if s.Color.A > 96 {
			return false
		}
	}
	return true
}

// IsOpaque returns whether all of the colors of the gradient are opaque.
func (g *Gradient) IsOpaque() bool {
	for _, s := range g.Stops {
		if s.Color.A < 255 {
			return false
		}
	}
	return true
}

// shape sets the direction or shape of the gradient from the given fields,
// and returns whether these are one.
func (g *Gradient) shape(env *LengthEnv, fs []string) bool {
	if g.Radial {
		return g.radialShape(env, fs)
	}
	if g.Conic {
		return g.conicShape(env, fs)
	}
	if fs[0] == "to" {
		for _, f := range fs[1:] {
			switch f {
			case "left":
				g.Corner.X = -1
			case "right":
				g.Corner.X = 1
			case "top":
				g.Corner.Y = -1
			case "bottom":
				g.Corner.Y = 1
			}
		}
		if g.Corner.X == 0 || g.Corner.Y == 0 { // (a side)
			g.Angle = math32.Atan2(g.Corner.X, -g.Corner.Y)
			g.Corner = math32.Vector2{}
		}
		return true
	}
	if len(fs) != 1 {
		return false
	}
	a, ok := gradientAngle(fs[0])
	if ok {
		g.Angle = a
	}
	return ok
}

// gradientAngle returns the given angle in radians.
func gradientAngle(v string) (float32, bool) {
	for _, u := range []struct {
		suffix string
		scale  float64
	}{{"grad", math.Pi / 200}, {"deg", math.Pi / 180}, {"rad", 1}, {"turn", 2 * math.Pi}} {
		if n, ok := strings.CutSuffix(v, u.suffix); ok {
			a, err := strconv.ParseFloat(n, 64)
			return float32(a * u.scale), err == nil
		}
	}
	return 0, false
}

// conicShape is [Gradient.shape] for a conic gradient, as
// "from 45deg at 50% 50%".
func (g *Gradient) conicShape(env *LengthEnv, fs []string) bool {
	found := false
	if len(fs) >= 2 && fs[0] == "from" {
		a, ok := gradientAngle(fs[1])
		if !ok && fs[1] != "0" {
			return false
		}
		g.Angle, found, fs = a, true, fs[2:]
	}
	if len(fs) >= 2 && fs[0] == "at" {
		g.center(env, fs[1:])
		found = true
	}
	return found
}

// stopPos returns the given position of a color stop.
func (g *Gradient) stopPos(env *LengthEnv, v string) (GradientLength, bool) {
	if g.Conic {
		if a, ok := gradientAngle(v); ok {
			return GradientLength{a / (2 * math.Pi), true}, true
		}
	}
	return gradientLength(env, v)
}

// radialShape is [Gradient.shape] for a radial gradient, as
// "circle 20px at left top".
func (g *Gradient) radialShape(env *LengthEnv, fs []string) bool {
	var sizes []GradientLength
	found := false
fields:
	for i, f := range fs {
		switch f {
		case "circle":
			g.Circle = true
		case "ellipse":
		case "closest-side", "closest-corner", "farthest-side", "farthest-corner":
			g.Extent = f
		case "at":
			g.center(env, fs[i+1:])
			found = true
			break fields
		default:
			l, ok := gradientLength(env, f)
			if !ok {
				return false
			}
			sizes = append(sizes, l)
		}
		found = true
	}
	if n := len(sizes); n > 0 {
		g.Extent = ""
		g.Size = [2]GradientLength{sizes[0], sizes[n-1]}
		g.Circle = g.Circle || n == 1
	}
	return found
}

// center sets the center of a radial gradient from the given position.
func (g *Gradient) center(env *LengthEnv, fs []string) {
	x, y := MaskPosition(strings.Join(fs, " "))
	g.Center = [2]GradientLength{{x, true}, {y, true}}
	for d := range min(2, len(fs)) { // (as "at 10px 20px")
		if l, ok := gradientLength(env, fs[d]); ok {
			g.Center[d] = l
		}
	}
}

// stop adds the color stop of the given fields: a color with up to two
// positions, and returns whether it is one. A position without a color
// (a hint) is ignored.
func (g *Gradient) stop(env *LengthEnv, fs []string) bool {
	if _, ok := g.stopPos(env, fs[0]); ok {
		return len(fs) == 1
	}
	u, ok := ParseColor(fs[0]).(*image.Uniform)
	if !ok || len(fs) > 3 {
		return false
	}
	st := GradientStop{Color: colors.AsRGBA(u.C)}
	if len(fs) == 1 {
		g.Stops = append(g.Stops, st)
	}
	for _, f := range fs[1:] {
		if st.Pos, st.HasPos = g.stopPos(env, f); !st.HasPos {
			return false
		}
		g.Stops = append(g.Stops, st)
	}
	return true
}

// gradientLength returns the given length or percentage.
func gradientLength(env *LengthEnv, v string) (GradientLength, bool) {
	if v == "" || (v[0] < '0' || v[0] > '9') && v[0] != '.' && v[0] != '-' && v[0] != '+' && !strings.HasSuffix(v, ")") {
		return GradientLength{}, false
	}
	if n, ok := strings.CutSuffix(v, "%"); ok {
		f, err := strconv.ParseFloat(n, 32)
		return GradientLength{float32(f) / 100, true}, err == nil
	}
	l, ok := env.Length(v, units.UnitPw)
	if !ok || l.Unit != units.UnitDp || l.Custom != nil {
		return GradientLength{}, false
	}
	return GradientLength{Value: l.Value}, true
}

// PlacedGradient is a [Gradient] in a box, with the colors of its pixels.
type PlacedGradient struct {
	radial, conic, repeating bool

	angle float32 // where a conic gradient starts

	// dir is the direction of a linear gradient, scaled so that its product
	// with a position from center is the position along the gradient, or the
	// inverse of the radii of a radial one.
	dir, center math32.Vector2
	stops       []placedStop
}

// placedStop is a color stop at a position along the gradient (0-1).
type placedStop struct {
	pos   float32
	color [4]float32
}

// Place places the gradient in a box of the given size, in pixels, with the
// given dots per px.
func (g *Gradient) Place(size math32.Vector2, dp float32) *PlacedGradient {
	pg := &PlacedGradient{radial: g.Radial, conic: g.Conic, repeating: g.Repeating, angle: g.Angle}
	length := float32(1) // that the positions of the stops are of, in pixels
	if g.Conic {
		pg.center = math32.Vec2(g.Center[0].dots(size.X, dp), g.Center[1].dots(size.Y, dp))
		pg.dir = math32.Vec2(1, 1)
	} else if g.Radial {
		c := math32.Vec2(g.Center[0].dots(size.X, dp), g.Center[1].dots(size.Y, dp))
		r := g.radii(c, size, dp)
		pg.center, length = c, r.X
		pg.dir = math32.Vec2(1/max(r.X, 1e-3), 1/max(r.Y, 1e-3))
	} else {
		dir := math32.Vec2(math32.Sin(g.Angle), -math32.Cos(g.Angle))
		if g.Corner != (math32.Vector2{}) {
			// (its middle goes through the other two corners)
			dir = math32.Vec2(g.Corner.X*size.Y, g.Corner.Y*size.X).Normal()
		}
		length = max(math32.Abs(dir.X)*size.X+math32.Abs(dir.Y)*size.Y, 1e-3)
		pg.dir = dir.DivScalar(length)
		pg.center = size.MulScalar(0.5).Sub(dir.MulScalar(length / 2)) // (the start)
	}
	pg.placeStops(g.Stops, length, dp)
	return pg
}

// radii returns the radii of a radial gradient of the given center in a box
// of the given size.
func (g *Gradient) radii(c, size math32.Vector2, dp float32) math32.Vector2 {
	if g.Extent == "" {
		r := math32.Vec2(g.Size[0].dots(size.X, dp), g.Size[1].dots(size.Y, dp))
		if g.Circle {
			r.Y = r.X
		}
		return r
	}
	pick := func(a, b float32) float32 { // of the distances to two sides
		a, b = math32.Abs(a), math32.Abs(b)
		if strings.HasPrefix(g.Extent, "closest") {
			return min(a, b)
		}
		return max(a, b)
	}
	r := math32.Vec2(pick(c.X, size.X-c.X), pick(c.Y, size.Y-c.Y))
	corner := strings.HasSuffix(g.Extent, "corner")
	switch {
	case g.Circle && corner:
		return math32.Vector2Scalar(r.Length())
	case g.Circle:
		return math32.Vector2Scalar(pick(r.X, r.Y))
	case corner: // the ellipse of the sides, through the corner
		return r.MulScalar(math32.Sqrt2)
	}
	return r
}

// placeStops sets the stops from the given ones, with the positions of those
// without one, for the given length of the gradient in pixels.
func (pg *PlacedGradient) placeStops(stops []GradientStop, length, dp float32) {
	n := len(stops)
	pg.stops = make([]placedStop, n)
	has := make([]bool, n)
	last := math32.Inf(-1)
	for i, s := range stops {
		c := s.Color
		pg.stops[i].color = [4]float32{float32(c.R), float32(c.G), float32(c.B), float32(c.A)}
		has[i] = s.HasPos || i == 0 || i == n-1
		if !has[i] {
			continue
		}
		p := float32(0)
		if s.HasPos {
			p = s.Pos.dots(length, dp) / max(length, 1e-3)
		} else if i > 0 {
			p = 1
		}
		last = max(last, p) // (they do not go back)
		pg.stops[i].pos = last
	}
	for i := 1; i < n; i++ { // evenly between the others
		if has[i] {
			continue
		}
		j := i
		for !has[j] {
			j++
		}
		from, to := pg.stops[i-1].pos, pg.stops[j].pos
		for k := i; k < j; k++ {
			pg.stops[k].pos = from + (to-from)*float32(k-i+1)/float32(j-i+1)
		}
		i = j
	}
}

// At returns the color (premultiplied by its alpha) at the given position in
// the box, in pixels.
func (pg *PlacedGradient) At(x, y float32) color.RGBA {
	dx, dy := (x-pg.center.X)*pg.dir.X, (y-pg.center.Y)*pg.dir.Y
	t := dx + dy
	if pg.radial {
		t = math32.Sqrt(dx*dx + dy*dy)
	} else if pg.conic {
		t = (math32.Atan2(dx, -dy) - pg.angle) / (2 * math.Pi)
		t -= math32.Floor(t)
	}
	first, last := &pg.stops[0], &pg.stops[len(pg.stops)-1]
	if span := last.pos - first.pos; pg.repeating && span > 0 {
		t = (t - first.pos) / span
		t = first.pos + (t-math32.Floor(t))*span
	}
	if t < first.pos {
		return first.rgba()
	}
	for i := 1; i < len(pg.stops); i++ {
		b := &pg.stops[i]
		if t >= b.pos {
			continue
		}
		a := &pg.stops[i-1]
		if a.color == b.color {
			return a.rgba()
		}
		f := (t - a.pos) / (b.pos - a.pos)
		var c placedStop
		for k := range c.color {
			c.color[k] = a.color[k] + (b.color[k]-a.color[k])*f
		}
		return c.rgba()
	}
	return last.rgba()
}

func (s *placedStop) rgba() color.RGBA {
	return color.RGBA{uint8(s.color[0] + 0.5), uint8(s.color[1] + 0.5), uint8(s.color[2] + 0.5), uint8(s.color[3] + 0.5)}
}

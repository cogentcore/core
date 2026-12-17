// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg

import (
	"encoding/xml"
	"fmt"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
)

// ArcTypes are the kinds of [EllipseArc]: how the ends of the arc
// are joined, as the arc-type of an Inkscape arc.
type ArcTypes int32 //enums:enum -trim-prefix Arc -transform lower

const (
	// ArcOpen is an open arc: its ends are not joined.
	ArcOpen ArcTypes = iota

	// ArcSlice is a slice (a pie): its ends are joined to the center.
	ArcSlice

	// ArcChord is a chord: its ends are joined by a line.
	ArcChord
)

// inkscapeArcType returns the value of the sodipodi:arc-type attribute of
// an Inkscape arc of the given type.
func inkscapeArcType(t ArcTypes) string {
	if t == ArcOpen {
		return "arc"
	}
	return t.String()
}

// EllipseArc is an arc of an ellipse whose axes are those of its
// coordinates (it is not rotated), as Inkscape has it (a path with
// sodipodi:type="arc"): from the angle Start to the angle End, in the
// direction of positive angles (from the x axis toward the y axis),
// where the point at angle t is Center + (Radius.X cos t, Radius.Y sin t).
type EllipseArc struct {
	Center math32.Vector2

	Radius math32.Vector2

	// Start and End are the angles of the ends of the arc, in radians,
	// with Start in [0, 2π) and Start < End <= Start + 2π. The arc is the
	// whole ellipse when End = Start + 2π.
	Start, End float32

	// Type is how the ends of the arc are joined.
	Type ArcTypes
}

// arcEpsilon is the tolerance of angles, in radians, and of distances,
// relative to the radius, for [EllipseArc].
const arcEpsilon = 1e-3

// Whole returns whether the arc is the whole ellipse.
func (a *EllipseArc) Whole() bool {
	return a.End-a.Start >= 2*math32.Pi-arcEpsilon
}

// Point returns the point of the ellipse of the arc at the given angle.
func (a *EllipseArc) Point(t float32) math32.Vector2 {
	sin, cos := math32.Sincos(t)
	return a.Center.Add(math32.Vec2(a.Radius.X*cos, a.Radius.Y*sin))
}

// Angle returns the angle of the point of the ellipse of the arc in the
// direction of the given point from its center, in [0, 2π).
func (a *EllipseArc) Angle(pt math32.Vector2) float32 {
	d := pt.Sub(a.Center)
	if a.Radius.X == 0 || a.Radius.Y == 0 {
		return 0
	}
	return normAngle(math32.Atan2(d.Y/a.Radius.Y, d.X/a.Radius.X))
}

// SetAngles sets the angles of the ends of the arc, which is the whole
// ellipse if they are the same (within a small tolerance).
func (a *EllipseArc) SetAngles(start, end float32) {
	a.Start = normAngle(start)
	span := normAngle(end - a.Start)
	if span < arcEpsilon || span > 2*math32.Pi-arcEpsilon {
		span = 2 * math32.Pi
	}
	a.End = a.Start + span
}

// normAngle returns the given angle in [0, 2π).
func normAngle(t float32) float32 {
	t = math32.Mod(t, 2*math32.Pi)
	if t < 0 {
		t += 2 * math32.Pi
	}
	if t >= 2*math32.Pi {
		t = 0
	}
	return t
}

// Path returns the path of the arc: a whole ellipse is drawn as two arcs
// and closed; a slice adds lines to and from the center, and a chord a
// line between the ends, which close it. The arcs are arc commands, made
// as such (not curves) whatever [ppath.ArcToCubeImmediate] is.
func (a *EllipseArc) Path() ppath.Path {
	p := ppath.Path{}
	st := a.Point(a.Start)
	p.MoveTo(st.X, st.Y)
	arc := func(t0, t1 float32) {
		e := a.Point(t1)
		large := ppath.ArcSize(t1-t0 > math32.Pi)
		p = append(p, ppath.ArcTo, a.Radius.X, a.Radius.Y, 0, ppath.FromArcFlags(large, ppath.Clockwise), e.X, e.Y, ppath.ArcTo)
	}
	if a.Whole() {
		arc(a.Start, a.Start+math32.Pi)
		arc(a.Start+math32.Pi, a.Start+2*math32.Pi)
		p.Close()
		return p
	}
	arc(a.Start, a.End)
	switch a.Type {
	case ArcSlice:
		p.LineTo(a.Center.X, a.Center.Y)
		p.Close()
	case ArcChord:
		p.Close()
	}
	return p
}

// PathArc returns the arc that the given path draws, and whether it draws
// one: a path of arcs of one ellipse that is not rotated (or of a circle),
// one after the other in one direction, from its start, which may then
// have a line to the center of the ellipse (a slice), and be closed (a
// slice, or a chord, or the whole ellipse), as [EllipseArc.Path] makes.
// A slice may also start at the center, with a line to the start of its
// arcs.
// An arc in the negative direction is the same arc from its end to its
// start. The Type of a whole ellipse is [ArcOpen].
func PathArc(p ppath.Path) (EllipseArc, bool) {
	var a EllipseArc
	narcs := 0
	var span float32
	toCenter, closed := false, false
	fromCenter := false // a line from the start, the center, before the arcs
	var start math32.Vector2
	for s := p.Scanner(); s.Scan(); {
		cmd := s.Cmd()
		if closed {
			return a, false // only one subpath
		}
		switch cmd {
		case ppath.MoveTo:
			if s.Index() > 0 {
				return a, false
			}
			start = s.End()
		case ppath.ArcTo:
			if toCenter {
				return a, false
			}
			rx, ry, phi, large, sweep := s.Arc()
			rx, ry = math32.Abs(rx), math32.Abs(ry)
			start, end := s.Start(), s.End()
			if lambda := ppath.EllipseRadiiCorrection(start, rx, ry, phi, end); lambda > 1 {
				rx *= lambda
				ry *= lambda
			}
			circle := math32.Abs(rx-ry) <= arcEpsilon*max(rx, ry)
			quarters, aligned := axisQuarters(phi)
			if !circle && !aligned {
				return a, false // rotated
			}
			cx, cy, t0, t1 := ppath.EllipseToCenter(start.X, start.Y, rx, ry, phi, large, sweep, end.X, end.Y)
			// the angles of the ellipse rotated by phi are those of the
			// drawing less phi, for a circle, and for an ellipse rotated
			// by quarter turns, whose radii are swapped for an odd number
			// of them (as ppath stores arcs whose ry is larger than rx)
			t0 += phi
			t1 += phi
			if !circle && quarters%2 == 1 {
				rx, ry = ry, rx
			}
			ctr := math32.Vec2(cx, cy)
			if narcs == 0 {
				a.Center = ctr
				a.Radius = math32.Vec2(rx, ry)
				a.Start = t0
			} else {
				tol := arcEpsilon * max(rx, ry, 1)
				if ctr.Sub(a.Center).Length() > tol || math32.Abs(rx-a.Radius.X) > tol || math32.Abs(ry-a.Radius.Y) > tol {
					return a, false
				}
				if (t1-t0 > 0) != (span > 0) {
					return a, false // turns back
				}
			}
			span += t1 - t0
			narcs++
		case ppath.LineTo:
			if narcs == 0 {
				if fromCenter {
					return a, false
				}
				fromCenter = true
				break
			}
			tol := arcEpsilon * max(a.Radius.X, a.Radius.Y, 1)
			if fromCenter || toCenter || s.End().Sub(a.Center).Length() > tol {
				return a, false
			}
			toCenter = true
		case ppath.Close:
			closed = true
		default:
			return a, false
		}
	}
	if narcs == 0 || span == 0 {
		return a, false
	}
	if fromCenter {
		if !closed || start.Sub(a.Center).Length() > arcEpsilon*max(a.Radius.X, a.Radius.Y, 1) {
			return a, false
		}
		toCenter = true
	}
	if span < 0 { // the same arc, from its end
		a.Start += span
		span = -span
	}
	if span > 2*math32.Pi+arcEpsilon {
		return a, false
	}
	a.Start = normAngle(a.Start)
	a.End = a.Start + min(span, 2*math32.Pi)
	switch {
	case a.Whole():
		a.End = a.Start + 2*math32.Pi
		if toCenter {
			return a, false
		}
	case toCenter:
		if !closed {
			return a, false
		}
		a.Type = ArcSlice
	case closed:
		a.Type = ArcChord
	}
	return a, true
}

// axisQuarters returns the number of quarter turns (0 to 3) of the given
// rotation of an ellipse, and whether it is a multiple of π/2, so that
// the axes of the ellipse are those of the coordinates.
func axisQuarters(phi float32) (int, bool) {
	q := phi / (math32.Pi / 2)
	n := math32.Round(q)
	if math32.Abs(q-n)*(math32.Pi/2) >= arcEpsilon {
		return 0, false
	}
	return ((int(n) % 4) + 4) % 4, true
}

// inkscapeArcProperties are the properties of a path that is an Inkscape
// arc: they are written from the arc that its data draws by
// [writeInkscapeArc], not as they are.
var inkscapeArcProperties = map[string]bool{
	"sodipodi:type": true, "sodipodi:cx": true, "sodipodi:cy": true,
	"sodipodi:rx": true, "sodipodi:ry": true, "sodipodi:start": true,
	"sodipodi:end": true, "sodipodi:open": true, "sodipodi:arc-type": true,
}

// writeInkscapeArc adds the attributes of an Inkscape arc to the given
// element of the given path, if it is one (with a sodipodi:type of "arc"),
// from the arc that its data draws, so that they are always those of its
// data, and none if it draws no such arc (then Inkscape draws it as the
// path it is). The type of a whole ellipse is that of its arc-type
// property.
func writeInkscapeArc(se *xml.StartElement, g *Path) {
	if t, _ := g.Properties["sodipodi:type"].(string); t != "arc" {
		return
	}
	a, ok := PathArc(g.Data)
	if !ok {
		return
	}
	typ := inkscapeArcType(a.Type)
	if a.Whole() {
		if at, ok := g.Properties["sodipodi:arc-type"].(string); ok {
			typ = at
		}
	}
	f := func(v float32) string {
		if v == 0 {
			v = 0 // not -0
		}
		return fmt.Sprintf("%g", v)
	}
	XMLAddAttr(&se.Attr, "sodipodi:type", "arc")
	XMLAddAttr(&se.Attr, "sodipodi:cx", f(a.Center.X))
	XMLAddAttr(&se.Attr, "sodipodi:cy", f(a.Center.Y))
	XMLAddAttr(&se.Attr, "sodipodi:rx", f(a.Radius.X))
	XMLAddAttr(&se.Attr, "sodipodi:ry", f(a.Radius.Y))
	XMLAddAttr(&se.Attr, "sodipodi:start", f(a.Start))
	XMLAddAttr(&se.Attr, "sodipodi:end", f(a.End))
	XMLAddAttr(&se.Attr, "sodipodi:arc-type", typ)
	if typ == "arc" && !a.Whole() {
		XMLAddAttr(&se.Attr, "sodipodi:open", "true")
	}
}

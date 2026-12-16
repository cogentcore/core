// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package intersect

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
)

// Distance returns the shortest distance from the point (x,y) to the
// outline of the path, i.e., its centerline as it would be stroked,
// including the closing segments of closed subpaths. Curves are
// flattened into lines with the given tolerance as the maximum deviation,
// but only the curves whose control points are near enough to the point
// to possibly be closer than the closest one found so far. It returns
// [math32.Inf] for a path with no segments.
func Distance(p ppath.Path, x, y, tolerance float32) float32 {
	return distance(p, math32.Vec2(x, y), math32.Inf(1), -1, tolerance)
}

// Near returns whether the point (x,y) is within the given distance d of the
// outline of the path, i.e., its centerline as it would be stroked, including
// the closing segments of closed subpaths. For a stroke of width w, d = w/2
// tests whether the point is on the stroke, with round joins and caps
// (miter joins and square caps reach a bit further). It is the same as
// Distance(p, x, y, tolerance) <= d, but faster: segments whose control
// points are further than d from the point are skipped without flattening
// them, and it stops at the first segment within d.
func Near(p ppath.Path, x, y, d, tolerance float32) bool {
	return distance(p, math32.Vec2(x, y), d, d, tolerance) <= d
}

// distance returns the distance from pt to the outline of p, or a value
// greater than maxd if no segment is within maxd of pt. It returns as soon
// as it finds a segment within stop of pt.
func distance(p ppath.Path, pt math32.Vector2, maxd, stop, tolerance float32) float32 {
	best := maxd // segments further than this are skipped
	found := math32.Inf(1)
	update := func(d float32) bool {
		if d < found {
			found = d
		}
		if d < best {
			best = d
		}
		return found <= stop
	}
	for s := p.Scanner(); s.Scan(); {
		cmd := s.Cmd()
		start, end := s.Start(), s.End()
		switch cmd {
		case ppath.MoveTo:
			continue
		case ppath.LineTo, ppath.Close:
			if update(SegmentDistance(pt, start, end)) {
				return found
			}
			continue
		}
		var bb math32.Box2
		switch cmd {
		case ppath.QuadTo:
			bb = pointsBox(start, s.CP1(), end) // the curve is within its control points
		case ppath.CubeTo:
			bb = pointsBox(start, s.CP1(), s.CP2(), end)
		case ppath.ArcTo:
			rx, ry, phi, large, sweep := s.Arc()
			cx, cy, _, _ := ppath.EllipseToCenter(start.X, start.Y, rx, ry, phi, large, sweep, end.X, end.Y)
			r := max(math32.Abs(rx), math32.Abs(ry)) * max(1, ppath.EllipseRadiiCorrection(start, rx, ry, phi, end))
			bb = math32.B2(cx-r, cy-r, cx+r, cy+r)
		}
		if bb.DistanceToPoint(pt) > best {
			continue
		}
		fl := Flatten(s.Path(), tolerance)
		for fs := fl.Scanner(); fs.Scan(); {
			if fs.Cmd() == ppath.MoveTo {
				continue
			}
			if update(SegmentDistance(pt, fs.Start(), fs.End())) {
				return found
			}
		}
	}
	return found
}

// SegmentDistance returns the shortest distance from the point pt
// to the line segment from a to b.
func SegmentDistance(pt, a, b math32.Vector2) float32 {
	ab := b.Sub(a)
	l2 := ab.LengthSquared()
	if l2 == 0 {
		return pt.Sub(a).Length()
	}
	t := math32.Clamp(pt.Sub(a).Dot(ab)/l2, 0, 1)
	return pt.Sub(a.Add(ab.MulScalar(t))).Length()
}

// pointsBox returns the bounding box of the given points.
func pointsBox(pts ...math32.Vector2) math32.Box2 {
	bb := math32.B2Empty()
	for _, p := range pts {
		bb.ExpandByPoint(p)
	}
	return bb
}

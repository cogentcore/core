// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package svg

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/ppath/intersect"
)

// NodePath returns the geometry of the given shape node as a path, in its
// local coordinates (before its transform), as it is drawn: the [Path] data
// itself, or a new path for a [Rect], [Circle], [Ellipse], [Line], [Polyline]
// or [Polygon]. It returns nil for other nodes (groups, text, images etc).
func NodePath(n Node) ppath.Path {
	p := ppath.New()
	switch g := n.(type) {
	case *Path:
		return g.Data
	case *Rect:
		if g.Radius.X == 0 && g.Radius.Y == 0 {
			p.Rectangle(g.Pos.X, g.Pos.Y, g.Size.X, g.Size.Y)
		} else {
			p.RoundedRectangle(g.Pos.X, g.Pos.Y, g.Size.X, g.Size.Y, g.Radius.X)
		}
	case *Circle:
		p.Circle(g.Pos.X, g.Pos.Y, g.Radius)
	case *Ellipse:
		p.Ellipse(g.Pos.X, g.Pos.Y, g.Radii.X, g.Radii.Y)
	case *Line:
		p.Line(g.Start.X, g.Start.Y, g.End.X, g.End.Y)
	case *Polygon:
		if len(g.Points) < 2 {
			return nil
		}
		p.Polygon(g.Points...)
	case *Polyline:
		if len(g.Points) < 2 {
			return nil
		}
		p.Polyline(g.Points...)
	default:
		return nil
	}
	return *p
}

// ContainsPoint returns whether the given node paints the given point, in
// the coordinates of its [NodeBase.BBox] (the pixels of the SVG). This is
// the hit test for selecting what is under the mouse. A point within the
// given tolerance (in the same pixels) of what is painted counts too, so
// that thin lines and small shapes can be hit.
//
// The bounding box is checked first, so most nodes are excluded at little
// cost. For a shape (see [NodePath]), a point is in its fill if the fill is
// painted and the point is inside the shape according to its fill rule (open
// subpaths are filled as if closed, as they are drawn), and on its stroke if
// it is within half the stroke width (plus tolerance) of the outline, which
// counts round joins and caps (miter joins and square caps reach a bit
// further). A shape with no visible fill or stroke paints nothing.
// A [Group] contains the point if any of its children does. Other nodes,
// such as text and images, are hit anywhere in their bounding box.
func ContainsPoint(n Node, pt math32.Vector2, tolerance float32) bool {
	nb := n.AsNodeBase()
	if nb.Paint.Off || !nb.Paint.Display {
		return false
	}
	bb := nb.BBox
	bb.Min.SetSubScalar(tolerance)
	bb.Max.SetAddScalar(tolerance)
	if !bb.ContainsPoint(pt) {
		return false
	}
	if _, isGroup := n.(*Group); isGroup {
		for _, kid := range nb.Children {
			if k, ok := kid.(Node); ok && ContainsPoint(k, pt, tolerance) {
				return true
			}
		}
		return false
	}
	p := NodePath(n)
	if p == nil {
		return nb.BBox.ContainsPoint(pt)
	}
	xf := nb.ParentTransform(true)
	lpt := xf.Inverse().MulPoint(pt)
	sx, sy := xf.ExtractScale()
	scale := max(math32.Abs(sx), math32.Abs(sy))
	if scale == 0 {
		return false
	}
	ltol := tolerance / scale // tolerance in local coordinates
	pc := &nb.Paint
	fill := pc.Fill.Color != nil && pc.Fill.Opacity > 0
	stroke := pc.Stroke.Color != nil && pc.Stroke.Opacity > 0 && pc.Stroke.Width.Dots > 0
	if !fill && !stroke {
		return false
	}
	if fill && intersect.Contains(closeSubpaths(p), lpt.X, lpt.Y, pc.Fill.Rule) {
		return true
	}
	d := ltol
	if stroke {
		d += 0.5 * pc.Stroke.Width.Dots
	}
	return intersect.Near(p, lpt.X, lpt.Y, d, max(ltol/4, 0.01))
}

// StrokeContainsPoint returns whether the stroke of the given node paints
// the given point, in the coordinates of its [NodeBase.BBox], within the
// given tolerance, as [ContainsPoint] tests it: whether the point is within
// half the stroke width (plus tolerance) of the outline of a shape with a
// visible stroke. It is false for a group and for a node that is not a shape
// (see [NodePath]). The stroke is painted over the fill, so a point that is
// on the stroke is where the stroke is seen, whatever the fill.
func StrokeContainsPoint(n Node, pt math32.Vector2, tolerance float32) bool {
	nb := n.AsNodeBase()
	if nb.Paint.Off || !nb.Paint.Display {
		return false
	}
	pc := &nb.Paint
	if pc.Stroke.Color == nil || pc.Stroke.Opacity <= 0 || pc.Stroke.Width.Dots <= 0 {
		return false
	}
	bb := nb.BBox
	bb.Min.SetSubScalar(tolerance)
	bb.Max.SetAddScalar(tolerance)
	if !bb.ContainsPoint(pt) {
		return false
	}
	if _, isGroup := n.(*Group); isGroup {
		return false
	}
	p := NodePath(n)
	if p == nil {
		return false
	}
	xf := nb.ParentTransform(true)
	lpt := xf.Inverse().MulPoint(pt)
	sx, sy := xf.ExtractScale()
	scale := max(math32.Abs(sx), math32.Abs(sy))
	if scale == 0 {
		return false
	}
	ltol := tolerance / scale // tolerance in local coordinates
	return intersect.Near(p, lpt.X, lpt.Y, ltol+0.5*pc.Stroke.Width.Dots, max(ltol/4, 0.01))
}

// closeSubpaths returns the path with every open subpath closed, as they
// are filled; it returns p itself if they all are closed.
func closeSubpaths(p ppath.Path) ppath.Path {
	ps := p.Split()
	open := false
	for _, sp := range ps {
		if !sp.Closed() {
			open = true
			break
		}
	}
	if !open {
		return p
	}
	cp := ppath.Path{}
	for _, sp := range ps {
		if !sp.Closed() {
			sp = sp.Clone()
			sp.Close()
		}
		cp = cp.Append(sp)
	}
	return cp
}

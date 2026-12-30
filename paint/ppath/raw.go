// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ppath

// The raw functions add exactly the commands that they are given, where
// [Path.LineTo] and the others leave out those without a length and merge
// lines that go on in the same direction. This is for what draws these
// differently, such as a line without a length, which is a dot if it is
// stroked with round caps. The functions that compute with paths, such as
// their intersections, expect paths without such commands.

// startRaw starts a subpath, for a raw command that is not in one: at the
// origin if the path is empty, or at the start of the subpath that was
// closed before it.
func (p *Path) startRaw() {
	if len(*p) == 0 || (*p)[len(*p)-1] == Close {
		pos := p.Pos()
		*p = append(*p, MoveTo, pos.X, pos.Y, MoveTo)
	}
}

// RawLineTo adds a line to (x,y) as [Path.LineTo] does, but always adds it,
// as its own command, even if it has no length or extends the last line.
func (p *Path) RawLineTo(x, y float32) {
	p.startRaw()
	*p = append(*p, LineTo, x, y, LineTo)
}

// RawQuadTo adds a quadratic Bézier curve as [Path.QuadTo] does, but always
// as a curve, even if it has no length or is a line.
func (p *Path) RawQuadTo(cpx, cpy, x, y float32) {
	p.startRaw()
	*p = append(*p, QuadTo, cpx, cpy, x, y, QuadTo)
}

// RawCubeTo adds a cubic Bézier curve as [Path.CubeTo] does, but always as
// a curve, even if it has no length or is a line.
func (p *Path) RawCubeTo(cpx1, cpy1, cpx2, cpy2, x, y float32) {
	p.startRaw()
	*p = append(*p, CubeTo, cpx1, cpy1, cpx2, cpy2, x, y, CubeTo)
}

// RawClose closes the current subpath as [Path.Close] does, but keeps its
// last line, even if that ends at its start, and a subpath of only its
// start. It does nothing if there is no subpath to close.
func (p *Path) RawClose() {
	if len(*p) == 0 || (*p)[len(*p)-1] == Close {
		return
	}
	start := p.StartPos()
	*p = append(*p, Close, start.X, start.Y, Close)
}

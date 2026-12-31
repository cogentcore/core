// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shaped

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/text/textpos"
)

// SelectRegion adds the selection to given region of runes from
// the original source runes. Use SelectReset to clear first if desired.
func (ls *Lines) SelectRegion(r textpos.Range) {
	nr := ls.Source.Len()
	r = r.Intersect(textpos.Range{Start: 0, End: nr})
	for li := range ls.Lines {
		ln := &ls.Lines[li]
		lr := r.Intersect(ln.SourceRange)
		if lr.Len() > 0 {
			ln.Selections = append(ln.Selections, lr)
		}
	}
}

// SelectReset removes all existing selected regions.
func (ls *Lines) SelectReset() {
	for li := range ls.Lines {
		ln := &ls.Lines[li]
		ln.Selections = nil
	}
}

// HighlightRegion adds the selection(s) to given region of runes from
// the original source runes. Use HighlightReset to clear first if desired.
func (ls *Lines) HighlightRegion(rs ...textpos.Range) {
	nr := ls.Source.Len()
	for _, r := range rs {
		r = r.Intersect(textpos.Range{Start: 0, End: nr})
		for li := range ls.Lines {
			ln := &ls.Lines[li]
			lr := r.Intersect(ln.SourceRange)
			if lr.Len() > 0 {
				ln.Highlights = append(ln.Highlights, lr)
			}
		}
	}
}

// HighlightReset removes all existing selected regions.
func (ls *Lines) HighlightReset() {
	for li := range ls.Lines {
		ln := &ls.Lines[li]
		ln.Highlights = nil
	}
}

// RuneToLinePos returns the [textpos.Pos] line and character position for given rune
// index in Lines source. If ti >= source Len(), returns a position just after
// the last actual rune.
func (ls *Lines) RuneToLinePos(ti int) textpos.Pos {
	if len(ls.Lines) == 0 {
		return textpos.Pos{}
	}
	n := ls.Source.Len()
	el := len(ls.Lines) - 1
	ep := textpos.Pos{Line: el, Char: ls.Lines[el].SourceRange.End}
	if ti >= n {
		return ep
	}
	for li := range ls.Lines {
		ln := &ls.Lines[li]
		if !ln.SourceRange.Contains(ti) {
			continue
		}
		return textpos.Pos{Line: li, Char: ti - ln.SourceRange.Start}
	}
	return ep // shouldn't happen
}

// RuneFromLinePos returns the rune index in Lines source for given
// [textpos.Pos] line and character position. Returns Len() of source
// if it goes past that.
func (ls *Lines) RuneFromLinePos(tp textpos.Pos) int {
	if len(ls.Lines) == 0 {
		return 0
	}
	n := ls.Source.Len()
	nl := len(ls.Lines)
	if tp.Line >= nl {
		return n
	}
	ln := &ls.Lines[tp.Line]
	return ln.SourceRange.Start + tp.Char
}

// RuneAtLineDelta returns the rune index in Lines source at given
// relative vertical offset in lines from the current line for given rune.
// It uses pixel locations of glyphs and the LineHeight to find the
// rune at given vertical offset with the same horizontal position.
// If the delta goes out of range, it will return the appropriate in-range
// rune index at the closest horizontal position.
func (ls *Lines) RuneAtLineDelta(ti, lineDelta int) int {
	rp := ls.RuneBounds(ti).Center()
	tp := rp
	ld := float32(lineDelta) * ls.LineHeight // todo: should iterate over lines for different sizes..
	tp.Y = math32.Clamp(tp.Y+ld, ls.Bounds.Min.Y+2, ls.Bounds.Max.Y-2)
	return ls.RuneAtPoint(tp, math32.Vector2{})
}

// RuneBounds returns the glyph bounds for given rune index in Lines source,
// relative to the upper-left corner of the lines bounding box.
// If the index is >= the source length, it returns a box at the end of the
// rendered text (i.e., where a cursor should be to add more text).
func (ls *Lines) RuneBounds(ti int) math32.Box2 {
	n := ls.Source.Len()
	zb := math32.Box2{}
	if len(ls.Lines) == 0 {
		return zb
	}
	start := ls.Offset
	if ti >= n { // goto end
		ln := ls.Lines[len(ls.Lines)-1]
		off := start.Add(ln.Offset)
		ep := ln.Bounds.Max.Add(off)
		ep.Y = ln.Bounds.Min.Y + off.Y
		return math32.Box2{Min: ep, Max: ep}
	}
	for li := range ls.Lines {
		ln := &ls.Lines[li]
		if !ln.SourceRange.Contains(ti) {
			continue
		}
		off := start.Add(ln.Offset)
		for ri := range ln.Runs {
			run := ln.Runs[ri]
			rr := run.Runes()
			if !rr.Contains(ti) { // (not in order in text that is right to left)
				off.X += run.Advance()
				continue
			}
			bb := run.RuneBounds(ti)
			return bb.Translate(off)
		}
	}
	return zb
}

// CursorX returns the horizontal position of a cursor before the rune with
// the given index in the source, or after the last one for the length of the
// source, relative to the left of the lines bounding box: on
// the left of the rune, or on its right if it is right to left.
func (ls *Lines) CursorX(ti int) float32 {
	n := ls.Source.Len()
	if ti < n || n == 0 {
		bb := ls.RuneBounds(ti)
		if ls.rightToLeftAt(ti) {
			return bb.Max.X
		}
		return bb.Min.X
	}
	if ls.rightToLeftAt(n - 1) {
		return ls.RuneBounds(n - 1).Min.X
	}
	return ls.RuneBounds(n).Max.X
}

// rightToLeftAt returns whether the rune with the given
// index in the source is in a run that is right to left.
func (ls *Lines) rightToLeftAt(ti int) bool {
	for li := range ls.Lines {
		if !ls.Lines[li].SourceRange.Contains(ti) {
			continue
		}
		for _, run := range ls.Lines[li].Runs {
			if run.Runes().Contains(ti) {
				return run.RightToLeft()
			}
		}
	}
	return false
}

// RuneAtPoint returns the rune index in Lines source, at given rendered location,
// based on given starting location for rendering. If the point is out of the
// line bounds, the nearest point is returned (e.g., start of line based on Y coordinate).
func (ls *Lines) RuneAtPoint(pt math32.Vector2, start math32.Vector2) int {
	start.SetAdd(ls.Offset)
	lbb := ls.Bounds.Translate(start)
	if !lbb.ContainsPoint(pt) {
		// smaller bb so point will be inside stuff
		sbb := math32.Box2{Min: lbb.Min.Add(math32.Vec2(0, 2)), Max: lbb.Max.Sub(math32.Vec2(0, 2))}
		pt = sbb.ClampPoint(pt)
	}
	nl := len(ls.Lines)
	for li := range ls.Lines {
		ln := &ls.Lines[li]
		off := start.Add(ln.Offset)
		lbb := ln.Bounds.Translate(off)
		if !lbb.ContainsPoint(pt) {
			if pt.Y >= lbb.Min.Y && pt.Y < lbb.Max.Y { // this is our line
				if pt.X <= lbb.Min.X {
					return ln.SourceRange.Start
				}
				return ln.SourceRange.End
			}
			continue
		}
		for ri := range ln.Runs {
			run := ln.Runs[ri]
			rbb := run.AsBase().MaxBounds.Translate(off)
			if !rbb.ContainsPoint(pt) {
				off.X += run.Advance()
				continue
			}
			rp := run.RuneAtPoint(ls.Source, pt, off)
			if rp == run.Runes().End && li < nl-1 { // if not at full end, don't go past
				rp--
			}
			return rp
		}
		return ln.SourceRange.End
	}
	return 0
}

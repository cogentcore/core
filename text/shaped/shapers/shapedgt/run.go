// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedgt

import (
	"slices"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/textpos"
	"github.com/cogentcore/typesetting/di"
	"github.com/cogentcore/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// Run is a span of text with the same font properties, with full rendering information.
type Run struct {
	shaped.RunBase
	shaping.Output
}

func (run *Run) AsBase() *shaped.RunBase {
	return &run.RunBase
}

func (run *Run) Advance() float32 {
	return math32.FromFixed(run.Output.Advance)
}

// Runes returns our rune range using textpos.Range
func (run *Run) Runes() textpos.Range {
	return textpos.Range{Start: run.Output.Runes.Offset, End: run.Output.Runes.Offset + run.Output.Runes.Count}
}

// GlyphBoundsBox returns the math32.Box2 version of [Run.GlyphBounds],
// providing a tight bounding box for given glyph within this run.
func (run *Run) GlyphBoundsBox(g *shaping.Glyph) math32.Box2 {
	if run.Math.Path != nil {
		return run.MaxBounds
	}
	return math32.B2FromFixed(run.GlyphBounds(g))
}

// GlyphBounds returns the tight bounding box for given glyph within this run.
func (run *Run) GlyphBounds(g *shaping.Glyph) fixed.Rectangle26_6 {
	if run.Math.Path != nil {
		return run.MaxBounds.ToFixed()
	}
	if run.Direction.IsVertical() {
		if run.Direction.IsSideways() {
			return fixed.Rectangle26_6{Min: fixed.Point26_6{X: g.XBearing, Y: -g.YBearing}, Max: fixed.Point26_6{X: g.XBearing + g.Width, Y: -g.YBearing - g.Height}}
		}
		return fixed.Rectangle26_6{Min: fixed.Point26_6{X: -g.XBearing - g.Width/2, Y: g.Height - g.YOffset}, Max: fixed.Point26_6{X: g.XBearing + g.Width/2, Y: -(g.YBearing + g.Height) - g.YOffset}}
	}
	return fixed.Rectangle26_6{Min: fixed.Point26_6{X: g.XBearing, Y: -g.YBearing}, Max: fixed.Point26_6{X: g.XBearing + g.Width, Y: -g.YBearing - g.Height}}
}

// GlyphLineBoundsBox returns the math32.Box2 version of [Run.GlyphLineBounds],
// providing a line-level bounding box for given glyph within this run.
func (run *Run) GlyphLineBoundsBox(g *shaping.Glyph) math32.Box2 {
	if run.Math.Path != nil {
		return run.MaxBounds
	}
	return math32.B2FromFixed(run.GlyphLineBounds(g))
}

// GlyphLineBounds returns the line-level bounding box for given glyph within this run.
func (run *Run) GlyphLineBounds(g *shaping.Glyph) fixed.Rectangle26_6 {
	if run.Math.Path != nil {
		return run.MaxBounds.ToFixed()
	}
	rb := run.Bounds()
	if run.Direction.IsVertical() { // todo: fixme
		if run.Direction.IsSideways() {
			return fixed.Rectangle26_6{Min: fixed.Point26_6{X: g.XBearing, Y: -g.YBearing}, Max: fixed.Point26_6{X: g.XBearing + g.Width, Y: -g.YBearing - g.Height}}
		}
		return fixed.Rectangle26_6{Min: fixed.Point26_6{X: -g.XBearing - g.Width/2, Y: g.Height - g.YOffset}, Max: fixed.Point26_6{X: g.XBearing + g.Width/2, Y: -(g.YBearing + g.Height) - g.YOffset}}
	}
	return fixed.Rectangle26_6{Min: fixed.Point26_6{X: g.XBearing, Y: rb.Min.Y}, Max: fixed.Point26_6{X: g.XBearing + g.Width, Y: rb.Max.Y}}
}

// LineBounds returns the LineBounds for given Run as a math32.Box2
// bounding box
func (run *Run) LineBounds() math32.Box2 {
	if run.Math.Path != nil {
		return run.MaxBounds
	}
	return math32.B2FromFixed(run.Bounds())
}

// Bounds returns the LineBounds for given Run as rect bounding box.
// See [Run.BoundsBox] for a version returning the float32 [math32.Box2].
func (run *Run) Bounds() fixed.Rectangle26_6 {
	if run.Math.Path != nil {
		return run.MaxBounds.ToFixed()
	}
	mb := run.MaxBounds
	// todo: for a vertical run, ascent and descent describe horizontal, and
	// advance is vertical: fixed.Rectangle26_6{Min: fixed.Point26_6{X: -lb.Ascent, Y: 0},
	// Max: fixed.Point26_6{X: -gapdec, Y: -run.Output.Advance}}
	return fixed.Rectangle26_6{Min: fixed.Point26_6{X: 0, Y: mb.Min.ToFixed().Y},
		Max: fixed.Point26_6{X: run.Output.Advance, Y: mb.Max.ToFixed().Y}}
}

// RunBounds returns the Advance-based Bounds for this Run as rect bounding box,
// that reflects the total space of the run, using Ascent & Descent for font
// for the vertical dimension in horizontal text.
func (run *Run) RunBounds() fixed.Rectangle26_6 {
	if run.Math.Path != nil {
		return run.MaxBounds.ToFixed()
	}
	lb := &run.Output.LineBounds
	if run.Direction.IsVertical() {
		// ascent, descent describe horizontal, advance is vertical
		return fixed.Rectangle26_6{Min: fixed.Point26_6{X: -lb.Ascent, Y: 0},
			Max: fixed.Point26_6{X: -lb.Descent, Y: -run.Output.Advance}}
	}
	return fixed.Rectangle26_6{Min: fixed.Point26_6{X: 0, Y: -lb.Ascent},
		Max: fixed.Point26_6{X: run.Output.Advance, Y: -lb.Descent}}
}

// GlyphsAt returns the indexs of the glyph(s) at given original source rune index.
// Empty if none found.
func (run *Run) GlyphsAt(i int) []int {
	var gis []int
	for gi := range run.Glyphs {
		g := &run.Glyphs[gi]
		if g.TextIndex() > i {
			break
		}
		if g.TextIndex() == i {
			gis = append(gis, gi)
		}
	}
	return gis
}

// FirstGlyphAt returns the index of the first glyph at or above given original
// source rune index, returns -1 if none found.
func (run *Run) FirstGlyphAt(i int) int {
	for gi := range run.Glyphs {
		g := &run.Glyphs[gi]
		if g.TextIndex() >= i {
			return gi
		}
	}
	return -1
}

// LastGlyphAt returns the index of the last glyph at given original source rune index,
// returns -1 if none found.
func (run *Run) LastGlyphAt(i int) int {
	ng := len(run.Glyphs)
	for gi := ng - 1; gi >= 0; gi-- {
		g := &run.Glyphs[gi]
		if g.TextIndex() <= i {
			return gi
		}
	}
	return -1
}

// SetGlyphXAdvance sets the x advance on all glyphs to given value:
// for monospaced case. If cells is non-nil, the advance of each glyph is
// multiplied by the number of cells for the index of its source rune,
// for wide characters, which are centered in their cells. Glyphs that
// do not have it yet are copied first, as runs of the shape cache share them.
func (run *Run) SetGlyphXAdvance(adv fixed.Int26_6, cells func(ri int) int) {
	ncells := func(g *shaping.Glyph) int {
		if cells == nil {
			return 1
		}
		return cells(g.TextIndex())
	}
	if slices.ContainsFunc(run.Glyphs, func(g shaping.Glyph) bool { return g.Advance != adv*fixed.Int26_6(ncells(&g)) }) {
		run.Glyphs = slices.Clone(run.Glyphs)
	}
	run.Output.Advance = 0
	for gi := range run.Glyphs {
		g := &run.Glyphs[gi]
		n := ncells(g)
		gadv := adv * fixed.Int26_6(n)
		if n > 1 { // center in the cells, from the last advance
			g.XOffset += (gadv - g.Advance) / 2
		}
		g.Advance = gadv
		run.Output.Advance += g.Advance
	}
	if !run.Direction.IsVertical() { // the background etc use the max bounds
		run.MaxBounds.Max.X = math32.FromFixed(run.Output.Advance)
	}
}

// RuneAtPoint returns the index of the rune in the source, which contains given point,
// using the maximal glyph bounding box. Off is the offset for this run within overall
// image rendering context of point coordinates. Assumes point is already identified
// as being within the [Run.MaxBounds].
func (run *Run) RuneAtPoint(src rich.Text, pt, off math32.Vector2) int {
	// todo: vertical case!
	adv := off.X
	rr := run.Runes()
	for gi := range run.Glyphs {
		g := &run.Glyphs[gi]
		cri := g.TextIndex()
		gadv := math32.FromFixed(g.Advance)
		mx := adv + gadv
		// fmt.Println(gi, cri, adv, mx, pt.X)
		if pt.X >= adv && pt.X < mx {
			// fmt.Println("fits!")
			return cri
		}
		adv += gadv
	}
	return rr.End
}

// RuneBounds returns the maximal line-bounds level bounding box for given rune index.
func (run *Run) RuneBounds(ri int) math32.Box2 {
	gis := run.GlyphsAt(ri)
	if len(gis) == 0 {
		return run.clusterRuneBounds(ri)
	}
	return run.GlyphRegionBounds(gis[0], gis[len(gis)-1])
}

// clusterRuneBounds returns the bounds of the given rune within the glyph
// cluster that it is shaped into, but does not start, such as the i of an
// fi ligature: its share of the advance of the cluster, from the start of
// the cluster in the direction of the run. Empty if it is not in a cluster.
func (run *Run) clusterRuneBounds(ri int) math32.Box2 {
	if run.Direction.IsVertical() {
		return math32.Box2{}
	}
	off, adv := float32(0), float32(0)
	nr, k := 0, -1
	for gi := range run.Glyphs {
		g := &run.Glyphs[gi]
		ga := math32.FromFixed(g.Advance)
		if g.TextIndex() <= ri && ri < g.TextIndex()+g.RunesCount() {
			adv += ga
			nr, k = g.RunesCount(), ri-g.TextIndex()
			continue
		}
		if k >= 0 {
			break
		}
		off += ga
	}
	if k < 0 || nr == 0 {
		return math32.Box2{}
	}
	// the share of the rune, counted from the right for right-to-left text
	if run.Direction.Progression() != di.FromTopLeft {
		k = nr - 1 - k
	}
	w := adv / float32(nr)
	mb := run.MaxBounds
	mb.Min.X = off + float32(k)*w
	mb.Max.X = mb.Min.X + w
	return mb
}

// RangeBounds returns the bounds of the glyphs of the given range of runes of
// the source, which are within the run, for drawing its background, as for a
// selection. It returns false if there are none.
func (run *Run) RangeBounds(r textpos.Range) (math32.Box2, bool) {
	if run.RightToLeft() {
		first, last := run.clusterRuneBounds(r.Start), run.clusterRuneBounds(r.End-1)
		if first == (math32.Box2{}) || last == (math32.Box2{}) {
			return first, false
		}
		first.ExpandByBox(last)
		return first, true
	}
	fi := run.FirstGlyphAt(r.Start)
	li := run.LastGlyphAt(r.End - 1)
	if fi < 0 || li < fi {
		return math32.Box2{}, false
	}
	return run.GlyphRegionBounds(fi, li).Canon(), true
}

// RightToLeft returns whether the text of the run is right to left.
func (run *Run) RightToLeft() bool {
	return !run.Direction.IsVertical() && run.Direction.Progression() != di.FromTopLeft
}

// GlyphRegionBounds returns the maximal line-bounds level bounding box
// between two glyphs in this run, where the st comes before the ed.
func (run *Run) GlyphRegionBounds(st, ed int) math32.Box2 {
	if run.Direction.IsVertical() {
		// todo: write me!
		return math32.Box2{}
	}
	sg := &run.Glyphs[st]
	stb := run.GlyphLineBoundsBox(sg)
	mb := run.MaxBounds
	off := float32(0)
	for gi := range st {
		g := &run.Glyphs[gi]
		off += math32.FromFixed(g.Advance)
	}
	mb.Min.X = off + stb.Min.X - 2
	for gi := st; gi <= ed; gi++ {
		g := &run.Glyphs[gi]
		gb := run.GlyphBoundsBox(g)
		mb.Max.X = off + gb.Max.X + 2
		off += math32.FromFixed(g.Advance)
	}
	return mb
}

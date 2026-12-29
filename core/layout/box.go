// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// BoxSizingSpace returns the size of the padding and border of an element
// with the given style if its Min and Max sizes include them
// ([styles.Style.BorderBox]), which is subtracted from them for the size of
// the content, or zero otherwise.
func BoxSizingSpace(s *styles.Style) math32.Vector2 {
	if !s.BorderBox {
		return math32.Vector2{}
	}
	return s.Padding.Dots().Size().Add(s.Border.Width.Dots().Size())
}

// BasisWidth returns the total width of an element with the given style and
// size from its [styles.Style.Basis] (which must be positive): the basis,
// which is of its border box for box-sizing: border-box, down to its
// min-content width, and up to its Max.
func BasisWidth(s *styles.Style, sz *GeomSize) float32 {
	fb := max(s.Basis.X.Dots-BoxSizingSpace(s).X, 0)
	w := math32.Ceil(max(fb+sz.Space.X, sz.MinWidth))
	if mx := sz.Max.X; mx > 0 {
		w = min(w, mx+sz.Space.X)
	}
	return w
}

// SetSpace sets the Space of an element with the given style and geometry
// to the size of its [styles.Style.BoxSpace], and its content offset to the
// position of it.
func SetSpace(s *styles.Style, g *GeomState) {
	space := s.BoxSpace()
	g.Size.Space = space.Size().Ceil()
	g.ContentOffset = space.Pos().Floor()
}

// SizeFromStyle sets the initial sizes of an element with the given style
// and geometry, which are its Min and Max, and its Actual size from its Min.
// It is the first step of SizeUp. Sizes that are relative to the size of the
// parent are not known yet (see [SizeFromParent]).
func SizeFromStyle(s *styles.Style, g *GeomState) {
	sz := &g.Size
	SetSpace(s, g)
	sz.InnerSpace.SetZero()
	sz.Min = s.Min.Dots().Ceil()
	sz.Max = s.Max.Dots().Ceil()
	if s.Min.X.Unit == units.UnitPw || s.Min.X.Unit == units.UnitPh {
		sz.Min.X = 0
	}
	if s.Min.Y.Unit == units.UnitPw || s.Min.Y.Unit == units.UnitPh {
		sz.Min.Y = 0
	}
	if s.Max.X.Unit == units.UnitPw || s.Max.X.Unit == units.UnitPh {
		sz.Max.X = 0
	}
	if s.Max.Y.Unit == units.UnitPw || s.Max.Y.Unit == units.UnitPh {
		sz.Max.Y = 0
	}
	if bs := BoxSizingSpace(s); bs != (math32.Vector2{}) {
		for d := math32.X; d <= math32.Y; d++ {
			if m := sz.Min.Dim(d); m > 0 {
				sz.Min.SetDim(d, max(m-bs.Dim(d), 0))
			}
			if m := sz.Max.Dim(d); m > 0 {
				sz.Max.SetDim(d, max(m-bs.Dim(d), 1))
			}
		}
	}
	sz.Internal.SetZero()
	sz.SetInitContentMin(sz.Min)
	sz.SetTotalFromContent(&sz.Actual)
}

// StyleMin returns the Min size of the style in dots, rounded up,
// without the dimensions that are relative to the size of the parent
// (pw and ph units), which are not known until the parent is sized (see
// [SizeFromParent]), as in [SizeFromStyle]:
// their dots are of the size of the parent when the element was styled (as
// the scene, for a text field of a height of 100% of the search box of
// duckduckgo.com, which was as high as the window).
func StyleMin(s *styles.Style) math32.Vector2 {
	m := s.Min.Dots().Ceil()
	if s.Min.X.Unit == units.UnitPw || s.Min.X.Unit == units.UnitPh {
		m.X = 0
	}
	if s.Min.Y.Unit == units.UnitPw || s.Min.Y.Unit == units.UnitPh {
		m.Y = 0
	}
	return m
}

// SizeFromParent updates the sizes of an element with the given style and
// size that are relative to the size of its parent, which has the given
// style and size, and returns whether there are any. The height is that
// which the style of the parent specifies, if hasHeight.
func SizeFromParent(s *styles.Style, sz *GeomSize, ps *styles.Style, pg *GeomSize, height float32, hasHeight bool) bool {
	effmin := sz.Min
	psz := pg.Alloc.Content.Sub(pg.InnerSpace)
	// A percentage Max width of a child of a grid that spans columns (and
	// that is not also its Min, as for the percentage tracks of grids and
	// the widths of the columns of tables, which are of the grid, as are
	// those of the cells of one column of tables) is of its grid area, the
	// columns that it spans with the gaps between them, as in CSS, not of
	// the grid without all of its gaps (as a max-width of 100% of a child
	// of 12 columns of nytimes.com/wirecutter, which was narrower than the
	// grid by its 11 gaps).
	maxBase := psz.X
	if ps.Display == styles.Grid && sz.Alloc.Total.X > 0 && s.Min.X.Unit != units.UnitPw && s.ColSpan > 1 {
		maxBase = sz.Alloc.Total.X
	}
	if hasHeight {
		// a percentage of the height of the parent is of its specified
		// height, as in CSS, not of the height that it is given, which can
		// be that of its content: with that, a text field of a height of
		// 100% in frames of 100% (as the search box of duckduckgo.com)
		// made them higher by its padding on each pass
		psz.Y = height
	}
	bs := BoxSizingSpace(s)
	got := false
	for d := math32.X; d <= math32.Y; d++ {
		if s.Min.Dim(d).Unit == units.UnitPw {
			got = true
			effmin.SetDim(d, max(psz.X*0.01*s.Min.Dim(d).Value-bs.Dim(d), 0))
		}
		if s.Min.Dim(d).Unit == units.UnitPh {
			got = true
			effmin.SetDim(d, max(psz.Y*0.01*s.Min.Dim(d).Value-bs.Dim(d), 0))
		}
		if s.Max.Dim(d).Unit == units.UnitPw {
			got = true
			base := psz.X
			if d == math32.X {
				base = maxBase
			}
			sz.Max.SetDim(d, max(base*0.01*s.Max.Dim(d).Value-bs.Dim(d), 1))
		}
		if s.Max.Dim(d).Unit == units.UnitPh {
			got = true
			sz.Max.SetDim(d, max(psz.Y*0.01*s.Max.Dim(d).Value-bs.Dim(d), 1))
		}
		// custom sizes are computed with the size of the parent too (as a
		// calc() of CSS with a percentage and a length, as the width of
		// calc(100% - 256px) of the grids of github.com)
		if mn := s.Min.Dim(d); mn.Custom != nil {
			got = true
			uc := s.UnitContext
			uc.Paw, uc.Pah = psz.X, psz.Y
			v := max(math32.Ceil(mn.Custom(&uc))-bs.Dim(d), 0)
			effmin.SetDim(d, v)
			sz.Min.SetDim(d, v)
		}
		if mx := s.Max.Dim(d); mx.Custom != nil {
			got = true
			uc := s.UnitContext
			uc.Paw, uc.Pah = psz.X, psz.Y
			sz.Max.SetDim(d, max(math32.Ceil(mx.Custom(&uc))-bs.Dim(d), 1))
		}
	}
	if got {
		// the min is of the content, and the total has the space around it
		// (as the padding of the 21.5% navigation of pkg.go.dev, which was
		// narrower by its padding)
		effmin = effmin.Add(sz.Space)
		sz.FitTotalMax(&sz.Actual.Total, effmin)
		sz.FitTotalMax(&sz.Alloc.Total, effmin)
		sz.SetContentFromTotal(&sz.Actual)
		sz.SetContentFromTotal(&sz.Alloc)
	}
	return got
}

// RelativeMax returns whether the Max size of the given style is relative
// to the size of the parent (a percentage of it, or a calc of one).
func RelativeMax(s *styles.Style) bool {
	for d := math32.X; d <= math32.Y; d++ {
		mx := s.Max.Dim(d)
		if mx.Custom != nil || mx.Unit == units.UnitPw || mx.Unit == units.UnitPh {
			return true
		}
	}
	return false
}

// aspectHeight returns the height of the content of an element with the given
// style for its
// [styles.Style.AspectRatio] at the given width of its content, or 0 if
// it has none, or if its height is set (by its Min).
func aspectHeight(s *styles.Style, w float32) float32 {
	r := s.AspectRatio
	if r <= 0 || w <= 0 || s.Min.Y.Value > 0 {
		return 0
	}
	if s.BorderBox {
		bs := BoxSizingSpace(s)
		return max(math32.Ceil((w+bs.X)/r-bs.Y), 0)
	}
	return math32.Ceil(w / r)
}

// SizeAspect makes the actual height of the content of an element with the
// given style and size at least the height for its aspect ratio at its actual width (see
// [styles.Style.AspectRatio]), and its allocated height too if alloc,
// for its children (in SizeDown). It returns whether the actual height
// changed.
func SizeAspect(s *styles.Style, sz *GeomSize, alloc bool) bool {
	w := sz.Actual.Content.X
	if alloc && s.Grow.X > 0 && sz.Alloc.Content.X > w {
		w = sz.Alloc.Content.X // as wide as its allocation (as a block)
		if sz.Max.X > 0 {
			w = min(w, sz.Max.X)
		}
	}
	h := aspectHeight(s, w)
	if h <= 0 {
		return false
	}
	if alloc && sz.Alloc.Content.Y < h {
		sz.Alloc.Content.Y = h
		sz.SetTotalFromContent(&sz.Alloc)
	}
	if sz.Actual.Content.Y >= h {
		return false
	}
	sz.Actual.Content.Y = h
	sz.SetTotalFromContent(&sz.Actual)
	return true
}

// GrowToAlloc returns the size that an element with the given style grows to
// from its actual size within its allocation,
// for any dimension with a non-zero Grow factor.
// If Grow is < 1, then the size is increased in proportion, but
// any factor > 1 produces a full fill along that dimension.
// Returns true if this resulted in a change.
// The given max is the Max size for the given sizes, which are both either
// Content or Total sizes, with 0 for no Max.
func GrowToAlloc(s *styles.Style, act, alloc, mx math32.Vector2) (math32.Vector2, bool) {
	change := false
	for d := math32.X; d <= math32.Y; d++ {
		grw := s.Grow.Dim(d)
		allocd := alloc.Dim(d)
		actd := act.Dim(d)
		if grw > 0 && allocd > actd {
			grw := min(1, grw)
			nsz := math32.Ceil(actd + grw*(allocd-actd))
			styles.SetClampMax(&nsz, mx.Dim(d))
			if nsz != actd {
				change = true
			}
			act.SetDim(d, nsz)
		}
	}
	return act.Ceil(), change
}

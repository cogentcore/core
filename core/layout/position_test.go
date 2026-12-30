// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

// insetStyle returns a style with no inset set.
func insetStyle() *styles.Style {
	s := &styles.Style{}
	s.Inset.Set(units.Auto())
	return s
}

func TestOutOfFlow(t *testing.T) {
	cbpos, cbsz := math32.Vec2(10, 20), math32.Vec2(200, 100)
	size, static := math32.Vec2(40, 30), math32.Vec2(15, 25)
	tests := []struct {
		name  string
		inset func(s *styles.Style)
		size  math32.Vector2
		pos   math32.Vector2
	}{
		{"none", func(s *styles.Style) {}, size, static},
		{"left and top", func(s *styles.Style) { s.Inset.Left, s.Inset.Top = dots(5), dots(6) }, size, math32.Vec2(15, 26)},
		{"right and bottom", func(s *styles.Style) { s.Inset.Right, s.Inset.Bottom = dots(5), dots(6) }, size, math32.Vec2(165, 84)},
		{"all sides", func(s *styles.Style) { s.Inset.Set(dots(5)) }, math32.Vec2(190, 90), math32.Vec2(15, 25)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, sz := insetStyle(), &GeomSize{}
			sz.Actual.Total = size
			tt.inset(s)
			SizeOutOfFlow(s, sz, cbsz)
			assert.Equal(t, tt.size, sz.Actual.Total)
			assert.Equal(t, tt.size, sz.Alloc.Total)
			assert.Equal(t, tt.pos, OutOfFlowPos(s, sz.Actual.Total, static, cbpos, cbsz))
		})
	}
}

func TestSizeOutOfFlowRelative(t *testing.T) {
	s, sz := insetStyle(), &GeomSize{}
	s.Min.Set(units.Pw(50), units.Ph(25))
	SizeOutOfFlow(s, sz, math32.Vec2(200, 100))
	assert.Equal(t, math32.Vec2(100, 25), sz.Actual.Total)
}

func TestAddOutOfFlowExtent(t *testing.T) {
	s, sz := insetStyle(), &GeomSize{MinWidth: 40}
	sz.Actual.Total.Set(40, 30)
	ext := math32.Vec2(20, 100)
	AddOutOfFlowExtent(s, sz, &ext)
	assert.Equal(t, math32.Vec2(40, 100), ext)
	s.Inset.Left, s.Inset.Bottom = dots(10), dots(500)
	AddOutOfFlowExtent(s, sz, &ext)
	assert.Equal(t, math32.Vec2(50, 100), ext, "nothing past the far side")
}

func TestRelativeOffset(t *testing.T) {
	s := insetStyle()
	assert.Equal(t, math32.Vector2{}, RelativeOffset(s))
	s.Inset.Right, s.Inset.Top = dots(5), dots(6)
	assert.Equal(t, math32.Vec2(-5, 6), RelativeOffset(s))
}

// TestStickyOffset has an element of a height of 20 that sticks 5 from the
// top of a view from 100 to 200, in content of a height of 300.
func TestStickyOffset(t *testing.T) {
	s := insetStyle()
	s.Inset.Top = dots(5)
	view := math32.B2(0, 100, 50, 200)
	tests := []struct {
		name         string
		pos, content float32
		offset       float32
	}{
		{"in view", 150, 0, 0},
		{"scrolled past", 60, 0, 45},
		{"up to the end of the content", 60, -190, 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := math32.B2(0, tt.content, 50, tt.content+300)
			off := StickyOffset(s, math32.Vec2(50, 20), math32.Vec2(0, tt.pos), view, content)
			assert.Equal(t, math32.Vec2(0, tt.offset), off)
		})
	}
}

func TestTranslateOffset(t *testing.T) {
	s, size := &styles.Style{}, math32.Vec2(40, 30)
	assert.Equal(t, math32.Vector2{}, TranslateOffset(s, size))
	s.Translate.Set(units.Ew(-50), units.Dot(7))
	assert.Equal(t, math32.Vec2(-20, 7), TranslateOffset(s, size))
}

func TestStackedPos(t *testing.T) {
	s, size, avail := &styles.Style{}, math32.Vec2(40, 30), math32.Vec2(101, 50)
	assert.Equal(t, math32.Vector2{}, StackedPos(s, size, avail))
	s.Justify.Self, s.Align.Self = styles.Center, styles.End
	assert.Equal(t, math32.Vec2(30, 20), StackedPos(s, size, avail))
	assert.Equal(t, math32.Vector2{}, StackedPos(s, avail, size), "larger than the stack")
}

// TestOutOfFlowExtent has elements that are 400 wide on one line and 50
// wide at least.
func TestOutOfFlowExtent(t *testing.T) {
	tests := []struct {
		name string
		set  func(s *styles.Style)
		ext  math32.Vector2
	}{
		{"none", func(s *styles.Style) {}, math32.Vec2(400, 30)},
		{"left and top", func(s *styles.Style) { s.Inset.Left, s.Inset.Top = dots(5), dots(6) }, math32.Vec2(405, 36)},
		{"right and bottom", func(s *styles.Style) { s.Inset.Right, s.Inset.Bottom = dots(5), dots(6) }, math32.Vector2{}},
		{"all sides", func(s *styles.Style) { s.Inset.Set(dots(5)) }, math32.Vec2(55, 35)},
		{"all sides, clipped", func(s *styles.Style) {
			s.Inset.Set(dots(5))
			s.Overflow.Set(styles.OverflowHidden)
		}, math32.Vec2(55, 5)},
		{"width of the block", func(s *styles.Style) { s.Max.X.Pw(100) }, math32.Vec2(50, 30)},
		{"wider than the block", func(s *styles.Style) { s.Max.X.Pw(300) }, math32.Vec2(400, 30)},
		{"moved from the start", func(s *styles.Style) { s.Translate.X.Ew(-25); s.Translate.Y.Eh(50) }, math32.Vec2(300, 45)},
		{"moved from the top", func(s *styles.Style) { s.Inset.Top = dots(10); s.Translate.Y.Eh(50) }, math32.Vec2(400, 55)},
		{"centered by a translation", func(s *styles.Style) {
			s.Inset.Left = dots(300)
			s.Translate.X.Ew(-50)
		}, math32.Vec2(500, 30)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, sz := insetStyle(), &GeomSize{MinWidth: 50}
			sz.Actual.Total.Set(400, 30)
			tt.set(s)
			var ext math32.Vector2
			AddOutOfFlowExtent(s, sz, &ext)
			assert.Equal(t, tt.ext, ext)
		})
	}
}

// TestSizeOutOfFlowLimits has elements of 80 by 60 in a block of 200 by 100,
// with 10 of padding in all in each dimension.
func TestSizeOutOfFlowLimits(t *testing.T) {
	calc := func(offset float32) units.Value { // of 50% of the width of the block
		return units.Custom(func(uc *units.Context) float32 { return uc.Paw/2 + offset })
	}
	tests := []struct {
		name string
		set  func(s *styles.Style)
		size math32.Vector2
	}{
		{"calc width", func(s *styles.Style) { s.Min.X = calc(20) }, math32.Vec2(130, 60)},
		{"calc width below 0", func(s *styles.Style) { s.Min.X = calc(-300) }, math32.Vec2(10, 60)},
		{"calc max-width", func(s *styles.Style) { s.Max.X = calc(-50) }, math32.Vec2(60, 60)},
		{"larger calc max-width", func(s *styles.Style) { s.Max.X = calc(50) }, math32.Vec2(80, 60)},
		{"calc max-width below 0", func(s *styles.Style) { s.Max.X = calc(-300) }, math32.Vec2(80, 60)},
		{"max-height", func(s *styles.Style) { s.Max.Y.Ph(30) }, math32.Vec2(80, 40)},
		{"larger max-height", func(s *styles.Style) { s.Max.Y.Ph(90) }, math32.Vec2(80, 60)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, sz := insetStyle(), &GeomSize{}
			sz.Space.Set(10, 10)
			sz.Actual.Total.Set(80, 60)
			tt.set(s)
			SizeOutOfFlow(s, sz, math32.Vec2(200, 100))
			assert.Equal(t, tt.size, sz.Actual.Total)
			assert.Equal(t, tt.size.Sub(sz.Space), sz.Alloc.Content)
		})
	}
}

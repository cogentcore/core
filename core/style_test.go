// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

func TestParentActualBackground(t *testing.T) {
	make := func() (b *Body, fr *Frame) {
		b = NewBody()
		fr = NewFrame(b)
		fr.Styler(func(s *styles.Style) {
			s.Min.Set(units.Em(5))
			s.CenterAll()
		})
		NewText(fr).SetType(TextHeadlineSmall).SetText("Test")
		return
	}

	sc, _ := make()
	AssertRender(t, sc, "style/parent-background-color/white")

	sc, fr := make()
	fr.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Hoverable)
	})
	fr.SetState(true, states.Hovered)
	AssertRender(t, sc, "style/parent-background-color/white-hovered-pre")

	sc, fr = make()
	fr.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Hoverable)
	})
	AssertRender(t, sc, "style/parent-background-color/white-hovered-post", func() {
		sc.AsyncLock()
		defer sc.AsyncUnlock()
		fr.SetState(true, states.Hovered)
		fr.StyleTree()
		fr.NeedsRender()
	})

	sc, fr = make()
	fr.Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.OutlineVariant
	})
	AssertRender(t, sc, "style/parent-background-color/gray")

	sc, fr = make()
	fr.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Hoverable)
		s.Background = colors.Scheme.OutlineVariant
	})
	fr.SetState(true, states.Hovered)
	AssertRender(t, sc, "style/parent-background-color/gray-hovered-pre")

	sc, fr = make()
	fr.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Hoverable)
		s.Background = colors.Scheme.OutlineVariant
	})
	AssertRender(t, sc, "style/parent-background-color/gray-hovered-post", func() {
		sc.AsyncLock()
		defer sc.AsyncUnlock()
		fr.SetState(true, states.Hovered)
		fr.StyleTree()
		fr.NeedsRender()
	})
}

func TestParentUnits(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(10), units.Em(20))
	})
	NewWidgetBase(b).Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.Primary.Base
		s.Min.Set(units.Pw(50), units.Ph(75))
	})
	AssertRender(t, b, "style/parent-units")
}

// TestDisplayNoneToggled tests that a widget whose Display is none is
// shown again, with a size, when its Display is no longer none, and that
// a widget made invisible otherwise stays invisible.
func TestDisplayNoneToggled(t *testing.T) {
	b := NewBody()
	hidden := true
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(100), units.Dp(50))
		if hidden {
			s.Display = styles.DisplayNone
		}
	})
	other := NewFrame(b)
	other.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(100), units.Dp(50))
	})
	other.SetState(false, states.Displayable)
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, fr.StateIs(states.Displayable))
		hidden = false
		b.Update()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, fr.StateIs(states.Displayable), "shown again")
		assert.Greater(t, fr.Geom.Size.Actual.Total.Y, float32(0), "laid out")
		assert.False(t, other.StateIs(states.Displayable), "invisible otherwise")
		hidden = true
		b.Update()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, fr.StateIs(states.Displayable), "hidden again")
	})
}

// TestBackgroundImageFit tests that a background image is fit into the
// box of the widget that has it by ObjectFit, wherever the widget is, as
// it is for the widgets in it, instead of drawn at its own size at the
// origin of the scene (#1623, #1576).
func TestBackgroundImageFit(t *testing.T) {
	red := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(red, red.Rect, image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	b := NewBody()
	NewFrame(b).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200), units.Dp(150)) })
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(200), units.Dp(100))
		s.Background = red
	})
	tx := NewText(fr).SetText("Over the image")
	small := NewFrame(b)
	small.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(200), units.Dp(100))
		s.Background = red
		s.ObjectFit = styles.FitNone
	})
	img := RenderImage(b)
	isRed := func(p image.Point) bool {
		c := img.RGBAAt(p.X, p.Y)
		return c.R > 200 && c.G < 50 && c.B < 50
	}
	bb := fr.Geom.TotalBBox
	assert.True(t, isRed(bb.Min.Add(image.Pt(2, 2))), "the top left of the box")
	assert.True(t, isRed(bb.Max.Sub(image.Pt(3, 3))), "the bottom right of the box: filled")
	tb := tx.Geom.TotalBBox
	assert.True(t, isRed(image.Pt(tb.Max.X+5, tb.Min.Y+1)), "beside the text, in the frame")
	sb := small.Geom.TotalBBox
	assert.True(t, isRed(sb.Min.Add(image.Pt(1, 1))), "at its own size, at the start")
	assert.False(t, isRed(sb.Min.Add(image.Pt(20, 20))), "only at its own size")
}

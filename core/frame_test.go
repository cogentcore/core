// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

func frameTestButtons(fr *Frame) {
	NewButton(fr).SetText("First")
	NewButton(fr).SetText("Second")
	NewButton(fr).SetText("Third")
}

func TestFrame(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	frameTestButtons(fr)
	AssertRender(t, b, "frame/basic")
}

func TestFrameBackground(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.Warn.Container
	})
	frameTestButtons(fr)
	AssertRender(t, b, "frame/background")
}

func TestFrameGradient(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Background = gradient.NewLinear().AddStop(colors.Yellow, 0).AddStop(colors.Orange, 0.5).AddStop(colors.Red, 1)
	})
	frameTestButtons(fr)
	AssertRender(t, b, "frame/gradient")
}

func TestFrameGradientConic(t *testing.T) {
	b := NewBody()
	for _, css := range []string{
		"conic-gradient(red, yellow, lime, aqua, blue, magenta, red)",
		"conic-gradient(from 45deg at 25% 75%, orange 0 90deg, teal 0 60%, purple 0)",
	} {
		g, err := gradient.FromString(css)
		assert.NoError(t, err)
		NewFrame(b).Styler(func(s *styles.Style) {
			s.Background = g
			s.Min.Set(units.Em(8), units.Em(5))
		})
	}
	AssertRender(t, b, "frame/gradient-conic")
}

func TestFrameBorder(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Border.Width.Set(units.Dp(4))
	})
	frameTestButtons(fr)
	AssertRender(t, b, "frame/border")
}
func TestFrameBorderRadius(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Border.Radius = styles.BorderRadiusLarge
		s.Border.Width.Set(units.Dp(4))
	})
	frameTestButtons(fr)
	AssertRender(t, b, "frame/border-radius")
}

func TestFrameNoGrow(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Grow.Set(0, 0)
		s.Border.Width.Set(units.Dp(4))
	})
	frameTestButtons(fr)
	AssertRender(t, b, "frame/no-grow")
}

func TestFrameScrollNoMargin(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowAuto)
		s.Border.Width.Set(units.Dp(4))
		s.Max.Set(units.Dp(40))
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(80))
		s.Background = colors.Scheme.Select.Container
	})
	AssertRender(t, b, "frame/scroll-no-margin")
}

func TestFrameScrollMargin(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowAuto)
		s.Border.Width.Set(units.Dp(4))
		s.Margin.Set(units.Dp(8))
		s.Max.Set(units.Dp(40))
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(80))
		s.Background = colors.Scheme.Select.Container
	})
	AssertRender(t, b, "frame/scroll-margin")
}

func TestFrameScrollMarginPadding(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowAuto)
		s.Border.Width.Set(units.Dp(4))
		s.Margin.Set(units.Dp(8))
		s.Padding.Set(units.Dp(16))
		s.Max.Set(units.Dp(40))
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(80))
		s.Background = colors.Scheme.Select.Container
	})
	AssertRender(t, b, "frame/scroll-margin-padding")
}

// TestFrameFocusOnName tests focusing the children of a frame by typing
// the start of their labels, and going to the next match with tab.
func TestFrameFocusOnName(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) { s.Direction = styles.Column })
	apple := NewButton(fr).SetText("Apple")
	NewText(fr).SetText("Avocado") // cannot be focused
	apricot := NewButton(fr).SetText("Apricot")
	banana := NewButton(fr).SetText("Banana")
	AssertRender(t, b, "frame/focus-on-name", Locked(b, func() {
		em := fr.Events()
		SendKey(fr, 'b', key.CodeB)
		assert.Equal(t, Widget(banana), em.focus)
		fr.focusName = "" // as after the timeout
		SendKey(fr, 'a', key.CodeA)
		assert.Equal(t, Widget(apple), em.focus)
		SendKey(fr, 'p', key.CodeP)
		assert.Equal(t, Widget(apple), em.focus, "ap")
		SendKey(fr, 'r', key.CodeR)
		assert.Equal(t, Widget(apricot), em.focus, "apr")
		SendKey(fr, 'z', key.CodeZ)
		assert.Equal(t, "", fr.focusName, "no match")

		SendKey(fr, 'a', key.CodeA)
		assert.Equal(t, Widget(apple), em.focus)
		SendKeyFunction(fr, keymap.FocusNext)
		assert.Equal(t, Widget(apricot), em.focus, "the next match")

		fr.focusName = ""
		SendKeyFunction(fr, keymap.FocusNext)
		assert.Nil(t, fr.focusNameLast, "tab with no name")
		SendKey(fr, 'a', key.CodeA, key.Control)
		assert.Equal(t, "", fr.focusName, "not with modifiers")
		assert.Nil(t, childByLabelCanFocus(fr, "q", nil))
	}))
}

// TestFrameTexts tests that all of the texts in a frame are shown,
// not only the first one (#1368).
func TestFrameTexts(t *testing.T) {
	b := NewBody()
	header := NewFrame(b)
	texts := []*Text{NewText(header).SetText("1"), NewText(header).SetText("2"), NewText(header).SetText("3")}
	NewButton(b).SetText("Hello, World!")
	RenderImage(b, Locked(b, func() {
		prev := -1
		for i, tx := range texts {
			bb := tx.Geom.TotalBBox
			assert.False(t, bb.Empty(), "text %d is shown", i+1)
			assert.Greater(t, bb.Min.X, prev, "text %d is after the one before it", i+1)
			prev = bb.Min.X
		}
	}))
}

// TestFrameGradientChildren tests that the children of a frame with a
// gradient background draw the part of it that is behind them, instead of
// the whole gradient in their own boxes, and that the frame draws all of it
// in its box (#1034).
func TestFrameGradientChildren(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Background = gradient.NewLinear().AddStop(colors.Yellow, 0).AddStop(colors.Orange, 0.5).AddStop(colors.Red, 1)
		s.Min.Set(units.Em(20), units.Em(6))
		s.Gap.Set(units.Em(1))
	})
	NewText(fr).SetText("Some text")
	bts := []*Button{
		NewButton(fr).SetText("Action").SetType(ButtonAction),
		NewButton(fr).SetText("Hovered").SetType(ButtonAction),
	}
	bts[1].SetState(true, states.Hovered)
	NewSwitch(fr)
	img := RenderImage(b)
	{
		above := fr.Geom.ContentBBox.Min.Y + 1 // the frame, above the children
		for i, bt := range bts {
			bb := bt.Geom.TotalBBox
			y := (bb.Min.Y + bb.Max.Y) / 2
			for _, x := range []int{bb.Min.X + 3, bb.Max.X - 3} {
				fc := colors.AsRGBA(img.At(x, above))
				bc := colors.AsRGBA(img.At(x, y))
				if i == 1 { // the state layer darkens it
					assert.Less(t, bc.G, fc.G, x)
					assert.InDelta(t, float64(fc.G), float64(bc.G), 40, x)
				} else {
					assert.Equal(t, fc, bc, x)
				}
			}
		}
		// the frame has the whole gradient: yellow at its left, red at its right
		fb := fr.Geom.ContentBBox
		left := colors.AsRGBA(img.At(fb.Min.X+1, fb.Max.Y-2))
		assert.InDelta(t, 255, float64(left.R), 1)
		assert.InDelta(t, 255, float64(left.G), 1)
		assert.InDelta(t, 0, float64(left.B), 1)
		assert.InDelta(t, 255, float64(colors.AsRGBA(img.At(fb.Max.X-2, fb.Max.Y-2)).R), 2)
		assert.InDelta(t, 0, float64(colors.AsRGBA(img.At(fb.Max.X-2, fb.Max.Y-2)).G), 8)
	}
}

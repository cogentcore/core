// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"testing"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
)

// newRTLBody returns a body with the direction of a language
// that is written from right to left.
func newRTLBody() *Body {
	b := NewBody()
	b.Scene.Styler(func(s *styles.Style) { s.Text.Direction = rich.RTL })
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
	return b
}

// TestRightToLeftLayout tests that a row starts at the right, with the
// sides of its widgets exchanged.
func TestRightToLeftLayout(t *testing.T) {
	b := newRTLBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) { s.Padding.Left.Dp(20) })
	first, second := NewButton(fr).SetText("First"), NewButton(fr).SetText("Second").SetIcon(icons.KeyboardArrowRight)
	RenderImage(b, func() {
		assert.Greater(t, first.Geom.Pos.Total.X, second.Geom.Pos.Total.X)
		right := b.Geom.Pos.Content.X + b.Geom.Size.Actual.Content.X
		assert.InDelta(t, right, fr.Geom.Pos.Total.X+fr.Geom.Size.Actual.Total.X, 1)
		assert.InDelta(t, right-20*fr.Styles.UnitContext.Dp(1), first.Geom.Pos.Total.X+first.Geom.Size.Actual.Total.X, 1)
		assert.Equal(t, icons.KeyboardArrowLeft, second.ChildByName("icon").(*Icon).prevIcon)
	})
}

// TestRightToLeftScroll tests that a frame starts scrolled to its
// right side, and scrolls to a widget at its end on the left.
func TestRightToLeftScroll(t *testing.T) {
	b := newRTLBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.X = styles.OverflowAuto
		s.Max.X.Dp(200)
	})
	var bts []*Button
	for i := range 10 {
		bts = append(bts, NewButton(fr).SetText(fmt.Sprint("Button ", i)))
	}
	in := func(bt *Button) bool {
		left, right := fr.Geom.ContentRangeDim(math32.X)
		return bt.Geom.Pos.Total.X >= left-1 && bt.Geom.Pos.Total.X+bt.Geom.Size.Actual.Total.X <= right+1
	}
	RenderImage(b, func() {
		assert.True(t, fr.HasScroll[math32.X])
		assert.True(t, in(bts[0]))
		assert.False(t, in(bts[9]))
		assert.True(t, bts[9].ScrollToThis())
		assert.True(t, in(bts[9]))
		assert.False(t, in(bts[0]))
		assert.True(t, bts[0].ScrollToThis())
		assert.True(t, in(bts[0]))
		assert.True(t, fr.scrollKey(keymap.MoveLeft))
		assert.Greater(t, fr.Scrolls[math32.X].Value, float32(0))
	})
}

// TestRightToLeftTextField tests the cursor of a text field with Hebrew.
func TestRightToLeftTextField(t *testing.T) {
	for i := range 3 { // short, long, and wrapped
		long, wrap := i == 1, i == 2
		b := newRTLBody()
		txt := "שלום עולם"
		if i > 0 {
			for range 4 {
				txt += " " + txt
			}
		}
		n := len([]rune(txt))
		tf := NewTextField(b).SetText(txt)
		tf.Styler(func(s *styles.Style) {
			if !wrap {
				s.Text.WhiteSpace = text.WrapNever
			}
		})
		RenderImage(b, func() {
			right := tf.effStartX + tf.effSize.X
			tf.cursorPos = 0
			tf.autoScroll()
			tf.alignEffPos()
			start := tf.charRenderPos(0).X
			assert.InDelta(t, right, start, 4)
			assert.Less(t, tf.charRenderPos(1).X, start)
			for i := range 5 { // clicking at the cursor gives its position
				p := tf.effPos.Add(tf.visibleCharPos(i)).Add(math32.Vec2(0, 4))
				assert.Equal(t, i, tf.pixelToCursor(p.ToPointRound()), i)
			}

			tf.cursorEnd()
			tf.autoScroll()
			tf.alignEffPos()
			end := tf.charRenderPos(n).X
			assert.GreaterOrEqual(t, end, tf.effStartX-4)
			assert.Less(t, end, right)
			assert.Equal(t, long, tf.dispRange.Start > 0)

			tf.cursorPos = 0
			SendKeyFunction(tf, keymap.MoveLeft)
			assert.Equal(t, 1, tf.cursorPos)
			SendKeyFunction(tf, keymap.MoveRight)
			assert.Equal(t, 0, tf.cursorPos)
		})
	}
}

// TestRightToLeftSlider tests that the value of
// a slider increases from right to left.
func TestRightToLeftSlider(t *testing.T) {
	b := newRTLBody()
	sr := NewSlider(b)
	RenderImage(b, func() {
		v := sr.Value
		SendKeyFunction(sr, keymap.MoveLeft)
		assert.Greater(t, sr.Value, v)
		SendKeyFunction(sr, keymap.MoveDown)
		assert.Greater(t, sr.Value, v+sr.Step/2)
		pos := sr.Geom.Pos.Content.Add(math32.Vec2(2, 2)).ToPoint()
		assert.Greater(t, sr.pointToRelPos(pos), sr.Geom.Size.Actual.Content.X/2)
	})
}

// TestRightToLeftSplits tests that dragging the handle of splits
// puts it where it is dragged to.
func TestRightToLeftSplits(t *testing.T) {
	b := newRTLBody()
	sp := NewSplits(b).SetSplits(0.3, 0.7)
	sp.Styler(func(s *styles.Style) { s.Direction = styles.Row })
	first, second := NewFrame(sp), NewFrame(sp)
	RenderImage(b, func() {
		assert.Greater(t, first.Geom.Pos.Total.X, second.Geom.Pos.Total.X)
		assert.Less(t, first.Geom.Size.Actual.Total.X, second.Geom.Size.Actual.Total.X)
		hl := sp.Parts.Child(0).(*Handle)
		bb := sp.Geom.ContentBBox
		pt := image.Pt(bb.Min.X+bb.Dx()/4, bb.Min.Y+20)
		e := events.NewMouse(events.SlideMove, events.Left, pt, 0)
		e.SetLocalOff(image.Point{})
		hl.HandleEvent(e)
		sp.Update()
	}, func() {
		assert.InDelta(t, 0.78, sp.Splits()[0], 0.05) // (within the range of the handle)
		assert.Greater(t, first.Geom.Size.Actual.Total.X, second.Geom.Size.Actual.Total.X)
	})
}

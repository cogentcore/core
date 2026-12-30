// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/abilities"

	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// positionTest makes a relative parent 300 x 200 dp with a 100 x 50 static
// child, and calls fun with the parent before laying it out.
func positionTest(_ *testing.T, fun func(parent *Frame, static *Frame), check func(parent, static *Frame)) {
	b := NewBody()
	parent := NewFrame(b)
	parent.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative
		s.Min.Set(units.Dp(300), units.Dp(200))
		s.Max.Set(units.Dp(300), units.Dp(200))
		s.Padding.Zero()
		s.Gap.Zero()
	})
	static := fixedFrame(parent, 100, 50)
	fun(parent, static)
	layoutGeom(b, func() { check(parent, static) })
}

func TestPositionAbsolute(t *testing.T) {
	var abs *Frame
	positionTest(t, func(parent, static *Frame) {
		abs = fixedFrame(parent, 40, 30)
		abs.Styler(func(s *styles.Style) {
			s.Position = styles.PositionContainer
			s.Inset.Top, s.Inset.Right = units.Dp(10), units.Dp(20)
		})
		NewFrame(parent) // after the absolute one
	}, func(parent, static *Frame) {
		dp := parent.Styles.UnitContext.Dots(units.UnitDp)
		// it takes no space in the layout
		assert.InDelta(t, parent.Geom.Pos.Content.X+static.Geom.Size.Actual.Total.X,
			parent.Child(2).(Widget).AsWidget().Geom.Pos.Total.X, 1)
		// it is at the top right of its containing block
		pr := parent.Geom.Pos.Total.X + parent.Geom.Size.Actual.Total.X
		assert.InDelta(t, pr-20*dp, abs.Geom.Pos.Total.X+abs.Geom.Size.Actual.Total.X, 1.5)
		assert.InDelta(t, parent.Geom.Pos.Total.Y+10*dp, abs.Geom.Pos.Total.Y, 1.5)
	})
}

func TestPositionAbsoluteStretch(t *testing.T) {
	var abs *Frame
	positionTest(t, func(parent, static *Frame) {
		abs = NewFrame(parent)
		abs.Styler(func(s *styles.Style) {
			s.Position = styles.PositionContainer
			s.Inset.Set(units.Dp(10))
		})
	}, func(parent, static *Frame) {
		dp := parent.Styles.UnitContext.Dots(units.UnitDp)
		assert.InDelta(t, 280*dp, abs.Geom.Size.Actual.Total.X, 2)
		assert.InDelta(t, 180*dp, abs.Geom.Size.Actual.Total.Y, 2)
	})
}

// TestPositionAbsoluteCenter tests that a positioned widget with all of its
// insets set and auto margins keeps its size, centered between its insets,
// and that with only its horizontal margins auto, it is centered in width
// and stretched in height.
func TestPositionAbsoluteCenter(t *testing.T) {
	var abs, horiz *Frame
	positionTest(t, func(parent, static *Frame) {
		abs = fixedFrame(parent, 40, 30)
		abs.Styler(func(s *styles.Style) {
			s.Position = styles.PositionContainer
			s.Inset.Set(units.Dp(10))
			s.Margin.Set(units.Auto())
		})
		horiz = fixedFrame(parent, 40, 30)
		horiz.Styler(func(s *styles.Style) {
			s.Position = styles.PositionContainer
			s.Inset.Set(units.Zero())
			s.Margin.Left, s.Margin.Right = units.Auto(), units.Auto()
		})
	}, func(parent, static *Frame) {
		dp := parent.Styles.UnitContext.Dots(units.UnitDp)
		pp, psz := parent.Geom.Pos.Total, parent.Geom.Size.Actual.Total
		assert.InDelta(t, 40*dp, abs.Geom.Size.Actual.Total.X, 1.5)
		assert.InDelta(t, 30*dp, abs.Geom.Size.Actual.Total.Y, 1.5)
		assert.InDelta(t, pp.X+(psz.X-40*dp)/2, abs.Geom.Pos.Total.X, 1.5)
		assert.InDelta(t, pp.Y+(psz.Y-30*dp)/2, abs.Geom.Pos.Total.Y, 1.5)
		assert.InDelta(t, 40*dp, horiz.Geom.Size.Actual.Total.X, 1.5)
		assert.InDelta(t, pp.X+(psz.X-40*dp)/2, horiz.Geom.Pos.Total.X, 1.5)
		assert.InDelta(t, psz.Y, horiz.Geom.Size.Actual.Total.Y, 1.5)
		assert.InDelta(t, pp.Y, horiz.Geom.Pos.Total.Y, 1.5)
	})
}

func TestPositionRelative(t *testing.T) {
	var rel, after *Frame
	positionTest(t, func(parent, static *Frame) {
		rel = fixedFrame(parent, 40, 30)
		rel.Styler(func(s *styles.Style) {
			s.Position = styles.PositionRelative
			s.Inset.Left, s.Inset.Top = units.Dp(5), units.Dp(7)
		})
		after = fixedFrame(parent, 40, 30)
	}, func(parent, static *Frame) {
		dp := parent.Styles.UnitContext.Dots(units.UnitDp)
		// it is offset from its place in the layout, which the next one is after
		assert.InDelta(t, after.Geom.Pos.Total.X-rel.Geom.Size.Actual.Total.X+5*dp, rel.Geom.Pos.Total.X, 1.5)
		assert.InDelta(t, after.Geom.Pos.Total.Y+7*dp, rel.Geom.Pos.Total.Y, 1.5)
		// the positioned child is rendered last
		order := parent.renderOrder()
		assert.Equal(t, Widget(rel), order[len(order)-1])
	})
}

func TestPositionRenderOrder(t *testing.T) {
	b := NewBody()
	a := NewFrame(b)
	a.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative; s.ZIndex = 2 })
	c := NewFrame(b)
	c.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative; s.ZIndex = 1 })
	d := NewFrame(b)
	e := NewFrame(b)
	e.Styler(func(s *styles.Style) { s.Position = styles.PositionContainer; s.ZIndex = -1 })
	f := NewFrame(b)
	f.Styler(func(s *styles.Style) { s.Float = styles.FloatLeft })
	g := NewFrame(b)
	h := NewFrame(g)
	layoutGeom(b, func() {
		// floating ones are between the static and the positioned ones
		assert.Equal(t, []Widget{e, d, g, f, c, a}, b.renderOrder())
		assert.Nil(t, g.renderOrder(), "in order")
		assert.Nil(t, h.renderOrder(), "no children")
	})
}

// TestPositionEvents tests that a positioned widget that is rendered over
// a widget after it in the tree gets the events at their overlap.
func TestPositionEvents(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative })
	over := fixedFrame(b, 100, 100)
	over.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
		s.SetAbilities(true, abilities.Clickable)
	})
	under := fixedFrame(b, 300, 300)
	under.Styler(func(s *styles.Style) { s.SetAbilities(true, abilities.Clickable) })
	var clicked Widget
	over.OnClick(func(e events.Event) { clicked = over })
	under.OnClick(func(e events.Event) { clicked = under })
	AssertRender(t, b, "position/events", Locked(b, func() {
		pos := over.Geom.TotalBBox.Min.Add(image.Pt(10, 10))
		b.Scene.RenderWindow().SystemWindow.Events().MouseButton(events.MouseDown, events.Left, pos, 0)
		b.Scene.RenderWindow().SystemWindow.Events().MouseButton(events.MouseUp, events.Left, pos, 0)
	}), Locked(b, func() {
		assert.Equal(t, Widget(over), clicked)
	}))
}

// TestPositionSticky tests a sticky widget at the top of a section of a
// frame that scrolls: it stays at its inset from the top of the visible
// part of the frame while the section is scrolled past it, and then goes
// with the end of the section.
func TestPositionSticky(t *testing.T) {
	b := NewBody()
	scroller := NewFrame(b)
	scroller.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto)
		s.Min.Set(units.Dp(200), units.Dp(200))
		s.Max.Set(units.Dp(200), units.Dp(200))
		s.Padding.Zero()
		s.Gap.Zero()
	})
	section := NewFrame(scroller)
	section.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Padding.Zero()
		s.Gap.Zero()
	})
	sticky := fixedFrame(section, 100, 30)
	sticky.Styler(func(s *styles.Style) {
		s.Position = styles.PositionSticky
		s.Inset.Top = units.Dp(5)
	})
	fixedFrame(section, 100, 500)
	fixedFrame(scroller, 100, 1000) // after the section
	RenderImage(b, func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		dp := scroller.Styles.UnitContext.Dots(units.UnitDp)
		top := scroller.Geom.Pos.Content.Y
		assert.InDelta(t, top+5*dp, sticky.Geom.Pos.Total.Y, 1.5, "at its inset, below its place in the layout")
		scroller.ScrollDimToStart(math32.Y, int(top+200*dp))
		scroller.ApplyScenePos()
		assert.InDelta(t, top+5*dp, sticky.Geom.Pos.Total.Y, 1.5, "at its inset from the top")
		scroller.ScrollDimToStart(math32.Y, int(top+(530-10)*dp))
		scroller.ApplyScenePos()
		sectionEnd := section.Geom.Pos.Total.Y + section.Geom.Size.Actual.Total.Y
		assert.InDelta(t, sectionEnd-30*dp, sticky.Geom.Pos.Total.Y, 1.5, "within its section")
	})
}

// TestPositionRaised tests an absolute widget with a positive z-index in a
// widget that is not a stacking context (as the dropdown menus in the
// header of Wikipedia): it is rendered over the widgets after the one that
// it is in, as in CSS, and it gets the events at their overlap.
func TestPositionRaised(t *testing.T) {
	b := NewBody()
	header := NewFrame(b)
	header.Styler(func(s *styles.Style) { s.Padding.Zero(); s.NoClip = true })
	wrap := fixedFrame(header, 50, 20)
	wrap.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative; s.NoClip = true })
	menu := fixedFrame(wrap, 100, 100)
	menu.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.ZIndex = 5
		s.Inset.Top, s.Inset.Left = units.Ph(100), units.Dp(0)
		s.Background = colors.Uniform(colors.Red)
		s.SetAbilities(true, abilities.Clickable)
	})
	after := fixedFrame(b, 300, 300)
	after.Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Blue)
		s.SetAbilities(true, abilities.Clickable)
	})
	var clicked Widget
	menu.OnClick(func(e events.Event) { clicked = menu })
	after.OnClick(func(e events.Event) { clicked = after })
	var pos image.Point
	img := RenderImage(b, Locked(b, func() {
		assert.Equal(t, b.Scene.AsWidget(), menu.raisedTo(), "raised to the scene")
		pos = menu.Geom.TotalBBox.Max.Sub(image.Pt(5, 5))
		assert.True(t, pos.In(after.Geom.TotalBBox), "over the widget after")
		b.Scene.RenderWindow().SystemWindow.Events().MouseButton(events.MouseDown, events.Left, pos, 0)
		b.Scene.RenderWindow().SystemWindow.Events().MouseButton(events.MouseUp, events.Left, pos, 0)
	}), Locked(b, func() {
		assert.Equal(t, Widget(menu), clicked)
	}))
	r, g, bl, _ := img.At(pos.X, pos.Y).RGBA()
	assert.Equal(t, [3]uint32{0xffff, 0, 0}, [3]uint32{r, g, bl}, "rendered over the widget after")
}

// TestPositionHiddenEvents tests that a raised widget that is not rendered
// (opacity 0, with no abilities, as for visibility: hidden in CSS) does
// not get the events at its overlap with a widget after it, nor do the
// clickable widgets in it, as the items of the closed menus of Wikipedia.
func TestPositionHiddenEvents(t *testing.T) {
	b := NewBody()
	header := NewFrame(b)
	header.Styler(func(s *styles.Style) { s.Padding.Zero(); s.NoClip = true })
	wrap := fixedFrame(header, 50, 20)
	wrap.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative; s.NoClip = true })
	menu := fixedFrame(wrap, 100, 100)
	menu.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.ZIndex = 5
		s.Inset.Top, s.Inset.Left = units.Ph(100), units.Dp(0)
		s.Opacity = 0
		s.NoClip = true
	})
	menu.FinalStyler(func(s *styles.Style) { s.Abilities = 0 })
	item := fixedFrame(menu, 100, 100)
	item.Styler(func(s *styles.Style) { s.SetAbilities(true, abilities.Clickable) })
	after := fixedFrame(b, 300, 300)
	after.Styler(func(s *styles.Style) { s.SetAbilities(true, abilities.Clickable) })
	var clicked Widget
	item.OnClick(func(e events.Event) { clicked = item })
	after.OnClick(func(e events.Event) { clicked = after })
	RenderImage(b, Locked(b, func() {
		pos := menu.Geom.TotalBBox.Max.Sub(image.Pt(5, 5))
		assert.True(t, pos.In(after.Geom.TotalBBox))
		b.Scene.RenderWindow().SystemWindow.Events().MouseButton(events.MouseDown, events.Left, pos, 0)
		b.Scene.RenderWindow().SystemWindow.Events().MouseButton(events.MouseUp, events.Left, pos, 0)
	}), Locked(b, func() {
		assert.Equal(t, Widget(after), clicked)
	}))
}

// TestPositionCoveredEvents tests that a widget under a raised widget that
// has no abilities (as the background of an open menu of Wikipedia, over a
// button of the page) does not get the hover nor the clicks over it, as in
// CSS, where only the element on top and those that it is in get them.
func TestPositionCoveredEvents(t *testing.T) {
	b := NewBody()
	header := NewFrame(b)
	header.Styler(func(s *styles.Style) { s.Padding.Zero(); s.NoClip = true })
	wrap := fixedFrame(header, 50, 20)
	wrap.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative; s.NoClip = true })
	menu := fixedFrame(wrap, 100, 100)
	menu.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.ZIndex = 5
		s.Inset.Top, s.Inset.Left = units.Ph(100), units.Dp(0)
		s.Background = colors.Uniform(colors.White)
	})
	menu.FinalStyler(func(s *styles.Style) { s.Abilities = 0 })
	under := fixedFrame(b, 300, 300)
	under.Styler(func(s *styles.Style) { s.SetAbilities(true, abilities.Clickable, abilities.Hoverable) })
	clicked := false
	under.OnClick(func(e events.Event) { clicked = true })
	var pos image.Point
	RenderImage(b, Locked(b, func() {
		pos = menu.Geom.TotalBBox.Max.Sub(image.Pt(5, 5))
		assert.True(t, pos.In(under.Geom.TotalBBox), "over the widget under it")
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseMove(pos.Sub(image.Pt(2, 2)))
		ev.MouseMove(pos)
		ev.MouseButton(events.MouseDown, events.Left, pos, 0)
		ev.MouseButton(events.MouseUp, events.Left, pos, 0)
	}), Locked(b, func() {
		assert.False(t, under.StateIs(states.Hovered), "not hovered under the menu")
		assert.False(t, clicked, "not clicked under the menu")
		// and outside of the menu, it is
		out := under.Geom.TotalBBox.Max.Sub(image.Pt(5, 5))
		b.Scene.RenderWindow().SystemWindow.Events().MouseMove(out)
	}), Locked(b, func() {
		assert.True(t, under.StateIs(states.Hovered), "hovered outside of the menu")
	}))
}

// TestPositionTransparentContent tests that the widgets in an absolute
// widget without a background do not paint the background of their
// parents over the widgets that they overlap (as the text over the green
// fill of the percentage bars of Wikipedia).
func TestPositionTransparentContent(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative })
	fill := fixedFrame(b, 200, 40)
	fill.Styler(func(s *styles.Style) { s.Background = colors.Uniform(colors.Green) })
	over := NewFrame(b)
	over.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
		s.Min.Set(units.Dp(200), units.Dp(40))
		s.Padding.Zero()
	})
	tx := NewText(over).SetText("  ")
	tx.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200), units.Dp(40)) })
	var pos image.Point
	img := RenderImage(b, Locked(b, func() { pos = tx.Geom.TotalBBox.Min.Add(image.Pt(5, 5)) }))
	r, g, bl, _ := img.At(pos.X, pos.Y).RGBA()
	assert.Equal(t, [3]uint32{0, 0x80, 0}, [3]uint32{r >> 8, g >> 8, bl >> 8}, "the fill under the text")
}

// TestPositionTranslucentBackground tests that an absolute widget with a
// translucent background (as the dimming overlay of a modal dialog) is
// blended with the widgets that it overlaps, not with the background of
// its parent, which made it opaque (the window of nytimes.com was gray
// under its consent dialog).
func TestPositionTranslucentBackground(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative })
	fill := fixedFrame(b, 200, 40)
	fill.Styler(func(s *styles.Style) { s.Background = colors.Uniform(colors.Red) })
	over := NewFrame(b)
	over.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
		s.Min.Set(units.Dp(200), units.Dp(40))
		s.Background = colors.Uniform(color.RGBA{0, 0, 0, 64}) // (premultiplied: 25% black)
	})
	var pos image.Point
	img := RenderImage(b, Locked(b, func() { pos = fill.Geom.TotalBBox.Min.Add(image.Pt(5, 5)) }))
	r, g, bl, _ := img.At(pos.X, pos.Y).RGBA()
	assert.InDelta(t, 191, r>>8, 2, "the red fill, darkened")
	assert.Equal(t, [2]uint32{0, 0}, [2]uint32{g >> 8, bl >> 8})
}

// TestPositionPercentOfContainingBlock tests that the percentages of an
// absolute widget (as of its margins) are of its containing block, as in
// CSS, not of its parent (as the dot under the bookmark icon of
// Wikipedia, with a margin of 50% of its item, which was a long bar).
func TestPositionPercentOfContainingBlock(t *testing.T) {
	b := NewBody()
	item := fixedFrame(b, 40, 40)
	item.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative; s.NoClip = true })
	wide := NewFrame(item) // a static parent, wider than the item
	wide.Styler(func(s *styles.Style) { s.Min.X = units.Dp(400); s.NoClip = true })
	dot := fixedFrame(wide, 12, 12)
	dot.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
		s.Margin.Left = units.Pw(50)
	})
	layoutGeom(b, func() {
		dp := dot.Styles.UnitContext.Dots(units.UnitDp)
		assert.InDelta(t, 20*dp, dot.Styles.Margin.Left.Dots, 1.5, "50% of the item")
		assert.Less(t, dot.Geom.Size.Actual.Total.X, 40*dp)
	})
}

// TestPositionNegativeZIndex tests that an absolute widget with a negative
// z-index is rendered under the other children of its parent (as the
// offset shadows of the screenshots of github.com, under their surface).
func TestPositionNegativeZIndex(t *testing.T) {
	b := NewBody()
	box := NewFrame(b)
	box.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative
		s.Padding.Zero()
		s.NoClip = true
	})
	shadow := NewFrame(box)
	shadow.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.ZIndex = -1
		s.Inset.Top, s.Inset.Left = units.Dp(4), units.Dp(-4)
		s.Min.Set(units.Dp(100), units.Dp(100))
		s.Background = colors.Uniform(colors.Green)
	})
	surface := fixedFrame(box, 100, 100)
	surface.Styler(func(s *styles.Style) { s.Background = colors.Uniform(colors.White) })
	b.Styler(func(s *styles.Style) { s.NoClip = true })
	fixedFrame(b, 200, 50) // room below the box for its shadow
	img := RenderImage(b)
	c := surface.Geom.TotalBBox.Min.Add(surface.Geom.TotalBBox.Size().Div(2))
	r, g, bl, _ := img.At(c.X, c.Y).RGBA()
	assert.Equal(t, [3]uint32{0xffff, 0xffff, 0xffff}, [3]uint32{r, g, bl}, "the surface over the shadow")
	r, g, _, _ = img.At(c.X, surface.Geom.TotalBBox.Max.Y+1).RGBA()
	assert.Equal(t, uint32(0), r, "the shadow below the surface")
	assert.Greater(t, g, uint32(0))
}

// TestPositionStatic tests that an absolute widget without a top (or
// left) inset is at its static position in those dimensions: below the
// widget before it in a column (as the dropdown panels of the menus of
// MDN, below their buttons, which they covered).
func TestPositionStatic(t *testing.T) {
	b := NewBody()
	col := NewFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Position = styles.PositionRelative
		s.NoClip = true
	})
	button := fixedFrame(col, 80, 40)
	panel := fixedFrame(col, 200, 100)
	panel.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Left = units.Dp(0)
	})
	RenderImage(b, Locked(b, func() {
		bb, pb := button.Geom.TotalBBox, panel.Geom.Pos.Total
		assert.InDelta(t, float32(bb.Max.Y), pb.Y, 1, "below the button")
		assert.InDelta(t, col.Geom.Pos.Content.X, pb.X, 1, "at the left of its containing block")
	}))
}

// TestPositionEmptyParentRendered tests that the positioned children of a
// widget that has no size and does not clip them are rendered, as in CSS
// (as the consent banner of nytimes.com, in a fixed div of no size, which
// was not shown, though it got the clicks).
func TestPositionEmptyParentRendered(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative })
	fill := fixedFrame(b, 200, 100)
	fill.Styler(func(s *styles.Style) { s.Background = colors.Uniform(colors.Green) })
	holder := NewFrame(b)
	holder.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
		s.Padding.Zero()
		s.ZIndex = 10
		s.NoClip = true
	})
	banner := fixedFrame(holder, 50, 50)
	banner.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
		s.Background = colors.Uniform(colors.Red)
	})
	var pos image.Point
	img := RenderImage(b, Locked(b, func() {
		assert.True(t, holder.Geom.TotalBBox.Empty(), "the holder has no size")
		pos = banner.Geom.TotalBBox.Min.Add(image.Pt(5, 5))
	}))
	r, g, bl, _ := img.At(pos.X, pos.Y).RGBA()
	assert.Equal(t, [3]uint32{0xff, 0, 0}, [3]uint32{r >> 8, g >> 8, bl >> 8}, "the banner over the fill")
}

// TestSceneWidgetAt tests that the widget at a position is the one that
// gets the events there: one rendered over the others, and none in one
// that is not rendered (as for visibility: hidden in CSS).
func TestSceneWidgetAt(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative })
	under := fixedFrame(b, 200, 100)
	over := fixedFrame(b, 50, 50)
	over.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(0)
	})
	hidden := fixedFrame(b, 50, 50)
	hidden.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Top, s.Inset.Left = units.Dp(0), units.Dp(100)
		s.Opacity = 0
		s.Abilities = 0
	})
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		at := func(w *Frame) Widget {
			return b.Scene.WidgetAt(w.Geom.TotalBBox.Min.Add(image.Pt(5, 5)))
		}
		assert.Equal(t, Widget(over), at(over), "the widget rendered over the other")
		assert.Equal(t, Widget(under), at(hidden), "not the hidden one over it")
		assert.Nil(t, b.Scene.WidgetAt(image.Pt(-10, -10)))
	})
}

// TestRoundedNoClipBorder tests that the rounded border of a parent that
// does not clip is not painted over by a child that fills it, with a
// background or not (as the search box of the results of google.com, of
// which only the top and bottom of the border were shown).
func TestRoundedNoClipBorder(t *testing.T) {
	for _, childBg := range []bool{false, true} {
		b := NewBody()
		b.Styler(func(s *styles.Style) { s.Padding.Set(units.Dp(20)) })
		box := NewFrame(b)
		box.Styler(func(s *styles.Style) {
			s.Min.Set(units.Dp(400), units.Dp(48))
			s.Border.Width.Set(units.Dp(2))
			s.Border.Color.Set(colors.Uniform(colors.Black))
			s.Border.Radius.Set(units.Dp(26))
			s.Background = colors.Uniform(colors.White)
			s.NoClip = true
			s.Padding.Zero()
		})
		kid := NewFrame(box)
		kid.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			if childBg {
				s.Background = colors.Uniform(colors.White)
				s.Border.Radius.Set(units.Dp(26))
			}
		})
		var pos image.Point
		img := RenderImage(b, Locked(b, func() {
			bb := box.Geom.TotalBBox
			// on the top left corner of the border, at 45 degrees
			r := float32(bb.Dy()) / 2
			d := r - (r-1)*0.7071
			pos = image.Pt(bb.Min.X+int(d), bb.Min.Y+int(d))
		}))
		r, g, bl, _ := img.At(pos.X, pos.Y).RGBA()
		assert.Less(t, (r+g+bl)/3>>8, uint32(128), "the corner of the border is shown (child background %v)", childBg)
	}
}

// testViewport is a frame whose fixed widgets are fixed in it
// (see [FixedContainer]), as a web page in the viewport of its tab.
type testViewport struct {
	Frame
}

func (tv *testViewport) FixedViewport() Widget { return tv }

// TestPositionFixedContainer tests that a fixed widget in a
// [FixedContainer] is positioned and sized in its viewport, not in the
// scene (as a web page in a browser tab whose content is all in a fixed
// element of inset 0, whose top was cut off, behind the tabs).
func TestPositionFixedContainer(t *testing.T) {
	b := NewBody()
	spacer := NewFrame(b)
	spacer.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300), units.Dp(100)) })
	vp := tree.New[testViewport](b)
	vp.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300), units.Dp(200)) })
	fixed := NewFrame(vp)
	fixed.Styler(func(s *styles.Style) {
		s.Position = styles.PositionScene
		s.Inset.Set(units.Zero())
	})
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, vp.Geom.Pos.Total, fixed.Geom.Pos.Total, "at the viewport")
		assert.InDelta(t, vp.Geom.Size.Actual.Total.Y, fixed.Geom.Size.Actual.Total.Y, 1, "as high as the viewport")
		assert.Greater(t, fixed.Geom.Pos.Total.Y, float32(100), "below the spacer")
	})
}

// TestViewportWidthFixedContainer tests that the width of the viewport of a
// widget in a [FixedContainer] is that of its viewport without its
// scrollbar, not that of the scene, so that it does not scroll sideways.
func TestViewportWidthFixedContainer(t *testing.T) {
	b := NewBody()
	vp := tree.New[testViewport](b)
	vp.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(200))
		s.Max = s.Min
		s.Overflow.Set(styles.OverflowAuto)
	})
	wide := NewFrame(vp)
	wide.Styler(func(s *styles.Style) { s.Min.Set(units.Vw(100), units.Dp(500)) })
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, vp.HasScroll[math32.Y])
		assert.False(t, vp.HasScroll[math32.X])
		assert.InDelta(t, vp.Geom.Size.Alloc.Content.X, wide.Geom.Size.Actual.Total.X, 1.5)
	})
}

// TestViewportWidthNested tests that a widget as wide as its viewport, in
// others, is without a scrollbar that is only added in the layout.
func TestViewportWidthNested(t *testing.T) {
	b := NewBody()
	vp := tree.New[testViewport](b)
	vp.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(200))
		s.Max = s.Min
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto)
	})
	page := NewFrame(vp)
	page.Styler(func(s *styles.Style) { s.Direction = styles.Column; s.Grow.Set(1, 0) })
	wide := NewFrame(page)
	wide.Styler(func(s *styles.Style) { s.Min.X.Vw(100); s.Max.X.Vw(100) })
	NewText(wide).SetText(strings.Repeat("some text that wraps ", 60))
	RenderImage(b, Locked(b, func() {
		assert.True(t, vp.HasScroll[math32.Y])
		assert.False(t, vp.HasScroll[math32.X])
		assert.InDelta(t, vp.Geom.Size.Alloc.Content.X, wide.Geom.Size.Actual.Total.X, 1.5)
	}))
}

// TestStackedOverOutOfFlow tests that a widget without a background does not
// paint that of its parent over the out of flow widgets under it: those with
// a z-index of its parent under one with a higher one, and those with a
// negative one under one without any.
func TestStackedOverOutOfFlow(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	for _, pos := range []styles.Positions{styles.PositionContainer, styles.PositionScene} {
		for _, z := range [][2]int{{0, 1}, {-1, 0}, {-1, 1}} {
			b := NewBody()
			fr := NewFrame(b)
			fr.Styler(func(s *styles.Style) {
				s.Position = styles.PositionRelative
				s.Min.Set(units.Dp(200))
				s.Background = colors.Uniform(colors.White)
			})
			under := NewFrame(fr)
			under.Styler(func(s *styles.Style) {
				s.Position = pos
				s.ZIndex = z[0]
				s.Inset.Set(units.Zero(), units.Auto(), units.Auto(), units.Zero())
				s.Min.Set(units.Dp(200))
				s.Background = colors.Uniform(red)
			})
			over := NewFrame(fr)
			over.Styler(func(s *styles.Style) {
				s.Position = styles.PositionRelative
				s.ZIndex = z[1]
				s.Min.Set(units.Dp(100))
			})
			in := NewFrame(over)
			in.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(50)) })
			var at image.Point
			img := RenderImage(b, func() {
				at = in.Geom.TotalBBox.Min.Add(image.Pt(5, 5))
				in.NeedsRender() // (alone, over what is under it)
			})
			assert.Equal(t, red, img.RGBAAt(at.X, at.Y), "position %v, z-index %v", pos, z)
		}
	}
}

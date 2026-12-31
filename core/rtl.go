// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"

	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
)

// setLanguageDirection sets the text direction of a scene, which its
// widgets inherit, to that of the current language. Widgets with content
// that has its own direction, such as code, set it back in a styler.
func setLanguageDirection(s *styles.Style) {
	if translate.RightToLeft(translate.Language()) {
		s.Text.Direction = rich.RTL
	}
}

// rightToLeft returns whether the widget is in a language that is written
// from right to left: its children are laid out from the right, as a mirror
// image of the usual layout, and its text is aligned to the right.
func (wb *WidgetBase) rightToLeft() bool {
	return wb.Styles.Text.Direction == rich.RTL
}

// childPos returns the position in the scene that the given child of the
// widget has in the flow of its layout, in which positions are from the
// left (as is [layout.GeomState.RelPos]), which are from the right in a
// widget that is right to left. So is the scroll position of the widget.
func (wb *WidgetBase) childPos(child *WidgetBase) math32.Vector2 {
	gm := &wb.Geom
	rel := child.Geom.RelPos
	scroll := gm.Scroll.Add(gm.Swipe)
	if !wb.laysOutFromRight() {
		// the scroll offset is in whole dots, so that the content is always
		// at the same position relative to the pixels (otherwise lines
		// thinner than a pixel come and go while scrolling)
		return rel.Add(gm.Pos.Content.Add(scroll.Round()))
	}
	scroll = math32.Vec2(gm.Swipe.X-gm.Scroll.X, scroll.Y).Round()
	rel.X = math32.Floor(gm.Size.Actual.Content.X - rel.X - child.Geom.Size.Actual.Total.X)
	return rel.Add(gm.Pos.Content.Add(scroll))
}

// laysOutFromRight returns whether the children of the widget are laid out
// from the right (see [WidgetBase.rightToLeft]). Floats, and the
// lines around them, are on their own sides in any language.
func (wb *WidgetBase) laysOutFromRight() bool {
	if !wb.rightToLeft() {
		return false
	}
	fr := AsFrame(wb)
	return fr == nil || fr.layout.Floats == nil
}

// mirrorSides exchanges the left and right sides of the style of the
// widget if it is right to left. It does not for the elements of HTML,
// whose sides are of the screen in any direction, as in CSS.
func (wb *WidgetBase) mirrorSides() {
	if !wb.rightToLeft() || wb.Property("tag") != nil {
		return
	}
	s := &wb.Styles
	for _, v := range []*sides.Values{&s.Padding, &s.Margin, &s.Border.Width, &s.MaxBorder.Width} {
		v.Left, v.Right = v.Right, v.Left
	}
	for _, r := range []*sides.Values{&s.Border.Radius, &s.MaxBorder.Radius} { // from the top left corner, clockwise
		r.Top, r.Right, r.Bottom, r.Left = r.Right, r.Top, r.Left, r.Bottom
	}
	for _, c := range []*sides.Sides[image.Image]{&s.Border.Color, &s.MaxBorder.Color} {
		c.Left, c.Right = c.Right, c.Left
	}
}

// directionKey returns the given key function with left and right
// exchanged in a widget that is right to left, for keys that go
// to the next or previous thing, or open or close it.
func (wb *WidgetBase) directionKey(kf keymap.Functions) keymap.Functions {
	if wb.rightToLeft() {
		return reverseKey(kf)
	}
	return kf
}

// reverseKey returns the given key function with left and right exchanged.
func reverseKey(kf keymap.Functions) keymap.Functions {
	switch kf {
	case keymap.MoveLeft:
		return keymap.MoveRight
	case keymap.MoveRight:
		return keymap.MoveLeft
	case keymap.WordLeft:
		return keymap.WordRight
	case keymap.WordRight:
		return keymap.WordLeft
	case keymap.WordPartLeft:
		return keymap.WordPartRight
	case keymap.WordPartRight:
		return keymap.WordPartLeft
	}
	return kf
}

// mirroredIcons are the icons that point in the direction of the layout, with
// those that are displayed instead in a widget that is right to left.
var mirroredIcons = func() map[icons.Icon]icons.Icon {
	m := map[icons.Icon]icons.Icon{}
	for _, p := range [][2]icons.Icon{
		{icons.ArrowBack, icons.ArrowForward},
		{icons.KeyboardArrowLeft, icons.KeyboardArrowRight},
	} {
		m[p[0]], m[p[1]] = p[1], p[0]
	}
	return m
}()

// newRichText returns the styles for shaping the text of a widget with
// the given style. In a widget that is right to left, text that has none that
// is, as a file name or a number with units, is still left to right (otherwise,
// a period at its end would be on the left), but aligned to the right.
func newRichText(s *styles.Style, runes func() []rune) (*rich.Style, *text.Style) {
	sty, tsty := s.NewRichText()
	if tsty.Direction == rich.RTL && !hasRightToLeft(runes()) {
		tsty.Direction = rich.LTR
		tsty.Align = swapAlign(tsty.Align)
	}
	return sty, tsty
}

// swapAlign returns the given alignment with start and end exchanged.
func swapAlign(al text.Aligns) text.Aligns {
	switch al {
	case text.Start:
		return text.End
	case text.End:
		return text.Start
	}
	return al
}

// hasRightToLeft returns whether the given text has
// any letters of a script that is written from right to left.
func hasRightToLeft(runes []rune) bool {
	for _, r := range runes {
		switch {
		case r < 0x590:
		case r <= 0x8FF, r >= 0xFB1D && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFC, r >= 0x10800 && r <= 0x10FFF, r >= 0x1E800 && r <= 0x1EFFF:
			return true
		}
	}
	return false
}

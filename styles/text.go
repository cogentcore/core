// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package styles

import (
	"image"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
)

// Text has styles for text layout styling.
// Most of these are inherited
type Text struct { //types:add

	// Align specifies how to align text along the default direction (inherited).
	// This *only* applies to the text within its containing element,
	// and is relevant only for multi-line text.
	Align text.Aligns

	// AlignV specifies "vertical" (orthogonal to default direction)
	// alignment of text (inherited).
	// This *only* applies to the text within its containing element:
	// if that element does not have a specified size
	// that is different from the text size, then this has *no effect*.
	AlignV text.Aligns

	// LineHeight is a multiplier on the default font size for spacing between lines.
	// If there are larger font elements within a line, they will be accommodated, with
	// the same amount of total spacing added above that maximum size as if it was all
	// the same height. The default of 1.3 represents standard "single spaced" text.
	LineHeight float32 `default:"1.3"`

	// WhiteSpace (not inherited) specifies how white space is processed,
	// and how lines are wrapped.  If set to WhiteSpaceNormal (default) lines are wrapped.
	// See info about interactions with Grow.X setting for this and the NoWrap case.
	WhiteSpace text.WhiteSpaces

	// LineClamp (not inherited), if positive, is the most lines that the
	// text has: the text after them is cut, and the last line ends with an
	// ellipsis (…), as the -webkit-line-clamp property of CSS.
	LineClamp int

	// Ellipsis (not inherited) is whether text that does not wrap and is
	// wider than its box is cut to fit in it, ending with an ellipsis (…),
	// as text-overflow: ellipsis in CSS.
	Ellipsis bool

	// BreakWords (not inherited) is whether the words of wrapped text can
	// be broken anywhere (as a long URL), as overflow-wrap: anywhere and
	// word-break: break-all in CSS, so that the text can be as narrow as a
	// character (its min-content width), rather than as wide as its
	// longest word, which otherwise widens the boxes that it is in. A word
	// that does not fit its line is broken either way when it is drawn.
	BreakWords bool

	// Direction specifies the default text direction, which can be overridden if the
	// unicode text is typically written in a different direction.
	Direction rich.Directions

	// Indent specifies how much to indent the first line in a paragraph (inherited).
	Indent units.Value

	// Hanging specifies how much to indent all but the first line
	// in a paragraph (inherited).
	Hanging units.Value

	// SingleParagraph (not inherited) is whether all of the text is one
	// paragraph for Indent and Hanging, so that only its first line has the
	// Indent, as for an element in HTML. Otherwise, each line break in the
	// text starts a new paragraph.
	SingleParagraph bool

	// TabSize specifies the tab size, in number of characters (inherited).
	TabSize int

	// SelectColor is the color to use for the background region of selected text (inherited).
	SelectColor image.Image

	// HighlightColor is the color to use for the background region of highlighted text (inherited).
	HighlightColor image.Image
}

func (ts *Text) Defaults() {
	ts.Align = text.Start
	ts.AlignV = text.Start
	ts.LineHeight = 1.3
	ts.Direction = rich.LTR
	ts.TabSize = 4
	ts.SelectColor = colors.Scheme.Select.Container
	ts.HighlightColor = colors.Scheme.Warn.Container
}

// ToDots runs ToDots on unit values, to compile down to raw pixels
func (ts *Text) ToDots(uc *units.Context) {
	ts.Indent.ToDots(uc)
	ts.Hanging.ToDots(uc)
}

// NoIndent sets [Text.Indent] and [Text.Hanging] to zero, for text that is
// not a paragraph, such as a label, which would otherwise inherit them.
func (ts *Text) NoIndent() {
	ts.Indent.Zero()
	ts.Hanging.Zero()
}

// InheritFields from parent
func (ts *Text) InheritFields(parent *Text) {
	ts.Align = parent.Align
	ts.AlignV = parent.AlignV
	ts.LineHeight = parent.LineHeight
	// ts.WhiteSpace = par.WhiteSpace // note: we can't inherit this b/c label base default then gets overwritten
	ts.Direction = parent.Direction
	ts.Indent = parent.Indent
	ts.Hanging = parent.Hanging
	ts.TabSize = parent.TabSize
	ts.SelectColor = parent.SelectColor
	ts.HighlightColor = parent.HighlightColor
}

// SetText sets the text.Style from this style.
func (ts *Text) SetText(tsty *text.Style) {
	tsty.Align = ts.Align
	tsty.AlignV = ts.AlignV
	tsty.LineHeight = ts.LineHeight
	tsty.WhiteSpace = ts.WhiteSpace
	tsty.LineClamp = ts.LineClamp
	tsty.Ellipsis = ts.Ellipsis
	tsty.BreakWords = ts.BreakWords
	tsty.Direction = ts.Direction
	tsty.Indent = ts.Indent
	tsty.Hanging = ts.Hanging
	tsty.SingleParagraph = ts.SingleParagraph
	tsty.TabSize = ts.TabSize
	tsty.SelectColor = ts.SelectColor
	tsty.HighlightColor = ts.HighlightColor
}

// SetFromText sets from the given [text.Style].
func (ts *Text) SetFromText(tsty *text.Style) {
	ts.Align = tsty.Align
	ts.AlignV = tsty.AlignV
	ts.LineHeight = tsty.LineHeight
	ts.WhiteSpace = tsty.WhiteSpace
	ts.LineClamp = tsty.LineClamp
	ts.Ellipsis = tsty.Ellipsis
	ts.BreakWords = tsty.BreakWords
	ts.Direction = tsty.Direction
	ts.Indent = tsty.Indent
	ts.Hanging = tsty.Hanging
	ts.SingleParagraph = tsty.SingleParagraph
	ts.TabSize = tsty.TabSize
	ts.SelectColor = tsty.SelectColor
	ts.HighlightColor = tsty.HighlightColor
}

// LineHeightDots returns the effective line height in dots (actual pixels)
// as FontHeight * LineHeight
func (s *Style) LineHeightDots() float32 {
	return math32.Ceil(s.Font.FontHeight() * s.Text.LineHeight)
}

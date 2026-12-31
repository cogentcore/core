// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package styles provides style objects containing style properties
// used for GUI widgets and other rendering contexts.
package styles

//go:generate core generate

import (
	"image"
	"image/color"
	"log/slog"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/text"
)

// IMPORTANT: any changes here must be updated in style_properties.go StyleStyleFuncs
// and likewise for all sub-styles as fields here.

// Style contains all of the style properties used for GUI widgets.
// The layout properties come first, followed by those of rendering.
// They are based on those of CSS, which the CSS section of the comment
// of each describes the mapping to.
type Style struct { //types:add

	// State holds style-relevant state flags, for convenient styling access,
	// given that styles typically depend on element states.
	//
	// CSS: the pseudo-classes of the state, as :hover, :focus, :active,
	// :checked and :disabled.
	State states.States

	// Abilities specifies the abilities of this element, which determine
	// which kinds of states the element can express.
	// This is used by the system/events system.  Putting this info next
	// to the State info makes it easy to configure and manage.
	//
	// CSS: none (determined by the type of an element in HTML, as a link
	// or a button being clickable and focusable).
	//
	// [abilities.Enabled], [abilities.Editable] and [abilities.Translate] are
	// inherited: an element only has them if its parent does
	// (see [Style.InheritAbilities]).
	Abilities abilities.Abilities

	// ownOff has those of [abilities.Defaults] that are turned off for this
	// element itself, as with [Style.SetEnabled], as opposed to its parent.
	ownOff abilities.Abilities

	// inheritedOff has those of [abilities.Defaults] that are turned off
	// because the parent does not have them (see [Style.InheritAbilities]).
	inheritedOff abilities.Abilities

	// notInherited has those of [abilities.Defaults] that do not depend on
	// the parent (see [Style.SetInherited]).
	notInherited abilities.Abilities

	// Display is how the element lays out its children (as a [Flex] row
	// or column, a [Grid], or [Stacked] on top of each other), or
	// [DisplayNone] for an element that is not displayed.
	//
	// CSS: display (flex, grid, none); the block and inline layouts of
	// CSS are made of [Flex] columns and rows that wrap.
	Display Displays

	// Direction specifies the way in which elements are laid out, or
	// the dimension on which an element is longer / travels in.
	//
	// CSS: flex-direction.
	Direction Directions

	// Wrap causes elements to wrap around in the CrossAxis dimension
	// to fit within sizing constraints.
	//
	// CSS: flex-wrap: wrap.
	Wrap bool

	// Justify specifies the distribution of elements along the main axis,
	// i.e., the same as Direction, for Flex Display.  For Grid, the main axis is
	// given by the writing direction (e.g., Row-wise for latin based languages).
	//
	// CSS: justify-content, justify-items and justify-self.
	Justify AlignSet `display:"inline"`

	// Align specifies the cross-axis alignment of elements, orthogonal to the
	// main Direction axis. For Grid, the cross-axis is orthogonal to the
	// writing direction (e.g., Column-wise for latin based languages).
	//
	// CSS: align-content, align-items and align-self.
	Align AlignSet `display:"inline"`

	// Min is the minimum size of the actual content, exclusive of additional space
	// from padding, border, margin; 0 = default is sum of Min for all content
	// (which _includes_ space for all sub-elements).
	// It is also the size that the element starts from, unless it has a
	// [Style.Basis], which it can shrink from to its Min.
	// A Min width of [units.Content] is the width of its content without
	// wrapping (its preferred width), whatever the width that it is given,
	// which it then overflows (as a ticker of items in a row that scrolls).
	//
	// CSS: min-width and min-height, and also width and height, which an
	// element starts from (a fixed width sets both Min and Max). A Min width
	// of [units.Content] is a width of max-content.
	Min units.XY `display:"inline"`

	// Max is the maximum size of the actual content, exclusive of additional space
	// from padding, border, margin; 0 = default provides no Max size constraint.
	// A Max width of [units.Content] is the Min width, unless the width
	// that the content needs (its min-content width) is larger, as which it
	// is then as wide as that.
	//
	// CSS: max-width and max-height (and width and height, with Min). A Max
	// width of [units.Content] is the width of a table with an automatic
	// layout, which is as wide as its cells need to be when they are wider
	// than it.
	Max units.XY `display:"inline"`

	// Basis, if positive, is the size that the element starts from: its
	// preferred size, from which it grows (by Grow) and shrinks (by Shrink)
	// down to the min-content size of its content (and not below Min).
	// A row that wraps needs room for it in a line. Unlike Min, it is not
	// a minimum. It is of the border box for [Style.BorderBox].
	// Only the X (width) dimension is currently supported, as for Shrink.
	//
	// CSS: flex-basis (the hypothetical main size of a flex item), and the
	// width of a table cell, which its column is narrowed from to fit its
	// table.
	Basis units.XY `display:"inline"`

	// Grow is the proportional amount that the element can grow (stretch)
	// if there is more space available.  0 = default = no growth.
	// Extra available space is allocated as: Grow / sum (all Grow).
	// Important: grow elements absorb available space and thus are not
	// subject to alignment (Center, End).
	//
	// CSS: flex-grow (in the main axis), and align-self: stretch (in the
	// cross axis); a block in CSS grows to the width of its parent.
	Grow math32.Vector2

	// Shrink is the proportional amount that the element shrinks in width,
	// from its preferred width toward its min-content width, if there is less
	// space available. Every element that can be narrower than its preferred
	// width (such as wrapping text) shrinks: 0 = default = a factor of 1.
	// In a row or a grid, the columns are narrowed in proportion to Shrink
	// and their width, to fit within the frame, and an element in a column
	// is at most as wide as the column. Elements that wrap their content
	// (such as text) then wrap it within their width.
	// Only the X (width) dimension is currently supported.
	//
	// CSS: flex-shrink.
	Shrink math32.Vector2

	// GrowWrap is a special case for Text elements where it grows initially
	// in the horizontal axis, so that its text is wrapped and aligned within
	// all of the available space, but then it does not grow thereafter, so
	// that alignment operations still work (Grow elements do not align because
	// they absorb all available space). Text that is aligned at the start does
	// not need this, as it starts out at its preferred width (its width on one
	// line), so it is only set for text with other alignments (such as
	// centered). Do NOT set this for non-Text elements.
	//
	// CSS: none (text in CSS is laid out in the width of its block).
	GrowWrap bool

	// Overflow determines how to handle overflowing content in a layout.
	// Default is OverflowVisible.  Set to OverflowAuto to enable scrollbars.
	//
	// CSS: overflow-x and overflow-y.
	Overflow XY[Overflows]

	// Padding is the transparent space around central content of box,
	// which is _included_ in the size of the standard box rendering.
	//
	// CSS: padding.
	Padding sides.Values `display:"inline"`

	// Margin is the outer-most transparent space around box element,
	// which is _excluded_ from standard box rendering. Auto margins
	// ([units.Auto]) center a positioned element between its insets
	// (see [Style.Inset]), and take the extra space along the main axis
	// of a [Flex] parent (as a Left one, which moves the element, and those
	// after it, to the end of a row), and that across a row.
	//
	// CSS: margin (in CSS, auto margins also align blocks, and the items
	// of a flex column across it, which [Style.Align] does here).
	Margin sides.Values `display:"inline"`

	// Gap is the extra space added between the elements in the layout.
	//
	// CSS: column-gap and row-gap (gap).
	Gap units.XY `display:"inline"`

	// ScrollbarWidth is the width of layout scrollbars. It defaults
	// to [DefaultScrollbarWidth], and it is inherited.
	//
	// CSS: scrollbar-width (as a length, instead of auto or thin).
	ScrollbarWidth units.Value

	// FixedSpacing is whether the spacing of the element (its margin,
	// padding and gap) is fixed: not scaled by the Spacing setting of the app
	// (see core.AppearanceSettingsData.Spacing), as for the elements of
	// web pages, whose spacing is that of their CSS. (The FontSize
	// setting still applies.)
	//
	// CSS: none (set for all of the elements of web pages).
	FixedSpacing bool

	// PackRows is whether the rows of a grid are only as high as their
	// items, which still fill them if they grow, and do not grow into the
	// extra height of the grid, in which Align.Content then places them
	// (as for an align-content in CSS that is not stretch).
	PackRows bool

	// SizeAsEmpty is, for each dimension (X, Y), whether the element is
	// sized in it as if it were empty: by its Min, padding and border, and
	// as it grows or shrinks in its parent, not by its children, which
	// overflow it instead of making it larger. Its children are still laid
	// out and rendered in it, within its size. This is how a block in a web
	// page is as wide as its parent, whatever the width of its content.
	//
	// CSS: the size containment of the contain property: contain:
	// inline-size (X) and size (X and Y), as container-type sets for
	// container queries (the other kinds of containment of CSS are not
	// supported). It is also set for blocks of an auto width, which are
	// as wide as their containing block in CSS.
	SizeAsEmpty XY[bool] `display:"inline"`

	// ZIndex orders the rendering of widgets that are not [PositionInParent],
	// or that are and have a ZIndex other than 0: they are rendered after the
	// other children of their parent (on top of them), in increasing order of
	// ZIndex, except that those with a negative ZIndex are rendered first.
	//
	// CSS: z-index (which also applies to the flex and grid items of CSS
	// that are not positioned).
	ZIndex int

	// Position is the way that the widget is positioned. The default,
	// [PositionInParent], is in the layout of its parent; the others are
	// positioned by [Style.Inset] (see [Positions]). It applies in any
	// [Style.Display] of the parent.
	//
	// CSS: position (static, relative, absolute, fixed and sticky are
	// [PositionInParent], [PositionRelative], [PositionContainer],
	// [PositionScene] and [PositionSticky]).
	Position Positions

	// Inset has the offsets (top, right, bottom, left) of the edges of
	// a widget that is not [PositionInParent] from those of its containing
	// block ([PositionContainer], [PositionScene]), or from its position in
	// the layout ([PositionRelative]). A side that is [units.Auto] (the
	// default) is not set: the size or the position in the layout of the
	// widget determine its position there (see [Style.InsetSet]). A widget
	// with both of its insets set in a dimension (as left and right) and
	// both of its margins in it auto keeps its own size in it, centered
	// between them, instead of being stretched to them (as a modal dialog,
	// centered in the window; see [Style.InsetCenter]).
	//
	// CSS: top, right, bottom and left (inset).
	Inset sides.Values `display:"inline"`

	// Translate moves the widget from its position by this offset when it
	// is rendered, without changing the layout. Percentages of the element
	// width and height ([units.UnitEw], [units.UnitEh]) are of its own size.
	//
	// CSS: the translate of the transform property.
	Translate units.XY `display:"inline"`

	// Rotate rotates the rendering of the widget by this angle in degrees
	// (clockwise) around its center, without changing the layout.
	//
	// CSS: the rotate of the transform property.
	Rotate float32

	// AspectRatio, if positive, is the ratio of the width to the height of
	// the element, from which its height follows its width when its height
	// is not set (by its Min); its content can still make it higher. It is
	// of the content box, or of the border box for [Style.BorderBox].
	//
	// CSS: aspect-ratio.
	AspectRatio float32

	// Zoom, if positive, is a factor that all of the absolute sizes of the
	// widget (as dp, px, and pt, and its font sizes) are multiplied by,
	// as the DPI of its [units.Context] is. It is inherited, as for zooming
	// the content of a frame (as a page in a web browser). Zero is 1.
	//
	// CSS: zoom.
	Zoom float32

	// Float makes the widget float to the left or right of its parent:
	// it is out of the flow of the layout of its parent (a column), and the
	// widgets after it that start beside it are narrowed to be beside it.
	//
	// CSS: float.
	Float Floats

	// Clear moves the widget down below the widgets before it that float
	// on the given sides.
	//
	// CSS: clear.
	Clear Clears

	// NoClip is whether the children of the widget are not clipped to its
	// content box: they are clipped by the nearest widget that it is in that
	// does clip (or scrolls) instead.
	//
	// CSS: overflow: visible, for which the content that overflows an
	// element is shown (which is clipped by its frame here otherwise, even
	// with [OverflowVisible]).
	NoClip bool

	// BorderBox is whether the Min, Max and Basis sizes include the
	// padding and border (the border box), instead of being of the content
	// alone (the default).
	//
	// CSS: box-sizing: border-box.
	BorderBox bool

	// Columns is, for a [Grid], the number of columns: the elements are
	// placed in rows of this many cells. If it is 0, the number of columns
	// is automatic with [Style.ColumnMin], or else the grid is about
	// square: the square root of the number of elements.
	//
	// CSS: grid-template-columns (the number of its tracks, whose widths
	// follow from the elements in them and their Min, Grow and Basis).
	Columns int

	// ColumnMin is, for a [Grid] whose [Style.Columns] is 0, the minimum
	// width of its columns, which makes the number of its columns automatic:
	// as many as fit in its width (with the [Style.Gap] between them), as
	// the window is resized, which share its width equally (the elements in
	// them grow to fill them if they grow, and are aligned in them by
	// [Style.Justify] otherwise). This is for elements of about the same
	// width, as a gallery of images or colors.
	//
	// CSS: grid-template-columns: repeat(auto-fill, minmax(ColumnMin, 1fr)).
	ColumnMin units.Value

	// ColSpan is the number of sequential columns that this element
	// occupies within a grid layout.
	//
	// CSS: grid-column: span n (and the colspan of a table cell).
	ColSpan int

	// RowSpan is the number of sequential rows that this element occupies
	// within a grid layout. The cells after it in the rows below it are
	// placed in the columns after it.
	//
	// CSS: grid-row: span n (and the rowspan of a table cell).
	RowSpan int

	// IconSize specifies the size of icons in this widget, if it has icons.
	// The default icon size is 1em for X and Y. This is inherited.
	//
	// CSS: none (icons in CSS are images or fonts, sized as those).
	IconSize units.XY `display:"inline"`

	// ObjectFit is, for a replaced object (an image, video, etc) or a
	// background image, the way in which the object is fit into the
	// element.
	//
	// CSS: object-fit (and background-size for a background image).
	ObjectFit ObjectFits

	// ObjectPosition is, for a replaced object (an image, video, etc) or a
	// background image, the X,Y position of the object within the space
	// allocated for it (see ObjectFit).
	//
	// CSS: object-position (and background-position).
	ObjectPosition units.XY

	// Border is a rendered border around the element.
	//
	// CSS: border (its width, style, color and radius).
	Border Border

	// MaxBorder is the largest border that will ever be rendered
	// around the element, the size of which is used for computing
	// the effective margin to allocate for the element.
	//
	// CSS: none (the layout of CSS changes with the border).
	MaxBorder Border

	// BoxShadow is the box shadows to render around box (can have multiple).
	//
	// CSS: box-shadow.
	BoxShadow []Shadow

	// MaxBoxShadow contains the largest shadows that will ever be rendered
	// around the element, the size of which are used for computing the
	// effective margin to allocate for the element.
	//
	// CSS: none.
	MaxBoxShadow []Shadow

	// BoxShadowOutside is whether the box shadows are outside of the
	// layout of the element: no space is allocated for them around it
	// (they are not in its effective margin), and they are rendered around
	// its box, outside of its bounds.
	//
	// CSS: box-shadow, which is always outside of the layout.
	BoxShadowOutside bool

	// Color specifies the text / content color, and it is inherited.
	//
	// CSS: color.
	Color image.Image

	// Background specifies the background of the element. It is not inherited,
	// and it is nil (transparent) by default.
	//
	// CSS: background-color and background-image.
	Background image.Image

	// Opacity is the alpha value between 0 and 1 to apply to the
	// foreground and background of this element and all of its children.
	//
	// CSS: opacity.
	Opacity float32

	// StateLayer, if above zero, indicates to create a state layer over
	// the element with this much opacity (on a scale of 0-1) and the
	// color Color (or StateColor if it defined). It is automatically
	// set based on State, but can be overridden in stylers.
	//
	// CSS: none (as the state layers of Material Design).
	StateLayer float32

	// StateColor, if not nil, is the color to use for the StateLayer
	// instead of Color. If you want to disable state layers
	// for an element, do not use this; instead, set StateLayer to 0.
	//
	// CSS: none.
	StateColor image.Image

	// ActualBackground is the computed actual background rendered for the element,
	// taking into account its Background, Opacity, StateLayer, and parent
	// ActualBackground. It is automatically computed and should not be set manually.
	//
	// CSS: none (computed).
	ActualBackground image.Image `display:"-"`

	// RenderBox determines whether to render the standard box model for the element.
	// This is typically necessary for most elements and helps prevent text, border,
	// and box shadow from rendering over themselves. Therefore, it should be kept at
	// its default value of true in most circumstances, but it can be set to false
	// when the element is fully managed by something that is guaranteed to render the
	// appropriate background color and/or border for the element.
	//
	// If you want to overlay widgets on top of each other, you might want
	// to use RenderBox so that the widget(s) on top do not fully obscure
	// the widgets below. (To place widgets on top of each other,
	// position them with [Style.Position] = [PositionContainer] in a
	// parent with [PositionRelative].)
	//
	// CSS: none.
	RenderBox bool

	// FillMargin determines is whether to fill the margin with
	// the surrounding background color before rendering the element itself.
	// This is typically necessary to prevent text, border, and box shadow from
	// rendering over themselves. Therefore, it should be kept at its default value
	// of true in most circumstances, but it can be set to false when the element
	// is fully managed by something that is guaranteed to render the
	// appropriate background color for the element. It is irrelevant if RenderBox
	// is false.
	//
	// CSS: none.
	FillMargin bool

	// VirtualKeyboard is the virtual keyboard to display, if any,
	// on mobile platforms when this element is focused. It is not
	// used if the element is read only.
	//
	// CSS: none (the inputmode attribute of HTML).
	VirtualKeyboard VirtualKeyboards

	// Cursor is the cursor to switch to upon hovering over the element.
	// It is inherited.
	//
	// CSS: cursor.
	Cursor cursors.Cursor

	// Font has the styling parameters applicable to individual spans of text.
	//
	// CSS: the font properties (font-family, font-size, font-weight,
	// font-style) and text-decoration.
	Font Font

	// Text has the styling parameters applicable to a paragraph of text.
	//
	// CSS: the text properties (text-align, line-height, white-space,
	// text-indent and others).
	Text Text

	// UnitContext has the parameters necessary for converting relative
	// units (as em and percentages) to dots.
	//
	// CSS: none (computed).
	UnitContext units.Context
}

func (s *Style) Defaults() {
	// mostly all the defaults are 0 initial values, except these..
	s.State = 1 << states.Displayable
	s.Abilities = abilities.Defaults
	s.UnitContext.Defaults()
	s.LayoutDefaults()
	s.Color = colors.Scheme.OnSurface
	s.Border.Color.Set(colors.Scheme.Outline)
	s.Opacity = 1
	s.RenderBox = true
	s.FillMargin = true
	s.Font.Defaults()
	s.Text.Defaults()
}

// Reset resets the style to the default values (see [Style.Defaults]), as
// before styling an element again, keeping what is not set anew each time:
// the State, and the [abilities.Defaults] abilities ([abilities.Enabled],
// [abilities.Editable] and [abilities.Translate]), as set for the element and
// inherited by it.
func (s *Style) Reset() {
	state, ownOff, inheritedOff, notInherited := s.State, s.ownOff, s.inheritedOff, s.notInherited
	*s = Style{}
	s.Defaults()
	s.State = state
	s.ownOff, s.inheritedOff, s.notInherited = ownOff, inheritedOff, notInherited
	s.Abilities &^= ownOff | inheritedOff
}

// ShouldDisplay returns whether the given field of the style is shown in
// the editor of the style (see core.ShouldDisplayer): only those that
// apply, given its other settings.
func (s *Style) ShouldDisplay(field string) bool {
	switch field {
	case "Direction", "Wrap":
		return s.Display == Flex
	case "Justify", "Align", "Gap":
		return s.Display == Flex || s.Display == Grid
	case "Columns", "ColumnMin":
		return s.Display == Grid
	case "Inset":
		return s.Position != PositionInParent
	case "Float":
		return s.Position == PositionInParent || s.Position == PositionRelative
	case "FillMargin":
		return s.RenderBox
	case "StateColor":
		return s.StateLayer > 0
	}
	return true
}

// InsetSet returns the sides of [Style.Inset] that are set: not
// [units.Auto].
func (s *Style) InsetSet() sides.Sides[bool] {
	in := &s.Inset
	return sides.Sides[bool]{Top: !in.Top.IsAuto(), Right: !in.Right.IsAuto(), Bottom: !in.Bottom.IsAuto(), Left: !in.Left.IsAuto()}
}

// InsetCenter returns, for each dimension (X, Y), whether both of the
// margins of the widget in it are [units.Auto], with which a widget that
// is not [PositionInParent] and has both of its insets set in it is centered
// between them, keeping its own size (see [Style.Inset]).
func (s *Style) InsetCenter() [2]bool {
	m := &s.Margin
	return [2]bool{m.Left.IsAuto() && m.Right.IsAuto(), m.Top.IsAuto() && m.Bottom.IsAuto()}
}

// ZeroSpace sets all the spacing elements to zero: Padding, Border, Margin, Gap
func (s *Style) ZeroSpace() {
	s.Padding.Zero()
	s.Margin.Zero()
	s.MaxBorder.Width.Zero()
	s.Border.Width.Zero()
	s.Gap.Zero()
	s.BoxShadow = nil
	s.MaxBoxShadow = nil
}

// VirtualKeyboards are all of the supported virtual keyboard types
// to display on mobile platforms.
type VirtualKeyboards int32 //enums:enum -trim-prefix Keyboard -transform kebab

const (
	// KeyboardNone indicates to display no virtual keyboard.
	KeyboardNone VirtualKeyboards = iota

	// KeyboardSingleLine indicates to display a virtual keyboard
	// with a default input style and a "Done" return key.
	KeyboardSingleLine

	// KeyboardMultiLine indicates to display a virtual keyboard
	// with a default input style and a "Return" return key.
	KeyboardMultiLine

	// KeyboardNumber indicates to display a virtual keyboard
	// for inputting a number.
	KeyboardNumber

	// KeyboardPassword indicates to display a virtual keyboard
	// for inputting a password.
	KeyboardPassword

	// KeyboardEmail indicates to display a virtual keyboard
	// for inputting an email address.
	KeyboardEmail

	// KeyboardPhone indicates to display a virtual keyboard
	// for inputting a phone number.
	KeyboardPhone

	// KeyboardURL indicates to display a virtual keyboard for
	// inputting a URL / URI / web address.
	KeyboardURL
)

// todo: Animation

// Clear -- no floating elements

// Clip -- clip images

// column- settings -- lots of those

// List-style for lists

// Object-fit for videos

// visibility -- support more than just hidden

// transition -- animation of hover, etc

// NewStyle returns a new [Style] object with default values.
func NewStyle() *Style {
	s := &Style{}
	s.Defaults()
	return s
}

// Is returns whether the given [states.States] flag is set
func (s *Style) Is(st states.States) bool {
	return s.State.HasFlag(st)
}

// AbilityIs returns whether the given [abilities.Abilities] flag is set
func (s *Style) AbilityIs(able abilities.Abilities) bool {
	return s.Abilities.HasFlag(able)
}

// SetState sets the given [states.States] flags to the given value
func (s *Style) SetState(on bool, state ...states.States) *Style {
	bfs := make([]enums.BitFlag, len(state))
	for i, st := range state {
		bfs[i] = st
	}
	s.State.SetFlag(on, bfs...)
	return s
}

// SetEnabled sets the [abilities.Enabled] ability to the given value for
// this element. It is still not enabled if its parent is not
// (see [Style.InheritAbilities]).
func (s *Style) SetEnabled(on bool) *Style {
	s.setOwn(on, 1<<abilities.Enabled)
	return s
}

// setOwn sets the given [abilities.Defaults] to the given value for this
// element, which has those turned on that its parent does not turn off.
func (s *Style) setOwn(on bool, able abilities.Abilities) {
	if on {
		s.ownOff &^= able
		s.Abilities |= able &^ s.inheritedOff
	} else {
		s.ownOff |= able
		s.Abilities &^= able
	}
}

// InheritAbilities updates the [abilities.Defaults] ([abilities.Enabled],
// [abilities.Editable] and [abilities.Translate]) of this element for those of
// the given parent (nil if it has none): an element does not have those that its parent does not have,
// whatever its own setting is (as with [Style.SetEnabled]), which applies
// again once the parent has them, except for those that are not inherited
// (see [Style.SetInherited]).
func (s *Style) InheritAbilities(parent *Style) {
	var off abilities.Abilities
	if parent != nil {
		off = abilities.Defaults &^ parent.Abilities &^ s.notInherited
	}
	if off == s.inheritedOff {
		return
	}
	on := s.inheritedOff &^ off
	s.inheritedOff = off
	s.Abilities |= on &^ s.ownOff
	s.Abilities &^= off
}

// SetInherited sets whether the given abilities, of [abilities.Enabled],
// [abilities.Editable] and [abilities.Translate], are inherited from the parent, which they are by
// default (see [Style.InheritAbilities]). It is for controls that do not
// change the content of what they are in, and thus work if it is read-only,
// as those that scroll it or open and close its parts. It is kept as the
// element is styled again, and applies the next time that it is.
func (s *Style) SetInherited(on bool, able ...abilities.Abilities) {
	for _, ab := range able {
		if on {
			s.notInherited &^= 1 << ab
		} else {
			s.notInherited |= 1 << ab & abilities.Defaults
		}
	}
}

// IsEnabled returns whether this style has the [abilities.Enabled]
// ability: the user can interact with the element.
func (s *Style) IsEnabled() bool {
	return s.Abilities.HasFlag(abilities.Enabled)
}

// IsEditable returns whether this style has the [abilities.Editable]
// ability (which does not depend on [abilities.Enabled]: see [Style.IsReadOnly]).
func (s *Style) IsEditable() bool {
	return s.Abilities.HasFlag(abilities.Editable)
}

// IsReadOnly returns whether the element cannot be edited by the user:
// it does not have the [abilities.Editable] ability, or is not
// [abilities.Enabled].
func (s *Style) IsReadOnly() bool {
	return !s.IsEditable() || !s.IsEnabled()
}

// SetAbilities sets the given [abilities.Abilities] flags to the given value.
// [abilities.Enabled], [abilities.Editable] and [abilities.Translate] are set
// for this element, as with [Style.SetEnabled] and [Style.SetReadOnly].
func (s *Style) SetAbilities(on bool, able ...abilities.Abilities) {
	var m abilities.Abilities
	for _, ab := range able {
		m |= 1 << ab
	}
	s.setOwn(on, m&abilities.Defaults)
	if m &^= abilities.Defaults; on {
		s.Abilities |= m
	} else {
		s.Abilities &^= m
	}
}

// InheritFields from parent
func (s *Style) InheritFields(parent *Style) {
	s.Color = parent.Color
	s.Opacity = parent.Opacity
	s.ScrollbarWidth = parent.ScrollbarWidth
	s.Zoom = parent.Zoom
	s.IconSize = parent.IconSize
	s.Font.InheritFields(&parent.Font)
	s.Text.InheritFields(&parent.Text)
}

// ToDotsImpl runs ToDots on unit values, to compile down to raw pixels
func (s *Style) ToDotsImpl(uc *units.Context) {
	s.LayoutToDots(uc)
	s.Font.ToDots(uc)
	s.Text.ToDots(uc)
	s.Border.ToDots(uc)
	s.MaxBorder.ToDots(uc)
	s.BoxShadowToDots(uc)
}

// ToDots caches all style elements in terms of raw pixel
// dots for rendering.
func (s *Style) ToDots() {
	if s.Min.X.Unit == units.UnitEw || s.Min.X.Unit == units.UnitEh ||
		s.Min.Y.Unit == units.UnitEw || s.Min.Y.Unit == units.UnitEh ||
		s.Max.X.Unit == units.UnitEw || s.Max.X.Unit == units.UnitEh ||
		s.Max.Y.Unit == units.UnitEw || s.Max.Y.Unit == units.UnitEh {
		slog.Error("styling error: cannot use Ew or Eh for Min size -- that is self-referential!")
	}
	s.ToDotsImpl(&s.UnitContext)
}

// BoxSpace returns the extra space around the central content in the box model in dots.
// It rounds all of the sides first.
func (s *Style) BoxSpace() sides.Floats {
	return s.TotalMargin().Add(s.Padding.Dots()).Round()
}

// TotalMargin returns the total effective margin of the element
// holding the style, using the sum of the actual margin, the max
// border width, and the max box shadow effective margin. If the
// values for the max border width / box shadow are unset, the
// current values are used instead, which allows for the omission
// of the max properties when the values do not change.
func (s *Style) TotalMargin() sides.Floats {
	mbw := s.MaxBorder.Width.Dots()
	if sides.AreZero(mbw.Sides) {
		mbw = s.Border.Width.Dots()
	}
	mbo := s.MaxBorder.Offset.Dots()
	if sides.AreZero(mbo.Sides) {
		mbo = s.Border.Offset.Dots()
	}
	mbw = mbw.Add(mbo)

	if s.Border.Style.Top == BorderNone {
		mbw.Top = 0
	}
	if s.Border.Style.Right == BorderNone {
		mbw.Right = 0
	}
	if s.Border.Style.Bottom == BorderNone {
		mbw.Bottom = 0
	}
	if s.Border.Style.Left == BorderNone {
		mbw.Left = 0
	}

	if s.BoxShadowOutside {
		return s.Margin.Dots().Add(mbw)
	}
	mbsm := s.MaxBoxShadowMargin()
	if sides.AreZero(mbsm.Sides) {
		mbsm = s.BoxShadowMargin()
	}
	return s.Margin.Dots().Add(mbw).Add(mbsm)
}

// SubProperties returns a sub-property map from given prop map for a given styling
// selector (property name) -- e.g., :normal :active :hover etc -- returns
// false if not found
func SubProperties(prp map[string]any, selector string) (map[string]any, bool) {
	sp, ok := prp[selector]
	if !ok {
		return nil, false
	}
	spm, ok := sp.(map[string]any)
	if ok {
		return spm, true
	}
	return nil, false
}

// StyleDefault is default style can be used when property specifies "default"
var StyleDefault Style

// TranslucentBackground is a background image that what is under it can be
// seen through (as the gradients of the background of an HTML element).
type TranslucentBackground interface {
	image.Image

	// IsTranslucent returns whether the image is not opaque.
	IsTranslucent() bool

	// Over returns the image over the given color: the same one each time
	// for the same color.
	Over(c color.RGBA) image.Image
}

// ComputeActualBackground sets [Style.ActualBackground] based on the
// given parent actual background and the properties of the style object.
func (s *Style) ComputeActualBackground(pabg image.Image) {
	s.ActualBackground = s.ComputeActualBackgroundFor(s.Background, pabg)
}

// ComputeActualBackgroundFor returns the actual background for
// the given background based on the given parent actual background
// and the properties of the style object.
func (s *Style) ComputeActualBackgroundFor(bg, pabg image.Image) image.Image {
	if bg == nil {
		bg = pabg
	} else if u, ok := bg.(*image.Uniform); ok && colors.IsNil(u.C) {
		bg = pabg
	} else if ok && pabg != nil {
		// A translucent background is what it looks like over the
		// background of the parent, so that the widgets in it (which
		// render the background of their parent) do not blend it again.
		if c := colors.AsRGBA(u.C); c.A < 255 {
			if pu, ok := pabg.(*image.Uniform); ok {
				bg = colors.Uniform(colors.AlphaBlend(pu.C, c))
			}
		}
	}

	if tb, ok := bg.(TranslucentBackground); ok && tb.IsTranslucent() {
		if pu, ok := pabg.(*image.Uniform); ok { // (as for a color)
			bg = tb.Over(colors.AsRGBA(pu.C))
		}
	}

	if s.Opacity >= 1 && s.StateLayer <= 0 {
		// we have no transformations to apply
		return bg
	}

	// TODO(kai): maybe improve this function to handle all
	// use cases correctly (image parents, image state colors, etc)

	upabg := colors.ToUniform(pabg)

	if s.Opacity < 1 {
		bg = gradient.Apply(bg, func(c color.Color) color.Color {
			// we take our opacity-applied background color and then overlay it onto our surrounding color
			obg := colors.ApplyOpacity(c, s.Opacity)
			return colors.AlphaBlend(upabg, obg)
		})
	}
	if s.StateLayer > 0 {
		sc := s.Color
		if s.StateColor != nil {
			sc = s.StateColor
		}
		// we take our state-layer-applied state color and then overlay it onto our background color
		sclr := colors.WithAF32(colors.ToUniform(sc), s.StateLayer)
		bg = gradient.Apply(bg, func(c color.Color) color.Color {
			return colors.AlphaBlend(c, sclr)
		})
	}
	return bg
}

// IsFlexWrap returns whether the style is both [Style.Wrap] and [Flex].
func (s *Style) IsFlexWrap() bool {
	return s.Wrap && s.Display == Flex
}

// SetReadOnly turns off the [abilities.Editable] ability for this element if
// the given value is true, and on otherwise. It is still read-only if its
// parent is (see [Style.InheritAbilities]).
func (s *Style) SetReadOnly(ro bool) {
	s.setOwn(!ro, 1<<abilities.Editable)
}

// CenterAll sets all of the alignment properties to [Center]
// such that all children are fully centered.
func (s *Style) CenterAll() {
	s.Justify.Content = Center
	s.Justify.Items = Center
	s.Align.Content = Center
	s.Align.Items = Center
	s.Text.Align = text.Center
	s.Text.AlignV = text.Center
}

// SetTextWrap sets the Text.WhiteSpace and GrowWrap properties in
// a coordinated manner.  If wrap == true, then WhiteSpaceNormal
// and GrowWrap = true; else WhiteSpaceNowrap and GrowWrap = false, which
// are typically the two desired stylings.
func (s *Style) SetTextWrap(wrap bool) {
	if wrap {
		s.Text.WhiteSpace = text.WrapAsNeeded
		s.GrowWrap = true
	} else {
		s.Text.WhiteSpace = text.WrapNever
		s.GrowWrap = false
	}
}

// SetNonSelectable turns off the Selectable and DoubleClickable
// abilities and sets the Cursor to None.
func (s *Style) SetNonSelectable() {
	s.SetAbilities(false, abilities.Selectable, abilities.DoubleClickable, abilities.TripleClickable, abilities.Slideable)
	s.Cursor = cursors.None
}

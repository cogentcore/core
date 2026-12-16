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
type Style struct { //types:add

	// State holds style-relevant state flags, for convenient styling access,
	// given that styles typically depend on element states.
	State states.States

	// Abilities specifies the abilities of this element, which determine
	// which kinds of states the element can express.
	// This is used by the system/events system.  Putting this info next
	// to the State info makes it easy to configure and manage.
	Abilities abilities.Abilities

	// the cursor to switch to upon hovering over the element (inherited)
	Cursor cursors.Cursor

	// Padding is the transparent space around central content of box,
	// which is _included_ in the size of the standard box rendering.
	Padding sides.Values `display:"inline"`

	// Margin is the outer-most transparent space around box element,
	// which is _excluded_ from standard box rendering.
	Margin sides.Values `display:"inline"`

	// Display controls how items are displayed, in terms of layout
	Display Displays

	// Direction specifies the way in which elements are laid out, or
	// the dimension on which an element is longer / travels in.
	Direction Directions

	// Wrap causes elements to wrap around in the CrossAxis dimension
	// to fit within sizing constraints.
	Wrap bool

	// Justify specifies the distribution of elements along the main axis,
	// i.e., the same as Direction, for Flex Display.  For Grid, the main axis is
	// given by the writing direction (e.g., Row-wise for latin based languages).
	Justify AlignSet `display:"inline"`

	// Align specifies the cross-axis alignment of elements, orthogonal to the
	// main Direction axis. For Grid, the cross-axis is orthogonal to the
	// writing direction (e.g., Column-wise for latin based languages).
	Align AlignSet `display:"inline"`

	// Min is the minimum size of the actual content, exclusive of additional space
	// from padding, border, margin; 0 = default is sum of Min for all content
	// (which _includes_ space for all sub-elements).
	// It is also the size that the element starts from, unless it has a
	// [Style.Basis], which it can shrink from to its Min.
	// A Min width of [units.Content] is the width of its content without
	// wrapping (its preferred width), whatever the width that it is given,
	// which it then overflows, as a width of max-content in CSS (as a ticker
	// of items in a row that scrolls).
	Min units.XY `display:"inline"`

	// Max is the maximum size of the actual content, exclusive of additional space
	// from padding, border, margin; 0 = default provides no Max size constraint
	// A Max width of [units.Content] is the Min width, unless the width
	// that the content needs (its min-content width) is larger, as which it
	// is then as wide as that, as the width of a table in CSS (with an automatic
	// layout), which is as wide as its cells need to be when they are wider
	// than it.
	Max units.XY `display:"inline"`

	// Basis, if positive, is the size that the element starts from: its
	// preferred size, from which it grows (by Grow) and shrinks (by Shrink)
	// down to the min-content size of its content (and not below Min), as
	// the flex-basis of CSS, and as the width of a table cell in CSS, which
	// its column is narrowed from to fit its table. A row that wraps needs
	// room for it in a line (as the hypothetical main size of a flex item).
	// Unlike Min, it is not a minimum: Min is the hard minimum (as the
	// min-width of CSS). It is of the border box for [BoxBorderBox].
	// Only the X (width) dimension is currently supported, as for Shrink.
	Basis units.XY `display:"inline"`

	// Grow is the proportional amount that the element can grow (stretch)
	// if there is more space available.  0 = default = no growth.
	// Extra available space is allocated as: Grow / sum (all Grow).
	// Important: grow elements absorb available space and thus are not
	// subject to alignment (Center, End).
	Grow math32.Vector2

	// GrowWrap is a special case for Text elements where it grows initially
	// in the horizontal axis, so that its text is wrapped and aligned within
	// all of the available space, but then it does not grow thereafter, so
	// that alignment operations still work (Grow elements do not align because
	// they absorb all available space). Text that is aligned at the start does
	// not need this, as it starts out at its preferred width (its width on one
	// line), so it is only set for text with other alignments (such as
	// centered). Do NOT set this for non-Text elements.
	GrowWrap bool

	// Shrink is the proportional amount that the element shrinks in width,
	// from its preferred width toward its min-content width, if there is less
	// space available, as in the CSS flex-shrink property. Every element that
	// can be narrower than its preferred width (such as wrapping text) shrinks:
	// 0 = default = a factor of 1. In a row or a grid, the columns are narrowed
	// in proportion to Shrink and their width, to fit within the frame, and an
	// element in a column is at most as wide as the column. Elements that
	// wrap their content (such as text) then wrap it within their width.
	// Only the X (width) dimension is currently supported.
	Shrink math32.Vector2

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
	// set [Style.Display] = [Custom] on the parent widget).
	RenderBox bool

	// FillMargin determines is whether to fill the margin with
	// the surrounding background color before rendering the element itself.
	// This is typically necessary to prevent text, border, and box shadow from
	// rendering over themselves. Therefore, it should be kept at its default value
	// of true in most circumstances, but it can be set to false when the element
	// is fully managed by something that is guaranteed to render the
	// appropriate background color for the element. It is irrelevant if RenderBox
	// is false.
	FillMargin bool

	// Overflow determines how to handle overflowing content in a layout.
	// Default is OverflowVisible.  Set to OverflowAuto to enable scrollbars.
	Overflow XY[Overflows]

	// For layouts, extra space added between elements in the layout.
	Gap units.XY `display:"inline"`

	// For grid layouts, the number of columns to use.
	// If > 0, number of rows is computed as N elements / Columns.
	// Used as a constraint in layout if individual elements
	// do not specify their row, column positions
	Columns int

	// If this object is a replaced object (image, video, etc)
	// or has a background image, ObjectFit specifies the way
	// in which the replaced object should be fit into the element.
	ObjectFit ObjectFits

	// If this object is a replaced object (image, video, etc)
	// or has a background image, ObjectPosition specifies the
	// X,Y position of the object within the space allocated for
	// the object (see ObjectFit).
	ObjectPosition units.XY

	// Border is a rendered border around the element.
	Border Border

	// MaxBorder is the largest border that will ever be rendered
	// around the element, the size of which is used for computing
	// the effective margin to allocate for the element.
	MaxBorder Border

	// BoxShadow is the box shadows to render around box (can have multiple)
	BoxShadow []Shadow

	// MaxBoxShadow contains the largest shadows that will ever be rendered
	// around the element, the size of which are used for computing the
	// effective margin to allocate for the element.
	MaxBoxShadow []Shadow

	// FixedSpacing is whether the spacing of the element (its margin,
	// padding and gap) is fixed: not scaled by the Spacing setting of the app
	// (see core.AppearanceSettingsData.Spacing), as for the elements of
	// web pages, whose spacing is that of their CSS. (The FontSize
	// setting still applies.)
	FixedSpacing bool

	// AspectRatio, if positive, is the ratio of the width to the height of
	// the element, from which its height follows its width when its height
	// is not set (by its Min), as the aspect-ratio property of CSS (its
	// content can still make it higher). It is of the content box, or of
	// the border box for [BoxBorderBox].
	AspectRatio float32

	// Contain is the dimensions in which the size of the element does not
	// depend on its content, as the size containment of CSS (for container
	// queries, which are of the size of the container, so its content
	// cannot change it).
	Contain Containments

	// BoxShadowOutside is whether the box shadows are outside of the
	// layout of the element, as in CSS: no space is allocated for them
	// around it (they are not in its effective margin), and they are
	// rendered around its box, outside of its bounds.
	BoxShadowOutside bool

	// Color specifies the text / content color, and it is inherited.
	Color image.Image

	// Background specifies the background of the element. It is not inherited,
	// and it is nil (transparent) by default.
	Background image.Image

	// alpha value between 0 and 1 to apply to the foreground and background
	// of this element and all of its children.
	Opacity float32

	// Zoom, if positive, is a factor that all of the absolute sizes of the
	// widget (as dp, px, and pt, and its font sizes) are multiplied by,
	// as the DPI of its [units.Context] is. It is inherited, as for zooming
	// the content of a frame (as a page in a web browser). Zero is 1.
	Zoom float32

	// StateLayer, if above zero, indicates to create a state layer over
	// the element with this much opacity (on a scale of 0-1) and the
	// color Color (or StateColor if it defined). It is automatically
	// set based on State, but can be overridden in stylers.
	StateLayer float32

	// StateColor, if not nil, is the color to use for the StateLayer
	// instead of Color. If you want to disable state layers
	// for an element, do not use this; instead, set StateLayer to 0.
	StateColor image.Image

	// ActualBackground is the computed actual background rendered for the element,
	// taking into account its Background, Opacity, StateLayer, and parent
	// ActualBackground. It is automatically computed and should not be set manually.
	ActualBackground image.Image

	// VirtualKeyboard is the virtual keyboard to display, if any,
	// on mobile platforms when this element is focused. It is not
	// used if the element is read only.
	VirtualKeyboard VirtualKeyboards

	// Pos is used for the position of the widget if the parent frame
	// has [Style.Display] = [Custom].
	Pos units.XY `display:"inline"`

	// Position is the way that the widget is positioned, as with the
	// position property of CSS. The default, [PositionStatic], is in the
	// layout of its parent. See [Positions] for the others, which are
	// positioned by [Style.Inset].
	Position Positions

	// Inset has the offsets (top, right, bottom, left) of the edges of
	// a widget that is not [PositionStatic] from those of its containing
	// block ([PositionAbsolute], [PositionFixed]), or from its position in
	// the layout ([PositionRelative]). A side that is [units.Auto] (the
	// default) is not set: the size or the position in the layout of the
	// widget determine its position there (see [Style.InsetSet]). A widget
	// with both of its insets set in a dimension (as left and right) and
	// both of its margins in it auto keeps its own size in it, centered
	// between them, instead of being stretched to them, as in CSS (as a
	// modal dialog, centered in the window; see [Style.InsetCenter]).
	Inset sides.Values `display:"inline"`

	// Translate moves the widget from its position by this offset when it
	// is rendered, without changing the layout, as the translate of the
	// transform property of CSS. Percentages of the element width and
	// height ([units.UnitEw], [units.UnitEh]) are of its own size.
	Translate units.XY `display:"inline"`

	// Rotate rotates the rendering of the widget by this angle in degrees
	// (clockwise) around its center, without changing the layout, as the
	// rotate of the transform property of CSS.
	Rotate float32

	// Float makes the widget float to the left or right of its parent,
	// as the float property of CSS: it is out of the flow of the layout of
	// its parent (a column), and the widgets after it that start beside it
	// are narrowed to be beside it.
	Float Floats

	// Clear moves the widget down below the widgets before it that float
	// on the given sides, as the clear property of CSS.
	Clear Clears

	// NoClip is whether the children of the widget are not clipped to its
	// content box, as for content that overflows it in CSS with visible
	// overflow: they are clipped by the nearest widget that it is in that
	// does clip (or scrolls) instead.
	NoClip bool

	// BoxSizing is whether the Min and Max sizes are of the content
	// (the default), or also include the padding and border, as the
	// box-sizing property of CSS.
	BoxSizing BoxSizings

	// ZIndex orders the rendering of widgets that are not [PositionStatic],
	// or that are and have a ZIndex other than 0 (as the flex and grid items
	// of CSS with a z-index), as the z-index property of CSS: they are
	// rendered after the other children of their parent (on top of them),
	// in increasing order of ZIndex, except that those with a negative
	// ZIndex are rendered first.
	ZIndex int

	// specifies the number of sequential columns that this element should occupy
	// within a grid layout
	ColSpan int

	// RowSpan is the number of sequential rows that this element occupies
	// within a grid layout. The cells after it in the rows below it are
	// placed in the columns after it.
	RowSpan int

	// ScrollbarWidth is the width of layout scrollbars. It defaults
	// to [DefaultScrollbarWidth], and it is inherited.
	ScrollbarWidth units.Value

	// IconSize specifies the size of icons in this widget, if it has icons.
	// The default icon size is 1em for X and Y. This is inherited.
	IconSize units.XY `display:"inline"`

	// Font styling parameters applicable to individual spans of text.
	Font Font

	// Text styling parameters applicable to a paragraph of text.
	Text Text

	// unit context: parameters necessary for anchoring relative units
	UnitContext units.Context
}

func (s *Style) Defaults() {
	// mostly all the defaults are 0 initial values, except these..
	s.UnitContext.Defaults()
	s.LayoutDefaults()
	s.Color = colors.Scheme.OnSurface
	s.Border.Color.Set(colors.Scheme.Outline)
	s.Opacity = 1
	s.RenderBox = true
	s.FillMargin = true
	s.IconSize.Set(units.Em(1))
	s.Font.Defaults()
	s.Text.Defaults()
	s.Inset.Set(units.Auto()) // not set
}

// InsetSet returns the sides of [Style.Inset] that are set: not
// [units.Auto].
func (s *Style) InsetSet() sides.Sides[bool] {
	in := &s.Inset
	return sides.Sides[bool]{Top: !in.Top.IsAuto(), Right: !in.Right.IsAuto(), Bottom: !in.Bottom.IsAuto(), Left: !in.Left.IsAuto()}
}

// InsetCenter returns, for each dimension (X, Y), whether both of the
// margins of the widget in it are [units.Auto], with which a widget that
// is not [PositionStatic] and has both of its insets set in it is centered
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

// SetEnabled sets the Disabled State flag according to given bool
func (s *Style) SetEnabled(on bool) *Style {
	s.State.SetFlag(!on, states.Disabled)
	return s
}

// IsReadOnly returns whether this style object is flagged as either [states.ReadOnly] or [states.Disabled].
func (s *Style) IsReadOnly() bool {
	return s.Is(states.ReadOnly) || s.Is(states.Disabled)
}

// SetAbilities sets the given [states.State] flags to the given value
func (s *Style) SetAbilities(on bool, able ...abilities.Abilities) {
	bfs := make([]enums.BitFlag, len(able))
	for i, st := range able {
		bfs[i] = st
	}
	s.Abilities.SetFlag(on, bfs...)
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

// SetReadOnly sets the [states.ReadOnly] flag to the given value.
func (s *Style) SetReadOnly(ro bool) {
	s.SetState(ro, states.ReadOnly)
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

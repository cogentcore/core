// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package layout has the parts of the layout of [Cogent Core] widgets that
// do not depend on widgets. A [Container] is a flex row or column, or a grid,
// and its [Item] elements are what it lays out. Both are plain data: they
// have the style of an element and a pointer to its geometry ([GeomState]),
// which the methods of the container read and set. They compute the sizes of
// the rows and columns ([Container.SizeCells], [Container.FitColumns]), grow,
// shrink and wrap the items ([Container.GrowItems], [Container.WrapItems]),
// position them ([Container.PositionItems]), and place those that float
// ([Container.LayoutFloats]). Functions such as [SizeFromStyle] and
// [OutOfFlowPos] compute the size and position of one element from its style.
//
// The passes of the layout over the tree of widgets are in the core package,
// which calls these methods for each frame, along with the scrollbars, the
// parts of widgets, stacked frames, and the positions in the scene.
//
// [Cogent Core]: https://cogentcore.org/core
package layout

//go:generate core generate

import (
	"fmt"
	"image"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
)

// Passes are the passes of the layout, for the SizeFromChildren method,
// which can potentially compute different sizes for different passes.
type Passes int32 //enums:enum

const (
	SizeUpPass Passes = iota
	SizeDownPass
	SizeFinalPass
)

// GeomCT has core layout elements: Content and Total
type GeomCT struct {
	// Content is for the contents (children, parts) of the widget,
	// excluding the Space (margin, padding, scrollbars).
	// This content includes the InnerSpace factor (Gaps in Layout)
	// which must therefore be subtracted when allocating down to children.
	Content math32.Vector2

	// Total is for the total exterior of the widget: Content + Space
	Total math32.Vector2
}

func (ct GeomCT) String() string {
	return fmt.Sprintf("Content: %v, \tTotal: %v", ct.Content, ct.Total)
}

// GeomSize has all of the relevant Layout sizes
type GeomSize struct {
	// Actual is the actual size for the purposes of rendering, representing
	// the "external" demands of the widget for space from its parent.
	// This is initially the bottom-up constraint computed by SizeUp,
	// and only changes during SizeDown when wrapping elements are reshaped
	// based on allocated size, or when scrollbars are added.
	// For elements with scrollbars (OverflowAuto), the Actual size remains
	// at the initial style minimums, "absorbing" is internal size,
	// while Internal records the true size of the contents.
	// For SizeFinal, Actual size can Grow up to the final Alloc size,
	// while Internal records the actual bottom-up contents size.
	Actual GeomCT `display:"inline"`

	// Alloc is the top-down allocated size, based on available visible space,
	// starting from the Scene geometry and working downward, attempting to
	// accommodate the Actual contents, and allocating extra space based on
	// Grow factors.  When Actual < Alloc, alignment factors determine positioning
	// within the allocated space.
	Alloc GeomCT `display:"inline"`

	// Internal is the internal size representing the true size of all contents
	// of the widget.  This can be less than Actual.Content if widget has Grow
	// factors but its internal contents did not grow accordingly, or it can
	// be more than Actual.Content if it has scrollbars (OverflowAuto).
	// Note that this includes InnerSpace (Gap).
	Internal math32.Vector2

	// Space is the padding, total effective margin (border, shadow, etc),
	// and scrollbars that subtracts from Total size to get Content size.
	Space math32.Vector2

	// InnerSpace is total extra space that is included within the Content Size region
	// and must be subtracted from Content when passing sizes down to children.
	InnerSpace math32.Vector2

	// Min is the Styles.Min.Dots() (Ceil int) that constrains the Actual.Content size
	Min math32.Vector2

	// Max is the Styles.Max.Dots() (Ceil int) that constrains the Actual.Content size
	Max math32.Vector2

	// slot is the size that the parent layout would have allocated
	// to a growing widget whose allocation is limited by its Max size,
	// which it is aligned within, and 0 otherwise.
	slot math32.Vector2

	// extent is the total size of the widget including any content of it
	// that overflows it visibly (as for a frame with a Max narrower than
	// its content), which is beyond its Actual size; it is zero or Actual
	// when there is none.
	extent math32.Vector2

	// Preferred is the actual total size of the widget from the SizeUp
	// pass, before its parent allocates it less, which is its max-content
	// size for widgets that shrink ([styles.Style.Shrink]), so that they
	// are as wide as they can be in the space that they have.
	Preferred math32.Vector2 `display:"-"`

	// MinWidth is the min-content width of the widget from the SizeUp
	// pass, as in CSS: its total width (with its Space) below which its
	// content overflows, such as the width of the longest word of text.
	// The layout does not narrow a widget below it.
	MinWidth float32 `display:"-"`

	// PrefWidth is the max-content (preferred) width of the widget from
	// the SizeUp pass: its total width without any wrapping, such as the
	// width of text on one line. A widget starts at this width, and is
	// narrowed toward its MinWidth only when there is too little space.
	PrefWidth float32 `display:"-"`
}

// SetIntrinsicWidths sets the MinWidth and PrefWidth from the given
// min-content and max-content widths of the content, within the Min and
// Max sizes, with the Space added.
func (ls *GeomSize) SetIntrinsicWidths(minw, prefw float32) {
	minw = max(minw, ls.Min.X)
	prefw = max(prefw, minw)
	if mx := ls.Max.X; mx > 0 {
		minw = min(minw, mx)
		prefw = min(prefw, mx)
	}
	ls.MinWidth = math32.Ceil(minw + ls.Space.X)
	ls.PrefWidth = math32.Ceil(prefw + ls.Space.X)
}

func (ls GeomSize) String() string {
	return fmt.Sprintf("Actual: %v, \tAlloc: %v", ls.Actual, ls.Alloc)
}

// SetInitContentMin sets initial Actual.Content size from given Styles.Min,
// further subject to the current Max constraint.
func (ls *GeomSize) SetInitContentMin(styMin math32.Vector2) {
	csz := &ls.Actual.Content
	*csz = styMin
	styles.SetClampMaxVector(csz, ls.Max)
}

// MaxTotal returns the Max size as a Total size, adding the Space
// to each dimension that has a Max (which is 0 for no Max).
func (ls *GeomSize) MaxTotal() math32.Vector2 {
	mt := ls.Max
	for d := math32.X; d <= math32.Y; d++ {
		if mt.Dim(d) > 0 {
			mt.SetDim(d, mt.Dim(d)+ls.Space.Dim(d))
		}
	}
	return mt
}

// FitTotalMax increases the given Total size to fit the given fm value,
// subject to the Max constraint on the content, as [GeomSize.FitSizeMax]
// does for a content size.
func (ls *GeomSize) FitTotalMax(to *math32.Vector2, fm math32.Vector2) {
	styles.SetClampMinVector(to, fm)
	styles.SetClampMaxVector(to, ls.MaxTotal())
}

// FitSizeMax increases given size to fit given fm value, subject to Max constraints
func (ls *GeomSize) FitSizeMax(to *math32.Vector2, fm math32.Vector2) {
	styles.SetClampMinVector(to, fm)
	styles.SetClampMaxVector(to, ls.Max)
}

// SetTotalFromContent sets the Total size as Content plus Space
func (ls *GeomSize) SetTotalFromContent(ct *GeomCT) {
	ct.Total = ct.Content.Add(ls.Space)
}

// SetContentFromTotal sets the Content from Total size,
// subtracting Space
func (ls *GeomSize) SetContentFromTotal(ct *GeomCT) {
	ct.Content = ct.Total.Sub(ls.Space)
}

// GeomState contains the the layout geometry state for each widget.
// Set by the parent Layout during the Layout process.
type GeomState struct {
	// Size has sizing data for the widget: use Actual for rendering.
	// Alloc shows the potentially larger space top-down allocated.
	Size GeomSize `display:"add-fields"`

	// Pos is position within the overall Scene that we render into,
	// including effects of scroll offset, for both Total outer dimension
	// and inner Content dimension.
	Pos GeomCT `display:"inline" edit:"-" copier:"-" json:"-" xml:"-" set:"-"`

	// Cell is the logical X, Y index coordinates (col, row) of element
	// within its parent layout
	Cell image.Point

	// RelPos is top, left position relative to parent Content size space
	RelPos math32.Vector2

	// Scroll is additional scrolling offset within our parent layout
	Scroll math32.Vector2

	// Swipe is the offset of the content of a frame while it is swiped
	// by a gesture, added to Scroll in positioning its children.
	Swipe math32.Vector2 `display:"-"`

	// 2D bounding box for Actual.Total size occupied within parent Scene
	// that we render onto, starting at Pos.Total and ending at Pos.Total + Size.Total.
	// These are the pixels we can draw into, intersected with parent bounding boxes
	// (empty for invisible). Used for render Bounds clipping.
	// This includes all space (margin, padding etc).
	TotalBBox image.Rectangle `edit:"-" copier:"-" json:"-" xml:"-" set:"-"`

	// 2D bounding box for our Content, which excludes our padding, margin, etc.
	// starting at Pos.Content and ending at Pos.Content + Size.Content.
	// It is intersected with parent bounding boxes.
	ContentBBox image.Rectangle `edit:"-" copier:"-" json:"-" xml:"-" set:"-"`

	// ContentOffset is the offset of Pos.Content from Pos.Total, the
	// position of the style's BoxSpace. It is set with Size.Space, so that
	// positioning, as when scrolling, need not compute it again.
	ContentOffset math32.Vector2 `display:"-"`
}

func (ls *GeomState) String() string {
	return "Size: " + ls.Size.String() + "\nPos: " + ls.Pos.String() + "\tCell: " + ls.Cell.String() +
		"\tRelPos: " + ls.RelPos.String() + "\tScroll: " + ls.Scroll.String()
}

// ContentRangeDim returns the Content bounding box min, max
// along given dimension
func (ls *GeomState) ContentRangeDim(d math32.Dims) (cmin, cmax float32) {
	cmin = float32(math32.PointDim(ls.ContentBBox.Min, d))
	cmax = float32(math32.PointDim(ls.ContentBBox.Max, d))
	return
}

// TotalRect returns Pos.Total -- Size.Actual.Total
// as an image.Rectangle, e.g., for bounding box
func (ls *GeomState) TotalRect() image.Rectangle {
	return math32.RectFromPosSizeMax(ls.Pos.Total, ls.Size.Actual.Total)
}

// ContentRect returns Pos.Content, Size.Actual.Content
// as an image.Rectangle, e.g., for bounding box.
func (ls *GeomState) ContentRect() image.Rectangle {
	return math32.RectFromPosSizeMax(ls.Pos.Content, ls.Size.Actual.Content)
}

// ScrollOffset computes the net scrolling offset as a function of
// the difference between the allocated position and the actual
// content position according to the clipped bounding box.
func (ls *GeomState) ScrollOffset() image.Point {
	return ls.ContentBBox.Min.Sub(ls.Pos.Content.ToPoint())
}

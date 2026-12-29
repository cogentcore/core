// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/goscript"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func layoutTestDir(t *testing.T) string {
	tnm := strcase.ToSnake(strings.TrimPrefix(t.Name(), "TestLayout"))
	n := filepath.Join("layout", tnm)
	p := filepath.Join("testdata", n)
	errors.Log(os.MkdirAll(p, 0750))
	return n
}

func TestLayoutFramesAlignItems(t *testing.T) {
	wraps := []bool{false, true}
	dirs := []styles.Directions{styles.Row, styles.Column}
	aligns := []styles.Aligns{styles.Start, styles.Center, styles.End}
	tdir := layoutTestDir(t)
	for _, wrap := range wraps {
		for _, dir := range dirs {
			for _, align := range aligns {
				tnm := fmt.Sprintf("wrap_%v_dir_%v_align_%v", wrap, dir, align)
				b := NewBody()
				b.Styler(func(s *styles.Style) {
					s.Overflow.Set(styles.OverflowVisible)
					s.Direction = dir
					s.Wrap = wrap
					s.Align.Items = align
				})
				plainFrames(b, math32.Vec2(0, 0))
				AssertRender(t, b, tdir+tnm)
			}
		}
	}
}

func TestLayoutFramesAlignContent(t *testing.T) {
	wraps := []bool{false, true}
	dirs := []styles.Directions{styles.Row, styles.Column}
	aligns := []styles.Aligns{styles.Start, styles.Center, styles.End}
	tdir := layoutTestDir(t)
	for _, wrap := range wraps {
		for _, dir := range dirs {
			for _, align := range aligns {
				tnm := fmt.Sprintf("wrap-%v-dir-%v-align-%v", wrap, dir, align)
				b := NewBody()
				b.Styler(func(s *styles.Style) {
					if dir == styles.Row {
						s.Min.Y.Dp(300)
					} else {
						s.Min.X.Dp(300)
					}
					s.Overflow.Set(styles.OverflowVisible)
					s.Direction = dir
					s.Wrap = wrap
					s.Align.Content = align
				})
				plainFrames(b, math32.Vec2(0, 0))
				AssertRender(t, b, tdir+tnm)
			}
		}
	}
}

func TestLayoutFramesJustifyContent(t *testing.T) {
	wraps := []bool{false, true}
	dirs := []styles.Directions{styles.Row, styles.Column}
	aligns := []styles.Aligns{styles.Start, styles.Center, styles.End}
	tdir := layoutTestDir(t)
	for _, wrap := range wraps {
		dsz := float32(600)
		if wrap {
			dsz = 400
		}
		for _, dir := range dirs {
			for _, align := range aligns {
				tnm := fmt.Sprintf("wrap_%v_dir_%v_align_%v", wrap, dir, align)
				b := NewBody()
				b.Styler(func(s *styles.Style) {
					if dir == styles.Row {
						s.Min.X.Dp(dsz)
					} else {
						s.Min.Y.Dp(dsz)
					}
					s.Overflow.Set(styles.OverflowVisible)
					s.Direction = dir
					s.Wrap = wrap
					s.Justify.Content = align
				})
				plainFrames(b, math32.Vec2(0, 0))
				AssertRender(t, b, tdir+tnm)
			}
		}
	}
}

func TestLayoutFramesJustifyItems(t *testing.T) {
	aligns := []styles.Aligns{styles.Start, styles.Center, styles.End}
	tdir := layoutTestDir(t)
	// dsz := float32(600)
	for _, align := range aligns {
		tnm := fmt.Sprintf("align_%v", align)
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Overflow.Set(styles.OverflowVisible)
			s.Display = styles.Grid
			s.Columns = 2
			s.Justify.Items = align
		})
		plainFrames(b, math32.Vec2(0, 0))
		AssertRender(t, b, tdir+tnm)
	}
}

func TestLayoutFramesJustifySelf(t *testing.T) {
	aligns := []styles.Aligns{styles.Start, styles.Center, styles.End}
	tdir := layoutTestDir(t)
	// dsz := float32(600)
	for ai, align := range aligns {
		tnm := fmt.Sprintf("align_%v", align)
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Overflow.Set(styles.OverflowVisible)
			s.Display = styles.Grid
			s.Columns = 2
			s.Justify.Items = align
		})
		plainFrames(b, math32.Vec2(0, 0))
		b.Child(2).(Widget).AsWidget().Styler(func(s *styles.Style) {
			s.Justify.Self = aligns[(ai+1)%len(aligns)]
		})
		AssertRender(t, b, tdir+tnm)
	}
}

func TestLayoutFramesAlignSelf(t *testing.T) {
	aligns := []styles.Aligns{styles.Start, styles.Center, styles.End}
	tdir := layoutTestDir(t)
	// dsz := float32(600)
	for ai, align := range aligns {
		tnm := fmt.Sprintf("align_%v", align)
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Overflow.Set(styles.OverflowVisible)
			s.Display = styles.Grid
			s.Columns = 2
			s.Align.Items = align
		})
		plainFrames(b, math32.Vec2(0, 0))
		b.Child(2).(Widget).AsWidget().Styler(func(s *styles.Style) {
			s.Align.Self = aligns[(ai+1)%len(aligns)]
		})
		AssertRender(t, b, tdir+tnm)
	}
}

func boxFrame(parent Widget) *Frame {
	fr := NewFrame(parent)
	fr.Styler(func(s *styles.Style) {
		s.Border.Width.Set(units.Dp(2))
	})
	return fr
}

func plainFrames(parent Widget, grow math32.Vector2) {
	for _, sz := range frameSizes {
		fr := boxFrame(parent)
		fr.Styler(func(s *styles.Style) {
			s.Min.X.Dp(sz.X)
			s.Min.Y.Dp(sz.Y)
			s.Grow = grow
		})
	}
}

var (
	longText = "This is a test of the layout logic, which is pretty complex and requires some experimenting to understand how it all works.  The styling and behavior is the same as the CSS / HTML Flex model, except we only support Grow, not Shrink. "

	frameSizes = [5]math32.Vector2{
		{X: 20, Y: 100},
		{X: 80, Y: 20},
		{X: 60, Y: 80},
		{X: 40, Y: 120},
		{X: 150, Y: 100},
	}
)

func TestLayoutScrollLabel(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Max.Set(units.Dp(50))
		s.Overflow.Set(styles.OverflowAuto)
	})
	NewText(b).SetText(longText)
	AssertRender(t, b, "layout/scroll/label")
}

func TestParentRelativeSize(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(100))
	})
	fr := NewFrame(b)
	fr.SetName("target")
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Grow.Set(1, 1)
		s.Overflow.Set(styles.OverflowAuto)
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.Select.Container
		s.Grow.Set(0, 0)
		s.Min.Set(units.Pw(50))
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.Error.Base
		s.Grow.Set(0, 0)
		s.Min.Set(units.Pw(50))
	})
	AssertRender(t, b, "layout/parent-relative")
}

func TestParentRelativeSizeSplits(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(400))
	})

	splitFrame := NewSplits(b)
	splitFrame.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Direction = styles.Row
	})
	splitFrame.SetSplits(20, 60, 20)
	//
	firstFrame := NewFrame(splitFrame)
	firstFrame.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Border.Width.Set(units.Dp(4))
		s.CenterAll()
	})
	NewText(firstFrame).SetText("20% Split Frame")

	// The center of the split, created so that we can put child widgets in it
	centerFrame := NewFrame(splitFrame)
	centerFrame.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
		//s.Overflow.Set(styles.OverflowHidden)
	})

	// represents a top "menu" bar that has buttons in it
	centerMenu := NewFrame(centerFrame)
	centerMenu.Styler(func(s *styles.Style) {
		s.Min.Set(units.Pw(100), units.Ph(10))
		s.Max.Set(units.Pw(100), units.Ph(10))
		s.Border.Width.Set(units.Dp(4))
		s.CenterAll()
	})
	NewText(centerMenu).SetText("Menu Bar")

	// the frame that the child widget will use to wrap its content so that from the outside we only have a single frame
	centerContentArea := NewFrame(centerFrame)
	centerContentArea.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Border.Width.Set(units.Dp(4))
		s.Overflow.Set(styles.OverflowScroll)
	})
	//
	// represents content that will be too large for this frame, user will need to scroll this on both
	// axes to interact with it correctly
	internalCenter := NewFrame(centerContentArea)
	internalCenter.Styler(func(s *styles.Style) {
		s.Min.Set(units.Pw(125), units.Ph(125))
		s.CenterAll()
	})
	NewText(internalCenter).SetText("Content in center frame")
	//
	lastFrame := NewFrame(splitFrame)
	lastFrame.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.CenterAll()
		s.Border.Width.Set(units.Dp(4))
	})
	NewText(lastFrame).SetText("20% Split Frame")
	AssertRender(t, b, "layout/parent-relative-splits")
}

func TestCustomLayout(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(100))
	})
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative // (their containing block)
		s.Grow.Set(1, 1)
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.Select.Container
		s.Min.Set(units.Dp(40))
		s.Position = styles.PositionContainer
		s.Inset.Left, s.Inset.Top = units.Dp(5), units.Dp(5)
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.Error.Base
		s.Min.Set(units.Dp(40))
		s.Position = styles.PositionContainer
		s.Inset.Left, s.Inset.Top = units.Dp(50), units.Dp(50)
	})
	AssertRender(t, b, "layout/custom")
}

func TestCustomLayoutButton(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(200), units.Dp(100))
	})
	bt := NewButton(b).SetText("Hello")
	bt.Styler(func(s *styles.Style) {
		s.Min.X.Dp(100)
		s.Position = styles.PositionContainer
		s.Inset.Left, s.Inset.Top = units.Dp(25), units.Dp(25)
	})
	AssertRender(t, b, "layout/custom-button")
}

func TestLayoutMaxGrow(t *testing.T) { // issue #1557
	names := []string{"none", "first", "two", "all"}
	for i, name := range names {
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Min.Set(units.Dp(400), units.Dp(50))
		})
		container := NewFrame(b)
		container.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			s.Border.Width.Set(units.Dp(4))
		})

		firstPane := NewFrame(container)
		firstPane.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			s.Border.Width.Set(units.Dp(2))
			if i >= 1 {
				s.Max.X.Dp(50)
			}
		})

		secondPane := NewFrame(container)
		secondPane.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			s.Border.Width.Set(units.Dp(2))
			if i == 3 {
				s.Max.X.Dp(50)
			}
		})

		thirdPane := NewFrame(container)
		thirdPane.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			s.Border.Width.Set(units.Dp(2))
			if i >= 2 {
				s.Max.X.Dp(50)
			}
		})
		AssertRender(t, b, "layout/maxgrow/"+name)
	}
}

// These tests are for the intrinsic widths of the layout
// ([layout.Container.IntrinsicWidths]), and the issues found with them.

// layoutAtWidth lays out the scene of the body at the given width and
// height in dp, as when its window is resized, and then calls check with
// the size of a dp in dots.
func layoutAtWidth(b *Body, w, h float32, check func(dp float32)) {
	RenderImage(b, func() {
		dp := b.Styles.UnitContext.Dots(units.UnitDp)
		b.AsyncLock()
		b.Scene.LayoutFrame(math32.Vec2(w*dp, h*dp))
		check(dp)
		b.AsyncUnlock()
	})
}

// scrollFrame adds a frame that scrolls and grows, in a column.
func scrollFrame(parent Widget) *Frame {
	fr := NewFrame(parent)
	fr.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowAuto)
		s.Grow.Set(1, 1)
		s.Direction = styles.Column
	})
	return fr
}

// columnFrame adds a column frame that grows, with a Min width in dp
// if it is above 0.
func columnFrame(parent Widget, minw float32) *Frame {
	fr := NewFrame(parent)
	fr.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Direction = styles.Column
		if minw > 0 {
			s.Min.X.Dp(minw)
		}
	})
	return fr
}

// wideRow adds a row that does not wrap, of n fixed frames w dp wide.
func wideRow(parent Widget, n int, w float32) *Frame {
	row := NewFrame(parent)
	row.Styler(func(s *styles.Style) {
		s.Gap.Zero()
		s.Padding.Zero()
	})
	for range n {
		fixedFrame(row, w, 20)
	}
	return row
}

// TestLayoutNestedScrollMin is for nested frames that scroll, in frames
// with a Min width, as tabs in tabs (the demo): when the window is
// narrower than the Min, the frames with the Min still have it, and only
// the frame that scrolls inside them scrolls in width, not also the
// frame that scrolls around them.
func TestLayoutNestedScrollMin(t *testing.T) {
	b := NewBody()
	outer := columnFrame(b, 0)
	holder := columnFrame(outer, 160)
	mid := scrollFrame(holder) // like the Widgets tab
	inner := columnFrame(mid, 0)
	holder2 := columnFrame(inner, 160)
	scroller := scrollFrame(holder2) // like the Inputs tab
	wideRow(scroller, 3, 100)
	layoutAtWidth(b, 120, 400, func(dp float32) {
		assert.GreaterOrEqual(t, holder.Geom.Size.Alloc.Total.X, 160*dp-1, "the frame keeps its Min")
		assert.GreaterOrEqual(t, holder2.Geom.Size.Alloc.Total.X, 160*dp-1, "the inner frame keeps its Min")
		assert.False(t, mid.HasScroll[math32.X], "the frame around does not also scroll in width")
		assert.True(t, scroller.HasScroll[math32.X], "the inner frame scrolls in width")
	})
}

// TestLayoutOverflowScrolls is for a row that does not wrap (as segmented
// buttons) in a frame that scrolls and is narrower than it: the row is
// narrowed as a block, and the frame scrolls to all of its width, instead
// of clipping it.
func TestLayoutOverflowScrolls(t *testing.T) {
	b := NewBody()
	scroller := scrollFrame(b)
	scroller.Styler(func(s *styles.Style) {
		s.Max.X.Dp(200)
	})
	NewText(scroller).SetText(wrapText)
	row := wideRow(scroller, 3, 120)
	layoutAtWidth(b, 400, 600, func(dp float32) {
		assert.True(t, scroller.HasScroll[math32.X], "the frame scrolls in width")
		assert.GreaterOrEqual(t, row.Geom.Size.Actual.Total.X, 360*dp-1, "the row is as wide as its content")
		assert.GreaterOrEqual(t, scroller.Geom.Size.Internal.X, row.Geom.Size.Actual.Total.X-1, "the frame scrolls to all of the row")
	})
}

// TestLayoutPartsNotNarrowed is for widgets with parts (such as tree
// nodes), which keep their width in a frame narrower than them, as their
// parts are laid out within their actual size, even when the text in
// their parts could wrap: the label stays on one line, and the frame
// scrolls to it.
func TestLayoutPartsNotNarrowed(t *testing.T) {
	b := NewBody()
	col := scrollFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Max.X.Dp(100)
	})
	tr := NewTree(col).SetText("A tree node with a long label")
	var label *Text
	RenderImage(b, func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		// the label of the tree node wraps
		label = tr.Parts.ChildByName("text", 1).(*Text)
		label.Styler(func(s *styles.Style) { s.SetTextWrap(true) })
		label.Style()
		tr.NeedsLayout()
	}, func() {
		dp := b.Styles.UnitContext.Dots(units.UnitDp)
		b.AsyncLock()
		b.Scene.LayoutFrame(math32.Vec2(400*dp, 400*dp))
		sz := &tr.Geom.Size
		assert.Equal(t, sz.PrefWidth, sz.MinWidth, "its minimum is its preferred width")
		assert.Greater(t, sz.MinWidth, 100*dp, "which is wider than the frame")
		assert.True(t, label.Styles.Text.WhiteSpace.HasWordWrap())
		assert.Len(t, label.paintText.Lines, 1, "its label is on one line")
		assert.True(t, col.HasScroll[math32.X], "the frame scrolls to it")
		b.AsyncUnlock()
	})
}

// TestLayoutTextWrapHeight is for text that starts out on one line and is
// then wrapped in a narrow width: all of its lines are laid out, not only
// those that fit in the height of one line that it was allocated.
func TestLayoutTextWrapHeight(t *testing.T) {
	b := NewBody()
	col := columnFrame(b, 0)
	col.Styler(func(s *styles.Style) {
		s.Max.X.Dp(150)
	})
	tx := NewText(col).SetText(wrapText)
	layoutAtWidth(b, 400, 2000, func(dp float32) {
		lines := len(tx.paintText.Lines)
		assert.Greater(t, lines, 10, "the text wraps in many lines")
		lht := tx.paintText.LineHeight
		assert.GreaterOrEqual(t, tx.Geom.Size.Actual.Content.Y, float32(lines)*lht-1, "it is as tall as all of its lines")
		assert.Contains(t, string(tx.paintText.Source.Join()), "wrap.", "all of its text is laid out")
		last := tx.paintText.Lines[lines-1]
		assert.Equal(t, len(tx.paintText.Source.Join()), last.SourceRange.End, "the last line ends the text")
	})
}

// TestLayoutShrinkToMin is for text in a row that is narrower than the
// longest word of the text: it shrinks to the width of that word (and
// the row scrolls), instead of staying as wide as it is on one line.
func TestLayoutShrinkToMin(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Max.Set(units.Dp(100))
		s.Overflow.Set(styles.OverflowAuto)
	})
	tx := NewText(row).SetText("Some text with an extraordinarily long word in it, " + wrapText)
	layoutAtWidth(b, 400, 400, func(dp float32) {
		sz := &tx.Geom.Size
		assert.Less(t, sz.MinWidth, sz.PrefWidth)
		assert.InDelta(t, sz.MinWidth, sz.Alloc.Total.X, 1, "it shrinks to its min-content width")
		assert.Greater(t, sz.Actual.Total.Y, 5*tx.paintText.LineHeight, "and wraps in it")
		assert.True(t, row.HasScroll[math32.X], "the row scrolls to the long word")
	})
}

// TestLayoutShrinkMaxBasis is for columns of a row that grow up to the
// same Max (as a CSS width of 100%), with texts of different lengths:
// they shrink to the same width, as for the flex basis of CSS.
func TestLayoutShrinkMaxBasis(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Min.X.Dp(300)
		s.Max.X.Dp(300)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	var cols []*Frame
	for i := range 3 {
		col := columnFrame(row, 0)
		col.Styler(func(s *styles.Style) {
			s.Max.X.Pw(100)
			s.Padding.Zero()
		})
		NewText(col).SetText(strings.Repeat("Words. ", 10*(i+1)))
		cols = append(cols, col)
	}
	layoutAtWidth(b, 400, 600, func(dp float32) {
		w0 := cols[0].Geom.Size.Alloc.Total.X
		for _, col := range cols[1:] {
			assert.InDelta(t, w0, col.Geom.Size.Alloc.Total.X, 2, "the columns have the same width")
			assert.InDelta(t, w0, col.Geom.Size.Actual.Total.X, 2, "and their text wraps in it")
		}
		assert.InDelta(t, 100*dp, w0, 2)
	})
}

// TestLayoutGridGrowShrinkable is for a grid column that grows into the
// extra width of the grid and has content that could shrink (a grid with
// a column that grows up to a Max, with wrapping text, beside a fixed
// column, as for grid template areas in CSS): it gets all of the extra
// width, not only its preferred width.
func TestLayoutGridGrowShrinkable(t *testing.T) {
	b := NewBody()
	grid := NewFrame(b)
	grid.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
		s.Min.X.Dp(600)
		s.Grow.Set(1, 0)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	fixedFrame(grid, 200, 20)
	inner := NewFrame(grid)
	inner.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
		s.Grow.Set(1, 1)
		s.Shrink.X = 1
		s.Gap.Zero()
		s.Padding.Zero()
	})
	title := columnFrame(inner, 0)
	title.Styler(func(s *styles.Style) {
		s.Max.X.Dp(300)
		s.Shrink.X = 1
		s.Padding.Zero()
	})
	NewText(title).SetText("Title")
	fixedFrame(inner, 100, 20)
	body := columnFrame(inner, 0)
	body.Styler(func(s *styles.Style) {
		s.Max.X.Dp(300)
		s.Shrink.X = 1
		s.Padding.Zero()
	})
	NewText(body).SetText("The body text of the page, which is long enough to wrap in the width of its column of the grid.")
	layoutAtWidth(b, 800, 400, func(dp float32) {
		gw := grid.Geom.Size.Actual.Content.X
		assert.InDelta(t, gw-200*dp, inner.Geom.Size.Alloc.Total.X, 2, "the growing column has all of the extra width")
	})
}

// TestLayoutGridColumnsAligned is for a grid with two kinds of cells
// that have the same Min and Max: one kind has a border, which makes it
// wider, and the other has a child (a button or an empty frame), which
// clamps its allocation to its Max. The cells of each column must still
// be at the same position in every row, instead of the narrower cells
// shifting the rest of their row (#1510).
func TestLayoutGridColumnsAligned(t *testing.T) {
	for _, child := range []string{"button", "frame"} {
		t.Run(child, func(t *testing.T) {
			const nx, ny = 4, 4
			b := NewBody()
			grid := NewFrame(b)
			grid.Styler(func(s *styles.Style) {
				s.Display = styles.Grid
				s.Columns = nx
			})
			var cells []*Frame
			for y := range ny {
				for x := range nx {
					w := float32(100)
					if x%2 == 1 {
						w = 75
					}
					fr := fixedFrame(grid, w, 75)
					cells = append(cells, fr)
					if y%2 == 0 || x%2 == 1 {
						fr.Styler(func(s *styles.Style) {
							s.Border.Width.Set(units.Dp(2))
						})
						continue
					}
					if child == "button" {
						NewButton(fr).SetText("F")
					} else {
						NewFrame(fr)
					}
				}
			}
			layoutAtWidth(b, 800, 800, func(dp float32) {
				for x := range nx {
					x0 := cells[x].Geom.Pos.Total.X
					for y := 1; y < ny; y++ {
						assert.Equal(t, x0, cells[y*nx+x].Geom.Pos.Total.X, "column %d, row %d", x, y)
					}
				}
			})
		})
	}
}

// TestLayoutContentSizingMeasure is for a window sized to its content
// with a long text: it is limited to a readable measure, within which the
// text wraps, instead of being as wide as the text on one line.
func TestLayoutContentSizingMeasure(t *testing.T) {
	skipOnWeb(t, "the window is the size of the page, not of its content")
	b := NewBody()
	tx := NewText(b).SetText(wrapText)
	RenderImage(b, Locked(b, func() {
		measure := units.Ch(contentSizingMeasure)
		measure.ToDots(&tx.Styles.UnitContext)
		w := b.Scene.Geom.Size.Actual.Total.X
		assert.LessOrEqual(t, w, measure.Dots+b.Styles.BoxSpace().Size().X+b.Scene.Styles.BoxSpace().Size().X+2, "the window is within the measure")
		assert.Greater(t, len(tx.paintText.Lines), 2, "the text wraps in it")
	}))
}

// TestLayoutTextScrollbar is for text in a frame that only gets a vertical
// scrollbar once its text is wrapped (and so taller), which makes it
// narrower: the text is wrapped again in that width, so that it is not
// hidden under the scrollbar. (When the scrollbar appears after the
// second iteration of SizeDown, as for nested frames in the w3c snapshot
// of htmlcore, the text is wrapped again because its width changed.)
func TestLayoutTextScrollbar(t *testing.T) {
	b := NewBody()
	scroller := scrollFrame(b)
	scroller.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(120))
		s.Max.Set(units.Dp(300), units.Dp(120))
	})
	var txs []*Text
	for range 3 {
		txs = append(txs, NewText(scroller).SetText(wrapText[:len(wrapText)/3]))
	}
	layoutAtWidth(b, 400, 400, func(dp float32) {
		assert.True(t, scroller.HasScroll[math32.Y], "the frame scrolls vertically")
		visible := scroller.Geom.Size.Alloc.Content.X
		for _, tx := range txs {
			assert.LessOrEqual(t, tx.Geom.Size.Actual.Total.X, visible+1, "the text is not wider than the frame within its scrollbar")
		}
	})
}

// TestLayoutOverflowBeyondMax is for content that overflows a frame with a
// Max narrower than it, in a frame that scrolls (as a row of cards in a
// page with a max-width in CSS): the overflow is still visible, and the
// frame that scrolls scrolls over all of it, not only to the Max.
func TestLayoutOverflowBeyondMax(t *testing.T) {
	b := NewBody()
	scroller := scrollFrame(b)
	scroller.Styler(func(s *styles.Style) {
		s.Max.X.Dp(300)
	})
	page := columnFrame(scroller, 0)
	page.Styler(func(s *styles.Style) {
		s.Max.X.Dp(200)
		s.Padding.Zero()
	})
	row := wideRow(page, 3, 150)
	layoutAtWidth(b, 800, 400, func(dp float32) {
		assert.LessOrEqual(t, page.Geom.Size.Actual.Total.X, 200*dp+1, "the page is within its Max")
		assert.GreaterOrEqual(t, row.Geom.Size.Actual.Total.X, 450*dp-1, "the row overflows it")
		assert.True(t, scroller.HasScroll[math32.X], "the frame scrolls in width")
		maxSize, _, _ := scroller.ScrollValues(math32.X)
		assert.GreaterOrEqual(t, maxSize, 450*dp-1, "over all of the row")
	})
}

// TestLayoutGrowWithinRow is for a row with a column that grows up to a
// Max and has text that can shrink, beside a column that grows and cannot
// shrink (as the header of a page with a heading and a button): when they
// fit, they grow into the width that is left, and do not overflow the row.
func TestLayoutGrowWithinRow(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Min.X.Dp(400)
		s.Max.X.Dp(400)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	heading := columnFrame(row, 0)
	heading.Styler(func(s *styles.Style) {
		s.Max.X.Dp(300)
		s.Padding.Zero()
	})
	NewText(heading).SetText(wrapText)
	side := columnFrame(row, 0)
	side.Styler(func(s *styles.Style) {
		s.Max.X.Pw(30)
		s.Padding.Zero()
	})
	fixedFrame(side, 80, 20)
	layoutAtWidth(b, 800, 600, func(dp float32) {
		w := heading.Geom.Size.Alloc.Total.X + side.Geom.Size.Alloc.Total.X
		assert.LessOrEqual(t, w, 400*dp+1, "the columns fit in the row")
		assert.GreaterOrEqual(t, w, 400*dp-2, "and fill it")
		assert.LessOrEqual(t, row.Geom.Size.Internal.X, 400*dp+1, "the row does not overflow")
	})
}

// TestLayoutGrowWithinRowAtMax is TestLayoutGrowWithinRow with a heading
// that is at its Max, whose share of the extra width is given to the side
// column: the share that it does not use is not rounded up first, which
// made the row overflow by a pixel (as with the text of the web, whose
// widths are fractional).
func TestLayoutGrowWithinRowAtMax(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Min.X.Dp(400)
		s.Max.X.Dp(400)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	heading := columnFrame(row, 0)
	heading.Styler(func(s *styles.Style) {
		s.Max.X.Dp(300)
		s.Padding.Zero()
	})
	NewText(heading).SetText(strings.Repeat("x", 80))
	side := columnFrame(row, 0)
	side.Styler(func(s *styles.Style) {
		s.Max.X.Pw(30)
		s.Padding.Zero()
	})
	fixedFrame(side, 80, 20)
	layoutAtWidth(b, 800, 600, func(dp float32) {

		w := heading.Geom.Size.Alloc.Total.X + side.Geom.Size.Alloc.Total.X
		assert.LessOrEqual(t, w, 400*dp+1, "the columns fit in the row")
		assert.GreaterOrEqual(t, w, 400*dp-2, "and fill it")
		assert.LessOrEqual(t, row.Geom.Size.Internal.X, 400*dp+1, "the row does not overflow")
	})
}

// TestLayoutWrapInRow is for a wrapped row (that does not shrink) beside
// text in a row: the wrapped row has its preferred width (its items on
// one line) and its min-content width (its widest item), so that both it
// and the text get their share of the row, and its items wrap within it.
func TestLayoutWrapInRow(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Min.X.Dp(300)
		s.Max.X.Dp(300)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	tx := NewText(row).SetText(wrapText)
	wrap := NewFrame(row)
	wrap.Styler(func(s *styles.Style) {
		s.Wrap = true
		s.Gap.Zero()
		s.Padding.Zero()
	})
	for range 5 {
		fixedFrame(wrap, 50, 20)
	}
	layoutAtWidth(b, 800, 600, func(dp float32) {
		wa := wrap.Geom.Size.Alloc.Total.X
		ta := tx.Geom.Size.Alloc.Total.X
		assert.LessOrEqual(t, wa+ta, 300*dp+1, "they fit in the row")
		assert.GreaterOrEqual(t, wa, 50*dp-1, "the wrapped row has at least its widest item")
		assert.Greater(t, ta, 50*dp, "the text has some of the row")
		assert.LessOrEqual(t, wrap.Geom.Size.Actual.Total.X, wa+1, "the items wrap within the wrapped row")
	})
}

// TestLayoutOverflowWithinRoom is for a frame whose content overflows
// it visibly beyond its Max, at the start of a row that fills the width
// of a frame that scrolls (as the icons of a footer on Wikipedia): the
// overflow is within the room after the frame in the row, so the frame
// that scrolls does not scroll in width for it.
func TestLayoutOverflowWithinRoom(t *testing.T) {
	b := NewBody()
	scroller := scrollFrame(b)
	scroller.Styler(func(s *styles.Style) {
		s.Max.X.Dp(240)
	})
	page := columnFrame(scroller, 0)
	page.Styler(func(s *styles.Style) {
		s.Padding.Zero()
	})
	row := NewFrame(page)
	row.Styler(func(s *styles.Style) {
		s.Gap.Zero()
		s.Padding.Zero()
	})
	box := NewFrame(row)
	box.Styler(func(s *styles.Style) {
		s.Max.X.Dp(80)
		s.Padding.Zero()
	})
	wideRow(box, 1, 120) // overflows the box by 40
	fixedFrame(row, 160, 20)
	// the sizes are whole dots (at 1.0125 dots per dp), so that they fit
	layoutAtWidth(b, 800, 400, func(dp float32) {
		assert.LessOrEqual(t, box.Geom.Size.Actual.Total.X, 80*dp+1, "the box is within its Max")
		assert.False(t, scroller.HasScroll[math32.X], "the overflow of the box is within the row")
	})
}

// TestLayoutWrapEmptyItem is for a wrapped row with a gap, of a frame of
// text that is wider than the row on one line and an empty frame after it
// (as the table of contents of MDN and the empty element of its ads): as
// in CSS, the text frame takes the width of the row, and the empty frame
// is on the next line, so that the line does not overflow the row by the
// gap.
func TestLayoutWrapEmptyItem(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Wrap = true
		s.Min.X.Dp(200)
		s.Max.X.Dp(200)
		s.Gap.Set(units.Dp(8))
		s.Padding.Zero()
	})
	textFrame := NewFrame(row)
	textFrame.Styler(func(s *styles.Style) {
		s.Padding.Zero()
	})
	NewText(textFrame).SetText(wrapText)
	empty := NewFrame(row)
	empty.Styler(func(s *styles.Style) {
		s.Padding.Zero()
	})
	layoutAtWidth(b, 800, 400, func(dp float32) {
		assert.LessOrEqual(t, row.Geom.Size.Actual.Total.X, 200*dp+1, "the line fits the row")
		assert.Equal(t, 1, empty.Geom.Cell.Y, "the empty frame is on the next line")
	})
}

// TestLayoutWrapRoundingFits is for a wrapped row of items whose exact
// widths fit it together, in a frame that scrolls: their widths are each
// rounded up to whole dots, which keeps them on one line (see
// TestShrinkWrapRow), and the row is still as wide as the frame, which
// does not scroll in width for those dots (as the navigation of the Rust
// site).
func TestLayoutWrapRoundingFits(t *testing.T) {
	b := NewBody()
	scroller := scrollFrame(b)
	scroller.Styler(func(s *styles.Style) {
		s.Max.X.Dp(100)
		s.Padding.Zero()
	})
	row := NewFrame(scroller)
	row.Styler(func(s *styles.Style) {
		s.Wrap = true
		s.Grow.Set(1, 0)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	var items []*Frame
	for range 4 { // 25.4 dots each, 26 rounded up, in 102 dots
		items = append(items, fixedFrame(row, 25.09, 20))
	}
	layoutAtWidth(b, 800, 400, func(dp float32) {
		for _, it := range items {
			assert.Equal(t, 0, it.Geom.Cell.Y, "the items are on one line")
		}
		assert.False(t, scroller.HasScroll[math32.X], "the frame does not scroll for the rounding")
	})
}

// TestTextWrapRounding is for a text that wraps, in a frame that is
// narrower than its preferred width (rounded up to whole dots) by less than
// a dot (as the menu items of pkg.go.dev, a text and an icon in a link
// whose width rounds down): it stays on one line.
func TestTextWrapRounding(t *testing.T) {
	var w float32
	b := NewBody()
	tx := NewText(b).SetText("Why Go")
	layoutAtWidth(b, 800, 400, func(dp float32) {
		w = tx.paintText.Bounds.Size().X // exactly, not rounded up
	})
	require.Greater(t, w, float32(0))
	b = NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Max.X.Dot(math32.Ceil(w) - 1) // less than w, by less than 1
		s.Padding.Zero()
	})
	tx = NewText(fr).SetText("Why Go")
	var h float32
	b2 := NewBody()
	one := NewText(b2).SetText("Why Go")
	layoutAtWidth(b2, 800, 400, func(dp float32) { h = one.Geom.Size.Actual.Content.Y })
	layoutAtWidth(b, 800, 400, func(dp float32) {
		assert.Equal(t, h, tx.Geom.Size.Actual.Content.Y, "one line")
	})
}

// TestLayoutFloatOfFloats is for a float that only has floats in it (as
// the icons in the footer of Wikipedia: a list that floats right, of
// items that float left): as in CSS, the float is as wide as its floats
// side by side, which are in it, within the column, instead of having no
// width and its floats overflowing the column on top of each other.
func TestLayoutFloatOfFloats(t *testing.T) {
	b := NewBody()
	page := columnFrame(b, 0)
	page.Styler(func(s *styles.Style) {
		s.Max.X.Dp(400)
		s.Padding.Zero()
	})
	fixedFrame(page, 100, 20)
	list := NewFrame(page)
	list.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Float = styles.FloatRight
		s.Padding.Zero()
	})
	var items []*Frame
	for range 2 {
		it := fixedFrame(list, 50, 20)
		it.Styler(func(s *styles.Style) { s.Float = styles.FloatLeft })
		items = append(items, it)
	}
	layoutAtWidth(b, 800, 400, func(dp float32) {
		right := page.Geom.Pos.Content.X + page.Geom.Size.Actual.Content.X
		assert.InDelta(t, 100*dp, list.Geom.Size.Actual.Total.X, 2, "the list is as wide as its floats")
		assert.Less(t, items[0].Geom.Pos.Total.X+1, items[1].Geom.Pos.Total.X, "the floats are side by side")
		for _, it := range items {
			assert.LessOrEqual(t, it.Geom.Pos.Total.X+it.Geom.Size.Actual.Total.X, right+1, "within the column")
		}
	})
}

// TestLayoutFloatsBesideInline tests right floats after inline content that
// is on one line (as the theme and search box of the header of the Python
// docs, after its links), which are on that line, beside it, when they fit,
// as in CSS; after a block (which takes its line in CSS), a float is below.
func TestLayoutFloatsBesideInline(t *testing.T) {
	b := NewBody()
	page := columnFrame(b, 0)
	page.Styler(func(s *styles.Style) {
		s.Max.X.Dp(600)
		s.Padding.Zero()
	})
	tx := NewText(page).SetText("Python » Tutorial")
	var floats []*Frame
	for range 2 {
		f := fixedFrame(page, 80, 20)
		f.Styler(func(s *styles.Style) { s.Float = styles.FloatRight })
		floats = append(floats, f)
	}
	block := fixedFrame(page, 100, 20)
	after := fixedFrame(page, 80, 20)
	after.Styler(func(s *styles.Style) { s.Float = styles.FloatRight })
	layoutAtWidth(b, 800, 400, func(dp float32) {
		for _, f := range floats {
			assert.Equal(t, tx.Geom.TotalBBox.Min.Y, f.Geom.TotalBBox.Min.Y, "the float is on the line of the text")
		}
		assert.GreaterOrEqual(t, after.Geom.TotalBBox.Min.Y, block.Geom.TotalBBox.Max.Y-1, "a float after a block is below it")
	})
}

// TestLayoutFloatsRounding tests floats whose widths fit a row exactly but
// are each rounded up to whole dots (as the nine slides of the photos of
// the postings of craigslist.org, of 442px in a row of nine times that):
// they are all on one row, without the last one wrapping below.
func TestLayoutFloatsRounding(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dot(9 * 100.4)
		s.Max.X.Dot(9 * 100.4)
		s.Padding.Zero()
	})
	var slides []*Frame
	for range 9 {
		f := NewFrame(row)
		f.Styler(func(s *styles.Style) {
			s.Float = styles.FloatLeft
			s.Min.Set(units.Dot(100.4), units.Dot(20))
			s.Max.Set(units.Dot(100.4), units.Dot(20))
			s.Padding.Zero()
		})
		slides = append(slides, f)
	}
	layoutAtWidth(b, 1200, 400, func(dp float32) {
		for _, f := range slides {
			assert.Equal(t, slides[0].Geom.TotalBBox.Min.Y, f.Geom.TotalBBox.Min.Y, "on one row")
		}
	})
}

// TestBaselineFields tests the baselines of a text field and a chooser in
// a row aligned on baselines beside a text (as the search field and the
// theme select of the header of the Python docs, beside their labels):
// their texts are on the baseline of the text.
func TestBaselineFields(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Align.Items = styles.Baseline
	})
	tx := NewText(row).SetText("Theme")
	ch := NewChooser(row).SetStrings("Auto", "Light")
	tf := NewTextField(row).SetText("Quick search")
	layoutAtWidth(b, 800, 400, func(dp float32) {
		base := func(wb *WidgetBase) float32 {
			bl, ok := wb.firstBaseline()
			require.True(t, ok)
			return wb.Geom.Pos.Total.Y + bl
		}
		want := base(tx.AsWidget())
		assert.InDelta(t, want, base(ch.AsWidget()), 2, "the chooser")
		assert.InDelta(t, want, base(tf.AsWidget()), 2, "the text field")
	})
}

// TestLayoutGridSpanPercentMax tests that a percentage Max width of a
// child of a grid is of its grid area, the columns that it spans with the
// gaps between them, as in CSS: a child of 12 columns with a Max of 100%
// (as the block of the sections of nytimes.com/wirecutter, of max-width:
// 100%) is as wide as the grid, not narrower by its 11 gaps.
func TestLayoutGridSpanPercentMax(t *testing.T) {
	b := NewBody()
	g := NewFrame(b)
	g.FrColumns = true
	g.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 12
		s.Gap.Set(units.Dp(20), units.Dp(0))
		s.Min.X.Dp(1024)
		s.Max.X.Dp(1024)
		s.Padding.Zero()
	})
	var wide *Frame
	for i, span := range []int{12, 8} {
		f := NewFrame(g)
		NewText(f).SetText("text")
		f.Styler(func(s *styles.Style) {
			s.ColSpan = span
			s.Grow.Set(1, 1)
			if i == 0 {
				s.Max.X = units.Pw(100)
			}
		})
		if i == 0 {
			wide = f
		}
	}
	RenderImage(b, Locked(b, func() {
		assert.InDelta(t, g.Geom.Size.Actual.Content.X, wide.Geom.Size.Actual.Total.X, 1, "as wide as the grid")
	}))
}

// TestLayoutPercentPaddingFirst tests that a percentage padding is of the
// width of the parent in the first layout of a widget, not of the width
// that its unit context had when it was styled (as the boxes of the
// aspect ratios of the images of edition.cnn.com, of padding-bottom:
// 56.25%, which its scripts make).
func TestLayoutPercentPaddingFirst(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) { s.Direction = styles.Column; s.Min.X.Dp(200); s.Max.X.Dp(200) })
	NewText(fr).SetText("before")
	RenderImage(b, func() {
		// a box added after the page is laid out (as by a script), in
		// one layout
		b.AsyncLock()
		defer b.AsyncUnlock()
		// (in a new parent, which has no size yet when it is styled)
		wrap := NewFrame(fr)
		wrap.Styler(func(s *styles.Style) { s.Grow.X = 1 })
		box := NewFrame(wrap)
		box.Styler(func(s *styles.Style) { s.Grow.X = 1; s.Padding.Bottom = units.Pw(50) })
		wrap.Update()
		b.Scene.LayoutScene()
		dp := b.Styles.UnitContext.Dots(units.UnitDp)
		assert.InDelta(t, 100*dp, box.Geom.Size.Actual.Total.Y, 3)
	})
}

// TestFloatOnlyItemWidth tests that a box in a row whose only content is a
// float is as wide as the float (as the buttons of the bar of google.com,
// floats in boxes in a row, which were as wide as their padding).
func TestFloatOnlyItemWidth(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Min.X.Dp(400)
		s.Justify.Content = styles.End
	})
	d := NewFrame(row)
	d.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Padding.Set(units.Dp(4))
		s.Shrink.X = 1
	})
	NewFrame(d).Styler(func(s *styles.Style) {
		s.Float = styles.FloatRight
		s.Min.Set(units.Dp(40), units.Dp(40))
	})
	layoutAtWidth(b, 600, 400, func(dp float32) {
		assert.InDelta(t, 48*dp, d.Geom.Size.Actual.Total.X, 1, "the float and the padding")
	})
}

// TestLayoutGridSpanGrowFlexible tests that a growing cell that spans the
// columns of a grid widens and grows only its growing columns, not the
// others: of the columns auto auto minmax(0, 1fr) auto auto of the page
// headers of github.com, with a description under them all, the empty
// auto columns were as wide as the title in the flexible one.
func TestLayoutGridSpanGrowFlexible(t *testing.T) {
	b := NewBody()
	g := NewFrame(b)
	g.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 3
		s.Gap.Zero()
		s.Min.X.Dp(600)
		s.Padding.Zero()
	})
	empty := func() *Frame {
		f := NewFrame(g)
		f.Styler(func(s *styles.Style) { s.Grow.Set(0, 0); s.Padding.Zero() })
		return f
	}
	first := empty()
	title := NewFrame(g)
	title.Styler(func(s *styles.Style) { s.Grow.Set(1, 0) })
	NewText(title).SetText("title")
	empty()
	desc := NewFrame(g)
	desc.Styler(func(s *styles.Style) { s.ColSpan = 3; s.Grow.Set(1, 0) })
	NewText(desc).SetText("a description that is wider than the title of this grid")
	RenderImage(b, Locked(b, func() {
		assert.Equal(t, float32(0), first.Geom.Size.Actual.Total.X, "the empty column")
		assert.InDelta(t, g.Geom.Size.Actual.Content.X, title.Geom.Size.Actual.Total.X, 1, "the title is as wide as the grid")
	}))
}

// layoutGeom lays out the body and calls fun with the layout done,
// holding the lock of its window, as it is still being rendered.
func layoutGeom(b *Body, fun func()) {
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		fun()
	})
}

// fixedFrame returns a new frame of the given size in dp.
func fixedFrame(parent Widget, w, h float32) *Frame {
	fr := NewFrame(parent)
	fr.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(w), units.Dp(h))
		s.Max.Set(units.Dp(w), units.Dp(h))
		s.Background = nil
	})
	return fr
}

func TestLayoutJustifySpaceBetween(t *testing.T) {
	for _, jc := range []styles.Aligns{styles.SpaceBetween, styles.SpaceAround, styles.SpaceEvenly} {
		b := NewBody()
		row := NewFrame(b)
		row.Styler(func(s *styles.Style) {
			s.Min.X.Dp(400)
			s.Gap.Zero()
			s.Justify.Content = jc
		})
		kids := []*Frame{fixedFrame(row, 50, 20), fixedFrame(row, 50, 20), fixedFrame(row, 50, 20)}
		layoutGeom(b, func() {
			x0 := row.Geom.Pos.Content.X
			w := row.Geom.Size.Actual.Content.X
			extra := w - 3*kids[0].Geom.Size.Actual.Total.X
			var want []float32
			switch jc {
			case styles.SpaceBetween:
				want = []float32{0, extra / 2, extra}
			case styles.SpaceAround:
				sp := extra / 3
				want = []float32{sp / 2, 1.5 * sp, 2.5 * sp}
			case styles.SpaceEvenly:
				sp := extra / 4
				want = []float32{sp, 2 * sp, 3 * sp}
			}
			for i, k := range kids {
				got := k.Geom.Pos.Total.X - x0 - float32(i)*k.Geom.Size.Actual.Total.X
				assert.InDelta(t, want[i], got, 1.5, "%v child %d", jc, i)
			}
		})
	}
}

func TestLayoutGridColSpan(t *testing.T) {
	b := NewBody()
	grid := NewFrame(b)
	grid.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 3
		s.Gap.Set(units.Dp(4))
	})
	var kids []*Frame
	for range 3 {
		kids = append(kids, fixedFrame(grid, 60, 20))
	}
	span := fixedFrame(grid, 0, 20) // spans the first two columns
	span.Styler(func(s *styles.Style) {
		s.ColSpan = 2
		s.Max.X.Zero()
		s.Grow.X = 1
	})
	last := fixedFrame(grid, 60, 20)
	// a wide spanning cell in the last row widens its columns
	wide := fixedFrame(grid, 300, 20)
	wide.Styler(func(s *styles.Style) { s.ColSpan = 3 })
	layoutGeom(b, func() {
		assert.Equal(t, image.Point{0, 1}, span.Geom.Cell)
		assert.Equal(t, image.Point{2, 1}, last.Geom.Cell)
		assert.Equal(t, image.Point{0, 2}, wide.Geom.Cell)
		assert.Equal(t, image.Point{3, 3}, grid.layout.Shape)
		// the cell after the span is in the column of the third cell of the first row
		assert.InDelta(t, kids[2].Geom.Pos.Total.X, last.Geom.Pos.Total.X, 1)
		// the span covers the first two columns and the gap between them
		assert.InDelta(t, kids[1].Geom.Pos.Total.X+kids[1].Geom.Size.Alloc.Total.X-kids[0].Geom.Pos.Total.X,
			span.Geom.Size.Alloc.Total.X, 1.5)
		total := kids[2].Geom.Pos.Total.X + kids[2].Geom.Size.Alloc.Total.X - kids[0].Geom.Pos.Total.X
		assert.GreaterOrEqual(t, total+1, wide.Geom.Size.Actual.Total.X)
	})
}

func TestLayoutGrowMaxAlign(t *testing.T) {
	b := NewBody()
	col := NewFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dp(400)
		s.Grow.Set(0, 0)
	})
	fr := NewFrame(col)
	fr.Styler(func(s *styles.Style) {
		s.Min.Y.Dp(20)
		s.Max.X.Dp(200)
		s.Grow.Set(1, 0)
		s.Align.Self = styles.Center
	})
	layoutGeom(b, func() {
		// it grows to its max, and is centered in the space it would have had
		w := fr.Geom.Size.Actual.Total.X
		assert.InDelta(t, fr.Styles.Max.X.Dots, w, 1)
		off := fr.Geom.Pos.Total.X - col.Geom.Pos.Content.X
		assert.InDelta(t, (col.Geom.Size.Actual.Content.X-w)/2, off, 1.5)
	})
}

func TestLayoutImagePercentWidth(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.X.Dp(400) })
	im := NewImage(b)
	im.SetImage(image.NewRGBA(image.Rect(0, 0, 200, 100)))
	im.Styler(func(s *styles.Style) {
		s.Min.X.Pw(50)
	})
	layoutGeom(b, func() {
		sz := im.Geom.Size.Actual.Content
		assert.Greater(t, sz.X, float32(0))
		assert.InDelta(t, sz.X/2, sz.Y, 1, "aspect ratio of %v", sz)
		_ = math32.Vector2{}
	})
}

// TestLayoutAlignBaseline tests a row aligned on baselines: texts of
// different sizes have the same baseline, as a group at the end of the
// line, and a frame without text is at the end of the line.
func TestLayoutAlignBaseline(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Align.Items = styles.Baseline
		s.Padding.Zero()
		s.Gap.Zero()
	})
	big := NewText(row).SetText("Big")
	big.Styler(func(s *styles.Style) { s.Font.Size = units.Dp(40) })
	small := NewText(row).SetText("small")
	small.Styler(func(s *styles.Style) { s.Font.Size = units.Dp(12) })
	box := fixedFrame(row, 10, 10)
	tall := fixedFrame(row, 10, 80) // the line is taller than the texts
	layoutGeom(b, func() {
		bigBase, ok := big.firstBaseline()
		assert.True(t, ok)
		smallBase, ok := small.firstBaseline()
		assert.True(t, ok)
		_, ok = box.firstBaseline()
		assert.False(t, ok, "no text")
		assert.InDelta(t, big.Geom.Pos.Total.Y+bigBase, small.Geom.Pos.Total.Y+smallBase, 1, "the same baseline")
		lineEnd := tall.Geom.Pos.Total.Y + tall.Geom.Size.Actual.Total.Y
		assert.InDelta(t, lineEnd, big.Geom.Pos.Total.Y+big.Geom.Size.Actual.Total.Y, 1, "the texts are at the end of the line")
		assert.InDelta(t, lineEnd, box.Geom.Pos.Total.Y+box.Geom.Size.Actual.Total.Y, 1, "a frame without text is at the end")
	})
}

// TestLayoutRowHeightColWidth tests the heights of the rows and widths of
// the columns of a grid, of rows that wrap, and of columns that wrap.
func TestLayoutRowHeightColWidth(t *testing.T) {
	b := NewBody()
	grid := NewFrame(b)
	grid.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
		s.Gap.Zero()
	})
	for _, h := range []float32{10, 20, 30, 40} { // rows of 20 and 40
		fixedFrame(grid, h, h)
	}
	rows := NewFrame(b)
	rows.Styler(func(s *styles.Style) {
		s.Wrap = true
		s.Min.X.Dp(110) // (room for 2, not 3, with rounding)
		s.Max.X.Dp(110)
		s.Gap.Zero()
	})
	for _, h := range []float32{10, 30, 50, 20} { // 50 wide: 2 per row
		fixedFrame(rows, 50, h)
	}
	cols := NewFrame(b)
	cols.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Wrap = true
		s.Min.Y.Dp(110)
		s.Max.Y.Dp(110)
		s.Gap.Zero()
	})
	for _, w := range []float32{10, 30, 50, 20} { // 50 high: 2 per column
		fixedFrame(cols, w, 50)
	}
	layoutAtWidth(b, 800, 600, func(dp float32) {
		near := func(want, got float32, err error, msg string) {
			t.Helper()
			require.NoError(t, err, msg)
			assert.InDelta(t, want*dp, got, 1, msg)
		}
		gl := &grid.layout
		h, err := gl.RowHeight(0, 0)
		near(20, h, err, "grid row 0")
		h, err = gl.RowHeight(1, 0)
		near(40, h, err, "grid row 1")
		w, err := gl.ColWidth(0, 1)
		near(40, w, err, "grid column 1")
		_, err = gl.RowHeight(2, 0)
		assert.Error(t, err)
		_, err = gl.ColWidth(0, 2)
		assert.Error(t, err)

		rl := &rows.layout
		require.Len(t, rl.Wraps, 2, "two rows")
		h, err = rl.RowHeight(0, 0)
		near(30, h, err, "wrapped row 0")
		h, err = rl.RowHeight(1, 1)
		near(50, h, err, "wrapped row 1")
		w, err = rl.ColWidth(1, 0)
		near(50, w, err, "a column of wrapped row 1")
		_, err = rl.RowHeight(2, 0)
		assert.Error(t, err)
		_, err = rl.RowHeight(0, 2)
		assert.Error(t, err)
		_, err = rl.ColWidth(2, 0)
		assert.Error(t, err)
		_, err = rl.ColWidth(0, 2)
		assert.Error(t, err)

		cl := &cols.layout
		require.Len(t, cl.Wraps, 2, "two columns")
		w, err = cl.ColWidth(0, 0)
		near(30, w, err, "wrapped column 0")
		w, err = cl.ColWidth(0, 1)
		near(50, w, err, "wrapped column 1")
		h, err = cl.RowHeight(1, 1)
		near(50, h, err, "a row of wrapped column 1")
		_, err = cl.RowHeight(0, 2)
		assert.Error(t, err)
		_, err = cl.RowHeight(2, 0)
		assert.Error(t, err)
		_, err = cl.ColWidth(0, 2)
		assert.Error(t, err)
		_, err = cl.ColWidth(2, 0)
		assert.Error(t, err)

		assert.NotEmpty(t, gl.String())
		assert.NotEmpty(t, rl.String())
	})
}

// TestLayoutFlexBasis tests that the children of a flex row with a flex
// basis start from it as their preferred width, limited by their max.
func TestLayoutFlexBasis(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Display = styles.Flex
		s.Direction = styles.Row
		s.Gap.Zero()
	})
	item := func(maxX float32) *Frame {
		fr := NewFrame(row)
		fr.Styler(func(s *styles.Style) {
			s.Min.Set(units.Dp(10), units.Dp(10))
			s.Basis.X.Dp(100)
			if maxX > 0 {
				s.Max.X.Dp(maxX)
			}
		})
		return fr
	}
	a, c := item(0), item(60)
	layoutAtWidth(b, 800, 600, func(dp float32) {
		assert.InDelta(t, 100*dp, a.Geom.Size.Preferred.X, 2, "the flex basis")
		assert.InDelta(t, 60*dp, c.Geom.Size.Preferred.X, 2, "limited by the max")
	})
}

// TestLayoutGridBasis tests that a column of a grid with a cell of a basis
// starts from it, and that the columns without one are narrowed first when
// the grid is too narrow, down to their content, before it is narrowed from
// its basis, down to its content, as the columns of a table of widths in CSS.
func TestLayoutGridBasis(t *testing.T) {
	for _, tc := range []struct {
		width    float32
		atBasis  bool
		describe string
	}{
		{500, true, "the other column is narrowed first"},
		{150, false, "narrowed from its basis when the other is at its minimum"},
	} {
		b := NewBody()
		b.Styler(func(s *styles.Style) { s.Padding.Zero() })
		grid := NewFrame(b)
		grid.Styler(func(s *styles.Style) {
			s.Display = styles.Grid
			s.Columns = 2
			s.Gap.Zero()
		})
		cell := func() *Frame {
			fr := NewFrame(grid)
			fr.Styler(func(s *styles.Style) { s.Padding.Zero() })
			return fr
		}
		a := cell()
		a.Styler(func(s *styles.Style) { s.Basis.X.Dp(300) })
		NewText(a).SetText("A")
		NewText(cell()).SetText(strings.Repeat("Some text that wraps in its column. ", 20))
		layoutAtWidth(b, tc.width, 600, func(dp float32) {
			w := a.Geom.Size.Actual.Total.X / dp
			if tc.atBasis {
				assert.InDelta(t, 300, w, 2, tc.describe)
			} else {
				assert.Less(t, w, float32(150), tc.describe)
				assert.Greater(t, w, float32(5), "not below its content")
			}
		})
	}
}

// TestLayoutRowBaseline tests that a row aligned on baselines within
// another one has the baseline of its first line, so that its text lines
// up with the text beside it.
func TestLayoutRowBaseline(t *testing.T) {
	b := NewBody()
	outer := NewFrame(b)
	outer.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Align.Items = styles.Baseline
	})
	tx := NewText(outer).SetText("Outer")
	inner := NewFrame(outer)
	inner.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Align.Items = styles.Baseline
	})
	fixedFrame(inner, 10, 60) // a tall item without text
	itx := NewText(inner).SetText("Inner")
	layoutAtWidth(b, 800, 600, func(dp float32) {
		base := func(wb *WidgetBase) float32 {
			bl, ok := wb.firstBaseline()
			require.True(t, ok)
			return wb.Geom.Pos.Total.Y + bl
		}
		ib, ok := inner.rowBaseline()
		require.True(t, ok)
		assert.Greater(t, ib, float32(0))
		assert.InDelta(t, base(tx.AsWidget()), base(itx.AsWidget()), 2, "the texts line up")
		_, ok = b.rowBaseline()
		assert.False(t, ok, "a column")
	})
}

// TestLayoutStacked tests that the children of a stacked frame all get its
// size, or only the top one with LayoutStackTopOnly, and the source and
// destination boxes of direct rendering.
func TestLayoutStacked(t *testing.T) {
	for _, topOnly := range []bool{false, true} {
		b := NewBody()
		st := NewFrame(b)
		st.Styler(func(s *styles.Style) {
			s.Display = styles.Stacked
			s.Min.Set(units.Dp(80), units.Dp(60))
		})
		st.LayoutStackTopOnly = topOnly
		a := fixedFrame(st, 10, 10)
		c := fixedFrame(st, 20, 20)
		st.StackTop = 1
		layoutAtWidth(b, 800, 600, func(dp float32) {
			csz := st.Geom.Size.Actual.Content
			assert.Equal(t, csz, c.Geom.Size.Alloc.Total, "the top gets the size")
			if !topOnly {
				assert.Equal(t, csz, a.Geom.Size.Alloc.Total, "all get the size")
			}
			dst, src, empty := c.DirectRenderDrawBBoxes(image.Rect(0, 0, 20, 20))
			assert.False(t, empty)
			assert.Equal(t, c.Geom.TotalBBox.Add(b.Scene.SceneGeom.Pos), dst)
			assert.Equal(t, image.Rect(0, 0, 20, 20), src)
			_, _, empty = c.DirectRenderDrawBBoxes(image.Rectangle{})
			assert.True(t, empty)
		})
	}
}

func TestGridRowSpan(t *testing.T) {
	b := NewBody()
	grid := NewFrame(b)
	grid.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
		s.Gap.Zero()
		s.Padding.Zero()
	})
	tall := fixedFrame(grid, 50, 100)
	tall.Styler(func(s *styles.Style) { s.RowSpan = 2 })
	top := fixedFrame(grid, 60, 30)
	bottom := fixedFrame(grid, 60, 30)
	next := fixedFrame(grid, 40, 20) // in the row below the spanning one
	layoutGeom(b, func() {
		dp := grid.Styles.UnitContext.Dots(units.UnitDp)
		assert.Equal(t, image.Point{1, 0}, top.Geom.Cell)
		assert.Equal(t, image.Point{1, 1}, bottom.Geom.Cell)
		assert.Equal(t, image.Point{0, 2}, next.Geom.Cell)
		x0, y0 := grid.Geom.Pos.Content.X, grid.Geom.Pos.Content.Y
		// the rows are heightened evenly to fit the cell that spans them
		assert.InDelta(t, y0+50*dp, bottom.Geom.Pos.Total.Y, 2)
		assert.InDelta(t, x0+50*dp, bottom.Geom.Pos.Total.X, 2)
		assert.InDelta(t, y0+100*dp, next.Geom.Pos.Total.Y, 2)
		assert.InDelta(t, x0, next.Geom.Pos.Total.X, 1)
	})
}

// wrapText is text that is much wider than 300 dp on one line.
var wrapText = strings.Repeat("Some words that wrap. ", 12)

// shrinkTest makes a frame 300 dp wide, styled by the given function,
// and calls add to add its children before laying it out.
func shrinkTest(_ *testing.T, style func(s *styles.Style), add func(fr *Frame), check func(fr *Frame, dp float32)) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Min.X.Dp(300)
		s.Max.X.Dp(300)
		s.Gap.Zero()
		s.Padding.Zero()
		style(s)
	})
	add(fr)
	layoutGeom(b, func() {
		check(fr, fr.Styles.UnitContext.Dots(units.UnitDp))
	})
}

// shrinkingText adds text that shrinks to the given frame.
func shrinkingText(fr *Frame, txt string) *Text {
	tx := NewText(fr).SetText(txt)
	tx.Styler(func(s *styles.Style) { s.Shrink.X = 1 })
	return tx
}

func TestShrinkRow(t *testing.T) {
	var a, c *Text
	shrinkTest(t, func(s *styles.Style) {}, func(fr *Frame) {
		a = shrinkingText(fr, wrapText)
		c = shrinkingText(fr, wrapText[:len(wrapText)/2])
	}, func(fr *Frame, dp float32) {
		wa, wc := a.Geom.Size.Alloc.Total.X, c.Geom.Size.Alloc.Total.X
		assert.LessOrEqual(t, wa+wc, 300*dp+1)
		// in proportion to their widths
		assert.Greater(t, wa, wc)
		// and the text wraps in them
		assert.LessOrEqual(t, a.Geom.Size.Actual.Total.X, wa+1)
		assert.Greater(t, a.Geom.Size.Actual.Total.Y, c.Geom.Size.Actual.Total.Y/2)
	})
}

func TestShrinkGrid(t *testing.T) {
	var cells []*Text
	shrinkTest(t, func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
	}, func(fr *Frame) {
		for range 4 {
			cells = append(cells, shrinkingText(fr, wrapText))
		}
	}, func(fr *Frame, dp float32) {
		assert.LessOrEqual(t, fr.Geom.Size.Actual.Total.X, 300*dp+1)
		w0, w1 := cells[0].Geom.Size.Alloc.Total.X, cells[1].Geom.Size.Alloc.Total.X
		assert.LessOrEqual(t, w0+w1, 300*dp+1)
		assert.InDelta(t, w0, cells[2].Geom.Size.Alloc.Total.X, 1) // columns are consistent
	})
}

func TestShrinkColumn(t *testing.T) {
	var inner *Frame
	var fixed *Frame
	shrinkTest(t, func(s *styles.Style) { s.Direction = styles.Column }, func(fr *Frame) {
		// a frame that does not grow, but shrinks, with wide text in it
		inner = NewFrame(fr)
		inner.Styler(func(s *styles.Style) { s.Shrink.X = 1; s.Direction = styles.Column })
		NewText(inner).SetText(wrapText).Styler(func(s *styles.Style) { s.Shrink.X = 1 })
		// a frame that does not shrink keeps its size
		fixed = fixedFrame(fr, 400, 10)
	}, func(fr *Frame, dp float32) {
		assert.LessOrEqual(t, inner.Geom.Size.Actual.Total.X, 300*dp+1)
		assert.InDelta(t, 400*dp, fixed.Geom.Size.Actual.Total.X, 1)
	})
}

func TestShrinkWrapRow(t *testing.T) {
	var row *Frame
	shrinkTest(t, func(s *styles.Style) { s.Direction = styles.Column }, func(fr *Frame) {
		// a shrinking wrapped row (that does not grow) is as wide as
		// its content on one line, up to the width of the column
		row = NewFrame(fr)
		row.Styler(func(s *styles.Style) { s.Wrap = true; s.Shrink.X = 1; s.Gap.Zero() })
		for range 3 {
			fixedFrame(row, 50, 10)
		}
	}, func(fr *Frame, dp float32) {
		assert.InDelta(t, 150*dp, row.Geom.Size.Actual.Total.X, 2)
		assert.InDelta(t, 10*dp, row.Geom.Size.Actual.Total.Y, 1)
	})
	shrinkTest(t, func(s *styles.Style) { s.Direction = styles.Column }, func(fr *Frame) {
		row = NewFrame(fr)
		row.Styler(func(s *styles.Style) { s.Wrap = true; s.Shrink.X = 1; s.Gap.Zero() })
		for range 8 {
			fixedFrame(row, 50, 10)
		}
	}, func(fr *Frame, dp float32) {
		// six fit on a line, as they do exactly (6 * 50 dp in 300 dp), with
		// their sizes rounded up to whole dots (less than a dot each)
		assert.LessOrEqual(t, row.Geom.Size.Actual.Total.X, 300*dp+6)
		assert.InDelta(t, 20*dp, row.Geom.Size.Actual.Total.Y, 2) // two lines
	})
}

func TestShrinkMinContent(t *testing.T) {
	var word *Text
	shrinkTest(t, func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
	}, func(fr *Frame) {
		// texts that are as wide as they are on one line, as in htmlcore
		word = shrinkingText(fr, "Unbreakable")
		shrinkingText(fr, wrapText+wrapText)
	}, func(fr *Frame, dp float32) {
		// the column is not narrower than the word
		w := word.minContentWidth()
		assert.Greater(t, w, float32(40)*dp)
		assert.GreaterOrEqual(t, word.Geom.Size.Alloc.Total.X, w-1)
		assert.LessOrEqual(t, word.Geom.Size.Actual.Total.Y, 30*dp) // one line
	})
}

// TestGridAutoColumns tests a grid whose number of columns is automatic,
// from its width and [styles.Style.ColumnMin]: as many as fit, of equal
// widths, changing as its width changes, in both directions (#754).
func TestGridAutoColumns(t *testing.T) {
	width := float32(450)
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(width)
		s.Max.X.Dp(width)
	})
	g := NewFrame(b)
	g.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.ColumnMin.Dp(100)
		s.Gap.Set(units.Dp(10))
		s.Grow.Set(1, 0)
	})
	for i := range 12 {
		NewText(g).SetText(fmt.Sprintf("item %d", i))
	}
	check := func(cols int) {
		t.Helper()
		assert.Equal(t, cols, g.layout.Shape.X, "width %v", width)
		w0 := g.Child(0).(Widget).AsWidget()
		w1 := g.Child(1).(Widget).AsWidget()
		wc := g.Child(cols).(Widget).AsWidget() // the first of the second row
		assert.Equal(t, w0.Geom.Pos.Total.X, wc.Geom.Pos.Total.X, "aligned in columns")
		colw := w1.Geom.Pos.Total.X - w0.Geom.Pos.Total.X - 10
		cw := g.Geom.Size.Actual.Content.X
		assert.InDelta(t, (cw-10*float32(cols-1))/float32(cols), colw, 1.5, "equal columns that fill it")
		assert.GreaterOrEqual(t, colw, float32(99))
	}
	RenderImage(b, Locked(b, func() {
		// 434 (in the padding of the body) fits 4 columns of 100 and 3 gaps
		check(int((g.Geom.Size.Actual.Content.X + 10) / 110))
		width = 700
		b.Update()
	}), Locked(b, func() {
		check(int((g.Geom.Size.Actual.Content.X + 10) / 110))
		assert.Equal(t, 6, g.layout.Shape.X)
		width = 250
		b.Update()
	}), Locked(b, func() {
		check(2)
	}))
}

// TestPreLayout tests that a widget laid out by [Scene.PreLayout] in
// another goroutine (while the scene renders) is laid out as one that is
// not once it is added to its parent, and that its texts are then laid
// out from the caches of the text shaper.
func TestPreLayout(t *testing.T) {
	makeContent := func() *Frame {
		fr := NewFrame()
		fr.Styler(func(s *styles.Style) {
			s.Direction = styles.Column
			s.Grow.Set(1, 0)
		})
		for i := range 20 {
			tx := NewText(fr).SetText(strings.Repeat("words that wrap in the width of the frame ", 5+i%3))
			tx.SetName("text" + string(rune('a'+i)))
		}
		row := NewFrame(fr)
		NewButton(row).SetText("button")
		NewTextField(row).SetText("field")
		return fr
	}
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(400), units.Dp(300))
	})
	host := NewFrame(b)
	host.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto)
	})
	// geoms returns the positions and sizes of the widgets in the content,
	// relative to it, in their order
	geoms := func(fr *Frame) []string {
		var gs []string
		origin := fr.Geom.Pos.Total
		fr.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			p := cwb.Geom.Pos.Total.Sub(origin)
			sz := cwb.Geom.Size.Actual.Total
			gs = append(gs, cwb.Name+" "+p.String()+" "+sz.String())
			return tree.Continue
		})
		return gs
	}
	pre, plain := makeContent(), makeContent()
	var preGeoms []string
	RenderImage(b, func() {
		b.AsyncLock()
		pl := b.Scene.PreLayout(host)
		b.AsyncUnlock()
		require.NotNil(t, pl)
		done := make(chan bool)
		go func() {
			pl(pre)
			done <- true
		}()
		for range 5 { // the scene is laid out meanwhile
			b.AsyncLock()
			b.Scene.LayoutScene()
			b.AsyncUnlock()
		}
		<-done
		assert.Nil(t, pre.Parent, "it is in no scene")
		b.AsyncLock()
		host.AddChild(pre)
		host.Update()
		b.AsyncUnlock()
	}, func() {
		b.AsyncLock()
		preGeoms = geoms(pre)
		pre.Delete()
		host.AddChild(plain)
		host.Update()
		b.AsyncUnlock()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Same(t, b.Scene, pre.Scene, "it was in the scene")
		assert.Equal(t, geoms(plain), preGeoms, "laid out as without PreLayout")
		assert.Greater(t, len(preGeoms), 20)
	})
}

// TestAlignItemsWithGrowingSibling tests that a child is aligned on the
// cross axis within the size of its line, which a sibling that grows can
// make larger than the children (as the sign up form of github.com, next
// to its heading, in a column whose items are centered).
func TestAlignItemsWithGrowingSibling(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Align.Items = styles.Center
		s.Min.X.Dp(600)
	})
	wide := NewFrame(fr)
	wide.Styler(func(s *styles.Style) { s.Grow.Set(1, 0); s.Min.Y.Dp(10) })
	small := NewFrame(fr)
	small.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(100), units.Dp(10)) })
	RenderImage(b, Locked(b, func() {
		wpos, wsz := wide.Geom.Pos.Total.X, wide.Geom.Size.Actual.Total.X
		spos, ssz := small.Geom.Pos.Total.X, small.Geom.Size.Actual.Total.X
		assert.Greater(t, wsz, 2*ssz)
		assert.InDelta(t, wpos+wsz/2, spos+ssz/2, 1, "centered within the width of the line")
	}))
}

// TestLayoutGrowBasisVisibility tests that frames that grow share the
// extra space on top of their content (as flex-grow with an automatic
// basis in CSS), so that showing an invisible widget in one changes its
// width, and that with the same Basis they keep equal widths (#1549).
func TestLayoutGrowBasisVisibility(t *testing.T) {
	for _, basis := range []bool{false, true} {
		b := NewBody()
		b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1100), units.Dp(600)) })
		center := NewFrame(b)
		center.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 1)
			s.Max.X = units.Dp(1000)
			s.Border.Width.Set(units.Dp(1))
		})
		half := func() *Frame {
			fr := NewFrame(center)
			fr.Styler(func(s *styles.Style) {
				s.Grow.Set(1, 1)
				s.Border.Width.Set(units.Dp(1))
				if basis {
					s.Basis.X.Dp(1000)
				}
			})
			return fr
		}
		first, second := half(), half()
		show := false
		NewButton(first).SetText("toggle")
		txt := NewText(first).SetText("unsaved changes")
		txt.Styler(func(s *styles.Style) {
			s.Font.Size.Dp(20)
			s.SetState(show, states.Displayable)
		})
		NewText(second).SetText("Example Text")
		var hidden, shown float32
		RenderImage(b, Locked(b, func() {
			hidden = first.Geom.Size.Actual.Total.X
			show = true
			txt.Update()
		}), Locked(b, func() {
			shown = first.Geom.Size.Actual.Total.X
			if basis {
				assert.Equal(t, hidden, shown, "the same width")
				assert.Equal(t, shown, second.Geom.Size.Actual.Total.X, "equal widths")
			} else {
				assert.Greater(t, shown, hidden+50, "wider for the text")
			}
		}))
	}
}

func TestFloat(t *testing.T) {
	b := NewBody()
	col := NewFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dp(400)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	block := func(h float32) *Frame {
		fr := NewFrame(col)
		fr.Styler(func(s *styles.Style) {
			s.Min.Y.Dp(h)
			s.Grow.X = 1
		})
		return fr
	}
	first := block(30)
	float := fixedFrame(col, 100, 100)
	float.Styler(func(s *styles.Style) { s.Float = styles.FloatRight })
	beside := block(40)
	cleared := block(20)
	cleared.Styler(func(s *styles.Style) { s.Clear = styles.ClearBoth })
	layoutGeom(b, func() {
		dp := col.Styles.UnitContext.Dots(units.UnitDp)
		x0, y0 := col.Geom.Pos.Content.X, col.Geom.Pos.Content.Y
		w := col.Geom.Size.Actual.Content.X
		// the float is at the right, where it is in the column
		assert.InDelta(t, x0+w-100*dp, float.Geom.Pos.Total.X, 1.5)
		assert.InDelta(t, first.Geom.Pos.Total.Y+first.Geom.Size.Actual.Total.Y, float.Geom.Pos.Total.Y, 1.5)
		// the block after it is beside it, and the one before is not narrowed
		assert.InDelta(t, w, first.Geom.Size.Actual.Total.X, 1.5)
		assert.InDelta(t, w-100*dp, beside.Geom.Size.Actual.Total.X, 1.5)
		assert.InDelta(t, float.Geom.Pos.Total.Y, beside.Geom.Pos.Total.Y, 1.5)
		// the cleared block is below the float, at the full width
		assert.InDelta(t, float.Geom.Pos.Total.Y+100*dp, cleared.Geom.Pos.Total.Y, 1.5)
		assert.InDelta(t, w, cleared.Geom.Size.Actual.Total.X, 1.5)
		// the column is as tall as its content with the float
		assert.InDelta(t, cleared.Geom.Pos.Total.Y+20*dp-y0, col.Geom.Size.Actual.Content.Y, 2)
		_ = x0
	})
}

// TestFloatClearFlow tests that a float that clears the floats before it
// is below them, but the widgets after it are still beside them.
func TestFloatClearFlow(t *testing.T) {
	b := NewBody()
	col := NewFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dp(400)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	first := fixedFrame(col, 100, 100)
	first.Styler(func(s *styles.Style) { s.Float = styles.FloatRight })
	second := fixedFrame(col, 100, 50)
	second.Styler(func(s *styles.Style) { s.Float = styles.FloatRight; s.Clear = styles.ClearRight })
	beside := NewFrame(col)
	beside.Styler(func(s *styles.Style) { s.Min.Y.Dp(20); s.Grow.X = 1 })
	layoutGeom(b, func() {
		dp := col.Styles.UnitContext.Dots(units.UnitDp)
		y0 := col.Geom.Pos.Content.Y
		assert.InDelta(t, y0+100*dp, second.Geom.Pos.Total.Y, 2)
		assert.InDelta(t, y0, beside.Geom.Pos.Total.Y, 2)
		assert.InDelta(t, 300*dp, beside.Geom.Size.Alloc.Total.X, 2)
	})
}

// TestFloatNotHigher tests that a float is not placed higher than the
// floats before it, even where there is room above.
func TestFloatNotHigher(t *testing.T) {
	b := NewBody()
	col := NewFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dp(300)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	tall := fixedFrame(col, 100, 200)
	tall.Styler(func(s *styles.Style) { s.Float = styles.FloatLeft })
	short := fixedFrame(col, 100, 50)
	short.Styler(func(s *styles.Style) { s.Float = styles.FloatLeft })
	cleared := fixedFrame(col, 100, 50) // below both, at the left
	cleared.Styler(func(s *styles.Style) { s.Float = styles.FloatLeft; s.Clear = styles.ClearBoth })
	next := fixedFrame(col, 100, 50) // beside it, not in the room below the short one
	next.Styler(func(s *styles.Style) { s.Float = styles.FloatLeft })
	layoutGeom(b, func() {
		dp := col.Styles.UnitContext.Dots(units.UnitDp)
		y0 := col.Geom.Pos.Content.Y
		assert.InDelta(t, y0+200*dp, cleared.Geom.Pos.Total.Y, 2)
		assert.InDelta(t, y0+200*dp, next.Geom.Pos.Total.Y, 2)
	})
}

// TestFloatNegativeMargin tests the layout of a sidebar beside a main
// column, as on slashdot.org: the main column is a float that grows to
// the whole width, with a right margin inside it for the sidebar, which
// is a float after it pulled back beside it by a negative left margin
// (that makes its total width 0). The sidebar is visible, though its
// total box is empty, and it clips its content to its own box.
func TestFloatNegativeMargin(t *testing.T) {
	b := NewBody()
	col := NewFrame(b)
	col.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dp(500)
		s.Gap.Zero()
		s.Padding.Zero()
	})
	main := NewFrame(col)
	main.Styler(func(s *styles.Style) {
		s.Float = styles.FloatLeft
		s.Grow.Set(1, 0)
		s.Padding.Zero()
		s.Margin.Zero()
	})
	content := fixedFrame(main, 100, 50)
	content.Styler(func(s *styles.Style) { s.Margin.Right.Dp(200) })
	rail := NewFrame(col)
	rail.Styler(func(s *styles.Style) {
		s.Float = styles.FloatLeft
		s.Min.X.Dp(200)
		s.Max.X.Dp(200)
		s.Margin.Zero()
		s.Margin.Left.Dp(-200)
		s.Padding.Zero()
		s.Overflow.Set(styles.OverflowHidden)
	})
	inRail := fixedFrame(rail, 200, 50)
	layoutGeom(b, func() {
		dp := col.Styles.UnitContext.Dots(units.UnitDp)
		x0 := col.Geom.Pos.Content.X
		assert.InDelta(t, 500*dp, main.Geom.Size.Actual.Total.X, 2, "the main column grows to the whole width")
		assert.InDelta(t, x0+300*dp, rail.Geom.Pos.Content.X, 2, "the sidebar is beside it")
		assert.InDelta(t, col.Geom.Pos.Content.Y, rail.Geom.Pos.Content.Y, 2)
		assert.False(t, rail.Geom.TotalBBox.Empty(), "the sidebar is visible")
		assert.False(t, inRail.Geom.TotalBBox.Empty(), "its content is visible")
	})
}

// TestGatherItems tests that the items of the layout of a frame are those of
// its visible children, using the same memory again, and that none are kept
// of children that it does not have anymore.
func TestGatherItems(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	for range 6 {
		NewFrame(fr)
	}
	hidden := fr.Child(1).(Widget).AsWidget()
	hidden.SetState(false, states.Displayable)
	check := func(want ...int) {
		t.Helper()
		assert.False(t, fr.gatherItems(false))
		got := []int{}
		for _, it := range fr.layout.Items {
			got = append(got, it.Index)
			assert.Same(t, &fr.Child(it.Index).(Widget).AsWidget().Styles, it.Style)
		}
		assert.Equal(t, want, got)
		items := fr.layout.Items
		for _, it := range items[len(items):cap(items)] {
			assert.Nil(t, it.Style, "an item is kept")
		}
	}
	check(0, 2, 3, 4, 5)
	fr.DeleteChildAt(5)
	fr.DeleteChildAt(4)
	check(0, 2, 3)
	hidden.SetState(true, states.Displayable)
	check(0, 1, 2, 3)
	NewFrame(fr)
	check(0, 1, 2, 3, 4)
	if !goscript.Enabled { // (it does not have AllocsPerRun)
		assert.Zero(t, testing.AllocsPerRun(10, func() { fr.gatherItems(false) }))
	}
}

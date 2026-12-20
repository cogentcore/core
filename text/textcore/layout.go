// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"fmt"
	"image"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textpos"
)

// maxGrowLines is the maximum number of lines to grow to
// (subject to other styling constraints).
const maxGrowLines = 25

// styleSizes gets the charSize based on Style settings,
// and updates lineNumberOffset.
func (ed *Base) styleSizes() {
	ed.lineNumberDigits = max(1+int(math32.Log10(float32(ed.NumLines()))), 3)
	sty, tsty := ed.Styles.NewRichText()
	lno := true
	if ed.Lines != nil {
		lno = ed.Lines.Settings.LineNumbers
		ed.Lines.SetFontStyle(sty)
	}
	if lno {
		ed.hasLineNumbers = true
		ed.lineNumberOffset = ed.lineNumberDigits + 2
	} else {
		ed.hasLineNumbers = false
		ed.lineNumberOffset = 0
	}

	if ed.Scene == nil {
		ed.charSize.Set(16, 22)
		return
	}
	sh := ed.Scene.TextShaper()
	if sh != nil {
		lht := ed.Styles.LineHeightDots()
		tx := rich.NewText(sty, []rune{'M'})
		r := sh.Shape(tx, tsty)
		ed.charSize.X = math32.Round(r[0].Advance())
		ed.charSize.Y = lht
	}
}

// visSizeFromAlloc updates visSize based on allocated size.
func (ed *Base) visSizeFromAlloc() {
	asz := ed.Geom.Size.Alloc.Content
	sbw := math32.Ceil(ed.Styles.ScrollbarWidth.Dots)
	if ed.HasScroll[math32.Y] {
		asz.X -= sbw
	}
	if ed.HasScroll[math32.X] {
		asz.Y -= sbw
	}
	ed.visSizeAlloc = asz
	ed.visSize.Y = visChars(asz.Y, ed.charSize.Y)
	ed.visSize.X = visChars(asz.X, ed.charSize.X)
	// fmt.Println("vis size:", ed.visSize, "alloc:", asz, "charSize:", ed.charSize, "grow:", sty.Grow)
}

// visChars returns the number of characters of the given size that fit in
// the given allocated size, which is 0 if either is not positive: the
// conversion of NaN or -Inf (as from a char size of 0 before styling) to
// int is MinInt64 on amd64, which made a slice of negative length.
func visChars(alloc, char float32) int {
	if alloc <= 0 || char <= 0 {
		return 0
	}
	return int(math32.Floor(alloc / char))
}

// layoutAllLines uses the visSize width to update the line wrapping
// of the Lines text, getting the total height.
func (ed *Base) layoutAllLines() {
	ed.visSizeFromAlloc()
	if ed.visSize.Y == 0 || ed.Lines == nil || ed.Lines.NumLines() == 0 {
		return
	}
	ed.lastFilename = ed.Lines.Filename()
	sty := &ed.Styles
	buf := ed.Lines
	// todo: self-lock method for this, and general better api
	buf.Highlighter.TabSize = sty.Text.TabSize

	// todo: may want to support horizontal scroll and min width
	ed.linesSize.X = ed.visSize.X - ed.lineNumberOffset // width
	buf.SetWidth(ed.viewID, ed.linesSize.X)             // inexpensive if same, does update
	ed.linesSize.Y = buf.ViewLines(ed.viewID)
	ed.totalSize.X = ed.charSize.X * float32(ed.visSize.X)
	ed.totalSize.Y = ed.charSize.Y * float32(ed.linesSize.Y)
	ed.lineRenders = make([]renderCache, ed.visSize.Y+1)
	ed.lineNoRenders = make([]renderCache, ed.visSize.Y+1)

	// ed.hasLinks = false // todo: put on lines
	ed.lastVisSizeAlloc = ed.visSizeAlloc
}

// reLayoutAllLines updates the Renders Layout given current size, if changed
func (ed *Base) reLayoutAllLines() {
	ed.visSizeFromAlloc()
	if ed.visSize.Y == 0 || ed.Lines == nil || ed.Lines.NumLines() == 0 {
		return
	}
	if ed.lastVisSizeAlloc == ed.visSizeAlloc {
		return
	}
	ed.layoutAllLines()
}

// note: Layout reverts to basic Widget behavior for layout if no kids, like us..

// sizeToLines sets the Actual.Content size based on number of lines of text,
// subject to maxGrowLines, for the non-grow case.
func (ed *Base) sizeToLines() {
	if ed.Styles.Grow.Y > 0 {
		return
	}
	nln := ed.Lines.ViewLines(ed.viewID)
	// if ed.linesSize.Y > 0 { // we have already been through layout
	// 	nln = ed.linesSize.Y
	// }
	nln = min(maxGrowLines, nln)
	maxh := float32(nln) * ed.charSize.Y
	sz := &ed.Geom.Size
	ty := styles.ClampMin(styles.ClampMax(maxh, sz.Max.Y), sz.Min.Y)
	sz.Actual.Content.Y = ty
	sz.Actual.Total.Y = sz.Actual.Content.Y + sz.Space.Y
	if core.DebugSettings.LayoutTrace {
		fmt.Println(ed, "textcore.Base sizeToLines targ:", ty, "nln:", nln, "Actual:", sz.Actual.Content)
	}
}

func (ed *Base) SizeUp() {
	ed.Frame.SizeUp() // sets Actual size based on styles
	if ed.Lines == nil || ed.Lines.NumLines() == 0 {
		return
	}
	ed.sizeToLines()
}

func (ed *Base) SizeDown(iter int) bool {
	if iter == 0 {
		if ed.NeedsRebuild() && ed.Lines != nil {
			ed.Lines.ReMarkup()
		}
		ed.layoutAllLines()
	} else {
		ed.reLayoutAllLines()
	}
	ed.sizeToLines()
	redo := ed.Frame.SizeDown(iter)
	chg := ed.ManageOverflow(iter, true)
	if !ed.HasScroll[math32.Y] {
		ed.scrollPos = 0
	}
	return redo || chg
}

func (ed *Base) SizeFinal() {
	ed.Frame.SizeFinal()
	ed.reLayoutAllLines()
}

func (ed *Base) Position() {
	ed.Frame.Position()
	ed.ConfigScrolls()
}

func (ed *Base) ApplyScenePos() {
	ed.Frame.ApplyScenePos()
	ed.PositionScrolls()
}

func (ed *Base) ScrollValues(d math32.Dims) (maxSize, visSize, visPct float32) {
	if d == math32.X {
		return ed.Frame.ScrollValues(d)
	}
	maxSize = float32(max(ed.linesSize.Y, 1)) * ed.charSize.Y
	visSize = float32(ed.visSize.Y) * ed.charSize.Y
	visPct = visSize / maxSize
	// fmt.Println("scroll values:", maxSize, visSize, visPct)
	return
}

func (ed *Base) ScrollChanged(d math32.Dims, sb *core.Slider) {
	ed.isScrolling = true
	if d == math32.X {
		ed.Frame.ScrollChanged(d, sb)
		return
	}
	ed.scrollPos = sb.Value / ed.charSize.Y
	ed.lineRenders = make([]renderCache, ed.visSize.Y+1)
	ed.lineNoRenders = make([]renderCache, ed.visSize.Y+1)
	ed.NeedsRender()
}

func (ed *Base) SetScrollParams(d math32.Dims, sb *core.Slider) {
	if d == math32.X {
		ed.Frame.SetScrollParams(d, sb)
		return
	}
	sb.Min = 0
	sb.Step = 1
	if ed.visSize.Y > 0 {
		sb.PageStep = float32(ed.visSize.Y) * ed.charSize.Y
	}
}

// VisibleSize returns the number of characters per line (excluding
// any line numbers) and the number of lines that are visible, as of the
// last layout, for example to size a terminal.
func (ed *Base) VisibleSize() image.Point {
	return image.Point{ed.linesSize.X, ed.visSize.Y}
}

// CharSize returns the size of one character cell, in dots.
func (ed *Base) CharSize() math32.Vector2 {
	return ed.charSize
}

// IsScrolledToEnd returns whether the view is scrolled to show the last
// lines of the text, as of the last layout.
func (ed *Base) IsScrolledToEnd() bool {
	return !ed.HasScroll[math32.Y] || ed.scrollPos >= float32(ed.linesSize.Y-ed.visSize.Y)-0.5
}

// ScrollPos returns the vertical scroll position, in lines of text.
func (ed *Base) ScrollPos() float32 {
	return ed.scrollPos
}

// SetScrollPos sets the vertical scroll position, in lines of text,
// e.g., to restore a position from [Base.ScrollPos] after the text has
// been replaced.
func (ed *Base) SetScrollPos(pos float32) {
	ed.updateScroll(pos)
}

// updateScroll sets the scroll position to given value, in lines.
// calls a NeedsRender if changed.
func (ed *Base) updateScroll(pos float32) bool {
	if !ed.HasScroll[math32.Y] || ed.Scrolls[math32.Y] == nil {
		return false
	}
	if pos < 0 {
		pos = 0
	}
	ed.scrollPos = pos
	ppos := pos * ed.charSize.Y
	sb := ed.Scrolls[math32.Y]
	if sb.Value != ppos {
		ed.isScrolling = true
		sb.SetValue(ppos)
		ed.NeedsRender()
		return true
	}
	return false
}

////////    Scrolling -- Vertical

// scrollLineToTop positions scroll so that the line of given source position
// is at the top (to the extent possible).
func (ed *Base) scrollLineToTop(pos textpos.Pos) bool {
	vp := ed.Lines.PosToView(ed.viewID, pos)
	return ed.updateScroll(float32(vp.Line))
}

// scrollCursorToTop positions scroll so the cursor line is at the top.
func (ed *Base) scrollCursorToTop() bool {
	return ed.scrollLineToTop(ed.CursorPos)
}

// scrollLineToBottom positions scroll so that the line of given source position
// is at the bottom (to the extent possible).
func (ed *Base) scrollLineToBottom(pos textpos.Pos) bool {
	vp := ed.Lines.PosToView(ed.viewID, pos)
	return ed.updateScroll(float32(vp.Line - ed.visSize.Y + 1))
}

// scrollCursorToBottom positions scroll so cursor line is at the bottom.
func (ed *Base) scrollCursorToBottom() bool {
	return ed.scrollLineToBottom(ed.CursorPos)
}

// scrollLineToCenter positions scroll so that the line of given source position
// is at the center (to the extent possible).
func (ed *Base) scrollLineToCenter(pos textpos.Pos) bool {
	vp := ed.Lines.PosToView(ed.viewID, pos)
	return ed.updateScroll(float32(max(vp.Line-ed.visSize.Y/2, 0)))
}

func (ed *Base) scrollCursorToCenter() bool {
	return ed.scrollLineToCenter(ed.CursorPos)
}

// maxTargetTries is the maximum number of renders that the deferred
// scroll to the cursor target waits for the layout to settle.
const maxTargetTries = 5

// scrollCursorToTarget moves the cursor to its target, and scrolls to it,
// unless the lines have been closed since the target was set. It is
// deferred by [Base.SetCursorTarget], to run after a render, once the
// editor has been laid out. While the editor is not visible (as in a tab
// that is not selected), it is deferred again, to run once it is shown.
// If its layout has not settled yet (the lines have changed since, or
// the scroll bar that they need is not there yet), it is deferred again,
// up to [maxTargetTries] times; the cursor is kept in view by
// RenderWidget in any case.
func (ed *Base) scrollCursorToTarget() {
	if ed.This == nil || ed.Lines == nil {
		ed.targetSet = false
		return
	}
	if ed.visSize.Y == 0 || !ed.IsVisible() {
		ed.Defer(ed.scrollCursorToTarget)
		return
	}
	if !ed.targetLayoutReady() && ed.targetTries < maxTargetTries {
		ed.targetTries++
		ed.Defer(ed.scrollCursorToTarget)
		ed.NeedsRender()
		return
	}
	ed.targetSet = false
	if ed.cursorTarget == textpos.PosErr {
		ed.cursorEndDoc()
		return
	}
	ed.CursorPos = ed.Lines.ValidPos(ed.cursorTarget)
	ed.scrollCursorToCenter()
	ed.NeedsRender()
}

// targetLayoutReady returns whether the editor has been laid out with
// its current lines, so that it can scroll to the cursor target.
func (ed *Base) targetLayoutReady() bool {
	if ed.Lines.ViewLines(ed.viewID) != ed.linesSize.Y {
		return false
	}
	if ed.linesSize.Y > ed.visSize.Y && ed.Styles.Overflow.Y >= styles.OverflowAuto {
		return ed.HasScroll[math32.Y] && ed.Scrolls[math32.Y] != nil
	}
	return true
}

// scrollToCenterIfHidden checks if the given position is not in view,
// and scrolls to center if so. returns false if in view already.
func (ed *Base) scrollToCenterIfHidden(pos textpos.Pos) bool {
	if ed.Lines == nil {
		return false
	}
	vp := ed.Lines.PosToView(ed.viewID, pos)
	spos := ed.Geom.ContentBBox.Min.X + int(ed.LineNumberPixels())
	epos := ed.Geom.ContentBBox.Max.X
	csp := ed.charStartPos(pos).ToPoint()
	if vp.Line >= int(ed.scrollPos) && vp.Line < int(ed.scrollPos)+ed.visSize.Y {
		if csp.X >= spos && csp.X < epos {
			return false
		}
	} else {
		ed.scrollLineToCenter(pos)
	}
	if csp.X < spos {
		ed.scrollCursorToRight()
	} // (a cursor after the end, csp.X > epos, could scroll to the left)
	ed.updateCursorPosition()
	return true
}

// scrollCursorToCenterIfHidden checks if the cursor position is not in view,
// and scrolls to center if so. returns false if in view already.
func (ed *Base) scrollCursorToCenterIfHidden() bool {
	return ed.scrollToCenterIfHidden(ed.CursorPos)
}

////////    Scrolling -- Horizontal

// scrollToRight tells any parent scroll layout to scroll to get given
// horizontal coordinate at right of view to extent possible -- returns true
// if scrolled
func (ed *Base) scrollToRight(pos int) bool {
	return ed.ScrollDimToEnd(math32.X, pos)
}

// scrollCursorToRight tells any parent scroll layout to scroll to get cursor
// at right of view to extent possible -- returns true if scrolled.
func (ed *Base) scrollCursorToRight() bool {
	curBBox := ed.cursorBBox(ed.CursorPos)
	return ed.scrollToRight(curBBox.Max.X)
}

// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"image"

	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/text/textpos"
)

// validateCursor sets current cursor to a valid cursor position
func (ed *Base) validateCursor() textpos.Pos {
	if ed.Lines != nil {
		ed.CursorPos = ed.Lines.ValidPos(ed.CursorPos)
	} else {
		ed.CursorPos = textpos.Pos{}
	}
	return ed.CursorPos
}

// setCursor sets a new cursor position, enforcing it in range.
// This is the main final pathway for all cursor movement.
func (ed *Base) setCursor(pos textpos.Pos) {
	if ed.Lines == nil {
		ed.CursorPos = textpos.PosZero
		return
	}
	ed.scopelightsReset()
	ed.CursorPos = ed.Lines.ValidPos(pos)
	ed.startCursor()
	bm, has := ed.Lines.BraceMatch(pos)
	if has {
		ed.addScopelights(pos, bm)
		ed.NeedsRender()
	}
}

// SetCursorShow sets a new cursor position, enforcing it in range, and shows
// the cursor (scroll to if hidden, render)
func (ed *Base) SetCursorShow(pos textpos.Pos) {
	ed.setCursor(pos)
	ed.scrollCursorToCenterIfHidden()
}

// SetCursorTarget sets a new cursor target position, ensures that it is visible.
// Setting the textpos.PosErr value causes it to go the end of doc, the position
// of which may not be known at the time the target is set.
// The scroll to the target is deferred until the editor has been laid
// out with its current lines (see [core.WidgetBase.Defer]).
func (ed *Base) SetCursorTarget(pos textpos.Pos) {
	ed.isScrolling = false
	ed.cursorTarget = pos
	ed.targetTries = 0
	if !ed.targetSet {
		// (once only, unless it might never run: an editor not in a
		// scene yet does not mark the scene to run it)
		ed.targetSet = ed.Scene != nil
		ed.Defer(ed.scrollCursorToTarget)
	}
	if pos == textpos.PosErr {
		ed.cursorEndDoc()
		return
	}
	ed.SetCursorShow(pos)
	// fmt.Println(ed, "set target:", ed.CursorTarg)
}

// savePosHistory saves the cursor position in history stack of cursor positions.
// Tracks across views. Returns false if position was on same line as last one saved.
func (ed *Base) savePosHistory(pos textpos.Pos) bool {
	if ed.Lines == nil {
		return false
	}
	did := ed.Lines.PosHistorySave(pos)
	if did {
		ed.posHistoryIndex = ed.Lines.PosHistoryLen() - 1
	}
	return did
}

// CursorToHistoryPrev moves cursor to previous position on history list.
// returns true if moved
func (ed *Base) CursorToHistoryPrev() bool {
	if ed.Lines == nil {
		ed.CursorPos = textpos.Pos{}
		return false
	}
	sz := ed.Lines.PosHistoryLen()
	if sz == 0 {
		return false
	}
	if ed.posHistoryIndex < 0 {
		ed.posHistoryIndex = 0
		return false
	}
	ed.posHistoryIndex = min(sz-1, ed.posHistoryIndex)
	pos, _ := ed.Lines.PosHistoryAt(ed.posHistoryIndex)
	ed.CursorPos = ed.Lines.ValidPos(pos)
	if ed.posHistoryIndex > 0 {
		ed.posHistoryIndex--
	}
	ed.scrollCursorToCenterIfHidden()
	ed.SendInput()
	return true
}

// CursorToHistoryNext moves cursor to previous position on history list --
// returns true if moved
func (ed *Base) CursorToHistoryNext() bool {
	if ed.Lines == nil {
		ed.CursorPos = textpos.Pos{}
		return false
	}
	sz := ed.Lines.PosHistoryLen()
	if sz == 0 {
		return false
	}
	ed.posHistoryIndex++
	if ed.posHistoryIndex >= sz-1 {
		ed.posHistoryIndex = sz - 1
	}
	pos, _ := ed.Lines.PosHistoryAt(ed.posHistoryIndex)
	ed.CursorPos = ed.Lines.ValidPos(pos)
	ed.scrollCursorToCenterIfHidden()
	ed.startCursor()
	ed.SendInput()
	return true
}

// setCursorColumn sets the current target cursor column (cursorColumn) to that
// of the given position, in cells (see [lines.Lines.ViewCell]).
func (ed *Base) setCursorColumn(pos textpos.Pos) {
	if ed.Lines == nil {
		return
	}
	vpos := ed.Lines.PosToView(ed.viewID, pos)
	ed.cursorColumn = ed.Lines.ViewCell(ed.viewID, vpos)
}

////////  cursor moving

// cursorSelect updates selection based on cursor movements, given starting
// cursor position and ed.CursorPos is current
func (ed *Base) cursorSelect() {
	if !ed.selectMode {
		return
	}
	ed.selectRegionUpdate(ed.CursorPos)
}

// cursorSelectShow does SetCursorShow, cursorSelect, and NeedsRender.
// This is typically called for move actions.
func (ed *Base) cursorSelectShow() {
	ed.SetCursorShow(ed.CursorPos)
	ed.cursorSelect()
	ed.SendInput()
	ed.NeedsRender()
}

// cursorForward moves the cursor forward
func (ed *Base) cursorForward(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveForward(org, steps)
	ed.setCursorColumn(ed.CursorPos)
	ed.cursorSelectShow()
}

// cursorForwardWord moves the cursor forward by words
func (ed *Base) cursorForwardWord(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveForwardWord(org, steps)
	ed.setCursorColumn(ed.CursorPos)
	ed.cursorSelectShow()
}

// cursorForwardWordPart moves the cursor forward by word parts: parts of
// camelCase and snake_case words, and other words.
func (ed *Base) cursorForwardWordPart(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveForwardWordPart(org, steps)
	ed.setCursorColumn(ed.CursorPos)
	ed.cursorSelectShow()
}

// cursorBackwardWordPart moves the cursor backward by word parts: parts
// of camelCase and snake_case words, and other words.
func (ed *Base) cursorBackwardWordPart(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveBackwardWordPart(org, steps)
	ed.setCursorColumn(ed.CursorPos)
	ed.cursorSelectShow()
}

// cursorBackward moves the cursor backward
func (ed *Base) cursorBackward(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveBackward(org, steps)
	ed.setCursorColumn(ed.CursorPos)
	ed.cursorSelectShow()
}

// cursorBackwardWord moves the cursor backward by words
func (ed *Base) cursorBackwardWord(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveBackwardWord(org, steps)
	ed.setCursorColumn(ed.CursorPos)
	ed.cursorSelectShow()
}

// cursorDown moves the cursor down line(s)
func (ed *Base) cursorDown(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveDown(ed.viewID, org, steps, ed.cursorColumn)
	ed.cursorSelectShow()
}

// cursorPageDown moves the cursor down page(s), where a page is defined
// dynamically as just moving the cursor off the screen
func (ed *Base) cursorPageDown(steps int) {
	ed.validateCursor()
	vp := ed.Lines.PosToView(ed.viewID, ed.CursorPos)
	cpr := max(0, vp.Line-int(ed.scrollPos))
	nln := max(1, ed.visSize.Y-cpr)
	for range steps {
		ed.CursorPos = ed.Lines.MoveDown(ed.viewID, ed.CursorPos, nln, ed.cursorColumn)
	}
	ed.setCursor(ed.CursorPos)
	ed.scrollCursorToTop()
	ed.startCursor()
	ed.cursorSelect()
	ed.SendInput()
	ed.NeedsRender()
}

// cursorUp moves the cursor up line(s)
func (ed *Base) cursorUp(steps int) {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveUp(ed.viewID, org, steps, ed.cursorColumn)
	ed.cursorSelectShow()
}

// cursorPageUp moves the cursor up page(s), where a page is defined
// dynamically as just moving the cursor off the screen
func (ed *Base) cursorPageUp(steps int) {
	ed.validateCursor()
	vp := ed.Lines.PosToView(ed.viewID, ed.CursorPos)
	cpr := max(0, vp.Line-int(ed.scrollPos))
	nln := max(1, cpr)
	for range steps {
		ed.CursorPos = ed.Lines.MoveUp(ed.viewID, ed.CursorPos, nln, ed.cursorColumn)
	}
	ed.setCursor(ed.CursorPos)
	ed.scrollCursorToBottom()
	ed.startCursor()
	ed.cursorSelect()
	ed.SendInput()
	ed.NeedsRender()
}

// cursorRecenter re-centers the view around the cursor position, toggling
// between putting cursor in middle, top, and bottom of view
func (ed *Base) cursorRecenter() {
	ed.validateCursor()
	ed.savePosHistory(ed.CursorPos)
	cur := (ed.lastRecenter + 1) % 3
	switch cur {
	case 0:
		ed.scrollCursorToBottom()
	case 1:
		ed.scrollCursorToCenter()
	case 2:
		ed.scrollCursorToTop()
	}
	ed.lastRecenter = cur
}

// cursorLineStart moves the cursor to the start of the line, updating selection
// if select mode is active
func (ed *Base) cursorLineStart() {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveLineStart(ed.viewID, org)
	ed.cursorColumn = 0
	ed.scrollCursorToRight()
	ed.cursorSelectShow()
}

// CursorStartDoc moves the cursor to the start of the text, updating selection
// if select mode is active
func (ed *Base) CursorStartDoc() {
	ed.validateCursor()
	ed.CursorPos.Line = 0
	ed.CursorPos.Char = 0
	ed.cursorColumn = 0
	ed.scrollCursorToTop()
	ed.cursorSelectShow()
}

// cursorLineEnd moves the cursor to the end of the text
func (ed *Base) cursorLineEnd() {
	org := ed.validateCursor()
	ed.CursorPos = ed.Lines.MoveLineEnd(ed.viewID, org)
	ed.setCursorColumn(ed.CursorPos)
	ed.scrollCursorToRight()
	ed.cursorSelectShow()
}

// cursorEndDoc moves the cursor to the end of the text, updating selection if
// select mode is active
func (ed *Base) cursorEndDoc() {
	ed.validateCursor()
	ed.CursorPos = ed.Lines.EndPos()
	ed.setCursorColumn(ed.CursorPos)
	ed.scrollCursorToBottom()
	ed.cursorSelectShow()
}

// todo: ctrl+backspace = delete word
// shift+arrow = select
// uparrow = start / down = end

// cursorBackspace deletes character(s) immediately before cursor
func (ed *Base) cursorBackspace(steps int) {
	org := ed.validateCursor()
	if ed.HasSelection() {
		org = ed.SelectRegion.Start
		ed.deleteSelection()
		ed.SetCursorShow(org)
		return
	}
	// note: no update b/c signal from buf will drive update
	ed.cursorBackward(steps)
	ed.scrollCursorToCenterIfHidden()
	ed.Lines.DeleteText(ed.CursorPos, org)
	ed.NeedsRender()
}

// cursorDelete deletes character(s) immediately after the cursor
func (ed *Base) cursorDelete(steps int) {
	org := ed.validateCursor()
	if ed.HasSelection() {
		ed.deleteSelection()
		return
	}
	// note: no update b/c signal from buf will drive update
	ed.cursorForward(steps)
	ed.Lines.DeleteText(org, ed.CursorPos)
	ed.SetCursorShow(org)
	ed.NeedsRender()
}

// cursorBackspaceWord deletes words(s) immediately before cursor
func (ed *Base) cursorBackspaceWord(steps int) {
	ed.cursorBackspaceBy(steps, ed.cursorBackwardWord)
}

// cursorBackspaceWordPart deletes word part(s) immediately before cursor
// (see [Base.cursorBackwardWordPart]).
func (ed *Base) cursorBackspaceWordPart(steps int) {
	ed.cursorBackspaceBy(steps, ed.cursorBackwardWordPart)
}

// cursorBackspaceBy deletes the text from where the given function moves
// the cursor back to, given steps, up to the cursor, or the selection if
// there is one.
func (ed *Base) cursorBackspaceBy(steps int, move func(steps int)) {
	org := ed.validateCursor()
	if ed.HasSelection() {
		ed.deleteSelection()
		ed.SetCursorShow(org)
		return
	}
	move(steps)
	ed.scrollCursorToCenterIfHidden()
	ed.Lines.DeleteText(ed.CursorPos, org)
	ed.NeedsRender()
}

// cursorDeleteWord deletes word(s) immediately after the cursor
func (ed *Base) cursorDeleteWord(steps int) {
	ed.cursorDeleteBy(steps, ed.cursorForwardWord)
}

// cursorDeleteWordPart deletes word part(s) immediately after the cursor
// (see [Base.cursorForwardWordPart]).
func (ed *Base) cursorDeleteWordPart(steps int) {
	ed.cursorDeleteBy(steps, ed.cursorForwardWordPart)
}

// cursorDeleteBy deletes the text from the cursor to where the given
// function moves it forward, given steps, or the selection if there is one.
func (ed *Base) cursorDeleteBy(steps int, move func(steps int)) {
	org := ed.validateCursor()
	if ed.HasSelection() {
		ed.deleteSelection()
		return
	}
	move(steps)
	ed.Lines.DeleteText(org, ed.CursorPos)
	ed.SetCursorShow(org)
	ed.NeedsRender()
}

// cursorBackspaceLine deletes the text from the start of the line to the
// cursor, or the selection if there is one, or the line break before the
// cursor at the start of a line (#1301).
func (ed *Base) cursorBackspaceLine() {
	org := ed.validateCursor()
	if ed.HasSelection() {
		ed.deleteSelection()
		ed.SetCursorShow(org)
		return
	}
	if org.Char == 0 {
		ed.cursorBackspace(1)
		return
	}
	st := org
	st.Char = 0
	ed.Lines.DeleteText(st, org)
	ed.SetCursorShow(st)
	ed.NeedsRender()
}

// cursorKill deletes text from cursor to end of text.
// if line is empty, deletes the line.
func (ed *Base) cursorKill() {
	org := ed.validateCursor()
	llen := ed.Lines.LineLen(ed.CursorPos.Line)
	if ed.CursorPos.Char == llen { // at end
		ed.cursorForward(1)
	} else {
		ed.cursorLineEnd()
	}
	ed.Lines.DeleteText(org, ed.CursorPos)
	ed.SetCursorShow(org)
	ed.NeedsRender()
}

// cursorTranspose swaps the character at the cursor with the one before it.
func (ed *Base) cursorTranspose() {
	ed.validateCursor()
	pos := ed.CursorPos
	if pos.Char == 0 {
		return
	}
	ed.Lines.TransposeChar(ed.viewID, pos)
	// ed.SetCursorShow(pos)
	ed.NeedsRender()
}

// cursorTransposeWord swaps the word at or before the cursor with the
// next word, moving the cursor after them.
func (ed *Base) cursorTransposeWord() {
	ed.validateCursor()
	if pos, ok := ed.Lines.TransposeWord(ed.CursorPos); ok {
		ed.SetCursorShow(pos)
	}
	ed.NeedsRender()
}

// setCursorFromMouse sets cursor position from mouse mouse action -- handles
// the selection updating etc.
func (ed *Base) setCursorFromMouse(pt image.Point, newPos textpos.Pos, selMode events.SelectModes) {
	oldPos := ed.CursorPos
	if newPos == oldPos || newPos == textpos.PosErr {
		return
	}
	//	fmt.Printf("set cursor fm mouse: %v\n", newPos)
	defer ed.NeedsRender()

	if !ed.selectMode && selMode == events.ExtendContinuous {
		if ed.SelectRegion == (textpos.Region{}) {
			ed.selectStart = ed.CursorPos
		}
		ed.setCursor(newPos)
		ed.selectRegionUpdate(ed.CursorPos)
		ed.startCursor()
		return
	}

	ed.setCursor(newPos)
	if ed.selectMode || selMode != events.SelectOne {
		if !ed.selectMode && selMode != events.SelectOne {
			ed.selectMode = true
			ed.selectStart = newPos
			ed.selectRegionUpdate(ed.CursorPos)
		}
		if !ed.StateIs(states.Sliding) && selMode == events.SelectOne {
			ln := ed.CursorPos.Line
			ch := ed.CursorPos.Char
			if ln != ed.SelectRegion.Start.Line || ch < ed.SelectRegion.Start.Char || ch > ed.SelectRegion.End.Char {
				ed.SelectReset()
			}
		} else {
			ed.selectRegionUpdate(ed.CursorPos)
		}
		if ed.StateIs(states.Sliding) {
			scPos := math32.FromPoint(pt) // already relative to editor
			ed.AutoScroll(scPos)
		} else {
			ed.scrollCursorToCenterIfHidden()
		}
	} else if ed.HasSelection() {
		ln := ed.CursorPos.Line
		ch := ed.CursorPos.Char
		if ln != ed.SelectRegion.Start.Line || ch < ed.SelectRegion.Start.Char || ch > ed.SelectRegion.End.Char {
			ed.SelectReset()
		}
	}
}

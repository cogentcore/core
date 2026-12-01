// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/events"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/text/lines"
	"cogentcore.org/core/text/parse/lexer"
	"cogentcore.org/core/text/spell"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/text/token"
)

// iSpellKeyInput locates the word to spell check based on cursor position and
// the key input, then passes the text region to SpellCheck
func (ed *Editor) iSpellKeyInput(kt events.Event) {
	if !ed.isSpellEnabled(ed.CursorPos) {
		return
	}
	isDoc := ed.Lines.FileInfo().Cat == fileinfo.Doc
	tp := ed.CursorPos
	kf := keymap.Of(kt.KeyChord())
	switch kf {
	case keymap.MoveUp:
		if isDoc {
			ed.spellCheckLineTag(tp.Line)
		}
	case keymap.MoveDown:
		if isDoc {
			ed.spellCheckLineTag(tp.Line)
		}
	case keymap.MoveRight:
		if ed.Lines.IsWordEnd(tp) {
			reg := ed.Lines.WordBefore(tp)
			ed.spellCheck(reg)
			break
		}
		if tp.Char == 0 { // end of line
			tp.Line--
			if tp.Line < 0 {
				tp.Line = 0
			}
			if isDoc {
				ed.spellCheckLineTag(tp.Line) // redo prior line
			}
			tp.Char = ed.Lines.LineLen(tp.Line)
			reg := ed.Lines.WordBefore(tp)
			ed.spellCheck(reg)
			break
		}
		txt := ed.Lines.Line(tp.Line)
		var r rune
		atend := false
		if tp.Char >= len(txt) {
			atend = true
			tp.Char++
		} else {
			r = txt[tp.Char]
		}
		if atend || textpos.IsWordBreak(r, rune(-1)) {
			tp.Char-- // we are one past the end of word
			if tp.Char < 0 {
				tp.Char = 0
			}
			reg := ed.Lines.WordBefore(tp)
			ed.spellCheck(reg)
		}
	case keymap.Enter:
		tp.Line--
		if tp.Line < 0 {
			tp.Line = 0
		}
		if isDoc {
			ed.spellCheckLineTag(tp.Line) // redo prior line
		}
		tp.Char = ed.Lines.LineLen(tp.Line)
		reg := ed.Lines.WordBefore(tp)
		ed.spellCheck(reg)
	case keymap.FocusNext:
		tp.Char-- // we are one past the end of word
		if tp.Char < 0 {
			tp.Char = 0
		}
		reg := ed.Lines.WordBefore(tp)
		ed.spellCheck(reg)
	case keymap.Backspace, keymap.Delete:
		if ed.Lines.IsWordMiddle(ed.CursorPos) {
			reg := ed.Lines.WordAt(ed.CursorPos)
			ed.spellCheck(ed.Lines.Region(reg.Start, reg.End))
		} else {
			reg := ed.Lines.WordBefore(tp)
			ed.spellCheck(reg)
		}
	case keymap.None:
		if unicode.IsSpace(kt.KeyRune()) || unicode.IsPunct(kt.KeyRune()) && kt.KeyRune() != '\'' { // contractions!
			tp.Char-- // we are one past the end of word
			if tp.Char < 0 {
				tp.Char = 0
			}
			reg := ed.Lines.WordBefore(tp)
			ed.spellCheck(reg)
		} else {
			if ed.Lines.IsWordMiddle(ed.CursorPos) {
				reg := ed.Lines.WordAt(ed.CursorPos)
				ed.spellCheck(ed.Lines.Region(reg.Start, reg.End))
			}
		}
	}
}

// spellCheck offers spelling corrections if we are at a word break or other word termination
// and the word before the break is unknown -- returns true if misspelled word found
func (ed *Editor) spellCheck(reg *textpos.Edit) bool {
	if ed.spell == nil {
		return false
	}
	wb := string(reg.ToBytes())
	lwb := lexer.FirstWordApostrophe(wb) // only lookup words
	if len(lwb) <= 2 {
		return false
	}
	widx := strings.Index(wb, lwb) // adjust region for actual part looking up
	ld := len(wb) - len(lwb)
	reg.Region.Start.Char += widx
	reg.Region.End.Char += widx - ld

	sugs, knwn := ed.spell.checkWord(lwb)
	if knwn {
		ed.Lines.RemoveTag(reg.Region.Start, token.TextSpellErr)
		return false
	}
	// fmt.Printf("spell err: %s\n", wb)
	ed.spell.setWord(wb, sugs, reg.Region.Start.Line, reg.Region.Start.Char)
	ed.Lines.RemoveTag(reg.Region.Start, token.TextSpellErr)
	ed.Lines.AddTagEdit(reg, token.TextSpellErr)
	return true
}

// OfferCorrect pops up a menu of possible spelling corrections for the
// word at the current CursorPos, if spelling correction is enabled there
// and the word is misspelled, as the [keymap.Complete] key does.
// Returns false if no menu was shown.
func (ed *Editor) OfferCorrect() bool {
	if !ed.isSpellEnabled(ed.CursorPos) {
		return false
	}
	return ed.offerCorrect()
}

// offerCorrect pops up a menu of possible spelling corrections for word at
// current CursorPos. If no misspelling there or not in spellcorrect mode
// returns false
func (ed *Editor) offerCorrect() bool {
	if ed.spell == nil || ed.ISearch.On || ed.QReplace.On || ed.IsDisabled() {
		return false
	}
	sel := ed.SelectRegion
	if !ed.selectWord() {
		ed.SelectRegion = sel
		return false
	}
	tbe := ed.Selection()
	if tbe == nil {
		ed.SelectRegion = sel
		return false
	}
	ed.SelectRegion = sel
	wb := string(tbe.ToBytes())
	wbn := strings.TrimLeft(wb, " \t")
	if len(wb) != len(wbn) {
		return false // SelectWord captures leading whitespace - don't offer if there is leading whitespace
	}
	sugs, knwn := ed.spell.checkWord(wb)
	if knwn && !ed.spell.isLastLearned(wb) {
		return false
	}
	ed.spell.setWord(wb, sugs, tbe.Region.Start.Line, tbe.Region.Start.Char)

	cpos := ed.charStartPos(ed.CursorPos).ToPoint() // physical location
	cpos.X += 5
	cpos.Y += 10
	ed.spell.show(wb, ed.Scene, cpos)
	return true
}

// cancelCorrect cancels any pending spell correction.
// Call this when new events have moved beyond any prior correction scenario.
func (ed *Editor) cancelCorrect() {
	if ed.spell == nil || ed.ISearch.On || ed.QReplace.On {
		return
	}
	if !ed.Lines.Settings.SpellCorrect {
		return
	}
	ed.spell.cancel()
}

// isSpellEnabled returns true if spelling correction is enabled,
// taking into account given position in text if it is relevant for cases
// where it is only conditionally enabled
func (ed *Editor) isSpellEnabled(pos textpos.Pos) bool {
	if ed.spell == nil || !ed.Lines.Settings.SpellCorrect {
		return false
	}
	switch ed.Lines.FileInfo().Cat {
	case fileinfo.Doc: // not in code!
		return !ed.Lines.InTokenCode(pos)
	case fileinfo.Code:
		return ed.Lines.InComment(pos) || ed.Lines.InLitString(pos)
	default:
		return false
	}
}

// setSpell sets spell correct functions so that spell correct will
// automatically be offered as the user types
func (ed *Editor) setSpell() {
	if ed.spell != nil {
		return
	}
	initSpell()
	ed.spell = newSpell()
	ed.spell.onSelect(func(e events.Event) {
		ed.correctText(ed.spell.correction)
	})
}

// correctText edits the text using the string chosen from the correction menu
func (ed *Editor) correctText(s string) {
	st := textpos.Pos{Line: ed.spell.srcLn, Char: ed.spell.srcCh} // start of word
	ed.Lines.RemoveTag(st, token.TextSpellErr)
	oend := st
	oend.Char += len(ed.spell.word)
	ed.Lines.ReplaceText(st, oend, st, s, lines.ReplaceNoMatchCase)
	ep := st
	ep.Char += len(s)
	ed.SetCursorShow(ep)
}

// SpellCheckLineErrors runs spell check on given line, and returns Lex tags
// with token.TextSpellErr for any misspelled words
func (ed *Editor) SpellCheckLineErrors(ln int) lexer.Line {
	if !ed.Lines.IsValidLine(ln) {
		return nil
	}
	return spell.CheckLexLine(ed.Lines.Line(ln), ed.Lines.HiTags(ln))
}

// spellCheckLineTag runs spell check on given line, and sets Tags for any
// misspelled words and updates markup for that line.
func (ed *Editor) spellCheckLineTag(ln int) {
	if !ed.Lines.IsValidLine(ln) {
		return
	}
	ser := ed.SpellCheckLineErrors(ln)
	ntgs := ed.Lines.AdjustedTags(ln)
	ntgs.DeleteToken(token.TextSpellErr)
	for _, t := range ser {
		ntgs.AddSort(t)
	}
	ed.Lines.SetTags(ln, ntgs)
	ed.Lines.MarkupLines(ln, ln)
	ed.Lines.StartDelayedReMarkup()
}

// spellCheckDelay is the pause in the changes of a document after which
// all of its lines are checked (see [Editor.scheduleSpellCheck]).
var spellCheckDelay = 750 * time.Millisecond

// maxSpellLines is the maximum number of lines of a document that are
// checked as a whole.
const maxSpellLines = 10000

// handleSpellCheck checks the spelling of the whole document when its
// text is set (as when it is opened), shown, or changed.
func (ed *Editor) handleSpellCheck() {
	ed.On(events.Show, func(e events.Event) { ed.scheduleSpellCheck() })
	ed.OnChange(func(e events.Event) { ed.scheduleSpellCheck() })
	ed.OnInput(func(e events.Event) { ed.scheduleSpellCheck() })
}

// scheduleSpellCheck checks the spelling of all of the lines of a document
// after a pause in its changes: the words typed are checked as they are
// ended, but not the text that is set (as a file opened, or the quoted
// message of a reply), pasted, or edited elsewhere. The lines are checked
// in the background, and their tags are set only if there were no changes
// meanwhile. The word being typed at the cursor is not marked until it is
// ended, but keeps its mark if it has one.
func (ed *Editor) scheduleSpellCheck() {
	if ed.spell == nil || ed.Lines == nil || !ed.Lines.Settings.SpellCorrect || ed.IsReadOnly() ||
		ed.Lines.FileInfo().Cat != fileinfo.Doc {
		return
	}
	ed.spellGen++
	gen, lns := ed.spellGen, ed.Lines
	if ed.spellTimer != nil {
		ed.spellTimer.Stop()
	}
	ed.spellTimer = time.AfterFunc(spellCheckDelay, func() {
		if spell.Spell == nil || !ed.AsyncLockIfShown() {
			return
		}
		current := gen == ed.spellGen && ed.Lines == lns
		ed.AsyncUnlock()
		n := lns.NumLines()
		if !current || n > maxSpellLines {
			return
		}
		errs := make([]lexer.Line, n)
		for ln := range n {
			errs[ln] = spell.CheckLexLine(lns.Line(ln), lns.HiTags(ln))
		}
		if !ed.AsyncLockIfShown() {
			return
		}
		defer ed.AsyncUnlock()
		if gen != ed.spellGen || ed.Lines != lns || lns.NumLines() != n {
			return // changed meanwhile
		}
		ed.setSpellTags(errs)
	})
}

// setSpellTags sets the spelling error tags of each line to the given ones,
// from [Editor.scheduleSpellCheck], updating the markup of the lines whose
// tags change.
func (ed *Editor) setSpellTags(errs []lexer.Line) {
	changed := false
	for ln, ser := range errs {
		tags := ed.Lines.AdjustedTags(ln)
		var old, kept lexer.Line
		for _, t := range tags {
			if t.Token.Token == token.TextSpellErr {
				old = append(old, t)
			} else {
				kept = append(kept, t)
			}
		}
		atCursor := func(t lexer.Lex) bool { // the word being typed
			return ln == ed.CursorPos.Line && t.End == ed.CursorPos.Char
		}
		var spell lexer.Line
		for _, t := range ser {
			if !atCursor(t) {
				spell = append(spell, t)
			}
		}
		for _, t := range old {
			if atCursor(t) {
				spell = append(spell, t)
			}
		}
		if sameSpans(old, spell) {
			continue
		}
		for _, t := range spell {
			kept.AddSort(t)
		}
		ed.Lines.SetTags(ln, kept)
		ed.Lines.MarkupLines(ln, ln)
		changed = true
	}
	if changed {
		ed.NeedsRender()
	}
}

// sameSpans returns whether the given tags have the same spans, in any
// order.
func sameSpans(a, b lexer.Line) bool {
	if len(a) != len(b) {
		return false
	}
	for _, t := range a {
		if !slices.ContainsFunc(b, func(u lexer.Lex) bool { return u.Start == t.Start && u.End == t.End }) {
			return false
		}
	}
	return true
}

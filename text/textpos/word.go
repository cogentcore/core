// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textpos

import "unicode"

// RuneIsWordBreak returns true if given rune counts as a word break
// for the purposes of selecting words: space, symbols and punctuation,
// except for the underscore, which is part of words such as snake_case
// identifiers, as in most editors.
func RuneIsWordBreak(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsSymbol(r) || (unicode.IsPunct(r) && r != '_')
}

// IsWordBreak defines what counts as a word break for the purposes of selecting words.
// r1 is the rune in question, r2 is the rune past r1 in the direction you are moving.
// Pass -1 for r2 if there is no rune past r1.
func IsWordBreak(r1, r2 rune) bool {
	if r2 == -1 {
		return RuneIsWordBreak(r1)
	}
	if unicode.IsSpace(r1) || unicode.IsSymbol(r1) {
		return true
	}
	if unicode.IsPunct(r1) && r1 != rune('\'') && r1 != '_' {
		return true
	}
	if unicode.IsPunct(r1) && r1 == rune('\'') {
		return unicode.IsSpace(r2) || unicode.IsSymbol(r2) || unicode.IsPunct(r2)
	}
	return false
}

// WordAt returns the range for a word within given text starting at given
// position index. If the current position is a word break then go to next
// break after the first non-break.
func WordAt(txt []rune, pos int) Range {
	var rg Range
	sz := len(txt)
	if sz == 0 {
		return rg
	}
	if pos < 0 {
		pos = 0
	}
	if pos >= sz {
		pos = sz - 1
	}
	rg.Start = pos
	if !RuneIsWordBreak(txt[rg.Start]) {
		for rg.Start > 0 {
			if RuneIsWordBreak(txt[rg.Start-1]) {
				break
			}
			rg.Start--
		}
		rg.End = pos + 1
		for rg.End < sz {
			if RuneIsWordBreak(txt[rg.End]) {
				break
			}
			rg.End++
		}
		return rg
	}
	// keep the space start -- go to next space..
	rg.End = pos + 1
	for rg.End < sz {
		if !RuneIsWordBreak(txt[rg.End]) {
			break
		}
		rg.End++
	}
	for rg.End < sz {
		if RuneIsWordBreak(txt[rg.End]) {
			break
		}
		rg.End++
	}
	return rg
}

// ForwardWord moves position index forward by words, for given
// number of steps, to the end of each word: past any word breaks
// (see [IsWordBreak]) and then the word after them, reaching the end
// of the text after its last word. Returns the number of steps actually
// moved, given the amount of text available.
func ForwardWord(txt []rune, pos, steps int) (wpos, nstep int) {
	sz := len(txt)
	pos = max(pos, 0)
	if pos >= sz {
		return sz, 0
	}
	// isBreak is whether the rune at i is a word break, going forward
	isBreak := func(i int) bool {
		if i+1 < sz {
			return IsWordBreak(txt[i], txt[i+1])
		}
		return IsWordBreak(txt[i], -1)
	}
	for range steps {
		if pos >= sz {
			break
		}
		ch := pos
		for ch < sz && isBreak(ch) { // if on a wb, go past
			ch++
		}
		for ch < sz && !isBreak(ch) { // now go to the next wb
			ch++
		}
		pos = ch
		nstep++
	}
	return pos, nstep
}

// BackwardWord moves position index backward by words, for given
// number of steps, to the start of each word: past any word breaks
// before it and then the word before them, reaching the start of the
// text before its first word. Returns the number of steps actually
// moved, given the amount of text available.
func BackwardWord(txt []rune, pos, steps int) (wpos, nstep int) {
	sz := len(txt)
	pos = min(pos, sz)
	if pos <= 0 {
		return 0, 0
	}
	// isBreak is whether the rune at i is a word break, going backward
	isBreak := func(i int) bool {
		if i > 0 {
			return IsWordBreak(txt[i], txt[i-1])
		}
		return IsWordBreak(txt[i], -1)
	}
	for range steps {
		if pos <= 0 {
			break
		}
		ch := pos
		for ch > 0 && isBreak(ch-1) { // if after a wb, go past
			ch--
		}
		for ch > 0 && !isBreak(ch-1) { // now go to the start of the word
			ch--
		}
		pos = ch
		nstep++
	}
	return pos, nstep
}

// isWordPartSeparator returns whether the given rune separates word parts
// (see [ForwardWordPart]): a word break or an underscore.
func isWordPartSeparator(r rune) bool {
	return RuneIsWordBreak(r) || r == '_'
}

// isWordPartBoundary returns whether there is a word part boundary in the
// given text before the rune at index i (0 < i < len(txt)), for moving by
// parts of camelCase and snake_case words (see [ForwardWordPart]): between
// a separator and a word rune, between a lower case letter or digit and an
// upper case letter (camel|Case), and before the last upper case letter of
// a run of them that a lower case letter follows (HTTP|Server).
func isWordPartBoundary(txt []rune, i int) bool {
	a, b := txt[i-1], txt[i]
	if isWordPartSeparator(a) != isWordPartSeparator(b) {
		return true
	}
	if (unicode.IsLower(a) || unicode.IsDigit(a)) && unicode.IsUpper(b) {
		return true
	}
	return unicode.IsUpper(a) && unicode.IsUpper(b) && i+1 < len(txt) && unicode.IsLower(txt[i+1])
}

// ForwardWordPart moves position index forward by word parts, for given
// number of steps: like [ForwardWord], except that it also stops within
// camelCase and snake_case words, at the end of each part: camel|Case|,
// HTTP|Server|, snake|_case|. Returns the number of steps actually moved.
func ForwardWordPart(txt []rune, pos, steps int) (wpos, nstep int) {
	sz := len(txt)
	pos = max(pos, 0)
	if pos >= sz {
		return sz, 0
	}
	for range steps {
		if pos >= sz {
			break
		}
		ch := pos
		for ch < sz && isWordPartSeparator(txt[ch]) {
			ch++
		}
		if ch < sz {
			ch++
			for ch < sz && !isWordPartBoundary(txt, ch) {
				ch++
			}
		}
		pos = ch
		nstep++
	}
	return pos, nstep
}

// BackwardWordPart moves position index backward by word parts, for given
// number of steps: like [BackwardWord], except that it also stops within
// camelCase and snake_case words, at the start of each part: |camel|Case,
// |HTTP|Server, |snake_|case. Returns the number of steps actually moved.
func BackwardWordPart(txt []rune, pos, steps int) (wpos, nstep int) {
	pos = min(pos, len(txt))
	if pos <= 0 {
		return 0, 0
	}
	for range steps {
		if pos <= 0 {
			break
		}
		ch := pos
		for ch > 0 && isWordPartSeparator(txt[ch-1]) {
			ch--
		}
		if ch > 0 {
			ch--
			for ch > 0 && !isWordPartBoundary(txt, ch) {
				ch--
			}
		}
		pos = ch
		nstep++
	}
	return pos, nstep
}

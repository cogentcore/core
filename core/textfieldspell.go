// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"unicode"

	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/spell"
	"cogentcore.org/core/text/textpos"
)

var (
	// initSpellOnce makes [InitSpell] set up the spell checker once.
	initSpellOnce sync.Once

	// spellGeneration is incremented when a word is learned or ignored,
	// so that text fields check their words again (see [TextField.SpellCheck]).
	spellGeneration atomic.Int64
)

// InitSpell ensures that the [spell.Spell] spell checker is set up, with
// the user dictionary in the Cogent Core data directory, for text fields
// (see [TextField.SpellCheck]) and text editors. It does not set it up on
// mobile platforms without a native spell checker, where the built-in
// one is too slow.
func InitSpell() {
	initSpellOnce.Do(func() {
		if spell.Spell != nil {
			return
		}
		if !spell.HasNative() && TheApp.Platform().IsMobile() {
			return
		}
		spell.Spell = spell.NewSpell(filepath.Join(TheApp.CogentCoreDataDir(), "user_dict_en_us"))
	})
}

// textFieldSpelling has the misspelled words of the text of a [TextField].
type textFieldSpelling struct {

	// text is the text that was checked.
	text string

	// generation is the [spellGeneration] of the check.
	generation int64

	// misspelled are the ranges of the misspelled words, in runes.
	misspelled []textpos.Range
}

// spellWords returns the words of the given text to check, with their
// ranges: the runs of letters (with apostrophes inside them) that are
// separated from other words by spaces and punctuation, not those that
// are part of a longer run of other characters, as file names, numbers,
// and identifiers (file.txt, x2, snake_case).
func spellWords(txt []rune) (words []string, ranges []textpos.Range) {
	isLetter := func(r rune) bool { return unicode.IsLetter(r) || r == '\'' || r == '’' }
	isSep := func(r rune) bool {
		return unicode.IsSpace(r) || (unicode.IsPunct(r) && r != '_' && r != '.' && r != '/' && r != '\\' && r != '\'' && r != '’' && r != '-' && r != '@') || unicode.IsSymbol(r)
	}
	n := len(txt)
	for i := 0; i < n; {
		if isSep(txt[i]) {
			i++
			continue
		}
		// a token: up to the next separator, or a period or other sentence
		// punctuation followed by a separator or the end
		st := i
		for i < n && !isSep(txt[i]) {
			if (txt[i] == '.' || txt[i] == '-') && (i+1 == n || isSep(txt[i+1])) {
				break
			}
			i++
		}
		ed := i
		if i < n && !isSep(txt[i]) {
			i++ // the final period
		}
		// apostrophes and quotes at the ends are not part of the word
		for st < ed && (txt[st] == '\'' || txt[st] == '’') {
			st++
		}
		for ed > st && (txt[ed-1] == '\'' || txt[ed-1] == '’') {
			ed--
		}
		if ed-st < 2 || !slices.ContainsFunc(txt[st:ed], unicode.IsLetter) {
			continue
		}
		if slices.ContainsFunc(txt[st:ed], func(r rune) bool { return !isLetter(r) }) {
			continue
		}
		words = append(words, string(txt[st:ed]))
		ranges = append(ranges, textpos.Range{Start: st, End: ed})
	}
	return
}

// updateSpelling checks the spelling of the words of the text, if it has
// changed since it was last checked, or words have been learned or ignored.
func (tf *TextField) updateSpelling() {
	sp := &tf.spelling
	gen := spellGeneration.Load()
	txt := string(tf.editText)
	if sp.text == txt && sp.generation == gen && txt != "" {
		return
	}
	sp.text, sp.generation, sp.misspelled = txt, gen, nil
	InitSpell()
	if spell.Spell == nil {
		return
	}
	words, ranges := spellWords(tf.editText)
	if len(words) == 0 {
		return
	}
	for _, bi := range spell.Spell.Misspelled(words) {
		sp.misspelled = append(sp.misspelled, ranges[bi])
	}
}

// misspelledShown returns the ranges of the misspelled words that are
// underlined: all of them, other than the one being typed, which the
// cursor is in or at the end of, while the text field is focused.
func (tf *TextField) misspelledShown() []textpos.Range {
	tf.updateSpelling()
	focused := tf.StateIs(states.Focused) && !tf.IsReadOnly()
	var shown []textpos.Range
	for _, r := range tf.spelling.misspelled {
		if focused && tf.cursorPos >= r.Start && tf.cursorPos <= r.End {
			continue
		}
		shown = append(shown, r)
	}
	return shown
}

// spellText returns the given visible text with the misspelled words in it
// underlined with dots, as in text editors, or the given text if there are none.
func (tf *TextField) spellText(sty *rich.Style, cur []rune, tx rich.Text) rich.Text {
	bad := tf.misspelledShown()
	if len(bad) == 0 {
		return tx
	}
	rs := shapedRunes(cur)
	usty := *sty
	usty.SetDecoration(rich.DottedUnderline)
	var stx rich.Text
	pos := 0
	for _, r := range bad {
		st := max(r.Start-tf.dispRange.Start, pos)
		ed := min(r.End-tf.dispRange.Start, len(cur))
		if st >= ed {
			continue
		}
		if st > pos {
			stx.AddSpan(sty, rs[pos:st])
		}
		stx.AddSpan(&usty, rs[st:ed])
		pos = ed
	}
	if pos == 0 {
		return tx
	}
	if pos < len(rs) {
		stx.AddSpan(sty, rs[pos:])
	}
	return stx
}

// misspelledAt returns the range of the misspelled word at the given rune
// index of the text, if any.
func (tf *TextField) misspelledAt(idx int) (textpos.Range, bool) {
	tf.updateSpelling()
	for _, r := range tf.spelling.misspelled {
		if idx >= r.Start && idx <= r.End {
			return r, true
		}
	}
	return textpos.Range{}, false
}

// spellMenu adds the corrections of the misspelled word at the given
// position (or else at the cursor) to the given context menu, with
// options to learn or ignore it, if [TextField.SpellCheck] is on.
func (tf *TextField) spellMenu(m *Scene, pos image.Point) {
	if !tf.SpellCheck || tf.NoEcho || tf.IsReadOnly() || spell.Spell == nil {
		return
	}
	idx := tf.cursorPos
	if pos != (image.Point{}) && tf.renderVisible != nil {
		idx = tf.pixelToCursor(pos)
	}
	r, ok := tf.misspelledAt(idx)
	if !ok {
		return
	}
	word := string(tf.editText[r.Start:r.End])
	suggests, _ := spell.Spell.CheckWord(word)
	if len(suggests) > 5 {
		suggests = suggests[:5]
	}
	for _, s := range suggests {
		NewButton(m).SetText(s).SetIcon(icons.Spellcheck).OnClick(func(e events.Event) {
			tf.replaceWord(r, word, s)
		})
	}
	if len(suggests) == 0 {
		NewButton(m).SetText("No suggestions").SetEnabled(false)
	}
	NewButton(m).SetText("Learn").SetIcon(icons.Add).SetTooltip(translate.Sprintf("Add %s to the dictionary of the user", word)).OnClick(func(e events.Event) {
		spell.Spell.AddWord(word)
		spell.Spell.SaveUserIfLearn()
		tf.spellChanged()
	})
	NewButton(m).SetText("Ignore").SetIcon(icons.Close).SetTooltip(translate.Sprintf("Ignore %s while the app runs", word)).OnClick(func(e events.Event) {
		spell.Spell.IgnoreWord(word)
		tf.spellChanged()
	})
	NewSeparator(m)
}

// replaceWord replaces the given misspelled word at the given range with
// the given correction, as an edit of the text, if it is still there.
func (tf *TextField) replaceWord(r textpos.Range, word, correction string) {
	if r.End > len(tf.editText) || string(tf.editText[r.Start:r.End]) != word {
		return
	}
	tf.selectRange = r
	tf.cursorPos = r.Start
	tf.insertAtCursor(correction)
	if !tf.StateIs(states.Focused) {
		tf.editDone() // (otherwise done when the focus leaves it)
	}
}

// spellChanged checks the spelling of all text fields again after a word
// is learned or ignored, starting with this one.
func (tf *TextField) spellChanged() {
	spellGeneration.Add(1)
	tf.renderVisible = nil
	tf.NeedsRender()
}

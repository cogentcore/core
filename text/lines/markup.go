// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"slices"
	"time"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/goscript"
	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/parse/lexer"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/text/token"
	"golang.org/x/exp/maps"
)

// setFileInfo sets the syntax highlighting and other parameters
// based on the type of file specified by given [fileinfo.FileInfo].
func (ls *Lines) setFileInfo(info *fileinfo.FileInfo) {
	// the file info is kept, for its language: all of it without a file,
	// and only the type of content with one, keeping that of the file.
	if info != &ls.fileInfo {
		if ls.filename == "" {
			ls.fileInfo = *info
		} else {
			ls.fileInfo.Known = info.Known
			ls.fileInfo.Cat = info.Cat
			ls.fileInfo.Mime = info.Mime
		}
	}
	ls.parseState.SetSrc(string(info.Path), "", info.Known)
	ls.Highlighter.Init(info, &ls.parseState)
	ls.Settings.ConfigKnown(info.Known)
	if ls.numLines() > 0 {
		ls.initialMarkup()
		ls.startDelayedReMarkup()
	}
}

// initialMarkup does the first-pass markup on the file
func (ls *Lines) initialMarkup() {
	if !ls.Highlighter.Has || ls.numLines() == 0 {
		ls.collectLinks()
		ls.layoutViews()
		return
	}
	if goscript.Enabled {
		ls.markupDeferred = true
		ls.collectLinks()
		ls.layoutViews()
		return
	}
	txt := ls.bytes(100)
	if ls.Highlighter.UsingParse() {
		fs := ls.parseState.Done() // initialize
		fs.Src.SetBytes(txt)
	}
	tags, err := ls.markupTags(txt)
	if err == nil {
		ls.markupApplyTags(tags)
	}
}

// startDelayedReMarkup starts a timer for doing markup after an interval.
func (ls *Lines) startDelayedReMarkup() {
	ls.markupDelayMu.Lock()
	defer ls.markupDelayMu.Unlock()

	if !ls.Highlighter.Has || ls.numLines() == 0 || ls.numLines() > maxMarkupLines {
		ls.collectLinks()
		ls.layoutViews()
		return
	}
	if ls.markupDeferred {
		return
	}
	if ls.markupDelayTimer != nil {
		ls.markupDelayTimer.Stop()
		ls.markupDelayTimer = nil
	}
	ls.markupDelayTimer = time.AfterFunc(markupDelay, func() {
		ls.markupDelayMu.Lock()
		ls.markupDelayTimer = nil
		ls.markupDelayMu.Unlock()
		ls.asyncMarkup() // already in a goroutine
	})
}

// StartDeferredMarkup starts the syntax highlighting markup in the background
// if it was deferred until the text is first shown, which is done when running
// in JavaScript (see goscript), where it can take a significant amount of time.
// Views call it when they render the text.
func (ls *Lines) StartDeferredMarkup() {
	ls.Lock()
	if !ls.markupDeferred {
		ls.Unlock()
		return
	}
	ls.markupDeferred = false
	ls.Unlock()
	ls.reMarkup()
}

// stopDelayedReMarkup stops timer for doing markup after an interval
func (ls *Lines) stopDelayedReMarkup() {
	ls.markupDelayMu.Lock()
	defer ls.markupDelayMu.Unlock()

	if ls.markupDelayTimer != nil {
		ls.markupDelayTimer.Stop()
		ls.markupDelayTimer = nil
	}
}

// reMarkup runs re-markup on text in background
func (ls *Lines) reMarkup() {
	if !ls.Highlighter.Has || ls.numLines() == 0 || ls.numLines() > maxMarkupLines {
		return
	}
	ls.stopDelayedReMarkup()
	go ls.asyncMarkup()
}

// asyncMarkup does the markupTags from a separate goroutine.
// Does not start or end with lock, but acquires at end to apply.
func (ls *Lines) asyncMarkup() {
	ls.Lock()
	txt := ls.bytes(0)
	ls.markupEdits = nil // only accumulate after this point; very rare
	ls.Unlock()

	tags, err := ls.markupTags(txt)
	if err != nil {
		return
	}
	ls.Lock()
	ls.markupApplyTags(tags)
	ls.Unlock()
	ls.sendInputAsync()
}

// markupTags generates the new markup tags from the highligher.
// this is a time consuming step, done via asyncMarkup typically.
// does not require any locking.
func (ls *Lines) markupTags(txt []byte) ([]lexer.Line, error) {
	return ls.Highlighter.MarkupTagsAll(txt)
}

// markupApplyEdits applies any edits in markupEdits to the
// tags prior to applying the tags. returns the updated tags.
// For parse-based updates, this is critical for getting full tags
// even if there aren't any markupEdits.
func (ls *Lines) markupApplyEdits(tags []lexer.Line) []lexer.Line {
	edits := ls.markupEdits
	ls.markupEdits = nil
	if ls.Highlighter.UsingParse() {
		pfs := ls.parseState.Done()
		// The types of the symbols of the file can be resolved from its
		// source in another goroutine, under the lock of its symbols.
		pfs.SymsMu.Lock()
		for _, tbe := range edits {
			if tbe.Delete {
				stln := tbe.Region.Start.Line
				edln := tbe.Region.End.Line
				pfs.Src.LinesDeleted(stln, edln)
			} else {
				stln := tbe.Region.Start.Line + 1
				nlns := (tbe.Region.End.Line - tbe.Region.Start.Line)
				pfs.Src.LinesInserted(stln, nlns)
			}
		}
		for ln := range tags { // todo: something weird about this -- not working in test
			tags[ln] = pfs.LexLine(ln) // does clone, combines comments too
		}
		pfs.SymsMu.Unlock()
	} else {
		for _, tbe := range edits {
			if tbe.Delete {
				stln := tbe.Region.Start.Line
				edln := tbe.Region.End.Line
				tags = append(tags[:stln], tags[edln:]...)
			} else {
				stln := tbe.Region.Start.Line + 1
				nlns := (tbe.Region.End.Line - tbe.Region.Start.Line)
				stln = min(stln, len(tags))
				tags = slices.Insert(tags, stln, make([]lexer.Line, nlns)...)
			}
		}
	}
	return tags
}

// markupApplyTags applies given tags to current text
// and sets the markup lines. Must be called under Lock.
func (ls *Lines) markupApplyTags(tags []lexer.Line) {
	tags = ls.markupApplyEdits(tags)
	maxln := min(len(tags), ls.numLines())
	for ln := range maxln {
		ls.hiTags[ln] = tags[ln]
		ls.tags[ln] = ls.adjustedTags(ln)
		mu := highlighting.MarkupLineRich(ls.Highlighter.Style, ls.fontStyle, ls.lines[ln], tags[ln], ls.tags[ln])
		ls.markup[ln] = mu
	}
	ls.collectLinks()
	ls.layoutViews()
}

// collectLinks finds all the links in markup into links.
func (ls *Lines) collectLinks() {
	ls.links = make(map[int][]rich.Hyperlink)
	for ln, mu := range ls.markup {
		lks := mu.GetLinks()
		if len(lks) > 0 {
			ls.links[ln] = lks
		}
	}
}

// layoutViews updates layout of all view lines.
func (ls *Lines) layoutViews() {
	for _, vw := range ls.views {
		ls.layoutViewLines(vw)
	}
}

// markupLines generates markup of given range of lines.
// end is *inclusive* line. Called after edits, under Lock().
// returns true if all lines were marked up successfully.
// Without syntax highlighting, the lines are marked up with their custom
// tags only, as the misspelled words and the diagnostics.
func (ls *Lines) markupLines(st, ed int) bool {
	n := ls.numLines()
	if n == 0 {
		return false
	}
	if ed >= n {
		ed = n - 1
	}
	allgood := true
	for ln := st; ln <= ed; ln++ {
		ltxt := ls.lines[ln]
		var mt lexer.Line
		var err error
		if ls.Highlighter.Has {
			mt, err = ls.Highlighter.MarkupTagsLine(ln, ltxt)
		}
		var mu rich.Text
		if err == nil {
			ls.hiTags[ln] = mt
			mu = highlighting.MarkupLineRich(ls.Highlighter.Style, ls.fontStyle, ltxt, mt, ls.adjustedTags(ln))
			lks := mu.GetLinks()
			if len(lks) > 0 {
				ls.links[ln] = lks
			}
		} else {
			mu = rich.NewText(ls.fontStyle, ltxt)
			allgood = false
		}
		ls.markup[ln] = mu
	}
	for _, vw := range ls.views {
		ls.layoutViewLinesRange(vw, st, ed)
	}
	// Now we trigger a background reparse of everything in a separate parse.FilesState
	// that gets switched into the current.
	return allgood
}

////////  Lines and tags

// linesEdited re-marks-up lines in edit (typically only 1).
func (ls *Lines) linesEdited(tbe *textpos.Edit) {
	if tbe == nil {
		return
	}
	st, ed := tbe.Region.Start.Line, tbe.Region.End.Line
	for ln := st; ln <= ed; ln++ {
		ls.markup[ln] = rich.NewText(ls.fontStyle, ls.lines[ln])
	}
	ls.markupLines(st, ed)
	ls.startDelayedReMarkup()
}

// linesInserted inserts new lines for all other line-based slices
// corresponding to lines inserted in the lines slice.
func (ls *Lines) linesInserted(tbe *textpos.Edit) {
	ls.insertLineSlices(tbe)
	ls.linesEdited(tbe)
}

// insertLineSlices inserts the per-line data for the lines inserted
// in the given edit, after its start line.
func (ls *Lines) insertLineSlices(tbe *textpos.Edit) {
	stln := tbe.Region.Start.Line + 1
	nsz := (tbe.Region.End.Line - tbe.Region.Start.Line)

	ls.markupEdits = append(ls.markupEdits, tbe)
	if nsz > 0 {
		tags := ls.splitTags(tbe)
		ls.markup = slices.Insert(ls.markup, stln, make([]rich.Text, nsz)...)
		ls.tags = slices.Insert(ls.tags, stln, make([]lexer.Line, nsz)...)
		ls.tags[stln-1], ls.tags[stln+nsz-1] = tags[0], tags[1]
		ls.hiTags = slices.Insert(ls.hiTags, stln, make([]lexer.Line, nsz)...)
		ls.virtual = slices.Insert(ls.virtualLinesFor(len(ls.tags)-nsz), stln, make([][]virtualText, nsz)...)

		for _, vw := range ls.views {
			vw.lineToVline = slices.Insert(vw.lineToVline, stln, make([]int, nsz)...)
		}
		if ls.Highlighter.UsingParse() {
			pfs := ls.parseState.Done()
			pfs.SymsMu.Lock() // (see markupApplyEdits)
			pfs.Src.LinesInserted(stln, nsz)
			pfs.SymsMu.Unlock()
		}
	}
}

// linesDeleted deletes lines in Markup corresponding to lines
// deleted in Lines text.
func (ls *Lines) linesDeleted(tbe *textpos.Edit) {
	ls.markupEdits = append(ls.markupEdits, tbe)
	stln := tbe.Region.Start.Line
	edln := tbe.Region.End.Line
	if edln > stln {
		// The slots of the lines from the start line to before the end
		// line are deleted, keeping that of the end line for the joined
		// line (see [Lines.virtualDeleted]), so its markup and tags are
		// set here for its text, before it is marked up again below:
		// otherwise it is shown with the markup of the end line, whose
		// text is only that of its end (as when joining a line with the
		// next, without syntax highlighting).
		tags := ls.joinTags(tbe)
		ls.markup = append(ls.markup[:stln], ls.markup[edln:]...)
		ls.markup[stln] = rich.NewText(ls.fontStyle, ls.lines[stln])
		ls.tags = append(ls.tags[:stln], ls.tags[edln:]...)
		ls.tags[stln] = tags
		ls.hiTags = append(ls.hiTags[:stln], ls.hiTags[edln:]...)
		ls.hiTags[stln] = nil
		if len(ls.virtual) > edln {
			ls.virtual = append(ls.virtual[:stln], ls.virtual[edln:]...)
		}
		// (the views are laid out again from the start line below, as the
		// number of their line starts is not that of the lines)
		if ls.Highlighter.UsingParse() {
			pfs := ls.parseState.Done()
			pfs.SymsMu.Lock() // (see markupApplyEdits)
			pfs.Src.LinesDeleted(stln, edln)
			pfs.SymsMu.Unlock()
		}
	}
	// remarkup of start line:
	st := tbe.Region.Start.Line
	ls.markupLines(st, st)
	ls.startDelayedReMarkup()
}

// splitTags returns the tags of the start line of the given edit that
// inserts lines, before it is applied to them, for that line and for the
// last line of the inserted text: the tags after the start of the insert
// go with the rest of the start line, to the end of the inserted text.
// The tags of the other lines stay with their lines, but a split line kept
// all of its tags at their positions, with the text after them moved to
// another line, until they were set again (as the semantic tokens of a
// language server are, after a delay).
func (ls *Lines) splitTags(tbe *textpos.Edit) [2]lexer.Line {
	var res [2]lexer.Line
	st, ed := tbe.Region.Start, tbe.Region.End
	for _, tg := range ls.adjustedTagsLine(ls.tags[st.Line], st.Line) {
		var ntr *lexer.Lex
		switch {
		case tg.End <= st.Char:
			ntr = res[0].AddLex(tg.Token, tg.Start, tg.End)
		case tg.Start >= st.Char:
			ntr = res[1].AddLex(tg.Token, ed.Char+tg.Start-st.Char, ed.Char+tg.End-st.Char)
		default: // the part on the start line
			ntr = res[0].AddLex(tg.Token, tg.Start, st.Char)
		}
		ntr.Time.Now() // (after the edit)
	}
	return res
}

// joinTags returns the tags of the start line of the given edit that
// deletes lines, before it is applied to them, with those of the rest of
// its end line, which joins the start line (see [Lines.splitTags]).
func (ls *Lines) joinTags(tbe *textpos.Edit) lexer.Line {
	var res lexer.Line
	st, ed := tbe.Region.Start, tbe.Region.End
	for _, tg := range ls.adjustedTagsLine(ls.tags[st.Line], st.Line) {
		if s := min(tg.Start, st.Char); s < min(tg.End, st.Char) {
			res.AddLex(tg.Token, s, min(tg.End, st.Char)).Time.Now()
		}
	}
	for _, tg := range ls.adjustedTagsLine(ls.tags[ed.Line], ed.Line) {
		if s := max(tg.Start, ed.Char); s < max(tg.End, ed.Char) {
			res.AddLex(tg.Token, st.Char+s-ed.Char, st.Char+max(tg.End, ed.Char)-ed.Char).Time.Now()
		}
	}
	return res
}

// adjustedTags updates tag positions for edits, for given list of tags
func (ls *Lines) adjustedTags(ln int) lexer.Line {
	if !ls.isValidLine(ln) {
		return nil
	}
	return ls.adjustedTagsLine(ls.tags[ln], ln)
}

// adjustedTagsLine updates tag positions for edits, for given list of tags
func (ls *Lines) adjustedTagsLine(tags lexer.Line, ln int) lexer.Line {
	sz := len(tags)
	if sz == 0 {
		return nil
	}
	ntags := make(lexer.Line, 0, sz)
	for _, tg := range tags {
		reg := textpos.Region{Start: textpos.Pos{Line: ln, Char: tg.Start}, End: textpos.Pos{Line: ln, Char: tg.End}}
		reg.Time = tg.Time
		reg = ls.undos.AdjustRegion(reg)
		if !reg.IsNil() {
			ntr := ntags.AddLex(tg.Token, reg.Start.Char, reg.End.Char)
			ntr.Time.Now()
		}
	}
	return ntags
}

// lexObjPathString returns the string at given lex, and including prior
// lex-tagged regions that include sequences of PunctSepPeriod and NameTag
// which are used for object paths -- used for e.g., debugger to pull out
// variable expressions that can be evaluated.
func (ls *Lines) lexObjPathString(ln int, lx *lexer.Lex) string {
	if !ls.isValidLine(ln) {
		return ""
	}
	lln := len(ls.lines[ln])
	if lx.End > lln {
		return ""
	}
	stlx := lexer.ObjPathAt(ls.hiTags[ln], lx)
	if stlx.Start >= lx.End {
		return ""
	}
	return string(ls.lines[ln][stlx.Start:lx.End])
}

// hiTagAtPos returns the highlighting (markup) lexical tag at given position
// using current Markup tags, and index, -- could be nil if none or out of range
func (ls *Lines) hiTagAtPos(pos textpos.Pos) (*lexer.Lex, int) {
	if !ls.isValidLine(pos.Line) {
		return nil, -1
	}
	return ls.hiTags[pos.Line].AtPos(pos.Char)
}

// inTokenSubCat returns true if the given text position is marked with lexical
// type in given SubCat sub-category.
func (ls *Lines) inTokenSubCat(pos textpos.Pos, subCat token.Tokens) bool {
	lx, _ := ls.hiTagAtPos(pos)
	return lx != nil && lx.Token.Token.InSubCat(subCat)
}

// inLitString returns true if position is in a string literal
func (ls *Lines) inLitString(pos textpos.Pos) bool {
	return ls.inTokenSubCat(pos, token.LitStr)
}

// inTokenCode returns true if position is in a Keyword,
// Name, Operator, or Punctuation.
// This is useful for turning off spell checking in docs
func (ls *Lines) inTokenCode(pos textpos.Pos) bool {
	lx, _ := ls.hiTagAtPos(pos)
	if lx == nil {
		return false
	}
	return lx.Token.Token.IsCode()
}

func (ls *Lines) braceMatch(pos textpos.Pos) (textpos.Pos, bool) {
	if !ls.isValidPos(pos) {
		return textpos.Pos{}, false
	}
	txt := ls.lines[pos.Line]
	ch := pos.Char
	if ch >= len(txt) {
		return textpos.Pos{}, false
	}
	r := txt[ch]
	if r == '{' || r == '}' || r == '(' || r == ')' || r == '[' || r == ']' {
		return lexer.BraceMatch(ls.lines, ls.hiTags, r, pos, maxScopeLines)
	}
	return textpos.Pos{}, false
}

// linkAt returns a hyperlink at given source position, if one exists,
// nil otherwise. this is fast so no problem to call frequently.
func (ls *Lines) linkAt(pos textpos.Pos) *rich.Hyperlink {
	ll := ls.links[pos.Line]
	if len(ll) == 0 {
		return nil
	}
	for _, l := range ll {
		if l.Range.Contains(pos.Char) {
			return &l
		}
	}
	return nil
}

// nextLink returns the next hyperlink after given source position,
// if one exists, and the line it is on. nil, -1 otherwise.
func (ls *Lines) nextLink(pos textpos.Pos) (*rich.Hyperlink, int) {
	cl := ls.linkAt(pos)
	if cl != nil {
		pos.Char = cl.Range.End
	}
	// the first link starting at or after pos on its line, which is past
	// the current link if pos is in one.
	ll := ls.links[pos.Line]
	for _, l := range ll {
		if l.Range.Start >= pos.Char {
			return &l, pos.Line
		}
	}
	// find next line
	lns := maps.Keys(ls.links)
	slices.Sort(lns)
	for _, ln := range lns {
		if ln <= pos.Line {
			continue
		}
		l := &ls.links[ln][0]
		return l, ln
	}
	return nil, -1
}

// prevLink returns the previous hyperlink before given source position,
// if one exists, and the line it is on. nil, -1 otherwise.
func (ls *Lines) prevLink(pos textpos.Pos) (*rich.Hyperlink, int) {
	cl := ls.linkAt(pos)
	if cl != nil {
		if cl.Range.Start == 0 {
			pos = ls.moveBackward(pos, 1)
		} else {
			pos.Char = cl.Range.Start - 1
		}
	}
	// the last link ending at or before pos on its line
	ll := ls.links[pos.Line]
	for ri := len(ll) - 1; ri >= 0; ri-- {
		l := ll[ri]
		if l.Range.End <= pos.Char {
			return &l, pos.Line
		}
	}
	// find prev line
	lns := maps.Keys(ls.links)
	slices.Sort(lns)
	nl := len(lns)
	for i := nl - 1; i >= 0; i-- {
		ln := lns[i]
		if ln >= pos.Line {
			continue
		}
		ll := ls.links[ln]
		return &ll[len(ll)-1], ln
	}
	return nil, -1
}

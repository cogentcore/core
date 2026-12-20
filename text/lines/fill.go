// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"slices"
	"strings"
	"unicode"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/text/runes"
	"cogentcore.org/core/text/textpos"
)

// FillParagraph rewraps the paragraph containing the given line so that
// its lines are at most width columns wide (counting tabs as
// Settings.TabSize), like fill-paragraph in Emacs or Rewrap in VS Code.
//
// In a line comment (Settings.CommentLine), the paragraph is the run of
// comment lines with the same indent and comment prefix, ending at a
// blank comment line or a line that is indented differently. Lines with
// no space after the comment marker (such as Go directives) and lines
// indented more than one space after it (such as Go doc code blocks)
// are left as is. A list item ("- ", "* ", "+ ", "1. ", "1) ") starts
// a new paragraph, and its continuation lines are indented to the
// item text. Inside a block comment, lines starting with "* " are
// filled the same way. In plain text, Markdown and TeX files, text
// outside comments is filled as well, with paragraphs separated by
// blank lines, headings, fences, tables, quotes and similar lines.
//
// Words are never broken: a word longer than the width gets a line of
// its own. Returns the region of the paragraph after filling, and false
// if the line is not in a paragraph that can be filled.
// The change is one undo step, and an Input event is sent if the text
// changed.
func (ls *Lines) FillParagraph(ln, width int) (textpos.Region, bool) {
	ls.Lock()
	ls.fileModCheck()
	autoSave := ls.batchUpdateStart()
	reg, changed, ok := ls.fillParagraph(ln, width)
	ls.batchUpdateEnd(autoSave)
	if changed && ls.Autosave {
		ls.autoSaves.Go(func() { ls.autoSave() })
	}
	ls.Unlock()
	if changed {
		ls.sendInput()
	}
	return reg, ok
}

// fillParagraph implements [Lines.FillParagraph], returning the new
// paragraph region, whether the text changed, and whether there is a
// paragraph to fill.
func (ls *Lines) fillParagraph(ln, width int) (reg textpos.Region, changed, ok bool) {
	if !ls.isValidLine(ln) {
		return
	}
	fs := ls.fillSyntax()
	info := func(l int) fillLine {
		return fs.parse(ls.lines[l], ls.fillBlockComment(l))
	}
	if fs.text && info(ln).mark == "" && ls.inFence(ln) {
		return
	}
	start, end, ok := fillParagraphLines(info, ln, ls.numLines())
	if !ok {
		return
	}
	paras := make([]fillLine, end-start)
	for i := range paras {
		paras[i] = info(start + i)
	}
	filled := fillWrap(paras, width, ls.Settings.TabSize)
	reg = textpos.Region{Start: textpos.Pos{Line: start}, End: textpos.Pos{Line: start + len(filled) - 1}}
	reg.End.Char = len(filled[len(filled)-1])
	old := ls.lines[start:end]
	if slices.EqualFunc(old, filled, slices.Equal) {
		return reg, false, true
	}
	st := textpos.Pos{Line: start}
	ed := textpos.Pos{Line: end - 1, Char: len(ls.lines[end-1])}
	ls.replaceText(st, ed, st, string(runes.Join(filled, []rune("\n"))), ReplaceNoMatchCase)
	return reg, true, true
}

// inFence returns whether the given line is inside a Markdown code
// fence, based on the number of fence lines before it.
func (ls *Lines) inFence(ln int) bool {
	in := false
	for l := range ln {
		t := runes.TrimLeftFunc(ls.lines[l], unicode.IsSpace)
		if runes.HasPrefix(t, []rune("```")) || runes.HasPrefix(t, []rune("~~~")) {
			in = !in
		}
	}
	return in
}

// fillSyntax returns the comment and text syntax for filling paragraphs
// in this text.
func (ls *Lines) fillSyntax() *fillSyntax {
	fs := &fillSyntax{}
	if cl := strings.TrimSpace(ls.Settings.CommentLine); cl != "" {
		fs.marker = []rune(cl)
	}
	switch ls.fileInfo.Known {
	case fileinfo.Unknown, fileinfo.Markdown, fileinfo.TeX:
		fs.text = true
	}
	return fs
}

// fillBlockComment returns whether lines starting with "* " are comment
// text on the given line: the language has /* */ comments and the line
// is highlighted as a comment.
func (ls *Lines) fillBlockComment(ln int) bool {
	return strings.TrimSpace(ls.Settings.CommentStart) == "/*" && ls.lineCommented(ln)
}

// fillSyntax has the syntax used to find paragraphs to fill.
type fillSyntax struct {
	// marker is the line comment marker, without spaces, if any.
	marker []rune

	// text is whether text outside comments is filled.
	text bool
}

// fillLine is a line parsed for filling paragraphs.
type fillLine struct {
	// prefix is the leading indent, comment marker and spaces
	// before the text.
	prefix []rune

	// text is the text after the prefix, with trailing space removed.
	text []rune

	// mark is the comment marker, or empty for text outside comments.
	mark string

	// gap is the number of spaces between the comment marker and the
	// text, with a tab counting as 8.
	gap int

	// item is the width of the list item marker starting the text,
	// including the space after it, or 0 if this is not a list item.
	item int

	// textual is whether this line has text that can be in a paragraph.
	textual bool
}

// parse returns the given line parsed for filling. If block is true,
// "*" is a comment marker, for block comments.
func (fs *fillSyntax) parse(line []rune, block bool) fillLine {
	fl := fillLine{}
	i := 0
	for i < len(line) && unicode.IsSpace(line[i]) {
		i++
	}
	rest := line[i:]
	var mark []rune
	switch {
	case len(fs.marker) > 0 && runes.HasPrefix(rest, fs.marker):
		mark = fs.marker
	case block && len(rest) > 0 && rest[0] == '*' && (len(rest) == 1 || unicode.IsSpace(rest[1])):
		mark = []rune("*")
	case !fs.text:
		return fl
	}
	j := i + len(mark)
	k := j
	for k < len(line) && unicode.IsSpace(line[k]) {
		k++
	}
	fl.prefix = line[:k]
	fl.text = runes.TrimRightFunc(line[k:], unicode.IsSpace)
	fl.mark = string(mark)
	for _, r := range line[j:k] {
		if r == '\t' {
			fl.gap += 8
		} else {
			fl.gap++
		}
	}
	if len(fl.text) == 0 || (mark != nil && fl.gap == 0) || fillBreak(fl.text) {
		return fl
	}
	fl.textual = true
	fl.item = listItem(fl.text)
	return fl
}

// fillBreak returns whether a line with the given text is never part of
// a paragraph: Markdown headings, fences, tables, quotes, HTML, rules and
// math, and TeX environments and display math.
func fillBreak(text []rune) bool {
	for _, p := range []string{"#", "```", "~~~", "|", ">", "<", "$$", `\begin`, `\end`, `\[`, `\]`} {
		if runes.HasPrefix(text, []rune(p)) {
			return true
		}
	}
	if len(text) >= 3 && (text[0] == '-' || text[0] == '*' || text[0] == '_' || text[0] == '=') {
		return len(runes.TrimFunc(text, func(r rune) bool { return r == text[0] || r == ' ' })) == 0
	}
	return false
}

// listItem returns the width of the list item marker at the start of
// the given text, including the space after it, or 0 if none.
func listItem(text []rune) int {
	if len(text) >= 2 && (text[0] == '-' || text[0] == '*' || text[0] == '+') && text[1] == ' ' {
		return 2
	}
	n := 0
	for n < len(text) && n < 9 && text[n] >= '0' && text[n] <= '9' {
		n++
	}
	if n > 0 && n+1 < len(text) && (text[n] == '.' || text[n] == ')') && text[n+1] == ' ' {
		return n + 2
	}
	return 0
}

// fillParagraphLines returns the lines [start, end) of the paragraph
// containing line ln, using info to parse each of the n lines,
// or false if the line is not in a paragraph that can be filled.
func fillParagraphLines(info func(ln int) fillLine, ln, n int) (start, end int, ok bool) {
	cur := info(ln)
	if !cur.textual {
		return
	}
	cols := len(cur.prefix)
	start = ln
	// Go up to the first line of the paragraph, or its list item.
	head := cur
	for cur.item == 0 && start > 0 {
		p := info(start - 1)
		if !p.textual || p.mark != cur.mark {
			break
		}
		if p.item > 0 {
			if len(p.prefix)+p.item == cols && runes.Equal(p.prefix, cur.prefix[:len(p.prefix)]) {
				start--
				head = p
			}
			break
		}
		if !runes.Equal(p.prefix, cur.prefix) {
			break
		}
		start--
		head = p
	}
	// Only list items and their continuations can have a gap of
	// more than one space after the comment marker: other lines
	// are preformatted.
	if head.mark != "" && head.item == 0 && head.gap != 1 {
		return 0, 0, false
	}
	if head.item == 0 && !runes.Equal(head.prefix, cur.prefix) {
		return 0, 0, false
	}
	// Go down to the last line of the paragraph.
	hang := len(head.prefix) + head.item
	end = start + 1
	for end < n {
		nx := info(end)
		if !nx.textual || nx.item > 0 || nx.mark != head.mark || len(nx.prefix) != hang {
			break
		}
		if !runes.Equal(nx.prefix[:len(head.prefix)], head.prefix) {
			break
		}
		end++
	}
	return start, end, true
}

// fillWrap returns the lines of the given paragraph rewrapped to the
// given width. The first line keeps its prefix, and the other lines
// use the prefix of the second line if any, or else the first prefix
// indented to the text of a list item.
func fillWrap(para []fillLine, width, tabSize int) [][]rune {
	first := para[0].prefix
	var cont []rune
	if len(para) > 1 {
		cont = para[1].prefix
	} else {
		cont = append(slices.Clone(first), []rune(strings.Repeat(" ", para[0].item))...)
	}
	var words [][]rune
	for _, pl := range para {
		for _, w := range strings.Fields(string(pl.text)) {
			words = append(words, []rune(w))
		}
	}
	// A list item marker stays with the word after it.
	if para[0].item > 0 && len(words) > 1 {
		words[1] = append(append(words[0], ' '), words[1]...)
		words = words[1:]
	}
	var out [][]rune
	line := slices.Clone(first)
	n := 0 // words on the line
	col := fillCols(line, tabSize)
	for _, w := range words {
		if n > 0 && col+1+len(w) > width {
			out = append(out, line)
			line = slices.Clone(cont)
			col = fillCols(line, tabSize)
			n = 0
		}
		if n > 0 {
			line = append(line, ' ')
			col++
		}
		line = append(line, w...)
		col += len(w)
		n++
	}
	return append(out, line)
}

// fillCols returns the number of columns taken by the given text,
// with tabs to the next multiple of tabSize.
func fillCols(text []rune, tabSize int) int {
	col := 0
	for _, r := range text {
		if r == '\t' && tabSize > 0 {
			col += tabSize - col%tabSize
		} else {
			col++
		}
	}
	return col
}

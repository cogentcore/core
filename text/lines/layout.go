// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"fmt"
	"log/slog"
	"slices"
	"unicode"

	"cogentcore.org/core/base/slicesx"
	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textpos"
)

// layoutViewLines performs view-specific layout of all lines of current lines markup.
// This manages its own memory allocation, so it can be called on a new view.
// It must be called after any update to the source text or view layout parameters.
func (ls *Lines) layoutViewLines(vw *view) {
	n := len(ls.markup)
	if n == 0 {
		return
	}
	vw.markup = vw.markup[:0]
	vw.vlineStarts = vw.vlineStarts[:0]
	vw.lineToVline = slicesx.SetLength(vw.lineToVline, n)
	nln := 0
	for ln, mu := range ls.markup {
		muls, vst := ls.layoutViewLine(vw, ln, ls.lines[ln], mu)
		vw.lineToVline[ln] = len(vw.vlineStarts)
		vw.markup = append(vw.markup, muls...)
		vw.vlineStarts = append(vw.vlineStarts, vst...)
		nln += len(vst)
	}
	vw.viewLines = nln
}

// layoutViewLinesFrom updates the layout of the view lines from the
// given source line onward, keeping the layout of the lines before it,
// which must not have changed.
func (ls *Lines) layoutViewLinesFrom(vw *view, start int) {
	n := len(ls.markup)
	if start <= 0 || n == 0 || start > len(vw.lineToVline) {
		ls.layoutViewLines(vw)
		return
	}
	vst := len(vw.vlineStarts)
	if start < len(vw.lineToVline) {
		vst = vw.lineToVline[start]
	}
	vw.markup = vw.markup[:vst]
	vw.vlineStarts = vw.vlineStarts[:vst]
	vw.lineToVline = slicesx.SetLength(vw.lineToVline, n)
	for ln := start; ln < n; ln++ {
		muls, vst := ls.layoutViewLine(vw, ln, ls.lines[ln], ls.markup[ln])
		vw.lineToVline[ln] = len(vw.vlineStarts)
		vw.markup = append(vw.markup, muls...)
		vw.vlineStarts = append(vw.vlineStarts, vst...)
	}
	vw.viewLines = len(vw.vlineStarts)
}

// layoutViewLinesRange updates the layout of the given range of source
// lines (inclusive) in the given view, after their markup changed, keeping
// the layout of the other lines, unless the number of view lines of the
// range changed, in which case the lines after it are laid out again too.
// This makes the markup of single lines, such as for tags, fast.
func (ls *Lines) layoutViewLinesRange(vw *view, st, ed int) {
	n := len(ls.markup)
	if st < 0 || st > ed || ed >= n || len(vw.lineToVline) != n || len(vw.vlineStarts) != vw.viewLines || len(vw.markup) != vw.viewLines {
		ls.layoutViewLinesFrom(vw, max(st, 0))
		return
	}
	vst := vw.lineToVline[st]
	ved := vw.viewLines // view lines of the range: [vst, ved)
	if ed+1 < n {
		ved = vw.lineToVline[ed+1]
	}
	// The layout of the other lines is kept only if it is of their lines
	// now: after lines are inserted or deleted, the view lines after them
	// are of their previous line numbers, so they are all laid out again.
	if vw.viewLines == 0 || vst < 0 || vst > ved || ved > vw.viewLines || vw.vlineStarts[min(vst, vw.viewLines-1)].Line != st || (ved < vw.viewLines && vw.vlineStarts[ved].Line != ed+1) {
		ls.layoutViewLinesFrom(vw, st)
		return
	}
	var muls []rich.Text
	var starts []textpos.Pos
	vls := make([]int, 0, ed-st+1) // the first view line of each line
	for ln := st; ln <= ed; ln++ {
		mu, vs := ls.layoutViewLine(vw, ln, ls.lines[ln], ls.markup[ln])
		vls = append(vls, vst+len(starts))
		muls = append(muls, mu...)
		starts = append(starts, vs...)
	}
	if len(starts) != ved-vst {
		ls.layoutViewLinesFrom(vw, st)
		return
	}
	copy(vw.markup[vst:ved], muls)
	copy(vw.vlineStarts[vst:ved], starts)
	copy(vw.lineToVline[st:ed+1], vls)
}

// layoutViewLine performs layout and line wrapping on the given text,
// for given view text, with the given markup rich.Text.
// The layout is implemented in the markup that is returned.
// This clones and then modifies the given markup rich text.
// Any [VirtualText] for the view is included, so the returned
// view line starts are in display chars (see [Lines.srcToDisplay]).
func (ls *Lines) layoutViewLine(vw *view, ln int, txt []rune, mu rich.Text) ([]rich.Text, []textpos.Pos) {
	mu = ls.markupOfText(ln, txt, mu)
	width := vw.width
	txt, mu, forced := ls.displayLine(vw, ln, txt, mu)
	n := len(txt)
	sp := textpos.Pos{Line: ln, Char: 0} // source startinng position
	vst := []textpos.Pos{sp}             // start with this line
	// The spans of the markup are split at the rune indexes in splits, and
	// the lines start at the spans that start at the indexes in breaks,
	// once all of them are known (both increase), as the spans are split
	// in one pass: splitting them in place as it goes, and finding the span
	// of each index from the start, made the layout of a long line take a
	// time of the square of its length (#889).
	var splits, breaks []int
	starts := newSpanStarts(mu)
	isStart := func(i int) bool {
		return starts.is(i) || (len(splits) > 0 && splits[len(splits)-1] == i)
	}
	split := func(i int) {
		if !isStart(i) {
			splits = append(splits, i)
		}
	}
	clen := 0 // current line length so far
	start := true
	prevWasTab := false
	i := 0
	for i < n {
		if len(forced) > 0 && i >= forced[0] { // next line of multi-line virtual text
			forced = forced[1:]
			clen = 0
			start = false
			prevWasTab = false
			if i > sp.Char || len(vst) == 0 {
				sp.Char = i
				vst = append(vst, sp)
				split(i)
				breaks = append(breaks, i)
			}
			continue
		}
		r := txt[i]
		switch {
		case start && r == '\t':
			clen += ls.Settings.TabSize
			split(i) // each tab gets its own
			prevWasTab = true
			i++
		case r == '\t':
			tp := (clen / 8) + 1
			tp *= 8
			clen = tp
			split(i)
			prevWasTab = true
			i++
		case unicode.IsSpace(r):
			start = false
			clen++
			if prevWasTab {
				split(i)
			}
			prevWasTab = false
			i++
		default:
			start = false
			if prevWasTab {
				split(i)
			}
			prevWasTab = false
			ns := NextSpace(txt, i)
			if len(forced) > 0 && forced[0] < ns {
				ns = forced[0]
			}
			wlen := textCells(txt[i:ns])       // width of word, in cells
			if clen+wlen > width && clen > 0 { // need to wrap
				clen = 0
				sp.Char = i
				vst = append(vst, sp)
				split(i)
				breaks = append(breaks, i)
			}
			if clen+wlen > width { // break the word, where it fills a line
				for bp := i; bp < ns; bp++ {
					w := RuneWidth(txt[bp])
					if clen+w > width && clen > 0 {
						split(bp)
						breaks = append(breaks, bp)
						sp.Char = bp
						vst = append(vst, sp)
						clen = 0
					}
					clen += w
				}
			} else {
				clen += wlen
			}
			i = ns
		}
	}
	lt, spanAt := splitSpans(mu, splits)
	if len(breaks) == 0 {
		return []rich.Text{lt}, vst
	}
	muls := make([]rich.Text, 0, len(breaks)+1)
	last := 0
	ltn := len(lt)
	for _, bi := range breaks {
		si := spanAt(bi)
		if si < 0 {
			fmt.Println("lines.layout si < 0")
			continue
		}
		if si < last || si > ltn {
			continue
		}
		muls = append(muls, lt[last:si])
		last = si
	}
	muls = append(muls, lt[last:])
	return muls, vst
}

// spanStarts has the rune indexes at which the spans of a text with runes
// start, to find whether increasing indexes are at the start of a span.
type spanStarts struct {
	starts []int
	k      int
}

func newSpanStarts(tx rich.Text) *spanStarts {
	ss := &spanStarts{}
	ci := 0
	for _, s := range tx {
		_, rn := rich.SpanLen(s)
		if rn > 0 {
			ss.starts = append(ss.starts, ci)
		}
		ci += rn
	}
	return ss
}

// is returns whether the given index, which is not less than the one
// before, is the start of a span.
func (ss *spanStarts) is(i int) bool {
	for ss.k < len(ss.starts) && ss.starts[ss.k] < i {
		ss.k++
	}
	return ss.k < len(ss.starts) && ss.starts[ss.k] == i
}

// splitSpans returns a copy of the given text with its spans split at the
// given increasing rune indexes (each piece with the style of its span), and
// a function that returns the index of the span with runes that starts at
// a given rune index (for increasing indexes), or -1 if there is none, as
// [rich.Text.Index] does after [rich.Text.SplitSpan].
func splitSpans(tx rich.Text, at []int) (rich.Text, func(i int) int) {
	lt := make(rich.Text, 0, len(tx)+len(at))
	var pos, idx []int // the starts of the spans with runes, and their indexes
	ci := 0
	ai := 0
	for _, s := range tx {
		sn, rn := rich.SpanLen(s)
		if rn == 0 {
			lt = append(lt, slices.Clone(s))
			continue
		}
		for ai < len(at) && at[ai] <= ci {
			ai++
		}
		st := 0 // the start of the current piece, in the runes of the span
		for ai < len(at) && at[ai] < ci+rn {
			ed := at[ai] - ci
			nr := slices.Clone(s[:sn])
			pos, idx = append(pos, ci+st), append(idx, len(lt))
			lt = append(lt, append(nr, s[sn+st:sn+ed]...))
			st = ed
			ai++
		}
		nr := slices.Clone(s[:sn])
		pos, idx = append(pos, ci+st), append(idx, len(lt))
		lt = append(lt, append(nr, s[sn+st:sn+rn]...))
		ci += rn
	}
	k := 0
	spanAt := func(i int) int {
		for k < len(pos) && pos[k] < i {
			k++
		}
		if k < len(pos) && pos[k] == i {
			return idx[k]
		}
		return -1
	}
	return lt, spanAt
}

// markupOfText returns the given markup of the given line if it is of its
// text, as it must be, or else, as a failsafe, the plain text, so that the
// text is always shown, logging the error: the markup is set from the text
// after each edit, and after it is highlighted (as of other text, the markup
// of the line after a joined line was shown for it, without its start).
// The markup of a line longer than [highlighting.MaxLineLen] is of its
// start only, after which the rest of it is added as plain text.
func (ls *Lines) markupOfText(ln int, txt []rune, mu rich.Text) rich.Text {
	i := 0
	ok := true
	for _, sp := range mu {
		if len(sp) == 0 {
			continue
		}
		sn, rn := rich.SpanLen(sp)
		if i+rn > len(txt) || !slices.Equal(sp[sn:sn+rn], txt[i:i+rn]) {
			ok = false
			break
		}
		i += rn
	}
	if ok && i == len(txt) {
		return mu
	}
	if ok && i == highlighting.MaxLineLen { // the markup of the start of a long line
		mu = slices.Clip(mu)
		return *mu.AddSpan(ls.fontStyle, txt[i:])
	}
	mj := mu.Join()
	slog.Error("lines: the markup of a line is not of its text, so it is shown as plain text", "line", ln, "text", string(txt[:min(len(txt), 200)]), "markup", string(mj[:min(len(mj), 200)]))
	return rich.NewText(ls.fontStyle, txt)
}

func NextSpace(txt []rune, pos int) int {
	n := len(txt)
	for i := pos; i < n; i++ {
		r := txt[i]
		if unicode.IsSpace(r) {
			return i
		}
	}
	return n
}

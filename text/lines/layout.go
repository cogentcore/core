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
	lt := mu.Clone()
	n := len(txt)
	sp := textpos.Pos{Line: ln, Char: 0} // source startinng position
	vst := []textpos.Pos{sp}             // start with this line
	breaks := []int{}                    // line break indexes into lt spans
	clen := 0                            // current line length so far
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
				if si := lt.SplitSpan(i); si >= 0 {
					breaks = append(breaks, si)
				}
			}
			continue
		}
		r := txt[i]
		si, sn, ri := lt.Index(i)
		startOfSpan := sn == ri
		// fmt.Printf("\n####\n%d\tclen:%d\tsi:%dsn:%d\tri:%d\t%v %v, sisrc: %q txt: %q\n", i, clen, si, sn, ri, startOfSpan, prevWasTab, string(lt[si][ri:]), string(txt[i:min(i+5, n)]))
		switch {
		case start && r == '\t':
			clen += ls.Settings.TabSize
			if !startOfSpan {
				lt.SplitSpan(i) // each tab gets its own
			}
			prevWasTab = true
			i++
		case r == '\t':
			tp := (clen / 8) + 1
			tp *= 8
			clen = tp
			if !startOfSpan {
				lt.SplitSpan(i)
			}
			prevWasTab = true
			i++
		case unicode.IsSpace(r):
			start = false
			clen++
			if prevWasTab && !startOfSpan {
				lt.SplitSpan(i)
			}
			prevWasTab = false
			i++
		default:
			start = false
			didSplit := false
			if prevWasTab && !startOfSpan {
				lt.SplitSpan(i)
				didSplit = true
				si++
			}
			prevWasTab = false
			ns := NextSpace(txt, i)
			if len(forced) > 0 && forced[0] < ns {
				ns = forced[0]
			}
			wlen := textCells(txt[i:ns]) // width of word, in cells
			// fmt.Println("word at:", i, "ns:", ns, string(txt[i:ns]))
			if clen+wlen > width && clen > 0 { // need to wrap
				clen = 0
				sp.Char = i
				vst = append(vst, sp)
				if !startOfSpan && !didSplit {
					lt.SplitSpan(i)
					si++
				}
				if si < 0 {
					fmt.Println("lines.layout si < 0")
				} else {
					breaks = append(breaks, si)
				}
			}
			if clen+wlen > width { // break the word, where it fills a line
				for bp := i; bp < ns; bp++ {
					w := RuneWidth(txt[bp])
					if clen+w > width && clen > 0 {
						si, sn, ri := lt.Index(bp)
						if sn != ri { // not start of span already
							lt.SplitSpan(bp)
							si++
						}
						if si < 0 {
							fmt.Println("lines.layout si < 0")
						} else {
							breaks = append(breaks, si)
						}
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
	nb := len(breaks)
	if nb == 0 {
		return []rich.Text{lt}, vst
	}
	muls := make([]rich.Text, 0, nb+1)
	last := 0
	ltn := len(lt)
	for _, si := range breaks {
		if si < last || si > ltn {
			continue
		}
		muls = append(muls, lt[last:si])
		last = si
	}
	muls = append(muls, lt[last:])
	return muls, vst
}

// markupOfText returns the given markup of the given line if it is of its
// text, as it must be, or else, as a failsafe, the plain text, so that the
// text is always shown, logging the error: the markup is set from the text
// after each edit, and after it is highlighted (as of other text, the markup
// of the line after a joined line was shown for it, without its start).
// The markup of a line longer than [highlighting.MaxLineLen] is of its
// start only.
func (ls *Lines) markupOfText(ln int, txt []rune, mu rich.Text) rich.Text {
	mt := txt[:min(len(txt), highlighting.MaxLineLen)]
	i := 0
	ok := true
	for _, sp := range mu {
		if len(sp) == 0 {
			continue
		}
		sn, rn := rich.SpanLen(sp)
		if i+rn > len(mt) || !slices.Equal(sp[sn:sn+rn], mt[i:i+rn]) {
			ok = false
			break
		}
		i += rn
	}
	if ok && i == len(mt) {
		return mu
	}
	slog.Error("lines: the markup of a line is not of its text, so it is shown as plain text", "line", ln, "text", string(txt), "markup", string(mu.Join()))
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

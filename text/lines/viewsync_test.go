// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"bytes"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"

	"cogentcore.org/core/base/slicesx"
	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/parse/lexer"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/text/token"
	"github.com/stretchr/testify/require"
)

// checkViewSync checks that the view lines of each source line, joined,
// are the text of the line, and that the starts of its view lines are in
// the line, in order: otherwise the editor shows other text than that of
// the lines (as the start of a line missing, after typing at its end).
func checkViewSync(t *testing.T, ls *Lines, vid int, step string) {
	t.Helper()
	ls.Lock()
	defer ls.Unlock()
	vw := ls.view(vid)
	n := ls.numLines()
	require.Len(t, vw.lineToVline, n, step)
	require.Len(t, vw.markup, vw.viewLines, step)
	require.Len(t, vw.vlineStarts, vw.viewLines, step)
	for ln := range n {
		vst := vw.lineToVline[ln]
		ved := vw.viewLines
		if ln+1 < n {
			ved = vw.lineToVline[ln+1]
		}
		require.Less(t, vst, ved, "%s: line %d has view lines", step, ln)
		var sb strings.Builder
		for vl := vst; vl < ved; vl++ {
			require.Equal(t, ln, vw.vlineStarts[vl].Line, "%s: view line %d of line %d", step, vl, ln)
			if vl > vst {
				require.Greater(t, vw.vlineStarts[vl].Char, vw.vlineStarts[vl-1].Char, "%s: view line starts of line %d", step, ln)
			}
			sb.WriteString(string(vw.markup[vl].Join()))
		}
		dtxt, _, _ := ls.displayLine(vw, ln, ls.lines[ln], ls.markup[ln])
		require.Equal(t, string(dtxt), sb.String(), "%s: view lines of line %d", step, ln)
	}
}

// TestViewSyncFuzz makes random edits to Markdown text, mostly typing at
// the ends of lines, so that lines wrap to more view lines, with the
// markup in the background applied as it is done, and checks after each
// edit and markup that the view lines are those of the text.
func TestViewSyncFuzz(t *testing.T) {
	prev := markupDelay
	markupDelay = 5 * time.Millisecond
	defer func() { markupDelay = prev }()
	var logBuf syncBuffer // (the markup is done in other goroutines)
	prevLog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelError})))
	defer func() {
		slog.SetDefault(prevLog)
		require.NotContains(t, logBuf.String(), "the markup of a line is not of its text", "the failsafe of the markup is not needed")
	}()
	words := []string{"the", "a", "message", "**bold**", "_it_", "`code`", "link", "[x](http://a.b)", "#", "-", "longerwordhere", "\t", "  "}
	for seed := range 40 {
		rnd := rand.New(rand.NewSource(int64(seed)))
		src := "Hello there,\n\nThis is a line.\n- item one\n\nBest,\nR\n"
		fname := "mail.md"
		if seed%2 == 1 {
			fname = "notes.zzq" // without syntax highlighting
		}
		ls, vid := NewLinesFromBytes(fname, 30+rnd.Intn(20), []byte(src))
		vid2 := ls.NewView(20 + rnd.Intn(40)) // another editor of the text
		checkViewSync(t, ls, vid, fmt.Sprintf("seed %d: start", seed))
		checkViewSync(t, ls, vid2, fmt.Sprintf("seed %d: start (view 2)", seed))
		var oldTags []lexer.Line // spelling tags of the lines before edits
		for step := range 200 {
			ls.Lock()
			nl := ls.numLines()
			ln := rnd.Intn(nl)
			llen := len(ls.lines[ln])
			ls.Unlock()
			what := ""
			switch r := rnd.Intn(20); {
			case r < 14: // type at the end of the line, one char at a time
				w := words[rnd.Intn(len(words))]
				if rnd.Intn(3) > 0 {
					w = " " + w
				}
				compose := rnd.Intn(4) == 0 // an input method shows each char first
				for i, c := range w {
					p := textpos.Pos{Line: ln, Char: llen + i}
					if compose {
						ls.SetVirtualText("ime", vid, VirtualText{Pos: p, Text: rich.NewText(ls.fontStyle, []rune{c, 'x'})})
						checkViewSync(t, ls, vid, fmt.Sprintf("seed %d step %d: composing %q", seed, step, c))
						ls.ClearVirtualText("ime", vid)
					}
					ls.InsertText(p, []rune{c})
				}
				what = fmt.Sprintf("type %q at end of line %d", w, ln)
			case r < 16 && rnd.Intn(2) == 0 && llen > 2: // new line in the middle, as Enter
				ls.InsertText(textpos.Pos{Line: ln, Char: rnd.Intn(llen)}, []rune("\n"))
				what = fmt.Sprintf("newline in line %d", ln)
			case r < 16: // new line at the end
				ls.InsertText(textpos.Pos{Line: ln, Char: llen}, []rune("\n"))
				what = fmt.Sprintf("newline at end of line %d", ln)
			case r < 17 && ln+1 < nl: // join the next line (Delete at the end)
				ls.DeleteText(textpos.Pos{Line: ln, Char: llen}, textpos.Pos{Line: ln + 1, Char: 0})
				what = fmt.Sprintf("join line %d with the next", ln)
			case r < 18 && llen > 0: // delete the last char
				ls.DeleteText(textpos.Pos{Line: ln, Char: llen - 1}, textpos.Pos{Line: ln, Char: llen})
				what = fmt.Sprintf("backspace at end of line %d", ln)
			case r < 19 && llen > 2: // type in the middle
				ls.InsertText(textpos.Pos{Line: ln, Char: llen / 2}, []rune(" mid "))
				what = fmt.Sprintf("type in middle of line %d", ln)
			case r < 19 && rnd.Intn(2) == 0: // a width change, as of a scroll bar
				ls.SetWidth(vid, 25+rnd.Intn(30))
				what = "width"
			case r < 19: // spelling tags, of the text now or before
				tags := ls.AdjustedTags(ln)
				if llen > 3 {
					tags.AddLex(token.KeyToken{Token: token.TextSpellErr}, 0, min(llen, 3+rnd.Intn(llen)))
				}
				if len(oldTags) > ln && rnd.Intn(2) == 0 {
					tags = oldTags[ln] // computed before the edits since
				}
				oldTags = slicesx.SetLength(oldTags, ls.NumLines())
				oldTags[ln] = tags
				ls.SetTags(ln, tags)
				ls.MarkupLines(ln, ln)
				what = fmt.Sprintf("spelling tags of line %d", ln)
			default: // wait for the markup in the background
				time.Sleep(time.Duration(rnd.Intn(15)) * time.Millisecond)
				what = "wait"
			}
			checkViewSync(t, ls, vid, fmt.Sprintf("seed %d step %d: %s", seed, step, what))
			checkViewSync(t, ls, vid2, fmt.Sprintf("seed %d step %d: %s (view 2)", seed, step, what))
		}
		time.Sleep(20 * time.Millisecond) // the last markup
		checkViewSync(t, ls, vid, fmt.Sprintf("seed %d: end", seed))
	}
}

// TestJoinWithoutHighlighting tests that joining a line with the next one,
// in text without syntax highlighting (as Markdown in Cogent Mail, which
// has neither its parser nor a lexer for it), shows the whole joined line:
// its view lines showed only the part from the next line, as its markup
// was left as that of the next line (see [Lines.linesDeleted]).
func TestJoinWithoutHighlighting(t *testing.T) {
	line := "Dimensions:140L 6'6\" / 198cm 33\" / 84cm 4 3/5\" / 11.7cm"
	ls, vid := NewLinesFromBytes("notes.zzq", 119, []byte("Hi,\n\n"+line+"\n\nThanks.\n"))
	require.False(t, ls.Highlighter.Has, "no highlighting")
	ls.InsertText(textpos.Pos{Line: 2, Char: 11}, []rune("\n")) // Enter after "Dimensions:"
	require.Empty(t, ls.ViewSyncErrors(vid, 0, 100), "split")
	ls.DeleteText(textpos.Pos{Line: 2, Char: 11}, textpos.Pos{Line: 3, Char: 0}) // and Delete at its end
	require.Equal(t, line, string(ls.Line(2)))
	require.Empty(t, ls.ViewSyncErrors(vid, 0, 100), "joined")
	checkViewSync(t, ls, vid, "joined")
}

// TestMarkupFailsafe tests that a line whose markup is not of its text is
// shown as its plain text, logging the error, and that the markup of a
// line longer than the maximum, which is of its start only, is kept.
func TestMarkupFailsafe(t *testing.T) {
	var buf bytes.Buffer
	prevLog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prevLog)

	ls, vid := NewLinesFromBytes("notes.md", 40, []byte("one\ntwo three\n"))
	ls.Lock()
	ls.markup[1] = rich.NewText(ls.fontStyle, []rune("stale"))
	ls.layoutViewLines(ls.view(vid))
	ls.Unlock()
	require.Contains(t, buf.String(), "the markup of a line is not of its text")
	checkViewSync(t, ls, vid, "plain text")

	buf.Reset()
	long := strings.Repeat("x", highlighting.MaxLineLen+10)
	ls.SetText([]byte("a\n" + long + "\n"))
	ls.Lock()
	require.Equal(t, highlighting.MaxLineLen, ls.markup[1].Len(), "the start of a long line")
	ls.layoutViewLines(ls.view(vid))
	ls.Unlock()
	require.Empty(t, buf.String(), "nothing logged for a long line")
}

// syncBuffer is a [bytes.Buffer] that can be written from goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (sb *syncBuffer) Write(p []byte) (int, error) {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return sb.buf.Write(p)
}

func (sb *syncBuffer) String() string {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return sb.buf.String()
}

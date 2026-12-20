// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLayoutViewLinesRange tests that the layout of a range of lines
// after their markup changes is that of all of the lines.
func TestLayoutViewLinesRange(t *testing.T) {
	src := "package main\n\nfunc main() {\n\tx := 1\n\tfmt.Println(x, \"a long string that wraps around\")\n}\n"
	ls, vid := NewLinesFromBytes("dummy.go", 20, []byte(src))
	ls.SetVirtualText("inlay", -1, VirtualText{Pos: textpos.Pos{Line: 3, Char: 2}, Text: rich.NewText(rich.NewStyle(), []rune(" int"))})
	ls.Lock()
	defer ls.Unlock()
	vw := ls.view(vid)
	// check compares the layout of the view with a full layout
	check := func(what string) {
		t.Helper()
		got := *vw
		got.markup, got.vlineStarts, got.lineToVline = append([]rich.Text{}, vw.markup...), append([]textpos.Pos{}, vw.vlineStarts...), append([]int{}, vw.lineToVline...)
		ls.layoutViewLines(vw)
		assert.Equal(t, vw.vlineStarts, got.vlineStarts, what)
		assert.Equal(t, vw.lineToVline, got.lineToVline, what)
		assert.Equal(t, vw.viewLines, got.viewLines, what)
		assert.Equal(t, len(vw.markup), len(got.markup), what)
		for i := range vw.markup {
			assert.Equal(t, vw.markup[i].Join(), got.markup[i].Join(), what)
		}
	}
	for ln := range ls.numLines() {
		ls.markupLines(ln, ln)
		check("the markup of a line")
	}
	// a line that wraps into more view lines, which moves the lines after it
	ls.lines[3] = []rune("\tx := 1 + 2 + 3 + 4 + 5 + 6")
	ls.markupLines(3, 3)
	check("a line with more view lines")
	ls.lines[3] = []rune("\tx := 1")
	ls.markupLines(2, 4)
	check("a range of lines with fewer view lines")
}

// TestLayoutLongLine tests the layout of a long line without spaces, as
// minified JSON, longer than [highlighting.MaxLineLen], with the spans of
// its highlighting: all of its text is in its view lines, which fill the
// width, and the time of its layout is not of the square of its length
// (it was minutes for a line of a few MB; #889).
func TestLayoutLongLine(t *testing.T) {
	// a line that is highlighted (with at most 1024 tags), and one that is too long for that
	for _, size := range []int{2000, 2 * highlighting.MaxLineLen} {
		var sb strings.Builder
		sb.WriteString("[")
		for i := 0; sb.Len() < size; i++ {
			fmt.Fprintf(&sb, `{"id":%d,"name":"item-%d","tags":["a","b"]},`, i, i)
		}
		sb.WriteString("{}]\n")
		src := []rune(sb.String())
		txt := src[:len(src)-1]
		width := 80
		ls, vid := NewLinesFromBytes("long.json", width, []byte(string(src)))
		ls.Lock()
		vw := ls.view(vid)
		require.True(t, ls.Highlighter.Has)
		tags, err := ls.markupTags(ls.bytes(0))
		require.NoError(t, err)
		st := time.Now()
		ls.markupApplyTags(tags)
		ls.layoutViewLines(vw)
		assert.Less(t, time.Since(st), 5*time.Second)
		var all []rune
		nv := 0
		spans := 0
		for i, mu := range vw.markup {
			if vw.vlineStarts[i].Line != 0 {
				break
			}
			lt := mu.Join()
			assert.Equal(t, vw.vlineStarts[i].Char, len(all), "the start of view line %d", i)
			if i < len(txt)/width-1 {
				assert.Equal(t, width, len(lt), "the length of view line %d", i)
			}
			all = append(all, lt...)
			spans += len(mu)
			nv++
		}
		assert.Equal(t, string(txt), string(all))
		assert.Equal(t, (len(txt)+width-1)/width, nv)
		if size == 2000 {
			assert.Greater(t, spans, 2*nv, "highlighted")
		}
		ls.Unlock()
	}
}

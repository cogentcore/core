// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"fmt"
	"slices"
)

// ViewSyncErrors returns the ways in which the layout of the given view,
// for the source lines of the given range of view lines (inclusive), is
// not that of the text: the view lines of each source line, joined, must
// be its display text (with any [VirtualText]), starting in order within
// it. It is for checking the display of the text (see
// core.DebugSettingsData.TextDisplayCheck), and returns nil if it is in sync.
func (ls *Lines) ViewSyncErrors(vid, stvl, edvl int) []string {
	ls.Lock()
	defer ls.Unlock()
	vw := ls.view(vid)
	if vw == nil {
		return nil
	}
	var errs []string
	errf := func(f string, args ...any) { errs = append(errs, fmt.Sprintf(f, args...)) }
	n := ls.numLines()
	if len(vw.lineToVline) != n || len(vw.markup) != vw.viewLines || len(vw.vlineStarts) != vw.viewLines {
		errf("view sizes: %d lines, %d line starts, %d view lines, %d markup lines, %d view line starts", n, len(vw.lineToVline), vw.viewLines, len(vw.markup), len(vw.vlineStarts))
		return errs
	}
	if vw.viewLines == 0 {
		return nil
	}
	stvl, edvl = max(stvl, 0), min(edvl, vw.viewLines-1)
	if stvl > edvl {
		return nil
	}
	stln, edln := vw.vlineStarts[stvl].Line, vw.vlineStarts[edvl].Line
	for ln := max(stln, 0); ln <= min(edln, n-1); ln++ {
		vst := vw.lineToVline[ln]
		ved := vw.viewLines
		if ln+1 < n {
			ved = vw.lineToVline[ln+1]
		}
		if vst >= ved {
			errf("line %d has no view lines (%d to %d)", ln, vst, ved)
			continue
		}
		var joined []rune
		for vl := vst; vl < ved; vl++ {
			if s := vw.vlineStarts[vl]; s.Line != ln || (vl > vst && s.Char <= vw.vlineStarts[vl-1].Char) {
				errf("view line %d of line %d starts at %v", vl, ln, s)
			}
			joined = append(joined, vw.markup[vl].Join()...)
		}
		dtxt, _, _ := ls.displayLine(vw, ln, ls.lines[ln], ls.markup[ln])
		if !slices.Equal(joined, dtxt) {
			errf("the view lines of line %d are %q, not %q", ln, string(joined), string(dtxt))
		}
	}
	return errs
}

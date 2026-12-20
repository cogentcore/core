// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"fmt"
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/text/lines"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
)

// numberedLines returns n numbered lines of text.
func numberedLines(n int) string {
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	return sb.String()
}

// sizedEditor returns a new editor in the given parent, with a fixed size.
func sizedEditor(par core.Widget) *Editor {
	ed := NewEditor(par)
	ed.Styler(func(s *styles.Style) {
		s.Min.X.Em(30)
		s.Min.Y.Em(10)
		s.Max.Y.Em(10)
	})
	return ed
}

// assertTargetCentered asserts that the cursor of the editor is at the
// given line, and that the line is scrolled to the center of the view,
// as of the last render of its window.
func assertTargetCentered(t *testing.T, ed *Editor, line int) {
	t.Helper()
	assert.Equal(t, line, ed.CursorPos.Line, "cursor at the target")
	assert.False(t, ed.targetSet, "no scroll to the target pending")
	assert.True(t, ed.visSize.Y > 0 && ed.visSize.Y < ed.linesSize.Y, "scrolls: %v of %v", ed.visSize.Y, ed.linesSize.Y)
	// (the lines do not wrap, so view lines are source lines; the view of
	// the editor is gone once its window is closed)
	assert.InDelta(t, float32(line-ed.visSize.Y/2), ed.scrollPos, 0.01, "target centered")
}

// TestCursorTargetBeforeShow tests that a cursor target set before the
// editor is laid out is scrolled to once it is.
func TestCursorTargetBeforeShow(t *testing.T) {
	b := core.NewBody()
	ed := sizedEditor(b)
	ed.Lines.SetString(numberedLines(200))
	ed.SetCursorTarget(textpos.Pos{Line: 150})
	core.RenderImage(b)
	assertTargetCentered(t, ed, 150)
}

// TestCursorTargetAfterLoad tests that a cursor target set right after
// new lines are loaded into a shown editor (as when opening a file at a
// line), which then needs a scroll bar it did not have, is scrolled to.
func TestCursorTargetAfterLoad(t *testing.T) {
	b := core.NewBody()
	ed := sizedEditor(b)
	ed.Lines.SetString("short\ntext\n")
	core.RenderImage(b, core.Locked(b, func() {
		assert.False(t, ed.HasScroll[1], "no scroll bar for the short text")
		ln := lines.NewLines()
		ln.SetString(numberedLines(300))
		ed.SetLines(ln)
		ed.SetCursorTarget(textpos.Pos{Line: 220, Char: 2})
	}))
	assertTargetCentered(t, ed, 220)
	assert.Equal(t, 2, ed.CursorPos.Char)
}

// TestCursorTargetHidden tests that a cursor target set in an editor that
// is not shown (in a tab that is not selected) is scrolled to once the
// editor is shown.
func TestCursorTargetHidden(t *testing.T) {
	b := core.NewBody()
	ts := core.NewTabs(b)
	ts.NewTab("first")
	tab, _ := ts.NewTab("second")
	ed := sizedEditor(tab)
	ed.Lines.SetString(numberedLines(200))
	core.RenderImage(b, core.Locked(b, func() {
		ed.SetCursorTarget(textpos.Pos{Line: 120})
	}), core.Locked(b, func() {
		assert.True(t, ed.targetSet, "pending while hidden")
		ts.SelectTabIndex(1)
	}))
	assertTargetCentered(t, ed, 120)
}

// TestCursorTargetOnce tests that a cursor target set again before the
// scroll to it has run is deferred once, going to the last target.
func TestCursorTargetOnce(t *testing.T) {
	b := core.NewBody()
	ed := sizedEditor(b)
	ed.Lines.SetString(numberedLines(200))
	core.RenderImage(b, core.Locked(b, func() {
		n := len(ed.Deferred)
		ed.SetCursorTarget(textpos.Pos{Line: 50})
		ed.SetCursorTarget(textpos.Pos{Line: 100})
		ed.SetCursorTarget(textpos.Pos{Line: 170})
		assert.Equal(t, n+1, len(ed.Deferred), "deferred once")
	}))
	assertTargetCentered(t, ed, 170)
}

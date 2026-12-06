// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/tree"
)

// displayCheck is the state of the checking of the display of an editor
// (see core.DebugSettingsData.TextDisplayCheck).
type displayCheck struct {
	// keys are the last keys typed, with the cursor before each.
	keys []string

	// prev are the problems of the previous render, which are only logged
	// if they are also found in the next one, as a render can be before
	// a layout that it asks for.
	prev string

	// logged are the problems logged last, which are not logged again
	// until they change.
	logged string
}

// maxDisplayCheckKeys is the number of the last keys typed that are logged.
const maxDisplayCheckKeys = 40

// handleDisplayCheck records the keys typed for the display check.
func (ed *Base) handleDisplayCheck() {
	ed.OnFirst(events.KeyChord, func(e events.Event) {
		if !core.DebugSettings.TextDisplayCheck {
			return
		}
		dc := &ed.displayCheck
		dc.keys = append(dc.keys, fmt.Sprintf("%v@%v", e.KeyChord(), ed.CursorPos))
		if len(dc.keys) > maxDisplayCheckKeys {
			dc.keys = dc.keys[len(dc.keys)-maxDisplayCheckKeys:]
		}
	})
}

// displayErrors returns the ways in which the last render of the editor
// does not show the text of its lines, as they are wrapped, at its scroll
// position, or nil.
func (ed *Base) displayErrors() []string {
	if ed.Lines == nil || ed.visSize.Y == 0 {
		return nil
	}
	var errs []string
	errf := func(f string, args ...any) { errs = append(errs, fmt.Sprintf(f, args...)) }
	stln, edln, _ := ed.renderLineStartEnd()
	errs = append(errs, ed.Lines.ViewSyncErrors(ed.viewID, stln, edln)...)
	if w := ed.Lines.Width(ed.viewID); w != ed.linesSize.X {
		errf("the lines are wrapped at %d chars, not %d", w, ed.linesSize.X)
	}
	if vl := ed.Lines.ViewLines(ed.viewID); vl != ed.linesSize.Y {
		errf("there are %d view lines, not %d", vl, ed.linesSize.Y)
	}
	// the lines wrap, so they are not scrolled horizontally
	for w := tree.Node(ed); w != nil; w = w.AsTree().Parent {
		if wb := core.AsWidget(w); wb != nil && wb.Geom.Scroll.X != 0 {
			errf("%s is scrolled horizontally by %v", wb.Path(), wb.Geom.Scroll.X)
		}
	}
	// the cached render of each line slot is of its view line (when it
	// has one span, as it does without tabs)
	ed.Lines.Lock()
	for li, ln := 0, stln; ln <= edln && li < len(ed.lineRenders); li, ln = li+1, ln+1 {
		rc := ed.lineRenders[li]
		tx := ed.Lines.ViewMarkupLine(ed.viewID, ln).Join()
		if rc.lns == nil || len(tx) == 0 || slices.Contains(tx, '\t') {
			continue
		}
		if src := rc.lns.Source.Join(); !slices.Equal(src, tx) {
			errf("view line %d is rendered as %q, not %q", ln, string(src), string(tx))
		}
		if len(rc.lns.Lines) != 1 {
			errf("view line %d is shaped as %d lines: %q", ln, len(rc.lns.Lines), string(tx))
		}
	}
	ed.Lines.Unlock()
	// (the cursor can be out of view, as when scrolled with the wheel)
	return errs
}

// checkDisplay checks the display of the last render of the editor, if
// core.DebugSettingsData.TextDisplayCheck is on, and logs the state of the
// editor with the problems found in two renders in a row, once.
func (ed *Base) checkDisplay() {
	if !core.DebugSettings.TextDisplayCheck {
		return
	}
	dc := &ed.displayCheck
	errs := ed.displayErrors()
	cur := strings.Join(errs, "; ")
	prev := dc.prev
	dc.prev = cur
	if cur == "" {
		dc.logged = ""
		return
	}
	if prev == "" || cur == dc.logged {
		return
	}
	dc.logged = cur
	vp := ed.Lines.PosToView(ed.viewID, ed.CursorPos)
	slog.Warn("textcore: the display is not that of the text", "editor", ed.Path(),
		"problems", errs, "before", prev,
		"cursor", ed.CursorPos, "cursorView", vp, "cursorLine", string(ed.Lines.Line(ed.CursorPos.Line)),
		"scrollPos", ed.scrollPos, "visSize", ed.visSize, "linesSize", ed.linesSize,
		"charSize", ed.charSize, "hasScroll", ed.HasScroll, "alloc", ed.Geom.Size.Alloc.Content,
		"lines", ed.Lines.NumLines(), "keys", strings.Join(dc.keys, " "))
}

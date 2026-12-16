// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"bytes"
	"fmt"
	"image"
	"log/slog"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/renderers/rasterx"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkDisplaySync checks that the display of the editor is that of its
// lines: no part of the lines is scrolled out of view horizontally (they
// wrap), the wrap width is that of the editor, the cursor is in view, and
// the rendered lines are the view lines at the scroll position.
func checkDisplaySync(ed *Editor) []string {
	var errs []string
	errf := func(f string, args ...any) { errs = append(errs, fmt.Sprintf(f, args...)) }
	if ed.Geom.Scroll.X != 0 {
		errf("scrolled horizontally by %v", ed.Geom.Scroll.X)
	}
	if w := ed.visSize.X - ed.lineNumberOffset; w != ed.linesSize.X {
		errf("wrap width %d, not %d", ed.linesSize.X, w)
	}
	if vw := ed.Lines.ViewLines(ed.viewID); vw != ed.linesSize.Y {
		errf("%d view lines, not %d", ed.linesSize.Y, vw)
	}
	vp := ed.Lines.PosToView(ed.viewID, ed.CursorPos)
	sp := int(math32.Floor(ed.scrollPos))
	if vp.Line < sp || vp.Line >= sp+max(ed.visSize.Y, 1) {
		errf("cursor view line %d not in view from %v (%d lines)", vp.Line, ed.scrollPos, ed.visSize.Y)
	}
	// the cached render of each line slot is of its view line, when it
	// has one span (as it does without tabs)
	stln, edln, _ := ed.renderLineStartEnd()
	ed.Lines.Lock()
	defer ed.Lines.Unlock()
	for li, ln := 0, stln; ln <= edln && li < len(ed.lineRenders); li, ln = li+1, ln+1 {
		rc := ed.lineRenders[li]
		tx := ed.Lines.ViewMarkupLine(ed.viewID, ln)
		if rc.lns == nil || len(tx) == 0 || slices.Contains(tx.Join(), '\t') {
			continue
		}
		if len(rc.lns.Lines) != 1 {
			errf("view line %d is shaped as %d lines: %q", ln, len(rc.lns.Lines), string(tx.Join()))
		}
		if string(rc.lns.Source.Join()) != string(tx.Join()) {
			errf("view line %d is rendered as %q, not %q", ln, string(rc.lns.Source.Join()), string(tx.Join()))
		}
	}
	return errs
}

// checkLineStarts checks in the rendered image of the editor that the
// first cell of each visible view line that starts with a letter has ink,
// as the start of a line was not shown after typing at its end.
func checkLineStarts(ed *Editor) []string {
	rd, ok := ed.Scene.Renderer.(*rasterx.Renderer)
	if os.Getenv("DISPLAYSYNC_DEBUG") != "" {
		fmt.Printf("DBG renderer %T ok %v\n", ed.Scene.Renderer, ok)
		if ok {
			fmt.Printf("DBG image %v\n", rd.Image() != nil)
		}
	}
	if !ok || rd.Image() == nil {
		return nil
	}
	img := rd.Image()
	bg := colors.AsRGBA(colors.ToUniform(ed.Styles.ActualBackground))
	inked := func(r image.Rectangle) bool {
		r = r.Intersect(img.Bounds())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				c := colors.AsRGBA(img.At(x, y))
				if absDiff(c.R, bg.R)+absDiff(c.G, bg.G)+absDiff(c.B, bg.B) > 120 {
					return true
				}
			}
		}
		return false
	}
	var errs []string
	stln, edln, spos := ed.renderLineStartEnd()
	cbb := ed.Geom.ContentBBox
	ed.Lines.Lock()
	defer ed.Lines.Unlock()
	for ln := stln; ln <= edln; ln++ {
		tx := ed.Lines.ViewMarkupLine(ed.viewID, ln).Join()
		if len(tx) == 0 || !unicode.IsLetter(tx[0]) {
			continue
		}
		x := int(spos.X + ed.LineNumberPixels())
		if os.Getenv("DISPLAYSYNC_SHIFT") != "" {
			x += int(float32(len(tx)+2) * ed.charSize.X) // a blank cell (to check the check)
		}
		y := int(spos.Y + float32(ln-stln)*ed.charSize.Y)
		cell := image.Rect(x, y+2, x+int(ed.charSize.X), y+int(ed.charSize.Y)-4)
		if cell.Min.Y < cbb.Min.Y || cell.Max.Y > cbb.Max.Y {
			continue // partly scrolled out
		}
		if os.Getenv("DISPLAYSYNC_DEBUG") != "" && ln == stln {
			fmt.Printf("DBGC ln %d cell %v cbb %v img %v bg %v px %v inked %v tx %q\n", ln, cell, cbb, img.Bounds(), bg, img.At(cell.Min.X+2, cell.Min.Y+5), inked(cell), string(tx))
		}
		if !inked(cell) {
			errs = append(errs, fmt.Sprintf("the start of view line %d is not shown: %q", ln, string(tx)))
		}
	}
	return errs
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// TestEditorDisplaySyncFuzz types at the ends of the lines of a Markdown
// message editor, as in Cogent Mail, so that its lines wrap, and its text
// becomes taller than the editor, with a scroll bar, checking that the
// display is that of the lines after each render (the start of a line
// was not shown after typing at its end).
func TestEditorDisplaySyncFuzz(t *testing.T) {
	words := []string{"the", "a", "message", "**bold**", "_it_", "longerwordhere", "x", "reply",
		"don’t", "“quoted”", "—", "café", "😀", "日本語", "a\u00a0b", "…", "> quoted", "https://example.com/a/long/path?q=1"}
	// the display check of the debug settings logs nothing either
	var logBuf bytes.Buffer
	prevLog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	prevCheck := core.DebugSettings.TextDisplayCheck
	core.DebugSettings.TextDisplayCheck = true
	defer func() {
		slog.SetDefault(prevLog)
		core.DebugSettings.TextDisplayCheck = prevCheck
		assert.NotContains(t, logBuf.String(), "the display is not that of the text")
	}()
	// 4 seeds by default: all 40 with TEXTCORE_FUZZ=1, or one with
	// TEXTCORE_FUZZ_SEED=n (as to reproduce a failure)
	seeds := []int{0, 1, 2, 3}
	if os.Getenv("TEXTCORE_FUZZ") != "" {
		seeds = make([]int, 40)
		for i := range seeds {
			seeds[i] = i
		}
	}
	if s := os.Getenv("TEXTCORE_FUZZ_SEED"); s != "" {
		n, err := strconv.Atoi(s)
		require.NoError(t, err)
		seeds = []int{n}
	}
	for _, seed := range seeds {
		rnd := rand.New(rand.NewSource(int64(seed)))
		spellOn := seed%2 == 1 // the image is compared without spelling marks
		width := float32(40 + rnd.Intn(30))
		fontSize := float32(10+rnd.Intn(80)) / 4 // in dp, with fractions
		newEditor := func(text string) (*core.Body, *Editor) {
			b := core.NewBody()
			b.Styler(func(s *styles.Style) {
				s.Min.Set(units.Ch(width), units.Em(14))
				s.Max.Set(units.Ch(width), units.Em(14))
			})
			ed := NewEditor(b)
			ed.Lines.SetLanguage(fileinfo.Markdown)
			ed.Lines.Settings.LineNumbers = false
			ed.Lines.Settings.SpellCorrect = spellOn
			ed.Styler(func(s *styles.Style) {
				s.Grow.Set(1, 1)
				s.Font.Size.Dp(fontSize)
			})
			ed.Lines.SetString(text)
			return b, ed
		}
		b, ed := newEditor("Hi,\n\nThanks for the note.\n\nBest,\nR\n")
		steps := []func(){func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			ed.SetFocus()
		}}
		failed := false
		var prevErrs []string
		maxLines, scrolled := 0, false
		// the keys typed, one per step: words at the ends of lines, and
		// sometimes a new line or the markup in the background
		var keys []rune
		var keyLines []int
		for range 40 {
			ln := -1 // a random line, chosen when typed
			w := ""
			for range 1 + rnd.Intn(4) {
				w += " " + words[rnd.Intn(len(words))]
			}
			for i, r := range w {
				keys = append(keys, r)
				if i == 0 {
					keyLines = append(keyLines, ln)
				} else {
					keyLines = append(keyLines, -2) // continue
				}
			}
			switch rnd.Intn(8) {
			case 0:
				keys = append(keys, '\n')
				keyLines = append(keyLines, -2)
			case 1:
				keys = append(keys, 0) // markup
				keyLines = append(keyLines, -2)
			}
		}
		for step, r := range keys {
			kln := keyLines[step]
			steps = append(steps, func() {
				b.AsyncLock()
				defer b.AsyncUnlock()
				if failed {
					return
				}
				what := fmt.Sprintf("seed %d key %d", seed, step)
				// a problem must last two renders, as one render can be
				// before a layout that it asks for, except for the start
				// of a line not shown, which is an error in any render
				errs := checkDisplaySync(ed)
				if len(errs) > 0 && len(prevErrs) > 0 {
					t.Errorf("%s: %v (and before: %v)", what, errs, prevErrs)
					failed = true
					return
				}
				prevErrs = errs
				if errs := checkLineStarts(ed); len(errs) > 0 {
					t.Errorf("%s: %v; text %q", what, errs, ed.Lines.String())
					failed = true
					if d := os.Getenv("DISPLAYSYNC_DIR"); d != "" {
						rd := ed.Scene.Renderer.(*rasterx.Renderer)
						imagex.Save(rd.Image(), filepath.Join(d, fmt.Sprintf("start-%d.png", seed)))
					}
					return
				}
				maxLines = max(maxLines, ed.linesSize.Y)
				scrolled = scrolled || ed.HasScroll[math32.Y]
				if kln == -1 {
					ln := rnd.Intn(ed.Lines.NumLines())
					ed.SetCursorShow(pos(ln, ed.Lines.LineLen(ln)))
				}
				switch r {
				case 0:
					ed.Lines.ReMarkup()
				case '\n':
					ed.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
				default:
					ed.HandleEvent(events.NewKey(events.KeyChord, r, 0, 0))
				}
			})
		}
		var cursor textpos.Pos
		var spos float32
		// the markup of all of the text, as for the fresh one, which is
		// waited for, as it is done in the background
		var markup func()
		steps = append(steps, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			markup = waitMarkup(t, &ed.Base) // (only now: it takes no more inputs than it holds)
		}, func() {
			markup() // (not locked: it waits for the event loop)
		}, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			cursor, spos = ed.CursorPos, ed.scrollPos
		})
		img := core.RenderImage(b, steps...)
		if failed {
			return
		}
		t.Logf("seed %d (font %vdp): up to %d view lines, %d shown, scroll bar: %v", seed, fontSize, maxLines, ed.visSize.Y, scrolled)
		if spellOn {
			continue
		}

		// a fresh editor with the same text, cursor and scroll shows the same
		b2, ed2 := newEditor(ed.Lines.String())
		img2 := core.RenderImage(b2, func() {
			b2.AsyncLock()
			defer b2.AsyncUnlock()
			ed2.SetFocus()
			ed2.SetCursorShow(cursor)
			ed2.updateScroll(spos)
		}, func() {})
		if !assert.Equal(t, img.Bounds(), img2.Bounds()) {
			return
		}
		nd := 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X-30; x++ { // (not the scroll bar)
				if img.At(x, y) != img2.At(x, y) {
					nd++
				}
			}
		}
		if nd > 0 {
			dir := t.TempDir()
			if d := os.Getenv("DISPLAYSYNC_DIR"); d != "" {
				dir = filepath.Join(d, fmt.Sprint(seed))
				os.MkdirAll(dir, 0o755)
			}
			imagex.Save(img, filepath.Join(dir, "edited.png"))
			imagex.Save(img2, filepath.Join(dir, "fresh.png"))
			t.Errorf("seed %d: %d pixels differ from a fresh editor, scroll %v and %v; see %s", seed, nd, spos, ed2.scrollPos, dir)
		}
	}
}

// TestDisplayCheckLogs tests that core.DebugSettingsData.TextDisplayCheck
// logs the state of an editor whose display is not that of its text, in
// two checks in a row, once, and nothing when it is.
func TestDisplayCheckLogs(t *testing.T) {
	var buf bytes.Buffer
	prevLog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prevLog)
	prev := core.DebugSettings.TextDisplayCheck
	core.DebugSettings.TextDisplayCheck = true
	defer func() { core.DebugSettings.TextDisplayCheck = prev }()

	b := core.NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Ch(40), units.Em(8))
		s.Max.Set(units.Ch(40), units.Em(8))
	})
	ed := NewEditor(b)
	ed.Styler(func(s *styles.Style) { s.Grow.Set(1, 1) })
	ed.Lines.SetString(strings.Repeat("a line of the text\n", 40))
	core.RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ed.SetFocus()
		ed.HandleEvent(events.NewKey(events.KeyChord, 'x', 0, 0))
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Empty(t, buf.String(), "nothing logged for a display in sync")
		assert.Empty(t, ed.displayErrors())

		ed.scrollPos = 20 // without a render, which is of the lines from 0
		ed.checkDisplay()
		assert.Empty(t, buf.String(), "not logged for one render")
		ed.checkDisplay()
		assert.Contains(t, buf.String(), "the display is not that of the text")
		assert.Contains(t, buf.String(), `view line 20 is rendered as`)
		assert.Contains(t, buf.String(), "keys=x@", "the keys typed")
		n := len(buf.String())
		ed.checkDisplay()
		assert.Len(t, buf.String(), n, "logged once")
		ed.scrollPos = 0
	})
}

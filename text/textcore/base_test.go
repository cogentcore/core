// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"embed"
	"image"
	"testing"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/text/lines"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// waitMarkup returns a function to pass to [core.AssertRender] that
// does the background syntax highlighting of the given editor again and
// waits for its input event, so that the highlighting is always rendered.
// Otherwise it is done after a delay, which can be before or after the
// render, and its update is skipped while the editor is not shown yet.
func waitMarkup(t *testing.T, ed *Base) func() {
	inputs := make(chan struct{}, 100)
	ed.OnInput(func(e events.Event) {
		inputs <- struct{}{}
	})
	return func() {
		for len(inputs) > 0 {
			<-inputs
		}
		ed.Lines.ReMarkup()
		select {
		case <-inputs:
		case <-time.After(10 * time.Second):
			t.Error("no input from the background markup")
		}
	}
}

func TestBase(t *testing.T) {
	b := core.NewBody()
	NewBase(b)
	core.AssertRender(t, b, "basic")
}

func TestBaseSetText(t *testing.T) {
	b := core.NewBody()
	NewBase(b).Lines.SetString("Hello, world!")
	core.AssertRender(t, b, "set-text")
}

func TestBaseLayout(t *testing.T) {
	b := core.NewBody()
	ed := NewBase(b)
	ed.Lines.SetLanguage(fileinfo.Go).SetString(`testing width
012345678 012345678 012345678 012345678
    fmt.Println("Hello, world!")
}
`)
	ed.Styler(func(s *styles.Style) {
		s.Min.X.Em(25)
	})
	core.AssertRender(t, b, "layout", waitMarkup(t, ed))
}

func TestBaseTabs(t *testing.T) {
	b := core.NewBody()
	ed := NewBase(b)
	ed.Lines.SetLanguage(fileinfo.Go).SetString("\t\tinitial tabs are ok\nin\ttabs\n0123456\t\tdoubletab\tand\tmore")
	ed.Styler(func(s *styles.Style) {
		s.Min.X.Em(25)
	})
	core.AssertRender(t, b, "tabs1", waitMarkup(t, ed))
}

func TestBaseSetLanguage(t *testing.T) {
	b := core.NewBody()
	ed := NewBase(b)
	ed.Lines.SetLanguage(fileinfo.Go).SetString(`package main
//
func main() {
    fmt.Println("Hello, world!")
}
`)
	ed.Styler(func(s *styles.Style) {
		s.Min.X.Em(29)
	})
	core.AssertRender(t, b, "set-lang", waitMarkup(t, ed))
}

// testFile is the file opened by the tests, which is a copy of an older
// version of base.go, so that the rendered images do not change when
// base.go changes.
const testFile = "testdata/base.go"

//go:embed testdata/base.go
var myFile embed.FS

func TestBaseOpenFS(t *testing.T) {
	b := core.NewBody()
	ed := NewBase(b)
	errors.Log(ed.Lines.OpenFS(myFile, testFile))
	core.AssertRender(t, b, "open-fs", waitMarkup(t, ed))
}

func TestBaseOpen(t *testing.T) {
	b := core.NewBody()
	ed := NewBase(b)
	ed.Styler(func(s *styles.Style) {
		s.Min.X.Em(40)
	})
	errors.Log(ed.Lines.Open(testFile))
	core.AssertRender(t, b, "open", waitMarkup(t, ed))
}

func TestBaseScroll(t *testing.T) {
	b := core.NewBody()
	ed := NewBase(b)
	ed.Styler(func(s *styles.Style) {
		s.Min.X.Em(40)
	})
	errors.Log(ed.Lines.Open(testFile))
	core.AssertRender(t, b, "scroll-40", waitMarkup(t, ed), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ed.scrollToCenterIfHidden(textpos.Pos{Line: 40})
	})
	// ed.scrollToCenterIfHidden(textpos.Pos{Line: 42})
	// core.AssertRender(t, b, "scroll-42")
	// ed.scrollToCenterIfHidden(textpos.Pos{Line: 20})
	// core.AssertRender(t, b, "scroll-20")
}

func TestBaseMulti(t *testing.T) {
	b := core.NewBody()
	tb := lines.NewLines().SetString("Hello, world!")
	NewBase(b).SetLines(tb)
	NewBase(b).SetLines(tb)
	core.AssertRender(t, b, "multi")
}

// The views of a shared Lines get the updates of the background markup
// even when there are other views whose scenes are not shown, which
// must not block them.
func TestBaseMultiNotShown(t *testing.T) {
	b := core.NewBody()
	tb := lines.NewLines()
	ed := NewBase(b).SetLines(tb)
	for range 8 {
		NewBase(core.NewBody()).SetLines(tb)
	}
	inputs := make(chan struct{}, 100)
	ed.OnInput(func(e events.Event) {
		inputs <- struct{}{}
	})
	core.AssertRender(t, b, "multi-not-shown", func() {
		b.AsyncLock()
		tb.SetLanguage(fileinfo.Go).SetString("package main\n\nfunc main() {\n}\n")
		b.AsyncUnlock()
		for len(inputs) > 0 { // the inputs of setting the text
			<-inputs
		}
		select {
		case <-inputs:
		case <-time.After(5 * time.Second):
			t.Error("no input from the background markup")
		}
	})
}

func TestEditorChange(t *testing.T) {
	b := core.NewBody()
	ed := NewEditor(b)
	n := 0
	text := ""
	ed.OnChange(func(e events.Event) {
		n++
		text = ed.Lines.String()
	})
	core.AssertRender(t, b, "change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ed.SetFocus()
		ed.HandleEvent(events.NewKey(events.KeyChord, 'G', 0, 0))
		assert.Equal(t, 0, n)
		assert.Equal(t, "", text)
		ed.HandleEvent(events.NewKey(events.KeyChord, 'o', 0, 0))
		assert.Equal(t, 0, n)
		assert.Equal(t, "", text)
		ed.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
		assert.Equal(t, 0, n)
		assert.Equal(t, "", text)
		mods := key.Modifiers(0)
		mods.SetFlag(true, key.Control)
		ed.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, mods))
		assert.Equal(t, 1, n)
		assert.Equal(t, "Go\n\n", text)
	})
}

func TestEditorInput(t *testing.T) {
	b := core.NewBody()
	ed := NewEditor(b)
	n := 0
	text := ""
	ed.OnInput(func(e events.Event) {
		n++
		text = ed.Lines.String()
	})
	core.AssertRender(t, b, "input", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ed.SetFocus()
		ed.HandleEvent(events.NewKey(events.KeyChord, 'G', 0, 0))
		assert.Equal(t, 1, n)
		assert.Equal(t, "G\n", text)
		ed.HandleEvent(events.NewKey(events.KeyChord, 'o', 0, 0))
		assert.Equal(t, 2, n)
		assert.Equal(t, "Go\n", text)
		ed.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
		assert.Equal(t, 4, n)
		assert.Equal(t, "Go\n\n", text)
	})
}

// TestReadOnlyClear tests that the Kill key (Control+K, or Command+K on
// macOS) clears a read-only editor, as its Clear context menu item, which
// shows it, does.
func TestReadOnlyClear(t *testing.T) {
	b := core.NewBody()
	ed := NewEditor(b)
	ed.Lines.SetString("some output\nmore output\n")
	ed.SetReadOnly(true)
	core.AssertRender(t, b, "read-only-clear", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		m := core.NewScene()
		for _, cm := range ed.ContextMenus {
			cm(m, image.Point{})
		}
		var clear *core.Button
		for _, kid := range m.Children {
			if bt, ok := kid.(*core.Button); ok && bt.Text == "Clear" {
				clear = bt
			}
		}
		require.NotNil(t, clear)
		assert.NotEmpty(t, clear.Shortcut, "the Kill key")

		ctrl := key.Modifiers(0)
		ctrl.SetFlag(true, key.Control)
		ed.SetFocus()
		ed.HandleEvent(events.NewKey(events.KeyChord, 'k', key.CodeK, ctrl))
		assert.Equal(t, "\n", ed.Lines.String(), "one empty line")
	})
}

// TestCursorTargetClosedLines tests that an editor whose lines are closed
// after it is given a cursor target, before it renders again, does not
// panic when it renders.
func TestCursorTargetClosedLines(t *testing.T) {
	b := core.NewBody()
	ed := NewEditor(b)
	ed.Lines.SetString("one\ntwo\nthree\n")
	core.RenderImage(b, core.Locked(b, func() {
		ed.SetCursorTarget(textpos.Pos{Line: 2})
		ed.Lines.Close()
		assert.Nil(t, ed.Lines, "dropped by the editor")
		ed.NeedsRender()
	}))
}

// TestVisChars tests that the visible size is never negative, as with a
// char size of 0 before styling (whose NaN or -Inf is MinInt64 as an int
// on amd64), so that the slices of line renders have a valid length.
func TestVisChars(t *testing.T) {
	assert.Equal(t, 0, visChars(100, 0))
	assert.Equal(t, 0, visChars(0, 0))
	assert.Equal(t, 0, visChars(-5, 22))
	assert.Equal(t, 0, visChars(-100, 0))
	assert.Equal(t, 4, visChars(100, 22))

	ed := NewBase(core.NewBody())
	ed.charSize.Set(0, 0)
	ed.Geom.Size.Alloc.Content.Set(200, 0)
	ed.visSizeFromAlloc()
	assert.Equal(t, image.Point{}, ed.visSize)
}

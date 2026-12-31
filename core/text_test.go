// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/matcolor"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextTypes(t *testing.T) {
	for _, typ := range TextTypesValues() {
		b := NewBody()
		NewText(b).SetType(typ).SetText("Hello, world!")
		AssertRender(t, b, "text/type/"+strcase.ToKebab(typ.String()))
	}
}

func TestTextRem(t *testing.T) {
	b := NewBody()
	NewText(b).SetText("Hello, world!").Styler(func(s *styles.Style) {
		s.Font.Size = units.Rem(2)
	})
	AssertRender(t, b, "text/rem")
}

func TestTextDecoration(t *testing.T) {
	for d := rich.Underline; d <= rich.LineThrough; d++ {
		for st := rich.SlantNormal; st <= rich.Italic; st++ {
			b := NewBody()
			NewText(b).SetText("Test").Styler(func(s *styles.Style) {
				s.Font.SetDecoration(d)
				s.Font.Slant = st
			})
			AssertRender(t, b, "text/decoration/"+d.BitIndexString()+"-"+st.String())
		}
	}
}

func TestTextLink(t *testing.T) {
	b := NewBody()
	NewText(b).SetText(`Hello, <a href="https://example.com">world</a>!`)
	AssertRender(t, b, "text/link")
}

// A restyle that changes neither the text nor its style keeps the rich
// text, and one that changes either makes it again.
func TestTextRichTextSource(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText(`Some <b>bold</b> and <a href="https://example.com">linked</a> text`)
	bold := false
	tx.Styler(func(s *styles.Style) {
		if bold {
			s.Font.Weight = rich.Bold
		}
	})
	tx.Style()
	first := tx.richText
	if len(first) < 3 || len(tx.Links) != 1 {
		t.Fatalf("rich text %v with links %v", first, tx.Links)
	}
	tx.Style()
	if &tx.richText[0][0] != &first[0][0] {
		t.Error("restyle made the rich text again")
	}

	bold = true
	tx.Style()
	if &tx.richText[0][0] == &first[0][0] || tx.richText.String() == first.String() {
		t.Error("style change kept the rich text")
	}
	styled := tx.richText

	tx.SetText("Other <i>text</i>")
	tx.Style()
	if &tx.richText[0][0] == &styled[0][0] || len(tx.Links) != 0 {
		t.Error("text change kept the rich text")
	}
}

// linkAndCodeColors returns the color of the link and the background
// of the code in the rich text of the given text.
func linkAndCodeColors(t *testing.T, tx *Text) (link, code color.RGBA) {
	t.Helper()
	for si := range tx.richText {
		s, _ := tx.richText.Span(si)
		switch {
		case s.Special == rich.Link:
			link = colors.AsRGBA(s.FillColor())
		case s.Family == rich.Monospace:
			code = colors.AsRGBA(s.Background())
		}
	}
	if link == (color.RGBA{}) || code == (color.RGBA{}) {
		t.Fatalf("no link or code colors in %v", tx.richText)
	}
	return
}

// A change of the color scheme makes the rich text again, so that the
// colors of links and code follow it.
func TestTextRichTextScheme(t *testing.T) {
	palette, schemes, scheme, dark := colors.Palette, colors.Schemes, colors.Scheme, matcolor.SchemeIsDark
	defer func() {
		colors.Palette, colors.Schemes, colors.Scheme, matcolor.SchemeIsDark = palette, schemes, scheme, dark
	}()
	colors.SetScheme(false)

	b := NewBody()
	tx := NewText(b).SetText(`A <a href="https://example.com">link</a> and <code>code</code>`)
	tx.Style()
	link, code := linkAndCodeColors(t, tx)
	if link != colors.ToUniform(colors.Scheme.Primary.Base) {
		t.Fatalf("link color %v is not the primary color %v", link, colors.Scheme.Primary.Base)
	}

	colors.SetSchemes(color.RGBA{200, 30, 30, 255})
	tx.Style()
	red, _ := linkAndCodeColors(t, tx)
	if red == link || red != colors.ToUniform(colors.Scheme.Primary.Base) {
		t.Errorf("link color %v after a primary color change, was %v", red, link)
	}

	colors.SetScheme(true)
	tx.Style()
	darkLink, darkCode := linkAndCodeColors(t, tx)
	if darkLink == red || darkCode == code || darkLink != colors.ToUniform(colors.Scheme.Primary.Base) {
		t.Errorf("link and code colors %v, %v after a dark mode change, were %v, %v", darkLink, darkCode, red, code)
	}
}

// A full rebuild ([UpdateAll]) makes the rich text again, even for a
// change of the color scheme in place.
func TestTextRichTextRebuild(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText(`A <a href="https://example.com">link</a> and <code>code</code>`)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	b.AsyncLock()
	scheme := colors.Scheme // the window can set the scheme when it is shown
	primary := scheme.Primary.Base
	scheme.Primary.Base = colors.Uniform(color.RGBA{200, 30, 30, 255})
	b.AsyncUnlock()
	UpdateAll()
	b.waitNoEvents(rw) // the window is updated by its event loop
	rw.waitRenderDone()
	rw.renderWindow()
	b.AsyncLock()
	rebuilt, _ := linkAndCodeColors(t, tx)
	b.AsyncUnlock()
	if rebuilt != colors.ToUniform(scheme.Primary.Base) {
		t.Errorf("link color %v after a rebuild is not %v", rebuilt, scheme.Primary.Base)
	}

	// restored with the lock of the window, as it was changed,
	// while it is still open (and rendering)
	b.AsyncLock()
	scheme.Primary.Base = primary
	b.AsyncUnlock()

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// [UpdateAll] can be called with the lock of a window, as in an event
// handler, as it does not wait on the other windows: each window is rebuilt
// by its own event loop. This test is also for the race detector.
func TestUpdateAllOtherWindow(t *testing.T) {
	skipOnWeb(t, "there is one window")
	a := NewBody()
	NewText(a).SetText("Settings")
	a.runAndShowNewWindow()
	b := NewBody()
	tx := NewText(b).SetText(`A <a href="https://example.com">link</a> and <code>code</code>`)
	b.runAndShowNewWindow()
	rwa, rw := a.Scene.RenderWindow(), b.Scene.RenderWindow()
	a.waitNoEvents(rwa)
	b.waitNoEvents(rw)

	// The scheme is changed with the locks of both windows, which use it.
	a.AsyncLock()
	b.AsyncLock()
	scheme := colors.Scheme // the window can set the scheme when it is shown
	primary := scheme.Primary.Base
	scheme.Primary.Base = colors.Uniform(color.RGBA{30, 160, 30, 255})
	b.AsyncUnlock()
	UpdateAll() // as from an event handler of the window of a
	a.AsyncUnlock()

	b.waitNoEvents(rw)
	rw.waitRenderDone()
	rw.renderWindow()
	b.AsyncLock()
	rebuilt, _ := linkAndCodeColors(t, tx)
	b.AsyncUnlock()
	if rebuilt != colors.ToUniform(scheme.Primary.Base) {
		t.Errorf("link color %v after a rebuild is not %v", rebuilt, scheme.Primary.Base)
	}

	// restored with the locks of both windows, as it was changed, while
	// they are still open (and rendering)
	a.AsyncLock()
	b.AsyncLock()
	scheme.Primary.Base = primary
	b.AsyncUnlock()
	a.AsyncUnlock()

	for _, bd := range []*Body{a, b} {
		rc := bd.Scene.renderContext()
		rc.Lock()
		bd.Close()
		rc.Unlock()
	}
}

// TestTextTruncation tests that text that does not wrap with an Ellipsis is
// cut to the width of its parent, and that text with a LineClamp has at
// most that many lines, both ending with an ellipsis.
func TestTextTruncation(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.X.Dp(150)
		s.Max.X.Dp(150)
		s.Overflow.X = styles.OverflowHidden
	})
	long := strings.Repeat("words that do not fit ", 8)
	cut := NewText(fr).SetText(long)
	cut.Styler(func(s *styles.Style) {
		s.Text.WhiteSpace = text.WrapNever
		s.Text.Ellipsis = true
	})
	clamped := NewText(fr).SetText(long)
	clamped.Styler(func(s *styles.Style) {
		s.Text.LineClamp = 2
	})
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		w := fr.Geom.Size.Actual.Content.X
		assert.LessOrEqual(t, cut.Geom.Size.Actual.Total.X, w+1, "cut to the width")
		assert.Greater(t, cut.Geom.Size.Actual.Total.X, w/2, "with the text that fits")
		assert.Len(t, cut.paintText.Lines, 1)
		assert.True(t, cut.paintText.Truncated)
		assert.Len(t, clamped.paintText.Lines, 2)
		assert.True(t, clamped.paintText.Truncated)
	})
}

// TestTextLabel tests that the label of a text (as in the tree of an
// inspector) is elided to 16 characters, on one line.
func TestTextLabel(t *testing.T) {
	tx := NewText().SetText("Real web pages for\ncomparing the rendering")
	assert.Equal(t, "Real web pages …", tx.Label())
	assert.Equal(t, "short", NewText().SetText("short").Label())
}

// runePoint returns the window position of the middle of the rune of the
// given index of the given text.
func runePoint(tx *Text, i int) image.Point {
	bb := tx.paintText.RuneBounds(i).Translate(tx.Geom.Pos.Content).ToRect()
	return bb.Min.Add(bb.Max).Div(2)
}

// TestTextSelect tests selecting text by sliding the mouse over it, back
// past where it started and forward again, and by double and triple
// clicking, and copying the selection.
func TestTextSelect(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Hello there world")
	var pt func(i int) image.Point
	sel := func() string {
		return string(tx.richText.Join()[tx.selectRange.Start:tx.selectRange.End])
	}
	mouse := func(typ events.Types, p image.Point) {
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		if typ == events.MouseMove {
			ev.MouseMove(p)
		} else {
			ev.MouseButton(typ, events.Left, p, 0)
		}
		time.Sleep(15 * time.Millisecond)
	}
	prev := DynamicsSettings.SlideStartTime
	DynamicsSettings.SlideStartTime = 0
	defer func() { DynamicsSettings.SlideStartTime = prev }()
	notMulti := func() { // not a multiple click with the clicks before
		time.Sleep(DynamicsSettings.DoubleClickInterval + 50*time.Millisecond)
	}
	AssertRender(t, b, "text/select", Locked(b, func() {
		pt = func(i int) image.Point { return runePoint(tx, i) }
		pt(0) // (computed under the lock, then used without it)
	}), func() {
		b.AsyncLock()
		from, to := pt(6), pt(11)
		b.AsyncUnlock()
		DragMouse(b, from, to)
	}, Locked(b, func() {
		assert.Equal(t, "there", sel())
		SendKeyFunction(tx, keymap.Copy)
		assert.Equal(t, "there", tx.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain))
		assert.False(t, tx.hasSelection(), "reset by copying")
	}), func() {
		// back past the start, and forward again
		notMulti()
		b.AsyncLock()
		p8, p3, p10 := pt(8), pt(3), pt(10)
		b.AsyncUnlock()
		mouse(events.MouseDown, p8)
		for _, p := range []image.Point{p8.Add(image.Pt(-6, 0)), p3, p10} {
			mouse(events.MouseMove, p)
		}
		mouse(events.MouseUp, p10)
	}, Locked(b, func() {
		assert.Equal(t, "er", sel(), "from where the selection started")
	}), func() {
		b.AsyncLock()
		p := pt(14)
		b.AsyncUnlock()
		mouse(events.MouseDown, p)
		mouse(events.MouseUp, p)
		mouse(events.MouseDown, p)
		mouse(events.MouseUp, p)
	}, Locked(b, func() {
		assert.Equal(t, "world", sel(), "a double click selects the word")
	}), func() {
		b.AsyncLock()
		p := pt(2)
		b.AsyncUnlock()
		for range 3 {
			mouse(events.MouseDown, p)
			mouse(events.MouseUp, p)
		}
	}, Locked(b, func() {
		assert.Equal(t, "Hello there world", sel(), "a triple click selects all")
		m := NewScene()
		tx.contextMenu(m, image.Point{})
		_, isFunc := m.Child(0).(*FuncButton)
		assert.True(t, isFunc, "the copy button")
	}))
}

// TestTextLinks tests finding links in text, their tooltips, and copying
// them from the context menu, and searching text.
func TestTextLinks(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText(`Go to <a href="https://example.com">the site</a> now`)
	AssertRender(t, b, "text/links", Locked(b, func() {
		require.Len(t, tx.Links, 1)
		p := runePoint(tx, 7)
		tl, bb := tx.findLink(p)
		require.NotNil(t, tl)
		assert.Equal(t, "https://example.com", tl.URL)
		tip, tpos := tx.WidgetTooltip(p)
		assert.Equal(t, "https://example.com", tip)
		assert.Equal(t, bb.Min, tpos)
		tx.Tooltip = "plain"
		tip, _ = tx.WidgetTooltip(runePoint(tx, 0))
		assert.Equal(t, "plain", tip, "not over the link")
		tip, _ = tx.WidgetTooltip(image.Pt(-1, -1))
		assert.Equal(t, "plain", tip)

		m := NewScene()
		tx.contextMenu(m, p)
		ButtonByText(m, "Copy link").Send(events.Click)
		assert.Equal(t, "https://example.com", tx.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain))

		tx.HandleEvent(events.NewMouseMove(events.NoButton, p, p, 0))
		assert.NotNil(t, tx.PaintText())
		assert.Equal(t, "Go to the site now", string(tx.TextRunes()))
		matches, ok := tx.Search("O", IgnoreCase)
		assert.True(t, ok)
		assert.Len(t, matches, 3)
		matches, _ = tx.Search("O", UseCase)
		assert.Empty(t, matches)
	}))
}

// TestTextLinkContextMenu tests that the context menu of a right click on
// a link that is not at the center of the text has Copy link: the context
// menu event made from the mouse event has its position.
func TestTextLinkContextMenu(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText(`<a href="https://example.com">Link</a> and then a lot more words after it`)
	var p image.Point
	RenderImage(b, Locked(b, func() {
		p = runePoint(tx, 1)
	}), func() {
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Right, p, 0)
		ev.MouseButton(events.MouseUp, events.Right, p, 0)
	}, Locked(b, func() {
		m := TopScene(b)
		require.NotEqual(t, b.Scene, m, "the menu")
		assert.NotNil(t, ButtonByText(m, "Copy link"))
		m.Close()
	}))
}

// TestTextLinkMiddleClick tests that a click with the middle mouse button
// on a link opens it, with the middle button, as for a new tab, and that
// middle clicks elsewhere and left clicks are as before (#1111).
func TestTextLinkMiddleClick(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText(`Go to <a href="https://example.com">the site</a> now`)
	var opened []string
	tx.HandleTextClick(func(tl *rich.Hyperlink, e events.Event) {
		opened = append(opened, fmt.Sprintf("%s %v", tl.URL, e.MouseButton()))
	})
	click := func(but events.Buttons, rn int) {
		var p image.Point
		b.AsyncLock()
		p = runePoint(tx, rn)
		b.AsyncUnlock()
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, but, p, 0)
		src.MouseButton(events.MouseUp, but, p, 0)
		time.Sleep(100 * time.Millisecond)
	}
	RenderImage(b, func() {
		click(events.Middle, 7)
		click(events.Middle, 1)
		click(events.Left, 8)
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, []string{"https://example.com Middle", "https://example.com Left"}, opened)
	})
}

// TestCopySelectionNoFocus tests that the Copy key chord copies selected
// text that is not in the widget with the focus, which has no selection
// itself, and that a focused text field with a selection copies its
// own (#1489).
func TestCopySelectionNoFocus(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Selected text")
	focus := NewTextField(b).SetText("focused")
	other := NewTextField(b).SetText("other field")
	var meta key.Modifiers
	copyMod := key.Control             // for Copy in the keymap of the tests
	if key.SystemPlatform == "MacOS" { // as on the web in a Mac
		copyMod = key.Meta
	}
	meta.SetFlag(true, copyMod)
	copyKey := func() string {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.Key(events.KeyDown, 'c', key.CodeC, meta)
		src.Key(events.KeyUp, 'c', key.CodeC, meta)
		time.Sleep(100 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		return focus.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain)
	}
	clear := func() {
		b.AsyncLock()
		focus.Clipboard().Write(mimedata.NewText("-"))
		b.AsyncUnlock()
	}
	RenderImage(b, func() {
		clear()
		b.AsyncLock()
		tx.selectAll()
		b.Scene.selectedText = []*Text{tx}
		focus.SetFocus()
		b.AsyncUnlock()
		assert.Equal(t, "Selected text", copyKey(), "the selected text")

		clear()
		b.AsyncLock()
		other.SetSelectRange(textpos.Range{Start: 6, End: 11})
		b.AsyncUnlock()
		assert.Equal(t, "field", copyKey(), "the selection of the other field")

		clear()
		b.AsyncLock()
		other.SetSelectRange(textpos.Range{Start: 0, End: 5})
		focus.SetSelectRange(textpos.Range{Start: 0, End: 5})
		b.AsyncUnlock()
		assert.Equal(t, "focus", copyKey(), "the focused field copies its own")
	})
}

// TestTextRestyleNewText tests that a text that is only restyled after it
// changed, as when the language is set, is laid out again: otherwise its
// lines are those of the previous text, which panics on the web.
func TestTextRestyleNewText(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("A longer text")
	RenderImage(b, Locked(b, func() {
		tx.SetText("Short")
		tx.Restyle()
	}), Locked(b, func() {
		lns := tx.paintText.Lines
		assert.Equal(t, "Short", string(tx.paintText.Source.Join()))
		assert.Equal(t, len("Short"), lns[len(lns)-1].SourceRange.End)
	}))
}

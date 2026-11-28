// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image/color"
	"strings"
	"testing"

	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/matcolor"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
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

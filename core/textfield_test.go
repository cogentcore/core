// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"errors"
	"image"
	"math/rand"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core/layout"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/spell"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/text/textpos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextField(t *testing.T) {
	b := NewBody()
	NewTextField(b)
	AssertRender(t, b, "text-field/basic")
}

func TestTextFieldPlaceholder(t *testing.T) {
	b := NewBody()
	NewTextField(b).SetPlaceholder("Jane Doe")
	AssertRender(t, b, "text-field/placeholder")
}

func TestTextFieldText(t *testing.T) {
	b := NewBody()
	NewTextField(b).SetText("Hello, world!")
	AssertRender(t, b, "text-field/text")
}

func TestTextFieldOverflow(t *testing.T) {
	b := NewBody()
	NewTextField(b).SetText("This is a long sentence that demonstrates how text field content can overflow onto multiple lines")
	AssertRender(t, b, "text-field/overflow")
}

func TestTextFieldOutlined(t *testing.T) {
	b := NewBody()
	NewTextField(b).SetType(TextFieldOutlined)
	AssertRender(t, b, "text-field/outlined")
}

func TestTextFieldPassword(t *testing.T) {
	b := NewBody()
	NewTextField(b).SetTypePassword().SetText("my password")
	AssertRender(t, b, "text-field/password")
}

func TestTextFieldPasswordClick(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetTypePassword().SetText("my password")
	AssertRender(t, b, "text-field/password-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.trailingIconButton.Send(events.Click)
	})
}

func TestTextFieldClear(t *testing.T) {
	b := NewBody()
	NewTextField(b).AddClearButton().SetText("Hello, world!")
	AssertRender(t, b, "text-field/clear")
}

func TestTextFieldClearClick(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).AddClearButton().SetText("Hello, world!")
	input := ""
	tf.OnInput(func(e events.Event) {
		input = tf.Text()
		if input == "" {
			input = "(cleared)"
		}
	})
	AssertRender(t, b, "text-field/clear-click", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.trailingIconButton.Send(events.Click)
		assert.Equal(t, "", tf.Text())
		assert.Equal(t, "(cleared)", input, "an Input event, as for other edits")
	})
}

func TestTextFieldIcons(t *testing.T) {
	b := NewBody()
	clicked := false
	tf := NewTextField(b).SetTrailingIcon(icons.Euro).SetLeadingIcon(icons.OpenInNew, func(e events.Event) {
		clicked = true
	})
	AssertRender(t, b, "text-field/icons", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.leadingIconButton.Send(events.Click)
		assert.True(t, clicked)
	})
}

func TestTextFieldValidatorValid(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("my secure password")
	tf.SetValidator(func() error {
		if len(tf.Text()) < 12 {
			return errors.New("password must be at least 12 characters")
		}
		return nil
	})
	AssertRender(t, b, "text-field/validator-valid", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.SendChange() // trigger validation
	})
}

func TestTextFieldValidatorInvalid(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(15), units.Em(10))
	})
	tf := NewTextField(b).SetText("my password")
	tf.SetValidator(func() error {
		if len(tf.Text()) < 12 {
			return errors.New("password must be at least 12 characters")
		}
		return nil
	})
	AssertRender(t, b, "text-field/validator-invalid", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.SendChange() // trigger validation
	})
}

func TestTextFieldChange(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b)
	text := ""
	tf.OnChange(func(e events.Event) {
		text = tf.Text()
	})
	AssertRender(t, b, "text-field/change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.HandleEvent(events.NewKey(events.KeyChord, 'G', 0, 0))
		tf.HandleEvent(events.NewKey(events.KeyChord, 'o', 0, 0))
		assert.Equal(t, "", text)
		tf.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
		assert.Equal(t, "Go", text)
	})
}

func TestTextFieldInput(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b)
	n := 0
	text := ""
	tf.OnInput(func(e events.Event) {
		n++
		text = tf.Text()
	})
	AssertRender(t, b, "text-field/input", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.HandleEvent(events.NewKey(events.KeyChord, 'G', 0, 0))
		assert.Equal(t, 1, n)
		assert.Equal(t, "G", text)
		tf.HandleEvent(events.NewKey(events.KeyChord, 'o', 0, 0))
		assert.Equal(t, 2, n)
		assert.Equal(t, "Go", text)
		tf.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
		assert.Equal(t, 2, n)
		assert.Equal(t, "Go", text)
	})
}

// TestTextFieldNewline tests that Shift+Enter inserts a new line in the
// text of a text field, which Enter accepts, and that the cursor moves
// between its lines.
func TestTextFieldNewline(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Y.Em(6) // room for its lines, in the window
	})
	tf := NewTextField(b)
	text := ""
	tf.OnChange(func(e events.Event) {
		text = tf.Text()
	})
	AssertRender(t, b, "text-field/newline", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		for _, r := range "ab" {
			SendKey(tf, r, 0)
		}
		SendKeyFunction(tf, keymap.Newline)
		for _, r := range "ab" { // as wide, for the column of the cursor
			SendKey(tf, r, 0)
		}
		assert.Equal(t, "", text, "no change before Enter")
		assert.Equal(t, "ab\nab", tf.Text())
	}, func() { // laid out on two lines, after it is rendered
		rw := b.Scene.RenderWindow()
		for range 3 {
			rw.waitRenderDone()
			rw.renderWindow()
		}
		rw.waitRenderDone()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		SendKey(tf, 0, key.CodeUpArrow)
		SendKey(tf, 'X', 0)
		SendKey(tf, 0, key.CodeReturnEnter)
		assert.Equal(t, "abX\nab", text)
	})
}

// TestTextFieldNewlineEnd tests that a new line at the end of a text field
// shows its empty line, with the cursor on it, before anything is typed on it.
func TestTextFieldNewlineEnd(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Y.Em(6)
	})
	tf := NewTextField(b)
	AssertRender(t, b, "text-field/newline-end", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.SetFocus()
		for _, r := range "ab" {
			SendKey(tf, r, 0)
		}
		SendKeyFunction(tf, keymap.Newline)
	}, func() {
		rw := b.Scene.RenderWindow()
		for range 3 {
			rw.waitRenderDone()
			rw.renderWindow()
		}
		rw.waitRenderDone()
		assert.Equal(t, 2, tf.numLines)
		assert.Equal(t, 1, tf.cursorLine)
		end, first := tf.charPos(3), tf.charPos(1)
		assert.Greater(t, end.Y, first.Y+tf.lineHeight/2, "cursor on the new line")
		assert.Less(t, end.X, first.X, "at its start")
		ms := b.Scene.Stage.Main
		sp, ok := ms.Sprites.SpriteByNameNoLock(textFieldSpriteName)
		if assert.True(t, ok, "cursor drawn") {
			assert.Equal(t, TextCursorPoint(tf.charRenderPos(3)), sp.EventBBox.Min, "cursor drawn on the new line")
		}
	})
}

// TestTextFieldCursorArrows tests that the cursor stays on the line of a
// text field while moving back to the start of random texts that are typed
// in, and forward to the end, including within ligatures such as fi.
func TestTextFieldCursorArrows(t *testing.T) {
	if testing.Short() {
		t.Skip("random texts")
	}
	b := NewBody()
	tf := NewTextField(b)
	tf.Styler(func(s *styles.Style) {
		s.Min.X.Em(30)
	})
	chars := []rune("abcdefghijklmnopqrstuvwxyz ABCXYZ fffiflffi 0123 .,:;'\"-_()[]/\\!?@#$%&*+=<>")
	rnd := rand.New(rand.NewSource(1))
	texts := []string{"fix the bug", "off the file", "a  b"}
	for range 20 {
		rs := make([]rune, 1+rnd.Intn(20))
		for i := range rs {
			rs[i] = chars[rnd.Intn(len(chars))]
		}
		texts = append(texts, string(rs))
	}
	arrow := func(code key.Codes) {
		tf.HandleEvent(events.NewKey(events.KeyChord, 0, code, 0))
	}
	var steps []func()
	for _, s := range texts {
		steps = append(steps, func() { // types the text, which is laid out after
			b.AsyncLock()
			defer b.AsyncUnlock()
			tf.SetText("")
			for _, r := range s {
				tf.HandleEvent(events.NewKey(events.KeyChord, r, 0, 0))
			}
		}, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			n := len([]rune(s))
			for range n {
				arrow(key.CodeLeftArrow)
			}
			assert.Equal(t, 0, tf.cursorPos, s)
			start := tf.charRenderPos(0)
			lastX := start.X
			for i := range n {
				arrow(key.CodeRightArrow)
				assert.Equal(t, i+1, tf.cursorPos, s)
				pos := tf.charRenderPos(tf.cursorPos)
				assert.InDelta(t, start.Y, pos.Y, 1, "%q: line of the cursor at %d", s, tf.cursorPos)
				assert.GreaterOrEqual(t, pos.X, lastX, "%q: the cursor goes right at %d", s, tf.cursorPos)
				lastX = pos.X
			}
		})
	}
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, b, "text-field/cursor-arrows", steps...)
}

// TestTextFieldCopy tests that copying the selected text, with the keys,
// clears the selection.
func TestTextFieldCopy(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("Hello world")
	AssertRender(t, b, "text-field/copy", func() {
		b.AsyncLock()
		tf.SetFocus()
		tf.SelectAll()
		assert.True(t, tf.hasSelection())
		b.AsyncUnlock()
		src := b.Scene.RenderWindow().SystemWindow.Events()
		for ch, kf := range *keymap.ActiveMap {
			if kf != keymap.Copy {
				continue
			}
			r, code, mods, err := ch.Decode()
			assert.NoError(t, err)
			src.Key(events.KeyDown, r, code, mods)
			src.Key(events.KeyUp, r, code, mods)
			break
		}
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		// the clipboard of the test driver does nothing, so it is not checked
		assert.False(t, tf.hasSelection(), "the selection is cleared")
	})
}

func TestTextFieldEdited(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("text")
	assert.False(t, tf.Edited())
	tf.editText = []rune("texts")
	tf.textEdited()
	assert.True(t, tf.Edited())
	tf.editDone()
	assert.False(t, tf.Edited(), "applied")
	assert.Equal(t, "texts", tf.Text())
}

// TestTextFieldWidths tests that a text field with a long text is as wide
// as its text on one line (its preferred width), within its Max, so that
// it has one line when there is room for it, and that it is narrower than
// its Min when it is given less width, down to the width of its longest
// word, wrapping its text, as text does. (The user agent of the settings
// of the web browser wrapped at its Min of 20ch, over many lines, in a
// window with room for it.)
func TestTextFieldWidths(t *testing.T) {
	const long = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) CogentCore/1.0 Safari/537.36"
	const short = "Mozilla/5.0 (Macintosh; Intel)"
	const words = "the quick brown fox jumps over the lazy dog, again and again and again"
	field := func(width float32, txt string) (tf *TextField, b *Body) {
		b = NewBody()
		fr := NewFrame(b)
		if width > 0 {
			fr.Styler(func(s *styles.Style) { s.Direction = styles.Column; s.Min.X.Dp(width); s.Max.X.Dp(width) })
		}
		tf = NewTextField(fr).SetText(txt)
		return
	}
	lines := func(tf *TextField) float32 {
		return tf.Geom.Size.Actual.Content.Y / tf.lineHeight
	}
	t.Run("short", func(t *testing.T) {
		tf, b := field(0, short)
		RenderImage(b, func() {}, Locked(b, func() {
			assert.InDelta(t, 1, lines(tf), 0.3, "one line")
			assert.Greater(t, tf.Geom.Size.Actual.Total.X, layout.StyleMin(&tf.Styles).X, "wider than its Min, for its text")
		}))
	})
	t.Run("max", func(t *testing.T) {
		tf, b := field(0, long)
		RenderImage(b, func() {}, Locked(b, func() {
			// as wide as its Max (the window is sized to it), wrapping in it
			// (the width of its lines, which wrap within it)
			assert.InDelta(t, tf.Geom.Size.Max.X, tf.Geom.Size.Actual.Content.X, 8)
			assert.LessOrEqual(t, lines(tf), float32(4.3), "a few lines at its Max")
		}))
	})
	t.Run("narrow", func(t *testing.T) {
		tf, b := field(120, words)
		RenderImage(b, func() {}, Locked(b, func() {
			w := tf.Geom.Size.Actual.Content.X
			assert.Less(t, w, layout.StyleMin(&tf.Styles).X, "narrower than its Min")
			assert.GreaterOrEqual(t, w, tf.minContentWidth(), "not narrower than its longest word")
			assert.Greater(t, lines(tf), float32(2.5), "wrapped")
		}))
	})
	t.Run("form", func(t *testing.T) {
		// as in the settings window, which is sized to its content
		skipOnWeb(t, "the window is the size of the page, not of its content")
		b := NewBody()
		st := &struct{ UserAgent string }{long}
		NewForm(b).SetStruct(st)
		RenderImage(b, func() {}, Locked(b, func() {
			var tf *TextField
			b.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
				if x, ok := cw.(*TextField); ok {
					tf = x
				}
				return tf == nil
			})
			if assert.NotNil(t, tf) {
				// (a form has no Max for its fields, which fill its width)
				assert.Greater(t, tf.Geom.Size.Actual.Content.X, 1.5*layout.StyleMin(&tf.Styles).X, "wider than its Min")
				assert.LessOrEqual(t, lines(tf), float32(4.3), "a few lines")
				// a window sized to it is not as wide as its text on one line
				assert.Greater(t, tf.Geom.Size.PrefWidth, float32(800))
				m := units.Ch(contentSizingMeasure)
				m.ToDots(&tf.Styles.UnitContext)
				// (as wide as the measure, within which its text wraps, not as
				// wide as the screen, as it is offered)
				csz := float32(b.Scene.contentSize(image.Pt(4000, 4000)).X)
				assert.Greater(t, csz, m.Dots, "as wide as a readable measure")
				assert.Less(t, csz, m.Dots+200, "within a readable measure")
			}
		}))
	})
}

// TestTextFieldWidthsRow tests that text fields in a row (as of an inline
// form) get the widths of their texts on one line when there is room.
func TestTextFieldWidthsRow(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	a := NewTextField(fr).SetText("MacStandard")
	d := NewTextField(fr).SetText("Standard Mac KeyMap")
	RenderImage(b, func() {}, Locked(b, func() {
		assert.InDelta(t, 1, d.Geom.Size.Actual.Content.Y/d.lineHeight, 0.3, "one line")
		assert.Less(t, a.Geom.Size.Actual.Total.X, d.Geom.Size.Actual.Total.X, "the one with the shorter text is narrower")
	}))
}

// TestTextFieldSetCursorPos tests that the cursor of a text field is put at
// a position in its text (as for one that replaces another in which the
// user was typing), within its text.
func TestTextFieldSetCursorPos(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("hello world")
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.SetCursorPos(5)
		assert.Equal(t, 5, tf.CursorPos())
		tf.SetCursorPos(100)
		assert.Equal(t, 11, tf.CursorPos(), "at most its end")
		tf.SetCursorPos(-1)
		assert.Equal(t, 0, tf.CursorPos())
	})
}

// TestTextFieldSlideOverDrag tests that sliding in a text field that has
// the focus (to select its text, as it is edited) has priority over
// dragging the widget that it is in (as a row of a tree table), and that
// the widget is dragged from a text field that does not have the focus.
func TestTextFieldSlideOverDrag(t *testing.T) {
	b := NewBody()
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) { s.SetAbilities(true, abilities.Draggable) })
	dragged := 0
	row.On(events.DragStart, func(e events.Event) {
		dragged++
		row.Scene.Events.DragStart(row, "row", e)
	})
	tf := NewTextField(row).SetText("some text to select")
	slide := func() {
		b.AsyncLock()
		bb := tf.Geom.TotalBBox
		b.AsyncUnlock()
		from := image.Pt(bb.Min.X+8, (bb.Min.Y+bb.Max.Y)/2)
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Left, from, 0)
		time.Sleep(200 * time.Millisecond) // (past the time to start a drag)
		for i := 1; i <= 8; i++ {
			ev.MouseMove(from.Add(image.Pt(10*i, 0)))
			time.Sleep(10 * time.Millisecond)
		}
		ev.MouseButton(events.MouseUp, events.Left, from.Add(image.Pt(80, 0)), 0)
		time.Sleep(50 * time.Millisecond)
	}
	unfocus := func() {
		b.AsyncLock()
		b.Scene.Events.focusClear() // (the first text field of a window has it)
		b.AsyncUnlock()
	}
	RenderImage(b, unfocus, slide, func() {
		assert.Equal(t, 1, dragged, "dragged from a text field without the focus")
		b.AsyncLock()
		tf.SetFocus()
		b.AsyncUnlock()
	}, slide, func() {
		assert.Equal(t, 1, dragged, "not dragged from the text field being edited")
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, tf.hasSelection(), "its text is selected")
	})
}

// TestTextFieldScrollCursorIntoView tests that a focused text field that
// grows as text is typed into it, at the bottom of a frame that scrolls,
// scrolls its cursor into view, and again after its window gets smaller,
// as when the virtual keyboard of a mobile platform is shown, but not
// when the frame is scrolled away from it otherwise.
func TestTextFieldScrollCursorIntoView(t *testing.T) {
	b := NewBody()
	height := float32(400)
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(height))
		s.Max.Set(units.Dp(300), units.Dp(height))
		s.Overflow.Set(styles.OverflowAuto)
	})
	for range 8 {
		NewTextField(b)
	}
	tf := NewTextField(b)
	tf.Styler(func(s *styles.Style) {
		s.SetTextWrap(true)
		s.Grow.Set(1, 0)
	})
	b.runAndShowNewWindow()
	defer func() {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}()
	rw := b.Scene.RenderWindow()
	render := func() { // the events are handled, and it is rendered
		b.waitNoEvents(rw)
		time.Sleep(50 * time.Millisecond)
		b.waitNoEvents(rw)
	}
	cursorShown := func() bool {
		b.AsyncLock()
		defer b.AsyncUnlock()
		y := tf.charRenderPos(tf.cursorPos).Y - float32(b.Scene.SceneGeom.Pos.Y)
		cmin, cmax := b.Geom.ContentRangeDim(math32.Y)
		return y >= cmin && y+tf.lineHeight <= cmax
	}
	b.AsyncLock()
	tf.SetFocus()
	b.AsyncUnlock()
	render()
	src := rw.SystemWindow.Events()
	for range 6 {
		for _, r := range "The quick brown fox jumps over the lazy dog. " {
			src.KeyChord(r, 0, 0)
		}
		render()
		assert.True(t, cursorShown(), "the cursor is shown as the text field grows")
	}
	b.AsyncLock()
	assert.Greater(t, tf.numLines, 3)
	height = 250 // smaller, as above a virtual keyboard
	b.Update()
	b.AsyncUnlock()
	render()
	assert.True(t, cursorShown(), "the cursor is shown after the frame gets smaller")

	b.AsyncLock()
	b.Scrolls[math32.Y].setValueEvent(0) // scrolled away
	b.AsyncUnlock()
	render()
	assert.False(t, cursorShown(), "not scrolled back to the cursor")
}

// TestTextFieldPasteFilter tests changing the pasted text with
// [TextField.PasteFilter].
func TestTextFieldPasteFilter(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetPasteFilter(strings.ToUpper)
	RenderImage(b, Locked(b, func() {
		tf.Clipboard().Write(mimedata.NewText("pasted"))
		tf.paste()
		assert.Equal(t, "PASTED", tf.Text())
	}))
}

// TestTextFieldTypeOverSelection tests that typing replaces the selected
// text (as all of it, selected with SelectAll), without putting it in the
// clipboard, as in browsers.
func TestTextFieldTypeOverSelection(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("Family")
	RenderImage(b, func() {}, Locked(b, func() {
		tf.Clipboard().Write(mimedata.NewText("kept"))
		tf.SetFocus()
		tf.SelectAll()
	}), func() {
		b.Scene.RenderWindow().SystemWindow.Events().KeyChord('W', key.CodeW, 0)
	}, Locked(b, func() {
		assert.Equal(t, "W", tf.Text(), "replaced")
		assert.Equal(t, "kept", tf.Clipboard().Read([]string{fileinfo.TextPlain}).Text(fileinfo.TextPlain), "the clipboard")
	}))
}

// cursorColumns returns the pixel columns of the given image in the given
// rows that are mostly of the given color, as those of a text cursor.
func cursorColumns(img *image.RGBA, y0, y1 int, clr image.Image) []int {
	r, g, b, _ := colors.ToUniform(clr).RGBA()
	near := func(a uint8, b uint32) bool {
		d := int(a)<<8 - int(b)
		return d > -0x3000 && d < 0x3000
	}
	var cols []int
	for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
		n := 0
		for y := y0; y < y1; y++ {
			c := img.RGBAAt(x, y)
			if near(c.R, r) && near(c.G, g) && near(c.B, b) {
				n++
			}
		}
		if n > (y1-y0)/2 {
			cols = append(cols, x)
		}
	}
	return cols
}

// inkColumns returns whether each pixel column of the given image in the
// given rows has dark (text) pixels in it.
func inkColumns(img *image.RGBA, y0, y1 int) []bool {
	ink := make([]bool, img.Bounds().Max.X)
	for x := range ink {
		for y := y0; y < y1; y++ {
			c := img.RGBAAt(x, y)
			if int(c.R)+int(c.G)+int(c.B) < 3*160 {
				ink[x] = true
				break
			}
		}
	}
	return ink
}

// TestTextFieldCursorPosition tests that the cursor of a text field, at normal
// zoom, is drawn where [TextCursorPoint] puts it, and that it is centered in
// the space between the ink of the characters before and after it, on
// average over the positions between the letters of a text: with the Floor
// of the exact position, it was about a pixel to the left of that space,
// touching the character before it.
func TestTextFieldCursorPosition(t *testing.T) {
	text := "Hello, World! The quick brown fox jumps over lazy dogs"

	// the exact positions between the characters, and the ink of the text
	b := NewBody()
	tf := NewTextField(b).SetText(text)
	tf.Styler(func(s *styles.Style) { s.Min.X.Dp(700) })
	var xs []float32
	var y0, y1 int
	img := RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		for i := 0; i <= len(text); i++ {
			p := tf.charRenderPos(i).Sub(math32.FromPoint(tf.Scene.SceneGeom.Pos))
			xs = append(xs, p.X)
			y0, y1 = int(p.Y)+2, int(p.Y+tf.lineHeight)-2
		}
	})
	ink := inkColumns(img, y0, y1)

	// the cursor is drawn at the columns of TextCursorPoint (its line is
	// 2 pixels wide, centered on it)
	const pos = 1 // between H and e
	cb := NewBody()
	ctf := NewTextField(cb).SetText(text)
	ctf.Styler(func(s *styles.Style) { s.Min.X.Dp(700) })
	cimg := RenderImage(cb, func() {
		cb.AsyncLock()
		ctf.SetFocus()
		cb.AsyncUnlock()
	}, func() {
		cb.AsyncLock()
		ctf.cursorPos = pos
		ctf.updateCursorPosition()
		cb.AsyncUnlock()
	})
	c := TextCursorPoint(math32.Vec2(xs[pos], 0)).X
	assert.Equal(t, []int{c - 1, c}, cursorColumns(cimg, y0, y1, ctf.CursorColor), "the cursor columns, at %.2f", xs[pos])

	// the gaps between the cursor and the ink before and after it
	sumBefore, sumAfter, n := 0, 0, 0
	for i := 1; i < len(text); i++ {
		if text[i-1] == ' ' || text[i] == ' ' {
			continue // only between the ink of two characters
		}
		x := xs[i]
		prev, next := -1, -1 // the last ink column left of x, the first right of it
		for c := int(x); c >= 0; c-- {
			if float32(c)+0.5 < x && ink[c] {
				prev = c
				break
			}
		}
		for c := int(x); c < len(ink); c++ {
			if float32(c)+0.5 > x && ink[c] {
				next = c
				break
			}
		}
		require.True(t, prev >= 0 && next >= 0, "ink around %d", i)
		c := TextCursorPoint(math32.Vec2(x, 0)).X
		sumBefore += (c - 1) - prev - 1 // negative: it overlaps the ink
		sumAfter += next - c - 1
		n++
	}
	before, after := float32(sumBefore)/float32(n), float32(sumAfter)/float32(n)
	t.Logf("%d positions: mean gap to the ink before %.2f, after %.2f", n, before, after)
	assert.InDelta(t, before, after, 0.5, "the cursor is centered between the characters")
}

// newEditTextField returns a new text field with the given text, in a
// new body, wide enough for the text to all be visible.
func newEditTextField(text string) (*Body, *TextField) {
	b := NewBody()
	tf := NewTextField(b).SetText(text)
	tf.Styler(func(s *styles.Style) {
		s.Min.X.Em(30)
	})
	return b, tf
}

// TestTextFieldWordPartMoves tests moving the cursor and deleting by the
// parts of camelCase and snake_case words (#667).
func TestTextFieldWordPartMoves(t *testing.T) {
	b, tf := newEditTextField("tf.layoutCurrent(HTTPServer)")
	AssertRender(t, b, "text-field/word-part-moves", Locked(b, func() {
		tf.SetFocus()
		SendKeyFunction(tf, keymap.Home)
		var stops []int
		for range 6 {
			SendKeyFunction(tf, keymap.WordPartRight)
			stops = append(stops, tf.CursorPos())
		}
		assert.Equal(t, []int{2, 9, 16, 21, 27, 28}, stops)
		SendKeyFunction(tf, keymap.WordPartLeft)
		assert.Equal(t, 21, tf.CursorPos())
		tf.cursorDeleteWordPart(1) // not bound to a key on all platforms
		assert.Equal(t, "tf.layoutCurrent(HTTP)", string(tf.editText))
		SendKeyFunction(tf, keymap.WordPartLeft)
		SendKeyFunction(tf, keymap.WordPartLeft)
		SendKeyFunction(tf, keymap.BackspaceWordPart)
		assert.Equal(t, "tf.Current(HTTP)", string(tf.editText))
		assert.Equal(t, 3, tf.CursorPos())
	}))
}

// TestTextFieldWordMoves tests moving the cursor by words, and to the
// start and end, with the keyboard.
func TestTextFieldWordMoves(t *testing.T) {
	b, tf := newEditTextField("one two three")
	AssertRender(t, b, "text-field/word-moves", Locked(b, func() {
		tf.SetFocus()
		SendKeyFunction(tf, keymap.Home)
		assert.Equal(t, 0, tf.CursorPos())
		SendKeyFunction(tf, keymap.WordRight)
		assert.Equal(t, 3, tf.CursorPos())
		SendKeyFunction(tf, keymap.WordRight)
		assert.Equal(t, 7, tf.CursorPos())
		SendKeyFunction(tf, keymap.WordLeft)
		assert.Equal(t, 4, tf.CursorPos(), "word left goes to the start of the word")
		SendKeyFunction(tf, keymap.WordRight)
		SendKeyFunction(tf, keymap.WordRight)
		assert.Equal(t, 13, tf.CursorPos(), "word right reaches the end of the text")
		SendKeyFunction(tf, keymap.WordLeft)
		assert.Equal(t, 8, tf.CursorPos())
		SendKeyFunction(tf, keymap.MoveLeft)
		assert.Equal(t, 7, tf.CursorPos())
		tf.SetCursorPos(100)
		assert.Equal(t, 13, tf.CursorPos(), "clamped to the end")
		tf.SetCursorPos(2).SetCursorEnd()
		assert.Equal(t, 13, tf.CursorPos())
	}))
}

// TestTextFieldDeleteWords tests deleting words and killing to the end
// of the text with the keyboard.
func TestTextFieldDeleteWords(t *testing.T) {
	b, tf := newEditTextField("one two three")
	AssertRender(t, b, "text-field/delete-words", Locked(b, func() {
		tf.SetFocus()
		SendKeyFunction(tf, keymap.End)
		SendKeyFunction(tf, keymap.BackspaceWord)
		assert.Equal(t, "one two ", string(tf.editText), "deletes the word back to its start")
		assert.Equal(t, 8, tf.CursorPos())
		SendKeyFunction(tf, keymap.Home)
		SendKeyFunction(tf, keymap.DeleteWord)
		assert.Equal(t, " two ", string(tf.editText))
		assert.Equal(t, 0, tf.CursorPos(), "the cursor stays")
		SendKeyFunction(tf, keymap.MoveRight)
		SendKeyFunction(tf, keymap.Kill)
		assert.Equal(t, " ", string(tf.editText))
		assert.Equal(t, 1, tf.CursorPos())
	}))
}

// TestTextFieldBackspaceLine tests deleting to the start of the text, as
// with Command+Backspace on macOS (#1301).
func TestTextFieldBackspaceLine(t *testing.T) {
	b, tf := newEditTextField("one two three")
	RenderImage(b, Locked(b, func() {
		tf.SetFocus()
		SendKeyFunction(tf, keymap.End)
		SendKeyFunction(tf, keymap.MoveLeft)
		SendKeyFunction(tf, keymap.BackspaceLine)
		assert.Equal(t, "e", string(tf.editText))
		assert.Equal(t, 0, tf.CursorPos())
		SendKeyFunction(tf, keymap.BackspaceLine)
		assert.Equal(t, "e", string(tf.editText), "nothing before the cursor")
	}))
	mac, _, ok := keymap.StandardMaps.MapByName("MacStandard")
	require.True(t, ok)
	assert.Equal(t, keymap.BackspaceLine, (*mac)["Meta+Backspace"], "Command+Backspace on macOS")
	assert.Equal(t, keymap.Kill, (*mac)["Meta+Delete"], "Command+Delete on macOS")
}

// TestTextFieldCutPaste tests cutting, copying, and pasting the selected
// text through the clipboard.
func TestTextFieldCutPaste(t *testing.T) {
	b, tf := newEditTextField("hello world")
	AssertRender(t, b, "text-field/cut-paste", Locked(b, func() {
		tf.SetFocus()
		tf.SetSelectRange(textpos.Range{Start: 0, End: 5})
		assert.True(t, tf.hasSelection())
		SendKeyFunction(tf, keymap.Copy)
		assert.False(t, tf.hasSelection(), "copying clears the selection")
		assert.Equal(t, "hello", tf.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain))

		tf.SetSelectRange(textpos.Range{Start: 5, End: 11})
		SendKeyFunction(tf, keymap.Cut)
		assert.Equal(t, "hello", string(tf.editText))
		assert.Equal(t, " world", tf.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain))

		tf.SetCursorPos(0)
		SendKeyFunction(tf, keymap.Paste)
		assert.Equal(t, " worldhello", string(tf.editText))
		assert.Equal(t, 6, tf.CursorPos())

		tf.SetSelectRange(textpos.Range{Start: 6, End: 11})
		tf.SetCursorPos(7)
		SendKeyFunction(tf, keymap.Paste)
		assert.Equal(t, " world world", string(tf.editText), "replaces the selection with the cursor in it")
	}))
}

// TestTextFieldNoEchoCopy tests that the text of a password field is not
// copied or cut to the clipboard.
func TestTextFieldNoEchoCopy(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetTypePassword().SetText("secret")
	AssertRender(t, b, "text-field/no-echo-copy", Locked(b, func() {
		tf.Clipboard().Write(mimedata.NewText("clip"))
		tf.SetSelectRange(textpos.Range{Start: 0, End: 6})
		tf.copy()
		tf.cut()
		assert.Equal(t, "clip", tf.Clipboard().Read([]string{mimedata.TextPlain}).Text(mimedata.TextPlain))
		assert.Equal(t, "secret", string(tf.editText))
	}))
}

// TestTextFieldUndoRedo tests undoing and redoing edits, where quick
// edits are grouped into one undo.
func TestTextFieldUndoRedo(t *testing.T) {
	b, tf := newEditTextField("start")
	AssertRender(t, b, "text-field/undo-redo", Locked(b, func() {
		tf.SetFocus()
		SendKeyFunction(tf, keymap.Undo)
		assert.Equal(t, "start", string(tf.editText), "nothing to undo")
		tf.SetText("")

		TypeText(tf, "hello")
		tf.undos.lastSave = time.Time{} // ends the group of edits
		TypeText(tf, " you")
		assert.Equal(t, "hello you", string(tf.editText))

		SendKeyFunction(tf, keymap.Undo)
		assert.Equal(t, "hello", string(tf.editText), "undoes the last group")
		SendKeyFunction(tf, keymap.Undo)
		assert.Equal(t, "", string(tf.editText), "undoes the first group")
		SendKeyFunction(tf, keymap.Undo)
		assert.Equal(t, "", string(tf.editText))

		SendKeyFunction(tf, keymap.Redo)
		assert.Equal(t, "hello", string(tf.editText))
		SendKeyFunction(tf, keymap.Redo)
		assert.Equal(t, "hello you", string(tf.editText))
		SendKeyFunction(tf, keymap.Redo)
		assert.Equal(t, "hello you", string(tf.editText), "nothing to redo")
	}))
}

// TestTextFieldSearch tests searching the text of a text field.
func TestTextFieldSearch(t *testing.T) {
	b, tf := newEditTextField("abc ABC abc")
	AssertRender(t, b, "text-field/search", Locked(b, func() {
		res := SearchWidgets(b, "abc", UseCase)
		assert.Equal(t, 2, res.Len())
		assert.Equal(t, 3, SearchWidgets(b, "abc", IgnoreCase).Len())
		SearchHighlight(b, res)
		assert.Len(t, tf.highlights, 2)
		SearchSelect(res, 1, SelectSet)
		assert.Equal(t, textpos.Range{Start: 8, End: 11}, tf.selectRange)
		SearchSelect(res, 1, SelectReset)
		assert.False(t, tf.hasSelection())
		assert.Equal(t, "abc ABC abc", string(tf.TextRunes()))
	}))
}

// TestTextFieldCompose tests composing text with an input method, as sent
// by the drivers: the text being composed is shown at the cursor without
// an Input event, and the committed text follows its end as KeyChords.
func TestTextFieldCompose(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("hello world")
	inputs := 0
	tf.OnInput(func(e events.Event) { inputs++ })
	compose := func(text string, start, end int) {
		tf.HandleEvent(events.NewTextComposition(text, start, end))
	}
	AssertRender(t, b, "text-field/compose", func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		tf.SetFocus()
		tf.cursorPos = 6
		compose("にほん", 3, 3)
		assert.Equal(t, "hello にほんworld", string(tf.editText))
		assert.Equal(t, 9, tf.cursorPos)
		compose("日本", 0, 2) // converted, with the clause selected
		assert.Equal(t, "hello 日本world", string(tf.editText))
		assert.Equal(t, 8, tf.cursorPos)
		assert.Equal(t, 0, inputs)
	}, func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		// commit
		compose("", 0, 0)
		assert.Equal(t, "hello world", string(tf.editText))
		assert.Equal(t, 6, tf.cursorPos)
		for _, r := range "日本" {
			tf.HandleEvent(events.NewKey(events.KeyChord, r, 0, 0))
		}
		assert.Equal(t, "hello 日本world", string(tf.editText))
		assert.Equal(t, 8, tf.cursorPos)

		// composing replaces the selection
		tf.selectRange.Start, tf.selectRange.End = 0, 5
		tf.cursorPos = 5
		compose("x", 1, 1)
		assert.Equal(t, "x 日本world", string(tf.editText))
		compose("", 0, 0)
		assert.Equal(t, " 日本world", string(tf.editText))
	})
}

// TestTextFieldTextInputBefore tests that a focused text field sets the
// text before its cursor in the text input state of its window, which
// the keyboard of iOS uses for its predictions: after the cursor moves,
// as by a tap, before the text being composed, and none for a password.
func TestTextFieldTextInputBefore(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("Milk and eggs")
	pw := NewTextField(b).SetTypePassword().SetText("secret")
	before := func() string {
		rw := b.Scene.RenderWindow()
		if rw.textInput == nil {
			return "<none>"
		}
		return rw.textInput.Before
	}
	b.runAndShowNewWindow()
	defer func() {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}()
	locked := func(fun func()) {
		b.AsyncLock()
		defer b.AsyncUnlock()
		fun()
	}
	locked(func() {
		tf.SetFocus()
		tf.cursorPos = 8
		tf.updateTextInput()
		assert.Equal(t, "Milk and", before())
		tf.cursorPos = 4 // moved, as by a tap
		tf.updateTextInput()
		assert.Equal(t, "Milk", before())
		tf.HandleEvent(events.NewTextComposition("にほん", 3, 3))
		tf.updateTextInput()
		assert.Equal(t, "Milk", before(), "before the text being composed")
		tf.HandleEvent(events.NewTextComposition("", 0, 0))
		pw.SetFocus()
		pw.cursorPos = 6
		pw.updateTextInput()
		assert.Equal(t, "", before(), "not the text of a password")
	})
}

// TestTextFieldBackspace tests deleting the rune before the cursor, and
// the selection, with backspace.
func TestTextFieldBackspace(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("hello")
	RenderImage(b, Locked(b, func() {
		tf.SetFocus()
		SendKeyFunction(tf, keymap.End)
		SendKeyFunction(tf, keymap.Backspace)
		SendKeyFunction(tf, keymap.Backspace)
		assert.Equal(t, "hel", string(tf.editText))
		SendKeyFunction(tf, keymap.Home)
		SendKeyFunction(tf, keymap.Backspace)
		assert.Equal(t, "hel", string(tf.editText), "nothing before the start")
		SendKeyFunction(tf, keymap.SelectAll)
		SendKeyFunction(tf, keymap.Backspace)
		assert.Equal(t, "", string(tf.editText), "the selection")
	}))
}

// TestTextFieldWrappedLines tests moving the cursor up and down the lines
// of a text field whose text wraps.
func TestTextFieldWrappedLines(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("one two three four five six seven eight nine ten eleven twelve")
	tf.Styler(func(s *styles.Style) {
		s.Min.X.Em(8)
		s.Max.X.Em(8)
	})
	AssertRender(t, b, "text-field/wrapped-lines", Locked(b, func() {
		require.Greater(t, tf.numLines, 2, "the text wraps")
		tf.SetFocus()
		SendKeyFunction(tf, keymap.Home)
		assert.Equal(t, 0, tf.cursorLine)
		SendKeyFunction(tf, keymap.MoveDown)
		SendKeyFunction(tf, keymap.MoveDown)
		assert.Equal(t, 2, tf.cursorLine)
		SendKeyFunction(tf, keymap.MoveUp)
		assert.Equal(t, 1, tf.cursorLine)
		pos := tf.cursorPos
		rn, code, mods, err := keymap.MoveDown.Chord().Decode()
		require.NoError(t, err)
		mods.SetFlag(true, key.Shift)
		sendKeyMods(tf, rn, code, mods)
		assert.True(t, tf.hasSelection(), "shift selects")
		assert.Greater(t, tf.cursorPos, pos)
		for range tf.numLines {
			SendKeyFunction(tf, keymap.MoveDown)
		}
		assert.Equal(t, tf.numLines-1, tf.cursorLine, "stops at the last line")
		for range tf.numLines {
			SendKeyFunction(tf, keymap.MoveUp)
		}
		assert.Equal(t, 0, tf.cursorLine, "stops at the first line")
	}))
}

// TestTextFieldContextMenuError tests the context menu of a text field,
// and clearing a validation error when the text becomes valid.
func TestTextFieldContextMenuError(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Em(15), units.Em(6)) })
	tf := NewTextField(b).SetText("short")
	tf.SetValidator(func() error {
		if len(tf.Text()) < 8 {
			return errors.New("too short")
		}
		return nil
	})
	RenderImage(b, Locked(b, func() {
		m := NewScene()
		tf.contextMenu(m, image.Point{})
		assert.NotNil(t, ButtonByText(m, "Copy"))
		assert.NotNil(t, ButtonByText(m, "Paste"))
		tf.SetReadOnly(true)
		m = NewScene()
		tf.contextMenu(m, image.Point{})
		assert.Nil(t, ButtonByText(m, "Paste"), "read-only")
		tf.SetReadOnly(false)

		tf.SendChange()
		assert.Error(t, tf.error)
		tf.SetText("long enough")
		tf.SendChange()
		assert.NoError(t, tf.error, "cleared")
	}))
}

// TestTextFieldReadOnlyShiftClick tests that shift clicking a read-only
// text field, as when selecting the rows of a table, does not select
// its text (#1559), while it does for an editable one.
func TestTextFieldReadOnlyShiftClick(t *testing.T) {
	b := NewBody()
	ro := NewTextField(b).SetText("read only text")
	ro.SetReadOnly(true)
	ed := NewTextField(b).SetText("editable text")
	var shift key.Modifiers
	shift.SetFlag(true, key.Shift)
	click := func(tf *TextField) func() {
		return func() {
			b.AsyncLock()
			bb := tf.Geom.ContentBBox
			b.AsyncUnlock()
			ev := b.Scene.RenderWindow().SystemWindow.Events()
			for i, x := range []int{2, 60} {
				var mods key.Modifiers
				if i == 1 {
					mods = shift
				}
				p := image.Pt(bb.Min.X+x, (bb.Min.Y+bb.Max.Y)/2)
				ev.MouseButton(events.MouseDown, events.Left, p, mods)
				ev.MouseButton(events.MouseUp, events.Left, p, mods)
				// (past the double click interval)
				time.Sleep(DynamicsSettings.DoubleClickInterval + 50*time.Millisecond)
			}
		}
	}
	RenderImage(b, click(ro), click(ed), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, ro.hasSelection(), "read only")
		assert.True(t, ed.hasSelection(), "editable")
	})
}

// TestTextFieldEllipsis tests that a read-only text field that does not
// wrap shows as much of its text as fits, ending with an ellipsis, and
// the range of it that is visible, as it is edited, when it is selected (#1568).
func TestTextFieldEllipsis(t *testing.T) {
	b := NewBody()
	long := strings.Repeat("a long value that does not fit ", 5)
	ro := NewTextField(b).SetText(long)
	ro.SetReadOnly(true)
	ed := NewTextField(b).SetText(long)
	short := NewTextField(b).SetText("short")
	short.SetReadOnly(true)
	for _, tf := range []*TextField{ro, ed, short} {
		tf.Styler(func(s *styles.Style) {
			s.Max.X.Dp(150)
			s.Text.WhiteSpace = text.WrapNever
		})
	}
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, ro.renderVisible.Truncated, "read only: cut with an ellipsis")
		assert.False(t, ed.renderVisible.Truncated, "editable: the visible range")
		assert.False(t, short.renderVisible.Truncated, "short: all of it fits")
		ro.SelectAll()
		ro.Render()
		assert.False(t, ro.renderVisible.Truncated, "selected: the visible range")
	})
}

// TestTextFieldAlign tests that the text of a text field is aligned at the
// end and center, as it is typed, with the cursor and clicks at the same
// positions as the text (#876).
func TestTextFieldAlign(t *testing.T) {
	for _, al := range []text.Aligns{text.Start, text.Center, text.End} {
		b := NewBody()
		tf := NewTextField(b).SetText("hello")
		tf.Styler(func(s *styles.Style) {
			s.Min.X.Dp(300)
			s.Text.Align = al
		})
		RenderImage(b, Locked(b, func() {
			tf.SetFocus()
			tf.cursorEnd()
			TypeText(tf, " world")
		}), Locked(b, func() {
			assert.Equal(t, "hello world", string(tf.editText))
			right := tf.Geom.Pos.Content.X + tf.Geom.Size.Actual.Content.X
			end := tf.charRenderPos(len(tf.editText)).X
			start := tf.charRenderPos(0).X
			left := tf.Geom.Pos.Content.X
			switch al {
			case text.Start:
				assert.InDelta(t, left, start, 1, "at the start")
			case text.End:
				assert.InDelta(t, right, end+tf.CursorWidth.Dots, 2, "at the end")
			default:
				assert.InDelta(t, start-left, right-end-tf.CursorWidth.Dots, 2, "centered")
			}
			// a click in the middle of the text puts the cursor there
			mid := tf.charRenderPos(6)
			mid.X += 0.25 * (tf.charRenderPos(7).X - mid.X)
			mid.Y += tf.lineHeight / 2
			assert.Equal(t, 6, tf.pixelToCursor(mid.ToPoint()))
		}))
	}
}

func TestSpellWords(t *testing.T) {
	words, ranges := spellWords([]rune("Teh quick, brwon fox's file.txt x2 snake_case end. It's “quoted” a-b"))
	assert.Equal(t, []string{"Teh", "quick", "brwon", "fox's", "end", "It's", "quoted"}, words)
	assert.Equal(t, textpos.Range{Start: 0, End: 3}, ranges[0])
	assert.Equal(t, textpos.Range{Start: 11, End: 16}, ranges[2])
}

// TestTextFieldSpellCheck tests that misspelled words of a text field are
// underlined, other than the one being typed, and that the context menu
// corrects one (#711).
func TestTextFieldSpellCheck(t *testing.T) {
	InitSpell()
	if spell.Spell == nil {
		t.Skip("no spell checker")
	}
	b := NewBody()
	tf := NewTextField(b).SetSpellCheck(true).SetText("the quick brwon fox")
	NewTextField(b).SetText("no brwon check") // off by default
	RenderImage(b, Locked(b, func() {
		require.Len(t, tf.spelling.misspelled, 1)
		assert.Equal(t, textpos.Range{Start: 10, End: 15}, tf.spelling.misspelled[0])
		assert.Len(t, tf.misspelledShown(), 1)

		tf.SetFocus()
		tf.cursorPos = 15 // at the end of the word, as when typing it
		assert.Len(t, tf.misspelledShown(), 0, "the word being typed")
		tf.cursorPos = 0
		assert.Len(t, tf.misspelledShown(), 1)

		// the context menu has the corrections of the word at the position
		m := NewScene()
		pos := tf.charRenderPos(12).ToPoint().Add(image.Pt(1, 2))
		tf.spellMenu(m, pos)
		require.Greater(t, m.NumChildren(), 3, "corrections, learn, ignore, separator")
		suggest, _ := spell.Spell.CheckWord("brwon")
		require.Contains(t, suggest, "brown")
		tf.replaceWord(tf.spelling.misspelled[0], "brwon", "brown")
		assert.Equal(t, "the quick brown fox", string(tf.editText))
		assert.Len(t, tf.misspelledShown(), 0)
	}))
}

// TestTextFieldClearCursor tests that clearing a text field moves its cursor
// to the start, so that typing in it does not insert past the end of its text
// (as in an editable chooser, which is cleared as it gets the focus: opening
// a page of the docs and then typing in its page chooser crashed).
func TestTextFieldClearCursor(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b).SetText("Install")
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.SetFocus()
		tf.cursorEnd()
		tf.clear()
		assert.Equal(t, 0, tf.cursorPos)
		tf.insertAtCursor("b")
		assert.Equal(t, "b", string(tf.editText))
		assert.Equal(t, 1, tf.cursorPos)
	})
}

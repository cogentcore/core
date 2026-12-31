// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package textcore provides the widgets for viewing and editing text:
// [Base], [Editor], and the diff and twin editors built on them.
package textcore

//go:generate core generate

import (
	"image"

	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/lines"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/text/textpos"
)

// TODO: move these into an editor settings object
var (
	// Maximum amount of clipboard history to retain
	clipboardHistoryMax = 100 // `default:"100" min:"0" max:"1000" step:"5"`
)

// Base is a widget with basic infrastructure for viewing and editing
// [lines.Lines] of monospaced text, used in [textcore.Editor] and
// terminal. There can be multiple Base widgets for each lines buffer.
//
// Use NeedsRender to drive an render update for any change that does
// not change the line-level layout of the text.
//
// All updating in the Base should be within a single goroutine,
// as it would require extensive protections throughout code otherwise.
type Base struct { //core:embedder
	core.Frame

	// Lines is the text lines content for this editor.
	Lines *lines.Lines `set:"-" json:"-" xml:"-"`

	// CursorWidth is the width of the cursor.
	// This should be set in Stylers like all other style properties.
	CursorWidth units.Value

	// LineNumberColor is the color used for the side bar containing the line numbers.
	// This should be set in Stylers like all other style properties.
	LineNumberColor image.Image

	// SelectColor is the color used for the user text selection background color.
	// This should be set in Stylers like all other style properties.
	SelectColor image.Image

	// ErrorColor is the background color of the regions of the code errors
	// of the text (see [Base.SetCodeErrors]).
	// This should be set in Stylers like all other style properties.
	ErrorColor image.Image

	// HighlightColor is the color used for the text highlight background color (like in find).
	// This should be set in Stylers like all other style properties.
	HighlightColor image.Image

	// CursorColor is the color used for the text editor cursor bar.
	// This should be set in Stylers like all other style properties.
	CursorColor image.Image

	// AutoscrollOnInput scrolls the display to the end when Input events are received.
	AutoscrollOnInput bool

	// viewID is the unique id of the Lines view.
	viewID int

	// cursorOn is whether the cursor of this editor is on: started and not
	// stopped (see [Base.toggleCursor]), so that it is started again when
	// the sprites are removed, even if the editor is not focused (as when
	// its cursor is shown with [Base.SetCursorShow]).
	cursorOn bool

	// charSize is the render size of one character (rune).
	// Y = line height, X = total glyph advance.
	charSize math32.Vector2

	// visSizeAlloc is the Geom.Size.Alloc.Total subtracting extra space,
	// available for rendering text lines and line numbers.
	visSizeAlloc math32.Vector2

	// lastVisSizeAlloc is the last visSizeAlloc used in laying out lines.
	// It is used to trigger a new layout only when needed.
	lastVisSizeAlloc math32.Vector2

	// visSize is the height in lines and width in chars of the visible area.
	visSize image.Point

	// linesSize is the height in lines and width in chars of the Lines text area,
	// (excluding line numbers), which can be larger than the visSize.
	linesSize image.Point

	// scrollPos is the position of the scrollbar, in units of lines of text.
	// fractional scrolling is supported.
	scrollPos float32

	// hasLineNumbers indicates that this editor has line numbers
	// (per [Editor] option)
	hasLineNumbers bool

	// lineNumberOffset is the horizontal offset in chars for the start of text
	// after line numbers. This is 0 if no line numbers.
	lineNumberOffset int

	// totalSize is total size of all text, including line numbers,
	// multiplied by charSize.
	totalSize math32.Vector2

	// lineNumberDigits is the number of line number digits needed.
	lineNumberDigits int

	// CursorPos is the current cursor position.
	CursorPos textpos.Pos `set:"-" edit:"-" json:"-" xml:"-"`

	// isScrolling is true when scrolling: prevents keeping current cursor position
	// in view.
	isScrolling bool

	// cursorTarget is the target cursor position for externally set targets.
	// It ensures that the target position is visible.
	cursorTarget textpos.Pos

	// composition is the state of text being composed with an input method.
	composition composition

	// cursorColumn is the desired cursor column, in cells, where the cursor
	// was last when moved using left / right arrows.
	// It is used when doing up / down to not always go to short line columns.
	cursorColumn int

	// posHistoryIndex is the current index within PosHistory.
	posHistoryIndex int

	// selectStart is the starting point for selection, which will either
	// be the start or end of selected region depending on subsequent selection.
	selectStart textpos.Pos

	// SelectRegion is the current selection region.
	SelectRegion textpos.Region `set:"-" edit:"-" json:"-" xml:"-"`

	// previousSelectRegion is the previous selection region that was actually rendered.
	// It is needed to update the render.
	previousSelectRegion textpos.Region

	// codeErrors are the code errors of the text (see [Base.SetCodeErrors]).
	codeErrors []CodeError

	// Highlights is a slice of regions representing the highlighted
	// regions, e.g., for search results.
	Highlights []textpos.Region `set:"-" edit:"-" json:"-" xml:"-"`

	// scopelights is a slice of regions representing the highlighted
	// regions specific to scope markers.
	scopelights []textpos.Region

	// InputPos, if set, returns the position at which text is input in a
	// read-only editor that sends the text typed in it elsewhere, such as
	// the cursor of a terminal, and whether text is input now. The text
	// being composed with an input method (IME) is shown there.
	InputPos func() (textpos.Pos, bool)

	// LinkHandler handles link clicks.
	// If it is nil, they are sent to the standard web URL handler.
	LinkHandler func(tl *rich.Hyperlink)

	// PasteHandler, if set, is called by [Base.Paste] (from its key, the
	// context menu, or a middle click) with the clipboard, before the text
	// on it is pasted, and returns whether it took the paste, as an app that
	// attaches an image or files on the clipboard, so that no text is pasted.
	// See also [Base.PasteAvailable].
	PasteHandler func(cb system.Clipboard) bool

	// PasteAvailable, if set, returns whether there is something on the
	// given clipboard to paste, which enables the Paste of the context menu,
	// as an image or files that the [Base.PasteHandler] takes. If it is
	// nil, Paste is enabled when the clipboard is not empty.
	PasteAvailable func(cb system.Clipboard) bool

	// lineRenders are the cached rendered lines of text.
	lineRenders []renderCache

	// lineNoRenders are the cached rendered line numbers
	lineNoRenders []renderCache

	// displayCheck is the state of the checking of the display
	// (see core.DebugSettingsData.TextDisplayCheck).
	displayCheck displayCheck

	// tabRender is a shaped tab
	tabRender *shaped.Lines

	// selectMode is a boolean indicating whether to select text as the cursor moves.
	selectMode bool

	// lastWasTabAI indicates that last key was a Tab auto-indent
	lastWasTabAI bool

	// lastWasUndo indicates that last key was an undo
	lastWasUndo bool

	// targetSet indicates that a scroll to the cursorTarget has been
	// deferred (see [Base.SetCursorTarget]), so that it is deferred once.
	targetSet bool

	// targetTries is the number of renders that the deferred scroll to
	// the cursorTarget has waited for the layout to settle.
	targetTries int

	lastRecenter int

	// autoInserted is the stack of closing brackets that were
	// auto-inserted after the cursor on line autoInsertLine, which are
	// typed over when typed right before them, so that typing the
	// closing bracket does not duplicate it.
	autoInserted   []rune
	autoInsertLine int

	lastFilename string
}

func (ed *Base) WidgetValue() any { return ed.Lines.Text() }

func (ed *Base) SetWidgetValue(value any) error {
	ed.Lines.SetString(reflectx.ToString(value))
	return nil
}

func (ed *Base) Init() {
	ed.Frame.Init()
	ed.Styles.Font.Family = rich.Monospace // critical
	ed.SetLines(lines.NewLines())
	ed.handleDisplayCheck()
	ed.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Activatable, abilities.Hoverable, abilities.Slideable, abilities.DoubleClickable, abilities.TripleClickable)
		s.SetAbilities(!ed.IsReadOnly(), abilities.Focusable)
		s.SetAbilities(false, abilities.ScrollableUnattended)
		ed.CursorWidth.Dp(1)
		ed.LineNumberColor = nil
		ed.SelectColor = colors.Scheme.Select.Container
		ed.HighlightColor = colors.Scheme.Warn.Container
		ed.ErrorColor = colors.Scheme.Error.Container
		ed.CursorColor = colors.Scheme.Primary.Base

		s.Cursor = cursors.Text
		s.VirtualKeyboard = styles.KeyboardMultiLine
		// if core.SystemSettings.Base.WordWrap {
		// 	s.Text.WhiteSpace = styles.WhiteSpacePreWrap
		// } else {
		// 	s.Text.WhiteSpace = styles.WhiteSpacePre
		// }
		s.Text.NoIndent()
		s.Text.Direction = rich.LTR // code is in all languages
		s.Text.LineHeight = 1.3
		s.Text.WhiteSpace = text.WrapNever
		s.Font.Family = rich.Monospace
		s.Grow.Set(1, 0)
		s.Overflow.Set(styles.OverflowAuto) // absorbs all
		s.Border.Radius = styles.BorderRadiusLarge
		s.Margin.Zero()
		s.Padding.Set(units.Em(0.5))
		s.Align.Content = styles.Start
		s.Align.Items = styles.Start
		s.Text.Align = text.Start
		s.Text.AlignV = text.Start
		s.Text.TabSize = core.SystemSettings.Editor.TabSize
		s.Color = colors.Scheme.OnSurface
		s.Min.X.Em(10)

		s.MaxBorder.Width.Set(units.Dp(2))
		s.Background = colors.Scheme.SurfaceContainerLow
		if s.IsReadOnly() {
			s.Background = colors.Scheme.SurfaceContainer
		}
		// note: a blank background does NOT work for depth color rendering
		if s.Is(states.Focused) {
			s.StateLayer = 0
			s.Border.Width.Set(units.Dp(2))
		}
	})

	ed.OnClose(func(e events.Event) {
		ed.editDone()
	})
}

func (ed *Base) Destroy() {
	ed.stopCursor()
	// Our view is deleted so that its listeners, which use us,
	// are not called anymore.
	if ed.Lines != nil {
		ed.Lines.DeleteView(ed.viewID)
		ed.viewID = -1
	}
	ed.Frame.Destroy()
}

func (ed *Base) NumLines() int {
	if ed.Lines != nil {
		return ed.Lines.NumLines()
	}
	return 0
}

// editDone completes editing and copies the active edited text to the text;
// called when the return key is pressed or goes out of focus
func (ed *Base) editDone() {
	if ed.Lines != nil {
		ed.Lines.EditDone() // sends the change event
	}
	ed.clearSelected()
}

// reMarkup triggers a complete re-markup of the entire text --
// can do this when needed if the markup gets off due to multi-line
// formatting issues -- via Recenter key
func (ed *Base) reMarkup() {
	if ed.Lines == nil {
		return
	}
	ed.Lines.ReMarkup()
}

// IsNotSaved returns true if buffer was changed (edited) since last Save.
func (ed *Base) IsNotSaved() bool {
	return ed.Lines != nil && ed.Lines.IsNotSaved()
}

// Clear resets all the text in the buffer for this editor.
func (ed *Base) Clear() {
	if ed.Lines == nil {
		return
	}
	ed.Lines.SetText([]byte{})
}

// resetState resets all the random state variables, when opening a new buffer etc
func (ed *Base) resetState() {
	ed.SelectReset()
	ed.Highlights = nil
	ed.scopelights = nil
	if ed.Lines == nil || ed.lastFilename != ed.Lines.Filename() { // don't reset if reopening..
		ed.CursorPos = textpos.Pos{}
	}
}

// SendInput sends the [events.Input] event, for fine-grained updates.
func (ed *Base) SendInput() {
	ed.Send(events.Input)
}

// SendClose sends the [events.Close] event, when lines buffer is closed.
func (ed *Base) SendClose() {
	ed.Send(events.Close)
}

// SetLines sets the [lines.Lines] that this is an editor of,
// creating a new view for this editor and connecting to events.
func (ed *Base) SetLines(ln *lines.Lines) *Base {
	oldln := ed.Lines
	if ed == nil || (ln != nil && oldln == ln) {
		return ed
	}
	if oldln != nil {
		oldln.DeleteView(ed.viewID)
		ed.viewID = -1
	}
	ed.Lines = ln
	ed.resetState()
	if ln != nil {
		ln.Settings.EditorSettings = core.SystemSettings.Editor
		wd := ed.linesSize.X
		if wd == 0 {
			wd = 80
		}
		ed.viewID = ln.NewView(wd)
		ln.OnChange(ed.viewID, func(e events.Event) {
			ed.validateCursor() // could have changed with remarkup
			ed.NeedsRender()
			ed.SendChange()
		})
		ln.OnInput(ed.viewID, func(e events.Event) {
			if ed.AutoscrollOnInput {
				ed.SetCursorTarget(textpos.PosErr) // special code to go to end
			}
			ed.NeedsRender()
			ed.SendInput()
		})
		// The markup is updated in the background, and then the
		// listeners must have the lock of our scene. They only render
		// us again, so they are skipped if our scene is not shown, so
		// that a scene that is closing does not block the updates of the
		// other views.
		ln.SetAsyncRunner(ed.viewID, func(f func()) {
			if !ed.AsyncLockIfShown() {
				return
			}
			defer ed.AsyncUnlock()
			f()
		})
		ln.OnVirtualText(ed.viewID, func(e events.Event) {
			ed.NeedsRender()
		})
		ln.OnClose(ed.viewID, func(e events.Event) {
			ed.SetLines(nil)
			ed.SendClose()
		})
		phl := ln.PosHistoryLen()
		if phl > 0 {
			cp, _ := ln.PosHistoryAt(phl - 1)
			ed.posHistoryIndex = phl - 1
			ed.SetCursorShow(cp)
		} else {
			ed.SetCursorShow(textpos.Pos{})
		}
	}
	ed.NeedsRender()
	return ed
}

// styleBase applies the editor styles.
func (ed *Base) styleBase() {
	if ed.NeedsRebuild() {
		highlighting.UpdateFromTheme()
		if ed.Lines != nil {
			ed.Lines.SetHighlighting(core.AppearanceSettings.Highlighting)
		}
	}
	ed.Frame.Style()
	ed.CursorWidth.ToDots(&ed.Styles.UnitContext)
}

func (ed *Base) Style() {
	ed.styleBase()
	ed.styleSizes()
}

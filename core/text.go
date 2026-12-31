// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"cogentcore.org/core/base/elide"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/matcolor"
	"cogentcore.org/core/core/layout"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/htmltext"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/text/textpos"
)

// Text is a widget for rendering text. It supports full HTML styling,
// including links. By default, text wraps and collapses whitespace, although
// you can change this by changing [styles.Text.WhiteSpace].
type Text struct {
	WidgetBase

	// Text is the text to display. If the text has the
	// [abilities.Translate] ability, which it does by default, its
	// translation to the language of the user is displayed, if there is one.
	Text string

	// Type is the styling type of text to use.
	// It defaults to [TextBodyLarge].
	Type TextTypes

	// Links is the list of links in the text.
	Links []rich.Hyperlink `copier:"-" json:"-" xml:"-" set:"-"`

	// richText is the conversion of the HTML text source.
	// This is what is actually rendered.
	richText rich.Text

	// minWordKey is the text and font size that minWord is for.
	minWordKey minWordKey

	// minWord is the cached width of the longest word, for minContentWidth.
	minWord float32

	// wrapWidth is the width that the text was last wrapped in by SizeDown,
	// which it wraps in again only if its allocated width changes.
	wrapWidth float32

	// richSource is the source that richText was made from, so that
	// a restyle that changes neither the text nor its style does not
	// parse the HTML again.
	richSource richTextSource

	// paintSource is the richSource that paintText was made from.
	paintSource richTextSource

	// SelectRange is the selected range, in terms of rune indexes
	// into the richText.Join() runes.
	selectRange textpos.Range

	// selectAnchor is the rune index where a selection by sliding started,
	// which stays an end of the selection as the other end moves.
	selectAnchor int

	// selectTexts are the texts that a selection by sliding that started in
	// this text can extend to, in the order of the document (see
	// [Text.selectTo]), found when it started.
	selectTexts []*Text

	// highlights are regions that will be highlighted in the text
	// when rendered. Indexes are into richText.Join() runes.
	highlights []textpos.Range

	// paintText is the [shaped.Lines] for the text.
	paintText *shaped.Lines

	// normalCursor is the cached cursor to display when there
	// is no link being hovered.
	normalCursor cursors.Cursor
}

// TextTypes is an enum containing the different
// possible styling types of [Text] widgets.
type TextTypes int32 //enums:enum -trim-prefix Text

const (
	// TextDisplayLarge is large, short, and important
	// display text with a default font size of 57dp.
	TextDisplayLarge TextTypes = iota
	// TextDisplayMedium is medium-sized, short, and important
	// display text with a default font size of 45dp.
	TextDisplayMedium
	// TextDisplaySmall is small, short, and important
	// display text with a default font size of 36dp.
	TextDisplaySmall

	// TextHeadlineLarge is large, high-emphasis
	// headline text with a default font size of 32dp.
	TextHeadlineLarge
	// TextHeadlineMedium is medium-sized, high-emphasis
	// headline text with a default font size of 28dp.
	TextHeadlineMedium
	// TextHeadlineSmall is small, high-emphasis
	// headline text with a default font size of 24dp.
	TextHeadlineSmall

	// TextTitleLarge is large, medium-emphasis
	// title text with a default font size of 22dp.
	TextTitleLarge
	// TextTitleMedium is medium-sized, medium-emphasis
	// title text with a default font size of 16dp.
	TextTitleMedium
	// TextTitleSmall is small, medium-emphasis
	// title text with a default font size of 14dp.
	TextTitleSmall

	// TextBodyLarge is large body text used for longer
	// passages of text with a default font size of 16dp.
	TextBodyLarge
	// TextBodyMedium is medium-sized body text used for longer
	// passages of text with a default font size of 14dp.
	TextBodyMedium
	// TextBodySmall is small body text used for longer
	// passages of text with a default font size of 12dp.
	TextBodySmall

	// TextLabelLarge is large text used for label text (like a caption
	// or the text inside a button) with a default font size of 14dp.
	TextLabelLarge
	// TextLabelMedium is medium-sized text used for label text (like a caption
	// or the text inside a button) with a default font size of 12dp.
	TextLabelMedium
	// TextLabelSmall is small text used for label text (like a caption
	// or the text inside a button) with a default font size of 11dp.
	TextLabelSmall

	// TextSupporting is medium-sized supporting text typically used for
	// secondary dialog information below the title. It has a default font
	// size of 14dp and color of [colors.Scheme.OnSurfaceVariant].
	TextSupporting
)

func (tx *Text) WidgetValue() any { return &tx.Text }

func (tx *Text) OnBind(value any, tags reflect.StructTag) {
	tx.Styles.SetAbilities(false, abilities.Translate) // it displays data
}

// PaintText returns the shaped representation of the text,
// which is needed for some specific special-case rendering
// situations.
func (tx *Text) PaintText() *shaped.Lines {
	return tx.paintText
}

func (tx *Text) Init() {
	tx.WidgetBase.Init()
	tx.AddContextMenu(tx.contextMenu)
	tx.SetType(TextBodyLarge)
	tx.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Selectable, abilities.DoubleClickable, abilities.TripleClickable, abilities.LongPressable, abilities.Slideable)
		if len(tx.Links) > 0 {
			s.SetAbilities(true, abilities.Clickable, abilities.LongHoverable, abilities.LongPressable)
		}
		if !tx.IsReadOnly() {
			s.Cursor = cursors.Text
		}
		s.GrowWrap = true // for text that is not aligned at the start; see below

		// Text styles based on https://m3.material.io/styles/typography/type-scale-tokens
		// We use Em for line height so that it scales properly with font size changes.
		switch tx.Type {
		case TextLabelLarge:
			s.Text.LineHeight = 20.0 / 14
			s.Font.Size.Dp(14)
			s.Font.Weight = rich.Medium
		case TextLabelMedium:
			s.Text.LineHeight = 16.0 / 12
			s.Font.Size.Dp(12)
			s.Font.Weight = rich.Medium
		case TextLabelSmall:
			s.Text.LineHeight = 16.0 / 11
			s.Font.Size.Dp(11)
			s.Font.Weight = rich.Medium
		case TextBodyLarge:
			s.Text.LineHeight = 24.0 / 16
			// s.Font.Size.Dp(16) // already the default so don't specify (to allow for inheritance) (important)
			s.Font.Weight = rich.Normal
		case TextSupporting:
			s.Color = colors.Scheme.OnSurfaceVariant
			fallthrough
		case TextBodyMedium:
			s.Text.LineHeight = 20.0 / 14
			s.Font.Size.Dp(14)
			s.Font.Weight = rich.Normal
		case TextBodySmall:
			s.Text.LineHeight = 16.0 / 12
			s.Font.Size.Dp(12)
			s.Font.Weight = rich.Normal
		case TextTitleLarge:
			s.Text.LineHeight = 28.0 / 22
			s.Font.Size.Dp(22)
			s.Font.Weight = rich.Normal
		case TextTitleMedium:
			s.Text.LineHeight = 24.0 / 16
			s.Font.Size.Dp(16)
			s.Font.Weight = rich.Bold
		case TextTitleSmall:
			s.Text.LineHeight = 20.0 / 14
			s.Font.Size.Dp(14)
			s.Font.Weight = rich.Medium
		case TextHeadlineLarge:
			s.Text.LineHeight = 40.0 / 32
			s.Font.Size.Dp(32)
			s.Font.Weight = rich.Normal
		case TextHeadlineMedium:
			s.Text.LineHeight = 36.0 / 28
			s.Font.Size.Dp(28)
			s.Font.Weight = rich.Normal
		case TextHeadlineSmall:
			s.Text.LineHeight = 32.0 / 24
			s.Font.Size.Dp(24)
			s.Font.Weight = rich.Normal
		case TextDisplayLarge:
			s.Text.LineHeight = 70.0 / 57
			s.Font.Size.Dp(57)
			s.Font.Weight = rich.Normal
		case TextDisplayMedium:
			s.Text.LineHeight = 52.0 / 45
			s.Font.Size.Dp(45)
			s.Font.Weight = rich.Normal
		case TextDisplaySmall:
			s.Text.LineHeight = 44.0 / 36
			s.Font.Size.Dp(36)
			s.Font.Weight = rich.Normal
		}
	})
	tx.FinalStyler(func(s *styles.Style) {
		// Text aligned at the start starts out at its preferred width,
		// while other text (centered, for example) is aligned within all
		// of the width that it can have, as text is in a block in CSS
		// (see [styles.Style.GrowWrap]).
		if s.Text.Align == text.Start {
			s.GrowWrap = false
		}
		tx.normalCursor = s.Cursor
		tx.updateRichText() // note: critical to update with final styles
		if tx.paintText != nil && !tx.richSource.sameText(&tx.paintSource) {
			// The lines are of another text (as in another language), so
			// they need to be laid out again. The renderer of the web, which
			// draws the text of the lines, panics if it does not match them.
			tx.NeedsLayout()
		} else if tx.paintText != nil && tx.Text != "" {
			var sty rich.Style
			var tsty text.Style
			sty.Defaults()
			tsty.Defaults()
			s.SetRichText(&sty, &tsty)
			tx.paintText.UpdateStyle(tx.richText, &tsty)
		}
	})

	tx.HandleTextClick(func(tl *rich.Hyperlink, e events.Event) {
		system.TheApp.OpenURL(tl.URL)
	})
	tx.OnFocusLost(func(e events.Event) {
		if tx.Scene.selectedText == nil || e.HasAnyModifier(key.Shift, key.Meta) {
			tx.selectReset()
		}
	})
	tx.OnKeyChord(func(e events.Event) {
		if tx.selectRange.Len() == 0 {
			return
		}
		kf := keymap.Of(e.KeyChord())
		if kf == keymap.Copy {
			e.SetHandled()
			tx.copy()
		}
	})
	tx.On(events.MouseMove, func(e events.Event) {
		tl, _ := tx.findLink(e.Pos())
		if tl != nil {
			tx.Styles.Cursor = cursors.Pointer
		} else {
			tx.Styles.Cursor = tx.normalCursor
		}
	})
	tx.OnFinal(events.Click, func(e events.Event) {
		if !e.HasAnyModifier(key.Shift, key.Meta) {
			tx.selectReset()
		}
		if !TheApp.SystemPlatform().IsMobile() {
			return
		}
		if tx.StateIs(states.Attended) { // toggle attention with clicking
			// this allows drag scrolling to proceed.
			e.SetHandled()
			em := tx.Events()
			if em != nil {
				em.setAttend(nil)
			}
		}
	})
	tx.On(events.DoubleClick, func(e events.Event) {
		e.SetHandled()
		if !slices.Contains(tx.Scene.selectedText, tx) {
			tx.Scene.selectedText = append(tx.Scene.selectedText, tx)
		}
		tx.selectWord(tx.pixelToRune(e.Pos()))
		tx.SetFocusQuiet()
	})
	tx.On(events.TripleClick, func(e events.Event) {
		e.SetHandled()
		if !slices.Contains(tx.Scene.selectedText, tx) {
			tx.Scene.selectedText = append(tx.Scene.selectedText, tx)
		}
		tx.selectAll()
		tx.SetFocusQuiet()
		if TheApp.SystemPlatform().IsMobile() {
			tx.Send(events.ContextMenu, e)
		}
	})
	tx.On(events.SlideStart, func(e events.Event) {
		e.SetHandled()
		tx.SetState(true, states.Sliding)
		tx.SetFocusQuiet()
		// the selection starts where the mouse was pressed, before it moved
		// far enough to start the slide
		tx.startSelect(tx.pixelToRune(e.StartPos()))
	})
	tx.On(events.SlideMove, func(e events.Event) {
		e.SetHandled()
		tx.selectTo(e.Pos())
	})
	tx.On(events.SlideStop, func(e events.Event) {
		if TheApp.SystemPlatform().IsMobile() {
			tx.Send(events.ContextMenu, e)
		}
	})

	tx.FinalUpdater(func() {
		// A text that has not been styled yet gets its rich text and size
		// when it is styled and laid out.
		if tx.Styles.Font.Size.Dots == 0 {
			return
		}
		tx.updateRichText()
		tx.configTextAlloc(tx.Geom.Size.Alloc.Content)
	})
}

// updateRichText gets the richtext from Text, using HTML parsing.
func (tx *Text) updateRichText() {
	src := richTextSource{text: tx.translate(tx.Text), pre: tx.Styles.Text.WhiteSpace.KeepWhiteSpace(), scheme: colors.Scheme}
	src.style.Defaults()
	tx.Styles.Font.SetRich(&src.style)
	if tx.richText != nil && src == tx.richSource && !tx.NeedsRebuild() {
		return
	}
	sty := src.style.Clone()
	tx.richSource = src
	if src.pre {
		tx.richText, _ = htmltext.HTMLPreToRich([]byte(src.text), sty, nil)
	} else {
		tx.richText, _ = htmltext.HTMLToRich([]byte(src.text), sty, nil)
	}
	tx.Links = tx.richText.GetLinks()
}

// richTextSource is the source of the rich text of a [Text]: its text (translated),
// whether its white space is kept, its rich text style, and
// the color scheme, which gives the colors of links and of marked and
// code text. [colors.SetSchemes] and [colors.SetScheme] (as in a change
// of the color or theme settings) set a new scheme, and a full rebuild
// ([UpdateAll]) also makes the rich text again.
type richTextSource struct {
	text   string
	pre    bool
	style  rich.Style
	scheme *matcolor.Scheme
}

// sameText returns whether the source has the same text as the given one,
// apart from its style and colors.
func (rs *richTextSource) sameText(o *richTextSource) bool {
	return rs.text == o.text && rs.pre == o.pre
}

// findLink finds the text link at the given scene-local position. If it
// finds it, it returns it and its bounds; otherwise, it returns nil.
func (tx *Text) findLink(pos image.Point) (*rich.Hyperlink, image.Rectangle) {
	if tx.paintText == nil || len(tx.Links) == 0 {
		return nil, image.Rectangle{}
	}
	tpos := tx.textPos()
	ri := tx.pixelToRune(pos)
	for li := range tx.Links {
		lr := &tx.Links[li]
		if !lr.Range.Contains(ri) {
			continue
		}
		gb := tx.paintText.RuneBounds(ri).Translate(tpos).ToRect()
		return lr, gb
	}
	return nil, image.Rectangle{}
}

// HandleTextClick handles click events such that the given function will be called
// on any links that are clicked on. It is also called for a link that is
// clicked on with the middle mouse button, which only sends a mouse up
// event, whose [events.Event.MouseButton] is [events.Middle], for the
// link to be opened in a new tab where there are tabs (#1111).
func (tx *Text) HandleTextClick(openLink func(tl *rich.Hyperlink, e events.Event)) {
	tx.OnClick(func(e events.Event) {
		tl, _ := tx.findLink(e.Pos())
		if tl == nil {
			return
		}
		openLink(tl, e)
		e.SetHandled()
	})
	tx.On(events.MouseUp, func(e events.Event) {
		if e.MouseButton() != events.Middle {
			return
		}
		tl, _ := tx.findLink(e.Pos())
		if tl == nil {
			return
		}
		openLink(tl, e)
		e.SetHandled()
	})
}

func (tx *Text) WidgetTooltip(pos image.Point) (string, image.Point) {
	if pos == image.Pt(-1, -1) {
		return tx.Tooltip, image.Point{}
	}
	tl, bounds := tx.findLink(pos)
	if tl == nil {
		return tx.Tooltip, tx.DefaultTooltipPos()
	}
	return tl.URL, bounds.Min
}

func (tx *Text) contextMenu(m *Scene, pos image.Point) {
	tl, _ := tx.findLink(pos)
	if tl != nil {
		bt := NewButton(m).SetIcon(icons.Copy).SetText("Copy link")
		bt.OnClick(func(e events.Event) {
			em := tx.Events()
			if em != nil {
				md := mimedata.NewText(tl.URL)
				em.Clipboard().Write(md)
			}
		})
	}
	NewFuncButton(m).SetFunc(tx.copy).SetIcon(icons.Copy).SetKey(keymap.Copy).SetEnabled(tx.hasSelection())
}

func (tx *Text) copy() { //types:add
	if !tx.hasSelection() {
		return
	}
	md := mimedata.NewText(tx.selectedText())
	em := tx.Events()
	if em != nil {
		em.Clipboard().Write(md)
	}
	tx.selectReset()
}

// Label returns the text of the text, elided to 16 characters (as in the
// tree of an inspector, where it was cut short by the panel), or its name
// if it has no text.
func (tx *Text) Label() string {
	if tx.Text != "" {
		return elide.End(strings.Join(strings.Fields(tx.Text), " "), 16)
	}
	return tx.Name
}

func (tx *Text) pixelToRune(pt image.Point) int {
	return tx.paintText.RuneAtPoint(math32.FromPoint(pt), tx.textPos())
}

// selectUpdate updates the selection to be between the anchor where it
// started and the given rune index, on either side of it.
func (tx *Text) selectUpdate(ri int) {
	tx.selectRange.Start = min(tx.selectAnchor, ri)
	tx.selectRange.End = max(tx.selectAnchor, ri)
}

// hasSelection returns true if there is an active selection.
func (tx *Text) hasSelection() bool {
	return tx.selectRange.Len() > 0
}

// selectReset resets any current selection, including for the multi-text
// Scene selectedText.
func (tx *Text) selectReset() {
	reset := func(t *Text) {
		t.selectRange.Start = 0
		t.selectRange.End = 0
		t.NeedsRender()
	}
	for _, st := range tx.Scene.selectedText {
		reset(st)
	}
	reset(tx)
	tx.Scene.selectedText = nil
}

// selectAll selects entire set of text
func (tx *Text) selectAll() {
	tx.selectAnchor = 0
	txt := tx.richText.Join()
	tx.selectUpdate(len(txt))
	tx.NeedsRender()
}

// selectWord selects word at given rune location
func (tx *Text) selectWord(ri int) {
	txt := tx.richText.Join()
	wr := textpos.WordAt(txt, ri)
	if wr.Start >= 0 {
		tx.selectRange = wr
		tx.paintText.SelectRegion(tx.selectRange)
	}
	tx.NeedsRender()
}

// configTextSize does the text shaping layout for text,
// using given size to constrain layout.
func (tx *Text) configTextSize(sz math32.Vector2) {
	if tx.Styles.Font.Size.Dots == 0 { // not init
		return
	}
	sty, tsty := newRichText(&tx.Styles, tx.richText.Join)
	tsty.Align, tsty.AlignV = text.Start, text.Start
	tx.paintText = tx.Scene.TextShaper().WrapLines(tx.richText, sty, tsty, sz)
	tx.paintSource = tx.richSource
	tx.setAnchorFromProperties()
}

// setAnchorFromProperties sets the Anchor string on paintText based on
// id and tag properties, which is needed for PDF print formatting.
// This is the only point at which we know we have the final
// shaped.Lines for a text item.
func (tx *Text) setAnchorFromProperties() {
	anc := ""
	if id, ok := tx.Properties["id"].(string); ok {
		anc = id
	}
	if tag, ok := tx.Properties["tag"].(string); ok && len(tag) > 1 && tag[0] == 'h' { // header
		if level, err := strconv.Atoi(tag[1:]); err == nil {
			anc += fmt.Sprintf(";Header %d:%s", level, tx.richSource.text)
		}
	}
	tx.paintText.Anchor = anc
}

// configTextAlloc is used for determining how much space the text
// takes, using given size (typically Alloc).
// In this case, alignment factors are turned off,
// because they otherwise can absorb much more space, which should
// instead be controlled by the base Align X,Y factors.
func (tx *Text) configTextAlloc(sz math32.Vector2) math32.Vector2 {
	if tx.Scene == nil || tx.Scene.TextShaper() == nil {
		return sz
	}
	if tx.Styles.Font.Size.Dots == 0 {
		return sz // not init
	}
	tsh := tx.Scene.TextShaper()
	sty, tsty := newRichText(&tx.Styles, tx.richText.Join)
	// The height of the text follows from wrapping it in the width, so it
	// is not limited by the allocated height, which is only that of one
	// line when it starts out at its preferred width.
	sz.Y = 0
	rsz := sz
	if tsty.Align != text.Start && tsty.AlignV != text.Start {
		etxs := *tsty
		etxs.Align, etxs.AlignV = text.Start, text.Start
		tx.paintText = tsh.WrapLines(tx.richText, sty, &etxs, rsz)
		rsz = tx.paintText.Bounds.Size().Ceil()
	}
	tx.paintText = tsh.WrapLines(tx.richText, sty, tsty, rsz)
	tx.paintSource = tx.richSource
	tx.setAnchorFromProperties()
	return tx.paintText.Bounds.Size().Ceil()
}

// contentSizingMeasure is the width in characters (ch) that text is
// limited to when its scene is sized to fit its content (as for a window
// or dialog), within which it wraps, so that the scene is not as wide as
// the text on one line: a readable measure of text.
const contentSizingMeasure = 70

func (tx *Text) SizeUp() {
	tx.WidgetBase.SizeUp() // sets Actual size based on styles
	sz := &tx.Geom.Size
	wraps := tx.wrapsToWidth()
	if wraps {
		// as wide as it is on one line (its preferred width), within any Max
		w := float32(1e6)
		if sz.Max.X > 0 {
			w = sz.Max.X
		}
		if tx.Scene != nil && tx.Scene.hasFlag(sceneContentSizing) {
			// a window (or dialog) sized to its content is not wider than
			// a readable measure of text, which it wraps at
			m := units.Ch(contentSizingMeasure)
			m.ToDots(&tx.Styles.UnitContext)
			w = min(w, m.Dots)
		}
		tx.configTextSize(math32.Vec2(w, sz.Actual.Content.Y))
	} else {
		tx.configTextSize(sz.Actual.Content)
	}
	if tx.paintText == nil {
		return
	}
	rsz := tx.paintText.Bounds.Size().Ceil()
	sz.FitSizeMax(&sz.Actual.Content, rsz)
	sz.SetTotalFromContent(&sz.Actual)
	if wraps {
		sz.SetIntrinsicWidths(tx.minContentWidth(), sz.Actual.Content.X)
	} else {
		sz.MinWidth, sz.PrefWidth = sz.Actual.Total.X, sz.Actual.Total.X
	}
	if DebugSettings.LayoutTrace {
		fmt.Println(tx, "Text SizeUp:", rsz, "Actual:", sz.Actual.Content)
	}
}

// minContentWidth returns the min-content width of the content of the
// text: the width of its longest word if it wraps, or of its line if not.
// It is cached for the text and its font size.
func (tx *Text) minContentWidth() float32 {
	if tx.cutsToWidth() {
		// it is cut to its width, down to about its ellipsis
		return min(tx.Styles.Font.Size.Dots, tx.Geom.Size.Actual.Content.X)
	}
	if !tx.Styles.Text.WhiteSpace.HasWordWrap() || tx.Scene == nil || tx.Styles.Font.Size.Dots == 0 {
		return tx.Geom.Size.Actual.Content.X
	}
	if tx.Styles.Text.BreakWords {
		// its words are broken to fit its lines (as a long URL), down to
		// about a character
		return min(tx.Styles.Font.Size.Dots, tx.Geom.Size.Actual.Content.X)
	}
	key := minWordKey{text: tx.richSource.text, size: tx.Styles.Font.Size.Dots}
	if tx.minWordKey == key {
		return tx.minWord
	}
	width := longestWordWidth(tx.Scene, &tx.Styles, string(tx.richText.Join()))
	tx.minWordKey, tx.minWord = key, width
	return width
}

// minWordKey is the text and font size that the cached width of the longest
// word of a text is for (see [Text.minContentWidth]).
type minWordKey struct {
	text string
	size float32
}

// longestWordWidth returns the width of the longest word (by its number of
// characters) of the given text in the given style, which is the
// min-content width of the text when it wraps. Words are separated by the
// spaces that lines break at: no-break spaces join them.
func longestWordWidth(sc *Scene, st *styles.Style, txt string) float32 {
	longest := ""
	for w := range strings.FieldsFuncSeq(txt, isBreakSpace) {
		if utf8.RuneCountInString(w) > utf8.RuneCountInString(longest) {
			longest = w
		}
	}
	if longest == "" || sc == nil || sc.TextShaper() == nil {
		return 0
	}
	sty, tsty := st.NewRichText()
	lines := sc.TextShaper().WrapLines(rich.NewText(sty, []rune(longest)), sty, tsty, math32.Vec2(1e6, 1e6))
	return math32.Ceil(lines.Bounds.Size().X)
}

// isBreakSpace returns whether the rune is a space that lines can break at,
// which is not a no-break space.
func isBreakSpace(r rune) bool {
	switch r {
	case '\u00a0', '\u2007', '\u202f': // no-break, figure, and narrow no-break
		return false
	}
	return unicode.IsSpace(r)
}

// wrapsToWidth returns whether the text is laid out in the width that it
// is given: it wraps, or it is cut to it (see [Text.cutsToWidth]).
func (tx *Text) wrapsToWidth() bool {
	return tx.Styles.Text.WhiteSpace.HasWordWrap() || tx.cutsToWidth()
}

// cutsToWidth returns whether the text does not wrap and is cut to its
// width with an ellipsis ([styles.Text.Ellipsis]).
func (tx *Text) cutsToWidth() bool {
	return tx.Styles.Text.Ellipsis && !tx.Styles.Text.WhiteSpace.HasWordWrap() && tx.Styles.Text.WhiteSpace != text.WhiteSpacePre
}

func (tx *Text) SizeDown(iter int) bool {
	if !tx.wrapsToWidth() {
		return false
	}
	sz := &tx.Geom.Size
	asz := sz.Alloc.Content
	// The width settles in the first iterations, but can still change
	// after them, as when a parent-relative Max is resolved.
	if iter > 1 && asz.X == tx.wrapWidth {
		return false
	}
	tx.wrapWidth = asz.X
	if pw := sz.PrefWidth - sz.Space.X; asz.X < pw && pw-asz.X <= 1 {
		// its preferred width (on one line) is rounded up, so it fits on
		// one line in a width that is less than 1 dot narrower than that
		// (as the menu items of pkg.go.dev, with an icon after the text)
		asz.X = pw
	}
	rsz := tx.configTextAlloc(asz) // use allocation
	prevContent := sz.Actual.Content
	// start over so we don't reflect hysteresis of prior guess
	sz.SetInitContentMin(layout.StyleMin(&tx.Styles))
	sz.FitSizeMax(&sz.Actual.Content, rsz)
	sz.SetTotalFromContent(&sz.Actual)
	chg := prevContent != sz.Actual.Content
	if chg {
		if DebugSettings.LayoutTrace {
			fmt.Println(tx, "Label Size Changed:", sz.Actual.Content, "was:", prevContent)
		}
	}
	return chg
}

// inkBBox returns the bounding box that the text is rendered in, which is
// higher than its box when its line height is less than the height of its
// font, so that the descenders of its last line and the ascenders of its
// first one, which are then outside of the box, are not cut off. The box
// of selected text is not extended, as its selection would remain there.
func (tx *Text) inkBBox() image.Rectangle {
	bb := tx.Geom.TotalBBox
	s := &tx.Styles
	if bb.Empty() || tx.hasSelection() || len(tx.highlights) > 0 || s.Text.Ellipsis || s.Text.LineClamp > 0 {
		return bb
	}
	const fontHeight = 1.5 // at most, of usual fonts, relative to their size
	out := int(math32.Ceil((fontHeight*s.Font.Size.Dots - s.LineHeightDots()) / 2))
	pwb := tx.parentWidget()
	if out <= 0 || pwb == nil {
		return bb
	}
	ext := image.Rect(bb.Min.X, bb.Min.Y-out, bb.Max.X, bb.Max.Y+out)
	return ext.Intersect(pwb.childClipBBox(false)).Union(bb)
}

// textPos returns the position of the text, which is at the right of the
// content of the widget if it is right to left and wider than the text.
func (tx *Text) textPos() math32.Vector2 {
	pos := tx.Geom.Pos.Content
	if tx.rightToLeft() && tx.Styles.Text.Align == text.Start {
		pos.X += math32.Floor(max(tx.Geom.Size.Actual.Content.X-tx.paintText.Bounds.Size().X, 0))
	}
	return pos
}

func (tx *Text) Render() {
	tx.WidgetBase.Render()
	tx.paintText.SelectReset()
	tx.paintText.SelectRegion(tx.selectRange)
	tx.paintText.HighlightReset()
	tx.paintText.HighlightRegion(tx.highlights...)
	tx.Scene.Painter.DrawText(tx.paintText, tx.textPos())
}

//////// Search interface

// TextRunes returns any text content associated with the widget, to be used
// for Search for example. If this is nil, then it is excluded from search.
func (tx *Text) TextRunes() []rune {
	return tx.richText.Join()
}

// Search returns text search results for this widget, searching for
// the find string with given case sensitivity. It is up to each widget
// to define the meaning of the Region line, char values for the matches.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (tx *Text) Search(find string, useCase CaseSensitive) ([]textpos.Match, bool) {
	return SearchRunes(tx.richText.Join(), find, useCase), true
}

// HighlightMatches does highlighting of the given matches within this widget,
// where the matches are as returned from the Search method.
// Passing a nil causes matches to be reset.
// Any existing highlighting should always be reset first regardless.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (tx *Text) HighlightMatches(matches []textpos.Match) bool {
	tx.highlights = nil
	tx.NeedsRender()
	if matches == nil {
		return true
	}
	for _, m := range matches {
		tx.highlights = append(tx.highlights, textpos.Range{Start: m.Region.Start.Char, End: m.Region.End.Char})
	}
	return true
}

// SelectMatch selects match at given index from among those returned
// from the Search method. scroll = scroll widget into view.
// reset = clear selection instead of selecting (does not scroll).
func (tx *Text) SelectMatch(matches []textpos.Match, index int, scroll SelectionScroll, reset SelectionReset) {
	if reset {
		tx.selectReset()
		return
	}
	match := matches[index]
	tx.selectRange = textpos.Range{Start: match.Region.Start.Char, End: match.Region.End.Char}
	tx.NeedsRender()
	if scroll {
		tx.ScrollThisToTop()
	}
}

// The selection of text by sliding (dragging) the mouse works as in a web
// browser: it is from the anchor, where the mouse was pressed in a [Text],
// to the focus, the closest place in a text to the mouse, and it includes
// all of the texts in between them in the order of the document (the
// widget tree), which is the order of the source of an htmlcore page, such
// as that of the columns of a multi-column layout. The selection is made
// again for each move of the mouse, from the anchor, so that it follows the
// mouse back past the anchor, up or down. The slide events all go to the
// anchor text (see [Text.selectTo]).

// selectionRoot returns the widget whose texts the selection of the given
// text can extend to: the closest frame around it that scrolls (such as
// the page of a [content.Content]), or else its scene, so that the
// selection does not extend into toolbars and side panels.
func (tx *Text) selectionRoot() Widget {
	for p := tx.Parent; p != nil; p = p.AsTree().Parent {
		w, ok := p.(Widget)
		if !ok {
			break
		}
		st := &w.AsWidget().Styles
		if st.Overflow.X >= styles.OverflowAuto || st.Overflow.Y >= styles.OverflowAuto {
			return w
		}
	}
	return tx.Scene
}

// selectableTexts returns the texts in the given widget that can be
// selected, in the order of the document. The texts of buttons and other
// widgets that are activated by clicking (such as the nodes of trees) are
// not part of the document text.
func selectableTexts(root Widget) []*Text {
	var texts []*Text
	root.AsWidget().WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if !cwb.IsDisplayable() {
			return false // hidden
		}
		if t, ok := cw.(*Text); ok {
			if t.AbilityIs(abilities.Selectable) {
				texts = append(texts, t)
			}
			return false
		}
		if cw != root && cwb.AbilityIs(abilities.Activatable) {
			return false
		}
		return true
	})
	return texts
}

// closestText returns the index of the text of the given texts that is
// closest to the given position (in the scene), and the index of the rune
// in it that is closest to it, or -1 if none of the texts is visible.
// The distance is to the visible box of each text, so that the position
// is in the text if it is over it, and otherwise it is the closest one,
// which is the one in the same column of a multi-column layout when it is
// between the paragraphs of a column.
func closestText(texts []*Text, pos image.Point) (int, int) {
	best, bestDist := -1, float32(0)
	pt := math32.FromPoint(pos)
	for i, t := range texts {
		bb := t.Geom.ContentBBox
		if bb.Empty() {
			continue
		}
		box := math32.B2FromRect(bb)
		d := box.ClampPoint(pt).DistanceToSquared(pt)
		if best < 0 || d < bestDist {
			best, bestDist = i, d
			if d == 0 {
				break
			}
		}
	}
	if best < 0 {
		return -1, 0
	}
	return best, texts[best].pixelToRune(pos)
}

// startSelect starts the selection of text by sliding the mouse at the
// given rune index of this text, the anchor, resetting any other selection.
func (tx *Text) startSelect(ri int) {
	tx.selectReset()
	tx.selectAnchor = ri
	tx.selectRange = textpos.Range{Start: ri, End: ri}
	tx.selectTexts = selectableTexts(tx.selectionRoot())
	tx.Scene.selectedText = []*Text{tx}
	tx.NeedsRender()
}

// selectTo selects the text from the anchor of the selection, in this
// text, to the closest place in a text to the given position (in the
// scene), as the mouse slides there (see [Text.startSelect]).
func (tx *Text) selectTo(pos image.Point) {
	texts := tx.selectTexts
	ai := slices.Index(texts, tx)
	fi, fr := -1, 0
	if ai >= 0 {
		fi, fr = closestText(texts, pos)
	}
	if fi < 0 || fi == ai {
		tx.setSelection(textpos.Range{Start: min(tx.selectAnchor, tx.pixelToRune(pos)), End: max(tx.selectAnchor, tx.pixelToRune(pos))})
		if ai >= 0 {
			tx.setSelectedTexts(texts[ai : ai+1])
		}
		return
	}
	lo, hi := min(ai, fi), max(ai, fi)
	for i := lo; i <= hi; i++ {
		t := texts[i]
		r := textpos.Range{Start: 0, End: t.textLen()}
		switch {
		case i == ai && fi > ai: // the selection goes down from the anchor
			r.Start = tx.selectAnchor
		case i == ai: // up from it
			r.End = tx.selectAnchor
		case i == fi && fi > ai:
			r.End = fr
		case i == fi:
			r.Start = fr
		}
		t.setSelection(r)
	}
	tx.setSelectedTexts(texts[lo : hi+1])
}

// setSelection sets the selection of the text to the given range,
// rendering it again if it changed.
func (tx *Text) setSelection(r textpos.Range) {
	if tx.selectRange == r {
		return
	}
	tx.selectRange = r
	tx.NeedsRender()
}

// setSelectedTexts sets the texts of the selection of the scene of the
// text, in the order of the document, resetting the selection of the
// texts that are no longer in it.
func (tx *Text) setSelectedTexts(texts []*Text) {
	for _, st := range tx.Scene.selectedText {
		if !slices.Contains(texts, st) {
			st.setSelection(textpos.Range{})
		}
	}
	tx.Scene.selectedText = slices.Clone(texts)
}

// textLen returns the number of runes of the text.
func (tx *Text) textLen() int {
	if tx.paintText == nil {
		return 0
	}
	return len(tx.richText.Join())
}

// selectedText returns the text that is selected in the texts of the
// selection of the scene of this text (one line for each text with a
// selection, in the order of the document), or in this text.
func (tx *Text) selectedText() string {
	if len(tx.Scene.selectedText) == 0 {
		// note: selectRange is in runes, not string indexes.
		return string(tx.richText.Join()[tx.selectRange.Start:tx.selectRange.End])
	}
	var sel []string
	for _, st := range tx.Scene.selectedText {
		if st.selectRange.Len() > 0 {
			sel = append(sel, string(st.richText.Join()[st.selectRange.Start:st.selectRange.End]))
		}
	}
	return strings.Join(sel, "\n")
}

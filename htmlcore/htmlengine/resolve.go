// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"math"
	"strconv"
	"strings"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/htmlcore/css"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/tree"
	"golang.org/x/net/html"
)

// resolver resolves the declarations of a widget that depend on each other
// and on its parent, after all of them have been applied (see
// [Context.resolveCSS]), in steps that each have a method.
type resolver struct {
	c       *Context
	wb      *core.WidgetBase
	node    *html.Node
	st      *cssState
	s, ps   *styles.Style
	bs, pbs *blockState

	// uc is the unit context for converting the lengths of the widget to dots.
	uc units.Context

	// parentDisplay is the display of the parent, or "" if there is none.
	parentDisplay string

	// pad and bw are the padding and border widths of the widget, in dots.
	pad, bw sides.Floats

	// tableMinContent is whether the widget is a table of a fixed width
	// that is at least as wide as its cells (a Max of [units.Content]).
	tableMinContent bool

	// insetCenter is, for each dimension (X, Y), whether the widget is
	// positioned and centered between its insets, by auto margins in it.
	insetCenter [2]bool
}

// resolveCSS resolves the declarations that depend on each other
// and on the parent, after all of them have been set.
func (c *Context) resolveCSS(wb *core.WidgetBase, node *html.Node, st *cssState, s, ps *styles.Style, bs, pbs *blockState) {
	r := &resolver{c: c, wb: wb, node: node, st: st, s: s, ps: ps, bs: bs, pbs: pbs}
	r.blockState()
	r.layoutDisplay()
	r.replacedSize()
	r.flow()
	r.lineHeight()
	r.itemGrowth()
	r.flexBasis()
	r.sizes()
	r.intrinsicSize()
	r.flexBasisGrowth()
	r.textAlign()
	r.tableBorders()
	r.margins()
	// visibility: hidden (inherited, unless visible) is not rendered, and
	// gets no events (as the items of closed drop-down menus, over
	// the page, which would otherwise get the clicks there)
	switch st.visibility {
	case "hidden", "collapse":
		bs.hidden = true
	case "visible":
		bs.hidden = false
	default:
		bs.hidden = pbs != nil && pbs.hidden
	}
	if bs.hidden {
		s.Opacity = 0
		setHiddenAbilities(s)
	}
	if st.clippedOut { // nothing of it is shown, nor gets events
		s.Opacity = 0
		s.Abilities = 0
	}
	if st.zeroScale { // a transform scales it to nothing, so it is not shown
		s.Opacity = 0
	}
	if st.hideText { // the text is not shown, and its box is (with its background)
		s.Color = colors.Uniform(colors.Transparent)
	}
}

// intrinsicSize sets the minimum size of a box with size containment in a
// dimension to its contain-intrinsic size there, as the size of its
// content, which is otherwise empty (as the rows of a
// virtualized list, of contain: strict and contain-intrinsic-height:
// auto 32px, which would otherwise be of no height, over each other).
func (r *resolver) intrinsicSize() {
	st, s := r.st, r.s
	pad := css.SideDots(&s.Padding, r.dots)
	border := css.SideDots(&s.Border.Width, r.dots)
	set := func(v *units.Value, min *units.Value, extra float32) {
		if v == nil {
			return
		}
		d := r.dots(v)
		if s.BorderBox {
			d += extra
		}
		if d > r.dots(min) {
			*min = units.Dot(d)
		}
	}
	if s.SizeAsEmpty.X {
		set(st.intrinsicWidth, &s.Min.X, pad.Left+pad.Right+border.Left+border.Right)
	}
	if s.SizeAsEmpty.Y {
		set(st.intrinsicHeight, &s.Min.Y, pad.Top+pad.Bottom+border.Top+border.Bottom)
	}
}

// dots returns the given length in dots, or 0 if it is nil.
func (r *resolver) dots(v *units.Value) float32 {
	if v == nil {
		return 0
	}
	return r.uc.ToDots(v.Value, v.Unit)
}

// blockState copies the state that the children need into the block state,
// and applies the legacy center and the background.
func (r *resolver) blockState() {
	st, s, bs, pbs := r.st, r.s, r.bs, r.pbs
	bs.display = st.display
	bs.alignItems = st.alignItems
	bs.borderCollapse = st.borderCollapse
	bs.legacyAlign = st.legacyAlign
	if st.legacyAlign != styles.Auto {
		s.Align.Items = st.legacyAlign
		s.Align.Content = st.legacyAlign
	}
	if pbs != nil && pbs.legacyAlign != styles.Auto && (st.display == "table" || st.display == "inline-table") {
		s.Text.Align = text.Start // tables do not inherit the legacy alignment
	}
	if st.hasBg {
		s.Background = st.background
		if st.bgCurrentColor { // the color of the element, as it is styled
			s.Background = s.Color
		}
	}
	if st.dark != nil {
		st.dark.apply(r.c, st, s, bs)
	}
	r.c.applyMask(st, s)
	r.c.applyBackgroundImage(st, s)
}

// layoutDisplay sets the core layout for the display of the element.
func (r *resolver) layoutDisplay() {
	node, st, s := r.node, r.st, r.s
	isTable := node != nil && node.Data == "table" // laid out as a grid of its cells
	switch st.display {
	case "block", "list-item", "table-cell", "flow-root", "inline-block", "table-caption":
		s.Display = styles.Flex
		s.Direction = styles.Column
		// flex-wrap (and flex-flow) only apply to flex containers (as a
		// block with a flex-flow of column wrap for narrow screens, whose
		// floats would otherwise not be laid out)
		s.Wrap = false
	case "table", "inline-table", "table-row-group", "table-header-group", "table-footer-group":
		if isTable && !strings.EqualFold(strings.TrimSpace(r.c.declaration(node, "table-layout")), "fixed") &&
			st.width != nil && st.width.Unit != units.UnitPw {
			// the width of a table is at least that of its cells (as
			// infobox tables with images wider than their width;
			// see sizes, which sets its Max)
			r.tableMinContent = true
		}

		if !isTable && (node == nil || !strings.HasPrefix(node.Data, "t")) {
			// other elements displayed as tables are approximated by their
			// rows (or caption and content) in a column
			s.Display = styles.Flex
			s.Direction = styles.Column
		}
	case "flex", "inline-flex":
		s.Display = styles.Flex
	case "grid", "inline-grid":
		s.Display = styles.Grid
		if node != nil && s.PackRows && strings.Contains(r.c.gridRowsDecl(node), "fr") {
			s.PackRows = false // (its fr rows take the extra height)
		}
		if node != nil && s.Columns <= 1 && strings.Contains(r.c.declaration(node, "grid-auto-flow"), "column") &&
			r.c.declaration(node, "grid-template-rows") == "" {
			// the items are in a row of columns (one row without row
			// tracks, as for a marquee)
			n := 0
			r.wb.ForWidgetChildren(func(i int, cw core.Widget, cwb *core.WidgetBase) bool {
				if p := cwb.Styles.Position; p != styles.PositionContainer && p != styles.PositionScene {
					n++
				}
				return tree.Continue
			})
			s.Columns = max(n, 1)
		}
		if s.Columns == 0 { // one column without column tracks, as in CSS
			s.Columns = 1
		}
	case "none":
		s.Display = styles.DisplayNone
	case anonymousInline:
		s.Display = styles.Flex
		s.Direction = styles.Row
		s.Wrap = true
		s.Align.Items = styles.Baseline // texts, and the end for images
		// as wide as its content on one line, and wraps in less width
		s.Shrink.X = 1
	}
}

// replacedSize sets the size of an img of an svg and of an svg element, from
// the intrinsic size of the svg and the sizes of their containers.
func (r *resolver) replacedSize() {
	c, wb, node, st, s := r.c, r.wb, r.node, r.st, r.s
	if size, ok := wb.Property("svg-size").(math32.Vector2); ok {
		// an img of an svg has the size of the svg, or that of its aspect,
		// within percentage max sizes of a parent with a size
		cb := node // the containing block: the nearest block it is in
		for cb != nil && cb.Parent != nil && cb.Parent.Type == html.ElementNode {
			cb = cb.Parent
			if d := c.displayOf(cb); d != "" && d != "inline" && d != "contents" {
				break
			}
		}
		if cb != nil && cb != node && cb.Type == html.ElementNode {
			scale := float32(1)
			for i, mx := range []*units.Value{st.maxWidth, st.maxHeight} {
				if mx == nil || (mx.Unit != units.UnitPw && mx.Unit != units.UnitPh) {
					continue
				}
				prop := "width"
				if i == 1 {
					prop = "height"
				}
				if px, ok := st.env.LengthPx(c.declaration(cb, prop)); ok && px > 0 {
					scale = min(scale, px*mx.Value/100/size.Dim(math32.Dims(i)))
				}
			}
			size = size.MulScalar(scale)
		}
		if st.width == nil && st.height == nil && node != nil {
			// an absolute max-width or max-height scales it down to it,
			// keeping its aspect, as its width and height are auto
			for i, prop := range []string{"max-width", "max-height"} {
				d := math32.Dims(i)
				if px, ok := st.env.LengthPx(c.declaration(node, prop)); ok && px > 0 && px < size.Dim(d) {
					size = size.MulScalar(px / size.Dim(d))
				}
			}
		}
		switch {
		case st.width != nil && st.height != nil && st.height.Unit != units.UnitPh:
			mh := *st.height
			s.Max.Y = mh // as an image is not higher than its height
		case st.width == nil && st.height == nil:
			s.Min.Set(units.Dp(size.X), units.Dp(size.Y))
			s.Max = s.Min
		// the other dimension is of the aspect of the svg, in the same unit
		case st.height == nil && st.width.Unit != units.UnitPw:
			s.Min.Y = units.Value{Value: st.width.Value * size.Y / size.X, Unit: st.width.Unit}
			s.Max.Y = s.Min.Y
		case st.width == nil && st.height.Unit != units.UnitPh && st.height.Unit != units.UnitPw:
			s.Min.X = units.Value{Value: st.height.Value * size.X / size.Y, Unit: st.height.Unit}
			s.Max.X = s.Min.X
			mh := *st.height
			s.Max.Y = mh // as an image is not higher than its height
		}
	}
	if _, isSVG := wb.This.(*core.SVG); isSVG && node != nil && node.Data == "svg" {
		// an svg without a size is as wide as its container, and as
		// high as the aspect ratio of its view box makes it
		aspect := float32(0.5)
		hasAspect := false
		vb := strings.Fields(strings.ReplaceAll(GetAttr(node, "viewBox")+GetAttr(node, "viewbox"), ",", " "))
		if len(vb) == 4 {
			w, _ := strconv.ParseFloat(vb[2], 32)
			h, _ := strconv.ParseFloat(vb[3], 32)
			if w > 0 && h > 0 {
				aspect, hasAspect = float32(h/w), true
			}
		}
		switch {
		case st.width == nil && st.height != nil && !css.PercentUnit(st.height.Unit) && hasAspect:
			// as wide as its height makes it, in the same unit (as
			// logos of a fixed height, which would otherwise be as wide as their
			// container, and quotation mark icons of height: 0.7em before
			// headlines, likewise)
			s.Min.X = units.Value{Value: st.height.Value / aspect, Unit: st.height.Unit}
			s.Max.X = s.Min.X
		case st.width == nil:
			s.Min.X, s.Max.X = units.Pw(100), units.Pw(100)
		}
		if st.height == nil {
			if st.width != nil && st.width.Unit == units.UnitDp {
				s.Min.Y = units.Dp(st.width.Value * aspect)
			} else if st.width != nil && st.width.Unit == units.UnitPw {
				// of its percentage of the width (as an illustration of
				// width: 20% in a footer, which would otherwise be as high
				// as the width of the footer)
				s.Min.Y = units.Pw(st.width.Value * aspect)
			} else {
				s.Min.Y = units.Pw(100 * aspect)
			}
			s.Max.Y = s.Min.Y
		}
	}
}

// isVideo returns whether the widget is the box of a video element that
// is not an image (see handleVideo), which has its own size.
func (r *resolver) isVideo() bool {
	_, ok := r.wb.Property("video-size").(math32.Vector2)
	return ok
}

// videoSize sets the size of the box of a video element, a replaced
// element of the size of its video (see [VideoDefaultWidth] until it is
// known), or of its aspect when only its width or height is set.
func (r *resolver) videoSize() {
	st, s := r.st, r.s
	if r.wb.Property("audio") == true {
		r.audioSize()
		return
	}
	size := r.wb.Property("video-size").(math32.Vector2)
	if size.X <= 0 || size.Y <= 0 {
		size = math32.Vec2(VideoDefaultWidth, VideoDefaultHeight)
	}
	if s.AspectRatio <= 0 {
		s.AspectRatio = size.X / size.Y
	}
	switch {
	case st.width == nil && st.height == nil:
		s.Min.X = units.Dp(size.X)
		s.Max.X, s.Grow.X = s.Min.X, 0
	case st.width == nil && st.height.Unit == units.UnitDp:
		s.Min.X = units.Dp(st.height.Value * s.AspectRatio)
		s.Max.X, s.Grow.X = s.Min.X, 0
	}
}

// audioSize sets the size of the box of an audio element with controls
// (see handleAudio): [AudioDefaultWidth] by [AudioDefaultHeight], as in
// browsers, unless its CSS sets them, without an aspect ratio.
func (r *resolver) audioSize() {
	st, s := r.st, r.s
	if st.width == nil {
		s.Min.X = units.Dp(AudioDefaultWidth)
		s.Max.X, s.Grow.X = s.Min.X, 0
	}
	if st.height == nil {
		s.Min.Y = units.Dp(AudioDefaultHeight)
		s.Max.Y, s.Grow.Y = s.Min.Y, 0
	}
}

// isIframe returns whether the element is an iframe.
// fixedHeight returns whether the box is exactly of the given height set
// in CSS, with overflow that is visible: one of a frame that does not clip
// its children (as is the default), and not of a part of a table, whose
// height is a minimum in CSS. The height is an absolute length (as px or
// em), not a percentage, a length of the viewport or a calc(), as of the
// containers of whole pages (as html and body), whose overflow is in the
// scrolling of the page, which that of a fixed box is not. Its content is
// only boxes (as text in a div), not
// inline content, whose lines can wrap differently than in browsers
// (it would overlap what is after the box when they do: the box grows).
func (r *resolver) fixedHeight(h *units.Value) bool {
	if _, ok := r.wb.This.(*core.Frame); !ok || !r.s.NoClip || h.Custom != nil {
		return false
	}
	switch h.Unit {
	case units.UnitDp, units.UnitPx, units.UnitRem, units.UnitEm, units.UnitEx, units.UnitCh,
		units.UnitCm, units.UnitMm, units.UnitQ, units.UnitIn, units.UnitPc, units.UnitPt:
	default:
		return false
	}
	if tag := r.wb.Property("tag"); tag == "html" || tag == "body" {
		return false
	}
	if r.node == nil {
		return false
	}
	for ch := r.node.FirstChild; ch != nil; ch = ch.NextSibling {
		switch ch.Type {
		case html.TextNode:
			if strings.TrimSpace(ch.Data) != "" {
				return false
			}
		case html.ElementNode:
			if d := r.c.displayOf(ch); d != "none" && r.c.isInlineLevel(ch) {
				return false
			}
		}
	}
	switch r.st.display {
	case "table", "inline-table", "table-row", "table-cell", "table-row-group", "table-header-group", "table-footer-group":
		return false
	}
	return true
}

func (r *resolver) isIframe() bool {
	return r.node != nil && r.node.Data == "iframe"
}

// isImage returns whether the widget is an image (as of an img).
func (r *resolver) isImage() bool {
	_, ok := r.wb.This.(*core.Image)
	return ok
}

// flow sets whether the widget is block-level, in the flow of blocks,
// and the alignment of an inline element in its line (or of the content
// of a table cell).
func (r *resolver) flow() {
	wb, st, s, bs, pbs := r.wb, r.st, r.s, r.bs, r.pbs
	if _, isImage := wb.This.(*core.Image); isImage && pbs != nil && pbs.display == anonymousInline {
		// images are on the baseline, above the descent of the text
		if st.margin[2] == nil {
			m := units.Em(0.27)
			st.margin[2] = &m
		}
	}
	if pbs != nil && s.Float != styles.FloatNone {
		switch pbs.display {
		case "flex", "inline-flex", "grid", "inline-grid":
			s.Float = styles.FloatNone // float does not apply to flex and grid items
		}
	}
	bs.block = isBlockDisplay(st.display) || st.display == anonymousInline
	if s.Position != styles.PositionInParent || frameOf(wb.This) != nil {
		// margins are transparent in CSS: the background of the parent in
		// them would cover what overflows into them (as the descenders of
		// text with a small line height above), and what positioned
		// elements, which are painted after the others, are over
		s.FillMargin = false
	}
	outOfFlow := s.Position == styles.PositionContainer || s.Position == styles.PositionScene
	if outOfFlow || s.Float != styles.FloatNone {
		bs.block = false // not in the flow of blocks, and its width fits its content
	}
	if st.display == "table-cell" {
		s.Grow.Set(1, 1)
		switch st.verticalAlign {
		case "top", "text-top":
			s.Justify.Content = styles.Start
		case "bottom", "text-bottom":
			s.Justify.Content = styles.End
		default:
			s.Justify.Content = styles.Center // middle
		}
	} else if !bs.block {
		// an inline element is aligned in the height of its line
		switch st.verticalAlign {
		case "middle":
			s.Align.Self = styles.Center
		case "top", "text-top":
			s.Align.Self = styles.Start
		case "bottom", "text-bottom":
			s.Align.Self = styles.End
		}
	}
}

// lineHeight sets the unit context for converting the lengths of the widget
// to dots, and the line height.
func (r *resolver) lineHeight() {
	st, s, ps := r.st, r.s, r.ps
	uc, dots := &r.uc, r.dots
	// units context for converting to dots
	*uc = s.UnitContext
	if ps != nil {
		*uc = ps.UnitContext
	}
	uc.FontEm = uc.ToDots(s.Font.Size.Value, s.Font.Size.Unit) * core.AppearanceSettings.FontSize / 100

	// line height
	switch lh := st.lineHeight; lh {
	case "":
	case "normal":
		s.Text.LineHeight = css.LineHeightNormal
	default:
		if f, err := strconv.ParseFloat(lh, 32); err == nil {
			s.Text.LineHeight = float32(f)
		} else if f, ok := css.UnitlessCalc(lh); ok {
			// a number of calc() (as calc(1.25 / .875), the line height of
			// the small text of Tailwind, which was taken to be in px: the
			// text was 1.4px high, cut off by its boxes)
			s.Text.LineHeight = f
		} else if v, ok := st.env.Length(lh, units.UnitEm); ok {
			if v.Unit == units.UnitEm {
				s.Text.LineHeight = v.Value / 100 // from %
				if !strings.HasSuffix(lh, "%") {
					s.Text.LineHeight = v.Value
				}
			} else if uc.FontEm > 0 {
				s.Text.LineHeight = dots(&v) / uc.FontEm
			}
		}
	}
}

// itemGrowth sets how the widget grows and shrinks in the formatting context
// of its parent: block, flex, grid or table, or shrink-to-fit.
func (r *resolver) itemGrowth() {
	c, node, wb, st, s, ps, bs, pbs := r.c, r.node, r.wb, r.st, r.s, r.ps, r.bs, r.pbs
	// block-level elements fill the width of a block container,
	// and flex items are stretched in the cross dimension
	if ps != nil && pbs != nil {
		r.parentDisplay = pbs.display
	}
	parentDisplay := r.parentDisplay
	switch {
	case parentDisplay == "flex" || parentDisplay == "inline-flex":
		main := ps.Direction.Dim()
		cross := main.Other()
		if st.hasGrow {
			s.Grow.SetDim(main, st.flexGrow)
		}
		// flex items shrink to fit in the main dimension (by flex-shrink,
		// which is 1 by default), and are at most as wide as a column
		s.Shrink.X = 1
		if main == math32.X && st.hasShrink {
			// a flex item that does not shrink (flex-shrink: 0) is still as
			// wide as its content (on one line, for wrapped content), which
			// core lays out for those that shrink, so it shrinks only a tiny bit
			s.Shrink.X = max(st.flexShrink, 1e-4)
		}
		align := st.alignSelf
		if align == "" || align == "auto" {
			align = pbs.alignItems
		}
		if align == "" || align == "stretch" || align == "normal" {
			if (cross == 0 && st.width == nil) || (cross == 1 && st.height == nil) {
				s.Grow.SetDim(cross, 1)
			}
		}
	case parentDisplay == "grid" || parentDisplay == "inline-grid":
		// grid items are stretched to their cells by default
		align := st.alignSelf
		if align == "" || align == "auto" {
			align = pbs.alignItems
		}
		// and to the width of their cells, unless they are justified in
		// them (as a logo centered in its cell by justify-items)
		justify := strings.TrimSpace(c.declaration(node, "justify-self"))
		if (justify == "" || justify == "auto") && node != nil && node.Parent != nil {
			justify = strings.TrimSpace(c.declaration(node.Parent, "justify-items"))
		}
		if st.width == nil {
			switch justify {
			case "", "auto", "normal", "stretch":
				s.Grow.X = 1
			default:
				s.Justify.Self = css.AlignValue(justify)
			}
		}
		if (align == "" || align == "stretch" || align == "normal") && st.height == nil {
			s.Grow.Y = 1
		}
		s.Shrink.X = 1
	case bs.block && st.width == nil && r.isImage():
		// a block image of an auto width is as wide as its image, as a
		// replaced element, not its line (as an image of display: block
		// and width: auto !important over its width="550", which would
		// otherwise fill its cell, of width="1456", at the height of its
		// image: stretched), up to its max-width
		s.Shrink.X = 1
	case bs.block && st.display != "table":
		s.Grow.X = 1
		if w := strings.TrimSpace(r.c.declaration(r.node, "width")); ((st.width == nil && (w == "" || w == "auto")) || (st.width != nil && st.width.Unit == units.UnitPw)) && !st.maxContent &&
			st.display == "flex" && !s.SizeAsEmpty.X && r.c.hasRigidItem(r.node) && r.c.inBlockFlow(r.node) {
			// a flex container of an auto (or percentage) width in blocks in
			// the flow, with
			// an item that does not shrink, is as wide as its containing
			// block, which its content that is wider overflows, as in CSS,
			// and does not widen (as a page header with navigation items
			// that its script hides until the rest fit in it, by its width)
			s.SizeAsEmpty.X = true
		}
		if st.width == nil && !s.SizeAsEmpty.X && !st.maxContent && (st.display == "block" || st.display == "flow-root") &&
			r.node != nil && r.node.Data != "body" && r.node.Data != "html" && r.c.hasFixedWidthChild(r.node) && r.c.inBlockFlow(r.node) {
			// a block of an auto width in blocks in the flow is as wide as
			// its containing block, which a child of a fixed width that is
			// wider overflows, as in CSS, and does not widen (as the
			// instructions of a challenge dialog, with a div of 400px and
			// padding, which overflow its frame of 400px in width)
			s.SizeAsEmpty.X = true
		}
	case st.display == "table-cell":
		s.Shrink.X = 1 // the columns of a table fit in its width
	case st.width == nil:
		// shrink-to-fit (tables, inline blocks, cells, and inline elements):
		// as wide as the content, up to the available width
		s.Shrink.X = 1
	}
	if _, isText := wb.This.(*core.Text); isText {
		s.Shrink.X = 1 // wraps in the available width
	}
	if s.IsFlexWrap() && s.Direction == styles.Row && s.Shrink.X == 0 {
		// a row that wraps is as wide as its content on one line, and wraps
		// in less width, as in CSS, wherever it is (as a row of social icons in
		// a page footer, in a block in a flex item, which would otherwise be
		// in a column at its min-content width)
		s.Shrink.X = 1
	}
}

// flexBasis sets the width of a flex item in a row from its flex-basis,
// which overrides its width, as in CSS. A basis of 0 (as of flex: 1) is
// none: when all of the items of the row have one, they are as wide as
// their share of the grow of the row, of its width less its gaps (as
// columns of flex: 3 1 0, 4 1 0 and 3 1 0, with a width of 100%,
// which would otherwise put each in a row of its own).
func (r *resolver) flexBasis() {
	c, node, st, ps, pbs := r.c, r.node, r.st, r.ps, r.pbs
	if ps == nil || pbs == nil || (pbs.display != "flex" && pbs.display != "inline-flex") || ps.Direction != styles.Row {
		return
	}
	switch st.flexBasis {
	case "", "auto", "content":
		return
	}
	if !css.ZeroLength(st.flexBasis) {
		if st.hasGrow && st.flexGrow > 0 && (!st.hasShrink || st.flexShrink > 0) {
			// an item that grows and shrinks from its basis is sized by
			// its content and grow in core, which can break a row that
			// wraps into lines by the width of its content (as items
			// of flex: 100 1 200px in a row that wraps, which would otherwise
			// be 200px wide with the basis as a width)
			// (its basis is where it starts from in a row that wraps)
			st.width = nil
			if l, ok := st.env.Length(st.flexBasis, units.UnitPw); ok {
				r.s.Basis.X = l
			}
			return
		}
		if l, ok := st.env.Length(st.flexBasis, units.UnitPw); ok {
			st.width = &l
		}
		return
	}
	st.width = nil
	if node == nil || node.Parent == nil || st.flexGrow <= 0 {
		return
	}
	if ps.IsFlexWrap() && st.minWidth != nil && !r.s.SizeAsEmpty.X {
		// an item of a basis of 0 with a min-width (not auto) in a row
		// that wraps is in a line by its min-width, not its content, which
		// it grows from to fill the line, as in CSS (as a main
		// content column of flex: 1 1 0 and min-width: 1px, beside which
		// a sidebar would otherwise not fit)
		r.s.SizeAsEmpty.X = true
	}
	sum, n := float32(0), 0
	for sib := node.Parent.FirstChild; sib != nil; sib = sib.NextSibling {
		if sib.Type != html.ElementNode || !c.inFlexFlow(sib) {
			continue
		}
		grow, basis := c.flexOf(sib)
		if !css.ZeroLength(basis) || grow <= 0 {
			return
		}
		sum += grow
		n++
	}
	if n < 2 {
		return
	}
	// (percentages of the width of a row in core are of it less its gaps;
	// a custom length, not a percentage width, which a row that wraps
	// would need room for in a line)
	l := css.CustomLength("calc", []css.Linear{{Pct: float64(100 * st.flexGrow / sum)}}, units.UnitPw)
	st.width = &l
}

// flexBasisGrowth restores the grow of a flex item with a flex-basis after
// [resolver.sizes], which does not grow elements with a width: the basis
// is where it starts from.
func (r *resolver) flexBasisGrowth() {
	st, s, ps, pbs := r.st, r.s, r.ps, r.pbs
	if ps == nil || pbs == nil || (pbs.display != "flex" && pbs.display != "inline-flex") || ps.Direction != styles.Row {
		return
	}
	switch st.flexBasis {
	case "", "auto":
		// the width is the basis, which the item grows from (as the search
		// field of craigslist.org, of width: 1em and flex-grow: 1, which was
		// 1em wide); one of a percentage grows up to it already
		if st.width != nil && st.width.Unit != units.UnitPw && st.hasGrow && st.flexGrow > 0 {
			s.Grow.X = st.flexGrow
			s.Max.X = units.Value{}
			if st.maxWidth != nil {
				s.Max.X = *st.maxWidth
			}
		}
		return
	case "content":
		return
	}
	if st.width == nil {
		return
	}
	if !css.ZeroLength(st.flexBasis) {
		if st.hasGrow && st.flexGrow > 0 {
			s.Grow.X = st.flexGrow
			return
		}
		if b := strings.TrimSpace(st.flexBasis); strings.HasSuffix(b, "%") && ps.IsFlexWrap() {
			// in a row that wraps, an item that does not grow needs its
			// basis in its line (its hypothetical main size in CSS), not
			// its content (as the columns of Bootstrap, of flex: 0 0 75%,
			// whose cards on one line would otherwise make it wrap below the
			// column of 25% beside it)
			if p, err := strconv.ParseFloat(strings.TrimSuffix(b, "%"), 32); err == nil {
				s.Basis.X = units.Pw(float32(p))
			}
			return
		}
		if strings.HasSuffix(strings.TrimSpace(st.flexBasis), "%") && !ps.IsFlexWrap() && s.Max.X.Unit == units.UnitPw {
			// an item that does not grow is as wide as its percentage
			// basis (of the row less its gaps in core), not only up to
			// it, and starts from it, so that the items that grow have
			// only the rest of the row (as the images of cards,
			// of flex-basis: 50%, beside text of flex-grow: 1 that
			// would otherwise take their width)
			s.Min.X, s.Basis.X = s.Max.X, s.Max.X
			s.Grow.X = 0
		}
		return
	}
	if !st.hasGrow || st.flexGrow <= 0 {
		return
	}
	// the share of the row, as a percentage width: it grows up to it,
	// from no minimum, so that the items are in one row while the
	// percentage is resolved
	s.Min.X = units.Value{}
	s.Grow.X = 1
	s.Shrink.X = 1
}

// flexOf returns the flex grow and basis of the given element, from its
// flex, flex-grow and flex-basis declarations, as for its siblings.
func (c *Context) flexOf(n *html.Node) (grow float32, basis string) {
	for _, d := range c.declarations(n) {
		if d.invalid {
			continue
		}
		v := strings.ToLower(strings.TrimSpace(d.Value))
		switch d.Property {
		case "flex", "-webkit-flex":
			if g, _, b, ok := css.ParseFlex(v); ok {
				grow, basis = g, b
			}
		case "flex-grow", "-webkit-flex-grow":
			if f, err := strconv.ParseFloat(v, 32); err == nil {
				grow = float32(f)
			}
		case "flex-basis", "-webkit-flex-basis":
			basis = v
		}
	}
	return
}

// inBlockFlow returns whether the given element is in blocks in the flow
// up to the body of a page of a known width ([Context.MediaWidth]) or an
// element with a width: each of its ancestors is a
// block (not a float, an absolute or fixed element, or a flex or grid
// item, which can be as wide as their content), so its width does not
// depend on its content, as in CSS.
func (c *Context) inBlockFlow(n *html.Node) bool {
	for p := n.Parent; p != nil && p.Type == html.ElementNode; p = p.Parent {
		if p.Data == "body" || p.Data == "html" {
			// the body is as wide as the viewport of a page whose width is
			// known (not as wide as its content, as in a window or a
			// dialog sized to its content)
			return c.MediaWidth > 0
		}
		switch strings.TrimSpace(c.displayOf(p)) {
		case "block", "flow-root", "list-item":
		default:
			return false
		}
		switch strings.TrimSpace(c.declaration(p, "position")) {
		case "absolute", "fixed":
			return false
		}
		if f := strings.TrimSpace(c.declaration(p, "float")); f != "" && f != "none" {
			return false
		}
		if pp := p.Parent; pp != nil && pp.Type == html.ElementNode {
			switch strings.TrimSpace(c.displayOf(pp)) {
			case "flex", "inline-flex", "grid", "inline-grid", "table-cell", "inline-block":
				return false
			}
		}
		if w := strings.TrimSpace(c.declaration(p, "width")); w != "" && w != "auto" && !strings.Contains(w, "content") {
			return true
		}
	}
	return false
}

// hasRigidItem returns whether the given flex container has an item that
// does not shrink (of flex: none, or a flex-shrink of 0).
func (c *Context) hasRigidItem(n *html.Node) bool {
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		if k.Type != html.ElementNode {
			continue
		}
		shrink := float32(1)
		for _, d := range c.declarations(k) {
			if d.invalid {
				continue
			}
			v := strings.ToLower(strings.TrimSpace(d.Value))
			switch d.Property {
			case "flex":
				if _, sh, _, ok := css.ParseFlex(v); ok {
					shrink = sh
				}
			case "flex-shrink":
				if f, err := strconv.ParseFloat(v, 32); err == nil {
					shrink = float32(f)
				}
			}
		}
		if shrink == 0 {
			return true
		}
	}
	return false
}

// hasFixedWidthChild returns whether the given element has a child element
// with a fixed width, of an absolute length (as px or em), in the flow.
func (c *Context) hasFixedWidthChild(n *html.Node) bool {
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		if k.Type != html.ElementNode {
			continue
		}
		switch strings.TrimSpace(c.declaration(k, "position")) {
		case "absolute", "fixed":
			continue
		}
		w := strings.ToLower(strings.TrimSpace(c.declaration(k, "width")))
		if strings.ContainsAny(w, "(%") {
			continue
		}
		for _, u := range []string{"px", "rem", "em"} {
			if num, ok := strings.CutSuffix(w, u); ok {
				if _, err := strconv.ParseFloat(num, 32); err == nil {
					return true
				}
				break
			}
		}
	}
	return false
}

// inFlexFlow returns whether the given element is an item in the flow of
// its flex container: it is displayed, and not absolute or fixed.
func (c *Context) inFlexFlow(n *html.Node) bool {
	switch strings.TrimSpace(c.declaration(n, "display")) {
	case "none", "contents":
		return false
	}
	switch strings.TrimSpace(c.declaration(n, "position")) {
	case "absolute", "fixed":
		return false
	}
	switch n.Data {
	case "script", "style", "template", "link", "meta":
		return false
	}
	return true
}

// sizes sets the sizes (Min and Max, of the content box), with percentage
// heights only of a parent with a definite height, and the overflow.
func (r *resolver) sizes() {
	c, wb, node, st, s, bs, pbs := r.c, r.wb, r.node, r.st, r.s, r.bs, r.pbs
	dots := r.dots
	// sizes: Min and Max are the size of the content box (or of the
	// border box, for box-sizing: border-box, of which core subtracts
	// the padding and border; see styles.Style.BorderBox)
	pad := css.SideDots(&s.Padding, dots)
	if bs.markers { // the markers of the items take the space of the padding
		mw := dots(&markerWidth)
		pl := max(pad.Left-mw, 0)
		s.Padding.Left = units.Dot(pl)
		pad.Left = pl
	}
	r.pad = pad
	r.bw = css.SideDots(&s.Border.Width, dots)
	if st.borderBox {
		s.BorderBox = true
	}
	if st.width != nil {
		intrinsic := s.Min.X
		s.Min.X, s.Max.X = *st.width, *st.width
		s.Grow.X = 0
		if r.widerThanParent() {
			s.Min.X, s.Max.X, s.Grow.X = units.Value{}, units.Value{}, 1
		}
		_, isImage := wb.This.(*core.Image)
		isImage = isImage || r.isIframe() // (replaced elements)
		if st.width.Unit == units.UnitPw && st.width.Value == 0 {
			// A width of 0% is no width, not a Max of 0, which is no Max
			// (as an empty segment of a stacked bar chart, which would
			// otherwise take a share of the width of the bars).
			s.Min.X, s.Max.X = units.Dot(0), units.Dot(0)
		} else if st.width.Unit == units.UnitPw && !isImage {
			// A percentage of the width of the parent fills that much
			// of it, which as a minimum would make a parent that is as
			// wide as its content grow without end.
			s.Min.X = units.Value{}
			s.Grow.X = 1
			if _, isField := wb.This.(*core.TextField); isField && intrinsic.Value > 0 {
				// A text field (input) starts at its intrinsic width (its
				// basis) in a parent that is as wide as its content, and
				// can shrink, as in CSS (as an email field in a form).
				s.Basis.X = intrinsic
				s.Shrink.X = 1
			}
			if r.ps != nil && r.pbs != nil && r.pbs.display == "flex" && r.ps.Wrap && r.ps.Direction == styles.Row {
				// In a row that wraps, an item needs its width in its
				// line, as for its hypothetical main size in CSS (as
				// containers of width: 100%, each on a line of its own, which
				// would otherwise all be on one line): its basis.
				s.Basis.X = *st.width
			}
		}
		if st.display == "table-cell" && st.width.Unit != units.UnitPw {
			// the width of a cell is the preferred width of its column, which
			// it fills (as the cells of captions under the photos of
			// infobox tables, narrower than the photos), without
			// taking the extra width of the table, which the columns of
			// automatic width get (as for a cell of a fixed width for a logo
			// in a header table)
			s.Max.X = units.Value{}
			s.Grow.X = 0.001
			// It is its basis, not its min: it is narrowed from it to fit its
			// table, down to the width of its content, as in CSS (as a cell
			// of width="1456" around an image, in a table of width 100% in a
			// column of 550px, which it would otherwise widen).
			s.Basis.X, s.Min.X = s.Min.X, units.Value{}
		}
		nowrap := s.Text.WhiteSpace == text.WrapNever || s.Text.WhiteSpace == text.WhiteSpacePre
		if st.display == "table-cell" && st.width.Unit == units.UnitPw && nowrap {
			// The column of a table cell is at least as wide as its content,
			// as in CSS, which for text that does not wrap is its whole
			// width: then a percentage width is not a limit (as for a cell
			// with a width of 1% to be as narrow as its text). Text that
			// wraps fits the percentage, which is kept (as for halves).
			s.Max.X = units.Value{}
		}
	}
	// A percentage height is only of a parent with a definite height,
	// and the viewport is definite. Content that overflows a height is
	// shown in CSS, but it is clipped in core, so the height is only a
	// minimum unless the overflow is clipped anyway.
	// (that of the containing block of a box out of flow is known in the
	// layout, whether or not its height is auto, as in CSS)
	outOfFlow := s.Position == styles.PositionContainer || s.Position == styles.PositionScene
	parentDefinite := pbs == nil || pbs.definiteHeight || outOfFlow
	if pbs != nil && pbs.display == anonymousInline {
		// An element in a run of inline content (as an image), in the
		// anonymous frame of the run, whose height is that of its line:
		// the percentages of its heights and of its top and bottom are of
		// its containing block, the block that the run is in, as in CSS
		// (as the tiles of an image grid cut from one image, of height:
		// 300% and top: -100% in wrappers of 126px, of which only the
		// first row would otherwise show).
		if cbh, ok := r.containingBlockHeight(); ok {
			for _, h := range []**units.Value{&st.height, &st.minHeight, &st.maxHeight} {
				if *h != nil && (*h).Unit == units.UnitPh {
					v := units.Dp((*h).Value * cbh / 100)
					*h = &v
				}
			}
			for _, side := range []*units.Value{&s.Inset.Top, &s.Inset.Bottom} {
				if side.Unit == units.UnitPh {
					*side = units.Dp(side.Value * cbh / 100)
				}
			}
		}
	}
	if pbs == nil && node != nil && node.Parent != nil && node.Parent.Data == "html" {
		// The html element (which has no widget) has a definite height,
		// taken to be that of the viewport, only when it has a height.
		parentDefinite = c.declaration(node.Parent, "height") != ""
	}
	for _, h := range []**units.Value{&st.height, &st.minHeight, &st.maxHeight} {
		if *h == nil || (*h).Unit != units.UnitPh {
			continue
		}
		switch {
		case !parentDefinite:
			*h = nil // auto
		case pbs == nil && !outOfFlow:
			// a percentage of the viewport (the containing block of the
			// top element), not of the scene, which is as high as the page
			c.viewportHeightUsed.Store(true)
			v := (*h).Value
			if c.MediaHeight > 0 {
				*h = new(units.Value)
				**h = units.Dp(v * c.MediaHeight / 100)
			} else {
				*h = new(units.Value)
				**h = units.Vh(v)
			}
		}
	}
	if r.isIframe() {
		// an iframe is a replaced element, of 300 by 150 without a width
		// or height (as of a percentage of a parent with an auto height),
		// and exactly of its height, as its document scrolls in it
		if st.width == nil {
			s.Min.X = units.Dp(IframeDefaultWidth)
			s.Max.X, s.Grow.X = s.Min.X, 0
		}
		if st.height == nil {
			h := units.Dp(IframeDefaultHeight)
			st.height = &h
		}
		defer func() { s.Max.Y = s.Min.Y }()
	}
	if r.isVideo() {
		r.videoSize()
	}
	if (st.overflowHidden[0] || s.Overflow.X == styles.OverflowVisible) &&
		(st.overflowHidden[1] || s.Overflow.Y == styles.OverflowVisible) && (st.overflowHidden[0] || st.overflowHidden[1]) {
		s.ScrollbarWidth.Zero() // hidden, not scrolled
	} else if s.ScrollbarWidth.Value == 0 && (s.Overflow.X >= styles.OverflowAuto || s.Overflow.Y >= styles.OverflowAuto) {
		// a box that scrolls has scrollbars, whose width is inherited in
		// core but not in CSS: not the zero width of a box that it is in
		// whose overflow is hidden (as the body of a page while a
		// modal dialog is open, whose overflow: auto overlay would otherwise
		// not scroll)
		s.ScrollbarWidth = styles.DefaultScrollbarWidth
		s.ScrollbarWidth.ToDots(&s.UnitContext)
	}
	if s.Overflow.X >= styles.OverflowAuto && s.Shrink.X == 0 {
		// a box that scrolls is as wide as its content, narrowed to fit
		// (to nothing), as in CSS (as a scrolling list of the
		// chapters of a video)
		s.Shrink.X = 1
	}
	// Overflow only scrolls (or clips) a box whose height is limited,
	// and that of the body is that of the viewport, which scrolls anyway.
	// A box that is out of flow with its top and bottom set is as high as
	// they make it (in its containing block), so it can scroll too, unless
	// its height is that of its content (as of a modal dialog).
	insetHeight := (s.Position == styles.PositionContainer || s.Position == styles.PositionScene) &&
		!s.Inset.Top.IsAuto() && !s.Inset.Bottom.IsAuto() && !st.heightFit
	// (an aspect ratio makes the height follow the width, which is
	// definite, and the top and bottom of a box out of flow make its height
	// that of its containing block between them, as in CSS: a video player
	// of height: 100% in its container of inset 0 would otherwise be of
	// no height)
	// The height of a flex item is definite when that of its flex container
	// is, and it is stretched across a row or grows in a column, so that it
	// can scroll too (as the navigation and the page of the sites made with
	// Cogent Core content, in a row that grows in a column of the height of
	// the viewport, which did not scroll).
	flexHeight := r.flexDefiniteHeight()
	bs.definiteHeight = st.height != nil || s.AspectRatio > 0 || insetHeight || flexHeight
	// (a max-height of a length, or inherited, not a percentage, which is
	// of no height in an element whose height is not definite, except of one
	// out of flow, whose containing block has one)
	bs.maxHeight = (st.maxHeight != nil && (st.maxHeight.Unit != units.UnitPh || outOfFlow)) ||
		(st.height == nil && s.Max.Y.Value > 0 && s.Max.Y.Unit != units.UnitPh)
	if st.height == nil && st.maxHeight == nil && s.Overflow.Y != styles.OverflowVisible && r.flexMaxColumn() {
		// it is as high as its content up to the max-height of its column,
		// and it shrinks in it to fit the others (see flexMaxColumn)
		switch mx := r.ps.Max.Y; {
		case mx.Custom != nil || mx.Unit == units.UnitPh:
			// (one with a percentage is of the parent of the column, not of
			// the column, as for the results of the search dialog of MDN, so
			// it is only as high as its content, and shrinks)
			s.Max.Y = units.Dp(1e5)
		case mx.Value > 0:
			s.Max.Y = mx
		}
	}
	if tag := wb.Property("tag"); tag == "body" || tag == "html" ||
		(st.height == nil && st.maxHeight == nil && !insetHeight && !flexHeight && !r.flexMaxColumn() && s.Overflow.Y != styles.OverflowVisible) {
		s.Overflow.Y = styles.OverflowVisible
	}
	if s.Position == styles.PositionContainer || s.Position == styles.PositionScene {
		// an element with both insets in a dimension, auto margins in it,
		// and a definite size in it is centered between the insets, not
		// stretched to them (as modal dialogs centered in
		// the window)
		// (with auto margins: see margins)
		r.insetCenter[0] = s.InsetSet().Left && s.InsetSet().Right && st.marginAuto[1] && st.marginAuto[3] && st.width != nil
		r.insetCenter[1] = s.InsetSet().Top && s.InsetSet().Bottom && st.marginAuto[0] && st.marginAuto[2] && (st.height != nil || st.heightFit)
		// otherwise, one with a size is of that size, at the left or top
		// inset, and the opposite one does not apply (as the canvas of
		// kaioreilly.com, of an inset of 0 and the size of the window)
		if st.width != nil && !r.insetCenter[0] && !s.Inset.Left.IsAuto() {
			s.Inset.Right = units.Auto()
		}
		if (st.height != nil || st.heightFit) && !r.insetCenter[1] && !s.Inset.Top.IsAuto() {
			s.Inset.Bottom = units.Auto()
		}
	}
	if st.height != nil {
		mn, mx := *st.height, *st.height
		s.Min.Y = mn
		if s.Overflow.Y != styles.OverflowVisible {
			s.Max.Y = mx
		} else if r.fixedHeight(st.height) && st.minHeight == nil && st.maxHeight == nil {
			// a box of a fixed height is of that height, and its content
			// overflows it visibly (as the instructions of a challenge
			// dialog, whose text is higher than them): its overflow is
			// hidden in the layout, but not clipped (NoClip)
			if r.dots(&mx) <= 0 {
				// a height of 0 (as a bar whose content hangs above
				// it, aligned at its end), which is not
				// a Max in core (that is none)
				mx = units.Dot(0.001)
			}
			s.Max.Y = mx
			s.Overflow.Y = styles.OverflowHidden
		}
		s.Grow.Y = 0
	}
	if st.minWidth != nil {
		// a fixed width larger than the min-width is kept, as min-width
		// only raises the width in CSS
		keepWidth := st.width != nil && st.width.Unit != units.UnitPw && r.dots(st.width) >= r.dots(st.minWidth)
		if !keepWidth {
			s.Min.X = *st.minWidth
		}
	}
	defer func() { // min-width wins over width and max-width, as in CSS
		if st.minWidth != nil && st.minWidth.Unit != units.UnitPw && s.Max.X.Custom == nil && s.Max.X.Value > 0 && s.Max.X.Unit != units.UnitPw &&
			r.dots(st.minWidth) > r.dots(&s.Max.X) {
			s.Max.X = *st.minWidth
		}
	}()
	if st.minHeight != nil {
		keepHeight := st.height != nil && st.height.Unit != units.UnitPh && r.dots(st.height) >= r.dots(st.minHeight)
		if !keepHeight && !r.minHeightWithin(st.minHeight) {
			s.Min.Y = *st.minHeight
		}
	}
	_, isImage := wb.This.(*core.Image)
	_, isSVG := wb.This.(*core.SVG)
	switch {
	case isImage && r.percentImageWidth():
	case r.calcWidth():
	case st.maxWidth == nil:
	case (isImage || isSVG) && st.width != nil && st.maxWidth.Unit == units.UnitPw:
		// an image is the smaller of its width and its percentage
		// max-width (as the responsive images of max-width: 100%, as
		// photos of width="399" in boxes of 200px, which they would otherwise
		// overflow): the smaller of the two (as an icon of width: 2rem and
		// max-width: 100%, which would otherwise be as wide as its container)
		s.Max.X = *st.maxWidth
		if st.width.Unit == units.UnitDp {
			s.Max.X = css.CustomLength("min", []css.Linear{{Px: float64(st.width.Value)}, {Pct: float64(st.maxWidth.Value)}}, units.UnitPw)
		}
	case st.width != nil && st.width.Unit != units.UnitPw && st.maxWidth.Unit == units.UnitPw:
		// a fixed width with a percentage max-width (as max-width: 100%) is
		// the width (the smaller of the two in CSS, as the width is, but
		// for a narrower parent, in which it overflows), as for the
		// percentage bars in a table (which would otherwise fill the max-width)
	case st.width != nil && st.width.Unit != units.UnitPw:
		if r.dots(st.maxWidth) < r.dots(st.width) { // the smaller of the two
			s.Min.X, s.Max.X = *st.maxWidth, *st.maxWidth
		}
	default:
		s.Max.X = *st.maxWidth
	}
	if st.maxHeight != nil {
		s.Max.Y = *st.maxHeight
	}
	if st.maxContent {
		// as wide as its content on one line, which it is not narrowed from
		s.Min.X = units.Content()
	}
	if r.tableMinContent {
		// as wide as its width (its Min), or its cells (see layoutDisplay)
		s.Max.X = units.Content()
	}
}

// minHeightWithin returns whether the given min-height of the element does
// not raise its height, as far as is known before the layout, so that its
// Min is that of its height, or none if that is auto: a min-height of 1px
// (as that of the thumbnails of videos, of height: 100%, which were 1px
// high), or that of an image that is itself higher, or whose height is a
// percentage, as the Min of an image is its height, not only the least
// that it can be.
func (r *resolver) minHeightWithin(minHeight *units.Value) bool {
	if minHeight.Unit == units.UnitPh || minHeight.Custom != nil {
		return false
	}
	mn := r.dots(minHeight)
	if mn <= r.uc.Dots(units.UnitDp) {
		return true
	}
	im, ok := r.wb.This.(*core.Image)
	if !ok {
		return false
	}
	if r.st.height != nil {
		return r.st.height.Unit == units.UnitPh
	}
	return im.Image != nil && float32(im.Image.Bounds().Dy()) >= mn
}

// widerThanParent returns whether the element is a block in the flow of a
// block, of a width that is a calc() wider than its parent, as calc(100% +
// 16px). As its Min, that would make a parent that is as wide as its content
// wider each time (as the current item of the contents of Wikipedia, which
// was as wide as the page), so it fills its parent instead, with a negative
// right margin of the rest.
func (r *resolver) widerThanParent() bool {
	st, s := r.st, r.s
	if st.width == nil || st.width.Custom == nil || !r.bs.block || st.minWidth != nil || st.maxWidth != nil ||
		r.pbs == nil || !r.pbs.block || s.Float != styles.FloatNone ||
		s.Position == styles.PositionContainer || s.Position == styles.PositionScene {
		return false
	}
	switch r.parentDisplay {
	case "flex", "inline-flex", "grid", "inline-grid":
		return false
	}
	const wide = 100000 // (the same for any parent that is wide enough)
	uc, w := s.UnitContext, *st.width
	uc.Paw = wide
	return w.ToDots(&uc) > wide
}

// calcWidth sets the Min and Max widths of an element with a width and
// limits of it (min-width and max-width), any of which is a calc() of a
// percentage and a length: the width within its limits, which is only known
// in the layout, from the width of the parent (as the table of contents of
// the specifications of the W3C, of width: 23.5em and max-width: calc(100% -
// 2em - 26px), which was as wide as its max-width, over the text beside it).
// It returns false for other widths, whose limits are applied when the
// element is styled.
func (r *resolver) calcWidth() bool {
	st, s := r.st, r.s
	isCalc := func(v *units.Value) bool { return v != nil && v.Custom != nil }
	if st.width == nil || st.display == "table-cell" || (st.minWidth == nil && st.maxWidth == nil) ||
		!(isCalc(st.width) || isCalc(st.minWidth) || isCalc(st.maxWidth)) {
		return false
	}
	width, minWidth, maxWidth := *st.width, st.minWidth, st.maxWidth
	w := units.Custom(func(uc *units.Context) float32 {
		// (a copy, as ToDots sets the dots of the value)
		dots := func(v units.Value) float32 { return v.ToDots(uc) }
		w := dots(width)
		if maxWidth != nil {
			// (the width of the parent is not known at first)
			if mx := dots(*maxWidth); mx > 0 {
				w = min(w, mx)
			}
		}
		if minWidth != nil {
			w = max(w, dots(*minWidth))
		}
		return w
	})
	s.Max.X = w
	outOfFlow := s.Position == styles.PositionContainer || s.Position == styles.PositionScene
	if outOfFlow || width.Custom != nil || width.Unit != units.UnitPw { // (a percentage grows to its Max in the flow: see above)
		s.Min.X = w
	}
	return true
}

// percentImageWidth sets the width of an image whose width is a percentage,
// up to any max-width (as width: 100% and max-width: 200px, for one that
// shrinks on small screens), as both its Min and its Max: it is exactly of
// that width (a Max is at least the Min in core, so that a smaller Max does
// not limit it), and until the size of its container is known, it is of its
// own size (see [core.Image.SizeUp]), as in CSS. It returns false for an
// image of another width, or with limits that can not be combined with it.
func (r *resolver) percentImageWidth() bool {
	st, s := r.st, r.s
	percent := func(v *units.Value) bool { return v.Custom == nil && v.Unit == units.UnitPw }
	fixed := func(v *units.Value) bool {
		return v.Custom == nil && v.Unit != units.UnitPw && v.Unit != units.UnitPh
	}
	if st.width == nil || !percent(st.width) || st.width.Value <= 0 {
		return false
	}
	mn, mx := st.minWidth, st.maxWidth
	if (mn != nil && !fixed(mn)) || (mx != nil && !fixed(mx) && !percent(mx)) {
		return false
	}
	w := *st.width
	if mx != nil && percent(mx) {
		w.Value = min(w.Value, mx.Value)
		mx = nil
	}
	if mn != nil || mx != nil {
		px := func(v *units.Value) css.Linear {
			return css.Linear{Px: float64(r.dots(v) / r.uc.Dots(units.UnitDp))}
		}
		vals := []css.Linear{{}, {Pct: float64(w.Value)}, {Px: math.MaxFloat32}}
		if mn != nil {
			vals[0] = px(mn)
		}
		if mx != nil {
			vals[2] = px(mx)
		}
		w = css.CustomLength("clamp", vals, units.UnitPw)
	}
	s.Min.X, s.Max.X = w, w
	return true
}

// containingBlockHeight returns the height in px of the containing block
// of the element of an anonymous frame of a run of inline content (the
// block that the run is in), from its height in CSS, if that is an
// absolute length.
func (r *resolver) containingBlockHeight() (float32, bool) {
	pw, _ := r.wb.Parent.(core.Widget)
	for pw != nil {
		pbs := r.c.blocks[pw]
		if pbs == nil || pbs.display != anonymousInline {
			break
		}
		pw, _ = pw.AsWidget().Parent.(core.Widget)
	}
	if pw == nil {
		return 0, false
	}
	n, _ := pw.AsWidget().Property("node").(*html.Node)
	if n == nil {
		return 0, false
	}
	return r.st.env.LengthPx(strings.TrimSpace(r.c.declaration(n, "height")))
}

// textAlign aligns text and inline rows within their block for text-align.
func (r *resolver) textAlign() {
	wb, st, s, bs := r.wb, r.st, r.s, r.bs
	// Text is only as wide as its lines, so it is aligned
	// within its block for text-align, as are inline rows.
	if _, isText := wb.This.(*core.Text); isText && bs.block {
		switch s.Text.Align {
		case text.Center:
			s.Align.Self = styles.Center
		case text.End:
			s.Align.Self = styles.End
		}
	}
	if st.display == anonymousInline {
		switch s.Text.Align {
		case text.Center:
			s.Justify.Content = styles.Center
		case text.End:
			s.Justify.Content = styles.End
		}
	}
}

// tableBorders approximates border-collapse and border-spacing of tables.
func (r *resolver) tableBorders() {
	st, s, ps, pbs := r.st, r.s, r.ps, r.pbs
	// border-collapse is approximated by the cells drawing their right
	// and bottom borders, and the table the top and left ones
	if st.borderCollapse {
		s.Gap.Zero()
	} else if st.display == "table" && s.Padding.Top.Value == 0 && s.Padding.Left.Value == 0 {
		// border-spacing is also between the cells and the table
		s.Padding.Set(s.Gap.Y, s.Gap.X)
	}
	if pbs != nil && pbs.borderCollapse && st.display == "table-cell" {
		if ps.Border.Width.Top.Value == 0 && ps.Border.Width.Left.Value == 0 {
			ps.Border.Width.Top = s.Border.Width.Top
			ps.Border.Width.Left = s.Border.Width.Left
			ps.Border.Color.Top = s.Border.Color.Top
			ps.Border.Color.Left = s.Border.Color.Left
			ps.Border.Style.Top = s.Border.Style.Top
			ps.Border.Style.Left = s.Border.Style.Left
			ps.Border.Width.ToDots(&ps.UnitContext)
		}
		s.Border.Width.Top.Value = 0
		s.Border.Width.Left.Value = 0
	}
}

// margins sets the margins: auto margins align a block, and the vertical
// margins of blocks collapse.
func (r *resolver) margins() {
	c, wb, st, s, ps, bs, pbs := r.c, r.wb, r.st, r.s, r.ps, r.bs, r.pbs
	dots, parentDisplay, pad, bw := r.dots, r.parentDisplay, r.pad, r.bw
	// margins: auto horizontal margins align a block that does not fill
	// the width, which it then does not grow to fill
	flexItem := (parentDisplay == "flex" || parentDisplay == "inline-flex") && ps != nil &&
		(s.Position == styles.PositionInParent || s.Position == styles.PositionRelative || s.Position == styles.PositionSticky)
	if flexItem && ps.Direction == styles.Row {
		// they take its extra space (see below), as which an item is
		// not stretched across it
		if st.marginAuto[0] || st.marginAuto[2] {
			s.Grow.Y = 0
			s.Align.Self = styles.Start
		}
	} else if st.marginAuto[1] || st.marginAuto[3] {
		if st.marginAuto[1] && st.marginAuto[3] {
			s.Align.Self = styles.Center
		} else if st.marginAuto[3] {
			s.Align.Self = styles.End
		}
		// A block of a fixed width grows to its width (its Max), so that
		// it is aligned within the width of its parent.
		if st.width != nil && st.width.Unit == units.UnitDp && bs.block && parentDisplay != "flex" && parentDisplay != "inline-flex" {
			s.Grow.X = 1
		}
	}
	// align-items of a flex container on one line aligns the line
	if (st.display == "flex" || st.display == "inline-flex") && !s.Wrap {
		switch s.Align.Items {
		case styles.Center, styles.End:
			s.Align.Content = s.Align.Items
		}
	}
	if st.margin[1] != nil {
		s.Margin.Right = *st.margin[1]
	}
	if st.margin[3] != nil {
		s.Margin.Left = *st.margin[3]
	}
	if r.widerThanParent() {
		width := *st.width
		s.Margin.Right = units.Custom(func(uc *units.Context) float32 {
			w := width // (a copy, as ToDots sets the dots of the value)
			return uc.Paw - w.ToDots(uc)
		})
	}
	if tag := wb.Property("tag"); tag == "body" && st.width == nil {
		// it fills the width of its parent (the viewport, as in a browser,
		// or a panel of a page, as in content), and no more
		s.Grow.X, s.Shrink.X = 1, 1
	}
	top, bottom := dots(st.margin[0]), dots(st.margin[2])
	bs.marginTop, bs.marginBottom = top, bottom
	c.collapseMargins(wb, s, ps, bs, pbs, pad, bw, &top, &bottom)
	s.Margin.Top = units.Dot(top)
	s.Margin.Bottom = units.Dot(bottom)
	if flexItem {
		row := ps.Direction == styles.Row
		for i := range 4 {
			// (across a column, they align the item, above)
			if st.marginAuto[i] && (row || i%2 == 0) {
				css.SetValueSide(&s.Margin, i, units.Auto())
			}
		}
	}
	// auto margins center a positioned element between its insets
	// (see styles.Style.Inset); those of an element of an auto size are
	// 0, which stretches it (see sizes)
	if r.insetCenter[0] {
		s.Margin.Left, s.Margin.Right = units.Auto(), units.Auto()
	}
	if r.insetCenter[1] {
		s.Margin.Top, s.Margin.Bottom = units.Auto(), units.Auto()
	}
}

// flexDefiniteHeight returns whether the element is a flex item whose
// height is definite, as in CSS: its flex container has a definite height,
// and it is stretched across the row of a row container, or it grows in a
// column container.
func (r *resolver) flexDefiniteHeight() bool {
	st, ps, pbs := r.st, r.ps, r.pbs
	if ps == nil || pbs == nil || !pbs.definiteHeight || (pbs.display != "flex" && pbs.display != "inline-flex") {
		return false
	}
	switch ps.Direction {
	case styles.Row:
		align := st.alignSelf
		if align == "" || align == "auto" {
			align = pbs.alignItems
		}
		return align == "" || align == "normal" || align == "stretch"
	case styles.Column:
		return st.flexGrow > 0
	}
	return false
}

// flexMaxColumn returns whether the element is a flex item of a column with
// a max-height, which it shrinks in to fit (see core.Frame.shrinkColumnHeights),
// so that its overflow scrolls (or clips) it, as in CSS (as the content of
// a cookie dialog, above its buttons).
func (r *resolver) flexMaxColumn() bool {
	ps, pbs := r.ps, r.pbs
	return ps != nil && pbs != nil && pbs.maxHeight && (pbs.display == "flex" || pbs.display == "inline-flex") && ps.Direction == styles.Column
}

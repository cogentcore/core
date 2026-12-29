// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedgt

import (
	"fmt"
	"math"
	"slices"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"github.com/cogentcore/typesetting/di"
	"github.com/cogentcore/typesetting/segmenter"
	"github.com/cogentcore/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// WrapLines performs line wrapping and shaping on the given rich text source,
// using the given style information, where the [rich.Style] provides the default
// style information reflecting the contents of the source (e.g., the default family,
// weight, etc), for use in computing the default line height. Paragraphs are extracted
// first using standard newline markers, assumed to coincide with separate spans in the
// source text, and wrapped separately. For horizontal text, the Lines will render with
// a position offset at the upper left corner of the overall bounding box of the text.
// This is called under a mutex lock, so it is safe for parallel use.
func (sh *Shaper) WrapLines(tx rich.Text, defSty *rich.Style, tsty *text.Style, size math32.Vector2) *shaped.Lines {
	sh.Lock()
	defer sh.Unlock()
	sh.addWebFonts()
	if tsty.FontSize.Dots == 0 {
		tsty.FontSize.Dots = 16
	}

	return sh.WrapLinesBoundsCached(tx, defSty, tsty, size, nil)
}

// truncates returns whether text in the given style is cut with an
// ellipsis when it has too many lines or does not fit on its line.
func truncates(tsty *text.Style) bool {
	return tsty.LineClamp > 0 || tsty.Ellipsis
}

// truncator returns the ellipsis (…) that ends the last line of text that is
// cut (see [text.Style.LineClamp] and [text.Style.Ellipsis]), shaped in the
// default style of the text. It reuses the buffers of shaping, so it is
// shaped before the text is.
func (sh *Shaper) truncator(defSty *rich.Style, tsty *text.Style) shaping.Output {
	r := []rune("…")
	outs := sh.ShapeTextOutput(rich.NewText(defSty, r), tsty, r)
	if len(outs) == 0 {
		return shaping.Output{}
	}
	o := outs[0]
	o.Glyphs = slices.Clone(o.Glyphs)
	return o
}

// WrapLinesOutput wraps the given outputs into lines. The mutex should
// already be locked; it is used by shapedjs but is not an end-user call.
// Returns new lines and number of truncations.
func (sh *Shaper) WrapLinesOutput(outs []shaping.Output, txt []rune, tx rich.Text, defSty *rich.Style, tsty *text.Style, size math32.Vector2) ([]shaping.Line, int) {
	cfg, maxSize := wrapConfig(defSty, tsty, size)
	if truncates(tsty) {
		// (shaped first, as shaping reuses the buffers of the outputs)
		outs = slices.Clone(outs)
		cfg.Truncator = sh.truncator(defSty, tsty)
	}
	if lines, ok := singleLine(outs, txt, cfg, maxSize, !cfg.DisableTrailingWhitespaceTrim); ok {
		return lines, 0
	}
	return sh.wrapParagraph(cfg, maxSize, txt, outs, nil, tsty)
}

// singleLine returns the outputs as one line when they fit on one line, as
// the line wrapper returns them, with the trailing whitespace of more than one
// run trimmed if trim, or false when the line wrapper is needed. The wrapper
// returns a single run that fits as it is, when the text has no mandatory line
// break before its end. For more than one run, the wrapper is needed when the
// text has a line break character, may break at every opportunity, is vertical
// or has runs in more than one direction, or does not fit.
func singleLine(outs []shaping.Output, txt []rune, cfg shaping.WrapConfig, maxSize int, trim bool) ([]shaping.Line, bool) {
	if len(outs) == 0 {
		return nil, false
	}
	maxWidth := fixed.I(min(maxSize, math.MaxInt32>>6))

	// A single run is checked as the wrapper checks it, in any direction.
	if len(outs) == 1 {
		if outs[0].Advance > maxWidth || hasMandatoryBreak(txt) {
			return nil, false
		}
		return []shaping.Line{outs}, true
	}

	// More runs must all be in the horizontal direction of the paragraph.
	dir := cfg.Direction
	if cfg.BreakPolicy == shaping.Always || dir.IsVertical() || dir.Progression() != di.FromTopLeft {
		return nil, false
	}
	var adv fixed.Int26_6
	for i := range outs {
		if outs[i].Direction != dir {
			return nil, false
		}
		adv += outs[i].Advance
	}
	if adv > maxWidth {
		return nil, false
	}

	// Any line break character (line break classes BK, CR, LF and NL) needs the wrapper.
	if slices.ContainsFunc(txt, isLineBreak) {
		return nil, false
	}

	// The wrapper sets the visual order of the runs (logical here)
	// and trims the trailing whitespace.
	for i := range outs {
		outs[i].VisualIndex = int32(i)
	}
	if !trim {
		return []shaping.Line{outs}, true
	}
	last := &outs[len(outs)-1]
	if n := len(last.Glyphs); n > 0 {
		if g := &last.Glyphs[n-1]; g.Width == 0 {
			g.XAdvance = 0
			g.Advance = 0
		}
		last.RecomputeAdvance()
	}
	return []shaping.Line{outs}, true
}

// isLineBreak returns whether the rune is a line break character
// (line break classes BK, CR, LF and NL).
func isLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// hasMandatoryBreak returns whether the text has a mandatory line break before
// its end, as the line wrapper finds them: after a line break character other
// than the last rune, where CR followed by LF breaks after the LF.
func hasMandatoryBreak(txt []rune) bool {
	for i := 0; i < len(txt)-1; i++ {
		if r := txt[i]; isLineBreak(r) && (r != '\r' || txt[i+1] != '\n') {
			return true
		}
	}
	return false
}

// wrapParagraph wraps the outputs as the line wrapper's WrapParagraph does,
// for outputs that [singleLine] has found need wrapping. WrapParagraph first
// checks for the case of singleLine, finding the break opportunities of the
// whole text, which it then finds again to wrap it. The segmenter, if
// non-nil, has the break opportunities of the text already, as kept for all
// the wrappings of a cached text; otherwise they are found for this one.
//
// A paragraph is the text from one newline to the next. [text.Style.Indent]
// shortens its first line and [text.Style.Hanging] shortens every line after
// that, so the line that follows fits in the box once it is shifted by that
// amount. Each paragraph starts again with the indent.
func (sh *Shaper) wrapParagraph(cfg shaping.WrapConfig, maxSize int, txt []rune, outs []shaping.Output, seg *segmenter.Segmenter, tsty *text.Style) ([]shaping.Line, int) {
	if seg != nil {
		sh.wrapper.PrepareSegmented(cfg, seg, shaping.NewSliceIterator(outs))
	} else {
		sh.wrapper.Prepare(cfg, txt, shaping.NewSliceIterator(outs))
	}
	indent, hanging := lineIndents(tsty)
	var lines []shaping.Line
	var truncated int
	first := true
	for {
		width := maxSize
		if first {
			width = indentWidth(maxSize, indent)
		} else {
			width = indentWidth(maxSize, hanging)
		}
		line, done := sh.wrapper.WrapNextLine(width)
		if line.Line != nil {
			lines = append(lines, line.Line)
		}
		truncated = line.Truncated
		if done {
			return lines, truncated
		}
		// A newline ends the paragraph, so the next line is a first line again.
		if line.NextLine > 0 && line.NextLine <= len(txt) && txt[line.NextLine-1] == '\n' {
			first = true
		} else {
			first = false
		}
	}
}

// lineIndents returns the first-line and following-line indents in pixels.
// A negative amount is treated as no indent.
func lineIndents(tsty *text.Style) (indent, hanging int) {
	if tsty == nil {
		return 0, 0
	}
	if tsty.Indent.Dots > 0 {
		indent = int(tsty.Indent.Dots)
	}
	if tsty.Hanging.Dots > 0 {
		hanging = int(tsty.Hanging.Dots)
	}
	return indent, hanging
}

// indentWidth returns the width a line has left once the indent is taken off,
// never less than one pixel, so a line still gets a glyph when the indent is
// wider than the box.
func indentWidth(maxSize, indent int) int {
	if indent <= 0 || maxSize >= 100000 {
		return maxSize
	}
	if indent >= maxSize {
		return 1
	}
	return maxSize - indent
}

// wrapConfig returns the line wrapping configuration and the maximum line
// size for wrapping text with the given styles to the given size.
func wrapConfig(defSty *rich.Style, tsty *text.Style, size math32.Vector2) (shaping.WrapConfig, int) {
	lht := tsty.LineHeightDots(defSty)
	dir := shaped.GoTextDirection(rich.Default, tsty)
	nlines := int(math32.Floor(size.Y/lht)) * 2
	maxSize := int(size.X)
	if dir.IsVertical() {
		nlines = int(math32.Floor(size.X / lht))
		maxSize = int(size.Y)
		// fmt.Println(lht, nlines, maxSize)
	}
	// fmt.Println("lht:", lns.LineHeight, lgap, nlines)
	brk := shaping.WhenNecessary
	switch tsty.WhiteSpace {
	case text.WrapNever:
		brk = shaping.Never
	case text.WhiteSpacePre:
		maxSize = 100000
	case text.WrapAlways:
		brk = shaping.Always
	}
	if brk == shaping.Never {
		maxSize = 100000
		nlines = 1
		if tsty.Ellipsis && !dir.IsVertical() {
			// it is cut to fit on one line, with an ellipsis, within words
			brk = shaping.WhenNecessary
			maxSize = int(size.X)
		}
	}
	if tsty.LineClamp > 0 && (nlines <= 0 || tsty.LineClamp < nlines) {
		nlines = tsty.LineClamp
	}
	// fmt.Println(brk, nlines, maxSize)
	cfg := shaping.WrapConfig{
		Direction:                     dir,
		TruncateAfterLines:            nlines,
		TextContinues:                 false, // todo! no effect if TruncateAfterLines is 0
		BreakPolicy:                   brk,   // or Never, Always
		DisableTrailingWhitespaceTrim: tsty.WhiteSpace.KeepWhiteSpace(),
	}
	// from gio:
	// if wc.TruncateAfterLines > 0 {
	// 	if len(params.Truncator) == 0 {
	// 		params.Truncator = "…"
	// 	}
	// 	// We only permit a single run as the truncator, regardless of whether more were generated.
	// 	// Just use the first one.
	// 	wc.Truncator = s.ShapeText(params.PxPerEm, params.Locale, []rune(params.Truncator))[0]
	// }
	// todo: WrapParagraph does NOT handle vertical text! file issue.
	return cfg, maxSize
}

// LinesBounds returns the shaped lines of the given lines, with their
// bounds. The mutex should already be locked; it is used by shapedjs but is
// not an end-user call.
func (sh *Shaper) LinesBounds(lines []shaping.Line, truncated int, tx rich.Text, defSty *rich.Style, tsty *text.Style, size math32.Vector2) *shaped.Lines {

	lht := tsty.LineHeightDots(defSty)
	lns := &shaped.Lines{Source: tx, Color: tsty.Color, SelectionColor: tsty.SelectColor, HighlightColor: tsty.HighlightColor, LineHeight: lht}
	lns.Truncated = truncated > 0

	fsz := tsty.FontHeight(defSty)
	dir := shaped.GoTextDirection(rich.Default, tsty)
	// fmt.Println(fsz, lht, lht/fsz, tsty.LineHeight)

	strutAsc, strutDesc := sh.strut(defSty, tsty)

	cspi := 0
	cspSt, cspEd := tx.Range(cspi)
	var off math32.Vector2
	for li, lno := range lines {
		// fmt.Println("line:", li, off)
		ln := shaped.Line{}
		var lsp rich.Text
		var pos fixed.Point26_6
		setFirst := false
		var maxAsc fixed.Int26_6
		maxLHt := lht
		if !dir.IsVertical() {
			// the strut of the primary font of the text, which every line has,
			// as in CSS, so that a line with only text in other fonts, as
			// Chinese in a fallback font, has the same baseline and box as
			// one that also has text in the primary font (#1540)
			maxAsc = strutAsc
			ln.Bounds.ExpandByBox(math32.B2(0, -math32.FromFixed(strutAsc), 0, -math32.FromFixed(strutDesc)))
		}
		for oi := range lno {
			out := &lno[oi]
			FixOutputZeros(out)
			if !dir.IsVertical() { // todo: vertical
				maxAsc = max(out.LineBounds.Ascent, maxAsc)
			}
			run := Run{Output: *out}
			rns := run.Runes()
			if !setFirst {
				ln.SourceRange.Start = rns.Start
				setFirst = true
			}
			ln.SourceRange.End = rns.End
			for rns.Start >= cspEd {
				cspi++
				cspSt, cspEd = tx.Range(cspi)
			}
			sty, cr := rich.NewStyleFromRunes(tx[cspi])
			if lns.FontSize == 0 {
				lns.FontSize = sty.Size * fsz
			}
			nsp := sty.ToRunes()
			coff := rns.Start - cspSt
			cend := coff + rns.Len()
			crsz := len(cr)
			if coff >= crsz || cend > crsz {
				// fmt.Println("out of bounds:", string(cr), crsz, coff, cend)
				cend = min(crsz, cend)
				coff = min(crsz, coff)
			}
			if cend-coff == 0 {
				continue
			}
			nr := cr[coff:cend] // note: not a copy!
			nsp = append(nsp, nr...)
			lsp = append(lsp, nsp)
			// fmt.Println(sty, string(nr))
			if cend > (cspEd - cspSt) { // shouldn't happen, to combine multiple original spans
				fmt.Println("combined original span:", cend, cspEd-cspSt, cspi, string(cr), "prev:", string(nr), "next:", string(cr[cend:]))
			}
			run.SetFromStyle(sty, tsty)
			if sty.IsMath() {
				mt := sh.maths[cspi]
				if mt != nil {
					run.Math = *mt
					run.MaxBounds = mt.BBox
					bb := run.MaxBounds.Translate(math32.Vector2FromFixed(pos))
					ln.Bounds.ExpandByBox(bb)
					pos.X += math32.ToFixed(run.MaxBounds.Size().X)
					ysz := bb.Size().Y
					// fmt.Println("math ysz:", ysz, "maxAsc:", maxAsc)
					maxAsc = max(maxAsc, math32.ToFixed(-bb.Min.Y))
					maxLHt = max(maxLHt, ysz)
				}
			} else {
				llht := tsty.LineHeightDots(sty)
				maxLHt = max(maxLHt, llht)
				bb := math32.B2FromFixed(run.RunBounds().Add(pos))
				ln.Bounds.ExpandByBox(bb)
				// fmt.Println("adv:", pos, run.Output.Advance, bb.Size().X)
				pos = DirectionAdvance(run.Direction, pos, run.Output.Advance)
			}
			ln.Runs = append(ln.Runs, &run)
		}
		if li == 0 { // set offset for first line based on max ascent
			if !dir.IsVertical() { // todo: vertical!
				off.Y = math32.FromFixed(maxAsc)
			}
		}
		ln.Source = lsp
		// offset has prior line's size built into it, but we need to also accommodate
		// any extra size in _our_ line beyond what is expected.
		ourOff := off
		// fmt.Println(ln.Bounds)
		// advance offset:
		if dir.IsVertical() {
			lwd := ln.Bounds.Size().X
			extra := max(lwd-lns.LineHeight, 0)
			if dir.Progression() == di.FromTopLeft {
				// fmt.Println("ftl lwd:", lwd, off.X)
				off.X += lwd // ?
				ourOff.X += extra
			} else {
				// fmt.Println("!ftl lwd:", lwd, off.X)
				off.X -= lwd // ?
				ourOff.X -= extra
			}
		} else { // always top-down, no progression issues
			lby := ln.Bounds.Size().Y // the result at this point is centered with this height
			// which includes the natural line height property of the font itself.
			lpd := 0.5 * (maxLHt - lby) // half of diff
			// the extra height of the line is half above its text and half
			// below it, as the half-leading of CSS, the first line too (as
			// the labels of buttons with a line height of their height,
			// which were at their tops)
			ourOff.Y += lpd
			if li > 0 {
				ourOff.Y += maxLHt - lns.LineHeight
			}
			ln.Bounds.Min.Y -= lpd
			ln.Bounds.Max.Y += lpd
			off.Y += maxLHt
			// fmt.Println("lby:", lby, fsz, maxLHt, lpd, ourOff.Y)
		}
		// go back through and give every run the expanded line-level box
		for ri := range ln.Runs {
			run := ln.Runs[ri]
			rb := run.LineBounds()
			if dir.IsVertical() {
				rb.Min.X, rb.Max.X = ln.Bounds.Min.X, ln.Bounds.Max.X
				rb.Min.Y -= 1 // ensure some overlap along direction of rendering adjacent
				rb.Max.Y += 1
			} else {
				rb.Min.Y, rb.Max.Y = ln.Bounds.Min.Y, ln.Bounds.Max.Y
				rb.Min.X -= 1
				rb.Max.Y += 1
			}
			run.AsBase().MaxBounds = rb
		}
		ln.Offset = ourOff
		// The first line of a paragraph was wrapped shorter by Indent, and
		// every following line by Hanging. Shift the line by that amount so
		// the glyphs start after the indent. A newline starts a new paragraph.
		if !dir.IsVertical() {
			ind, hang := lineIndents(tsty)
			if ind > 0 || hang > 0 {
				paraFirst := li == 0 || (ln.SourceRange.Start > 0 && tx.At(ln.SourceRange.Start-1) == '\n')
				shift := hang
				if paraFirst {
					shift = ind
				}
				if shift > 0 {
					ln.Offset.X += float32(shift)
					ln.Bounds.Min.X += float32(shift)
					ln.Bounds.Max.X += float32(shift)
				}
			}
		}
		if tsty.WhiteSpace.HasWordWrap() && size.X > 0 && ln.Bounds.Size().X > size.X {
			// fmt.Println("size exceeded:", ln.Bounds.Size().X, size.X)
			ln.Bounds.Max.X -= ln.Bounds.Size().X - size.X
		}
		lns.Bounds.ExpandByBox(ln.Bounds.Translate(ln.Offset))
		lns.Lines = append(lns.Lines, ln)
	}
	if lns.Bounds.Size().Y < lht {
		lns.Bounds.Max.Y = lns.Bounds.Min.Y + lht
	}
	// fmt.Println(lns.Bounds)
	lns.AlignX(tsty)
	return lns
}

// strut returns the ascent and (negative) descent of the primary font of
// the given default style of a text, the font of its family for Latin
// text, which every line of the text has in its bounds, as the strut of
// CSS (see [Shaper.LinesBounds]), or zeros if it has no font. The mutex
// should already be locked.
func (sh *Shaper) strut(defSty *rich.Style, tsty *text.Style) (asc, desc fixed.Int26_6) {
	sh.fontMap.SetQuery(StyleToQuery(defSty, tsty))
	face := sh.fontMap.ResolveFace('x')
	if face == nil {
		return 0, 0
	}
	ext, ok := face.FontHExtents()
	if !ok || face.Upem() == 0 {
		return 0, 0
	}
	// as the shaper scales them for the line bounds of its outputs
	scale := float32(math32.ToFixed(tsty.FontHeight(defSty)).Ceil()<<6) / float32(face.Upem())
	return fixed.Int26_6(math32.Round(ext.Ascender * scale)), fixed.Int26_6(math32.Round(ext.Descender * scale))
}

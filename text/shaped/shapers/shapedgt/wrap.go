// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedgt

import (
	"cmp"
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
	ind := newLineIndents(tsty, maxSize)
	if fitsOneLine(outs, txt, cfg, maxSize-ind.first) {
		return singleLine(outs, !cfg.DisableTrailingWhitespaceTrim), 0
	}
	return sh.wrapParagraph(cfg, maxSize, ind, txt, outs, nil)
}

// maxLineWidth returns the maximum width of a line for the given maximum size.
func maxLineWidth(maxSize int) fixed.Int26_6 {
	return fixed.I(min(maxSize, math.MaxInt32>>6))
}

// fitsOneLine returns whether the outputs fit on one line, with [singleLine]
// for them, or false when the line wrapper is needed. The wrapper
// returns a single run that fits as it is, when the text has no mandatory line
// break before its end. For more than one run, the wrapper is needed when the
// text has a line break character, may break at every opportunity, is vertical
// or has runs in more than one direction, or does not fit.
func fitsOneLine(outs []shaping.Output, txt []rune, cfg shaping.WrapConfig, maxSize int) bool {
	if len(outs) == 0 {
		return false
	}
	maxWidth := maxLineWidth(maxSize)

	// A single run is checked as the wrapper checks it, in any direction.
	if len(outs) == 1 {
		return outs[0].Advance <= maxWidth && !hasMandatoryBreak(txt)
	}

	// More runs must all be in the horizontal direction of the paragraph.
	dir := cfg.Direction
	if cfg.BreakPolicy == shaping.Always || dir.IsVertical() || dir.Progression() != di.FromTopLeft {
		return false
	}
	var adv fixed.Int26_6
	for i := range outs {
		if outs[i].Direction != dir {
			return false
		}
		adv += outs[i].Advance
	}
	if adv > maxWidth {
		return false
	}

	// Any line break character (line break classes BK, CR, LF and NL) needs the wrapper.
	return !slices.ContainsFunc(txt, isLineBreak)
}

// singleLine returns the outputs, for which [fitsOneLine] is true, as one
// line, as the line wrapper returns them, with the trailing whitespace of
// more than one run trimmed if trim.
func singleLine(outs []shaping.Output, trim bool) []shaping.Line {
	if len(outs) == 1 {
		return []shaping.Line{outs}
	}

	// The wrapper sets the visual order of the runs (logical here)
	// and trims the trailing whitespace.
	for i := range outs {
		outs[i].VisualIndex = int32(i)
	}
	if !trim {
		return []shaping.Line{outs}
	}
	last := &outs[len(outs)-1]
	if n := len(last.Glyphs); n > 0 {
		if g := last.Glyphs[n-1]; g.Width == 0 && (g.XAdvance != 0 || g.Advance != 0) {
			last.Glyphs = slices.Clone(last.Glyphs) // (the cached text shares them)
			g := &last.Glyphs[n-1]
			g.XAdvance = 0
			g.Advance = 0
		}
		last.RecomputeAdvance()
	}
	return []shaping.Line{outs}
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
// Each line is shorter by its indent.
func (sh *Shaper) wrapParagraph(cfg shaping.WrapConfig, maxSize int, ind lineIndents, txt []rune, outs []shaping.Output, seg *segmenter.Segmenter) ([]shaping.Line, int) {
	if seg != nil {
		sh.wrapper.PrepareSegmented(cfg, seg, shaping.NewSliceIterator(outs))
	} else {
		sh.wrapper.Prepare(cfg, txt, shaping.NewSliceIterator(outs))
	}
	var lines []shaping.Line
	first := true
	for {
		line, done := sh.wrapper.WrapNextLine(maxSize - ind.line(first))
		if line.Line != nil {
			lines = append(lines, line.Line)
		}
		if done {
			return lines, line.Truncated
		}
		first = !ind.single && line.NextLine > 0 && line.NextLine <= len(txt) && isLineBreak(txt[line.NextLine-1])
	}
}

// lineIndents are the indents of the lines of a text in dots: that of the
// first line of each paragraph, which a line break character ends (see
// [text.Style.Indent]), and that of its other lines ([text.Style.Hanging]).
type lineIndents struct {
	first, rest int

	// single is whether line break characters do not end a paragraph
	// (see [text.Style.SingleParagraph]).
	single bool
}

// newLineIndents returns the indents for the given style and maximum line
// size. One that leaves no room for the text is half of that size (but not
// one that leaves a little, as the box of a short text is as wide as both).
// Negative indents, and those of vertical text, are not supported: they are 0.
func newLineIndents(tsty *text.Style, maxSize int) lineIndents {
	if (tsty.Indent.Dots <= 0 && tsty.Hanging.Dots <= 0) || tsty.Direction.IsVertical() {
		return lineIndents{}
	}
	indent := func(dots float32) int {
		ind := max(int(dots), 0)
		if ind >= maxSize {
			ind = max(maxSize, 0) / 2
		}
		return ind
	}
	return lineIndents{first: indent(tsty.Indent.Dots), rest: indent(tsty.Hanging.Dots), single: tsty.SingleParagraph}
}

// line returns the indent of a line, which can be the first one of a paragraph.
func (li lineIndents) line(first bool) int {
	if first {
		return li.first
	}
	return li.rest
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

	_, maxSize := wrapConfig(defSty, tsty, size)
	indents := newLineIndents(tsty, maxSize)
	var lineInds []float32 // the indents of the lines, if there are any

	strutAsc, strutDesc := sh.strut(defSty, tsty)

	// The runs, spans and runes of all of the lines are each allocated at
	// once, as there are usually as many as there are outputs.
	nout, nrunes := 0, 0
	for _, lno := range lines {
		nout += len(lno)
	}
	for _, s := range tx {
		nrunes += len(s)
	}
	lns.Lines = make([]shaped.Line, 0, len(lines))
	runs := make([]Run, nout)
	lineRuns := make([]shaped.Run, 0, nout)
	spans := make(rich.Text, 0, nout)
	runes := make([]rune, 0, nrunes+4*max(nout-len(tx), 0)) // (with the styles of the spans that are split)
	runi := 0
	sty := &rich.Style{}

	cspi := 0
	cspSt, cspEd := tx.Range(cspi)
	var off math32.Vector2
	for li, lno := range lines {
		// fmt.Println("line:", li, off)
		ln := shaped.Line{}
		spanSt, runSt := len(spans), len(lineRuns)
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
			run := &runs[runi]
			*run = Run{Output: *out}
			runi++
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
			*sty = rich.Style{}
			sty.Defaults()
			cr := sty.FromRunes(tx[cspi])
			if lns.FontSize == 0 {
				lns.FontSize = sty.Size * fsz
			}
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
			nst := len(runes)
			runes = append(runes, tx[cspi][:len(tx[cspi])-crsz]...) // the style
			runes = append(runes, nr...)
			spans = append(spans, runes[nst:len(runes):len(runes)])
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
			lineRuns = append(lineRuns, run)
		}
		if n := len(lineRuns); n > runSt {
			ln.Runs = lineRuns[runSt:n:n]
		}
		if li == 0 { // set offset for first line based on max ascent
			if !dir.IsVertical() { // todo: vertical!
				off.Y = math32.FromFixed(maxAsc)
			}
		}
		if n := len(spans); n > spanSt {
			ln.Source = spans[spanSt:n:n]
		}
		visualOrder(&ln)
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
		var ind float32
		if indents != (lineIndents{}) {
			st := ln.SourceRange.Start
			ind = float32(indents.line(li == 0 || (!indents.single && st > 0 && isLineBreak(tx.At(st-1)))))
			lineInds = append(lineInds, ind)
		}
		if tsty.WhiteSpace.HasWordWrap() && size.X > 0 && ln.Bounds.Size().X > size.X-ind {
			// fmt.Println("size exceeded:", ln.Bounds.Size().X, size.X)
			ln.Bounds.Max.X -= ln.Bounds.Size().X - (size.X - ind)
		}
		// The bounds of the text have the indent, which is on the right for
		// right to left text; those of the line are relative to its offset.
		lns.Bounds.ExpandByBox(ln.Bounds.Translate(ourOff.Add(math32.Vec2(ind, 0))))
		if tsty.Direction != rich.RTL {
			ln.Offset.X += ind
		}
		lns.Lines = append(lns.Lines, ln)
	}
	if lns.Bounds.Size().Y < lht {
		lns.Bounds.Max.Y = lns.Bounds.Min.Y + lht
	}
	// fmt.Println(lns.Bounds)
	if lineInds == nil {
		lns.AlignX(tsty)
		return lns
	}
	// Lines are aligned in the space that their indents leave.
	if fact, _ := tsty.AlignFactors(); fact > 0 {
		for i, ind := range lineInds {
			ln := &lns.Lines[i]
			ln.Offset.X += fact * max(lns.Bounds.Size().X-ind-ln.Bounds.Size().X, 0)
		}
	}
	return lns
}

// visualOrder puts the runs of the line (and their spans of its source) in
// the order in which they are displayed, from left to right, which the line
// wrapper has found, for a line with text that is right to left, such as
// Latin words in an Arabic sentence.
func visualOrder(ln *shaped.Line) {
	if len(ln.Runs) < 2 || len(ln.Source) != len(ln.Runs) {
		return
	}
	index := func(i int) int32 { return ln.Runs[i].(*Run).VisualIndex }
	order := make([]int, len(ln.Runs))
	sorted := true
	for i := range order {
		order[i] = i
		sorted = sorted && (i == 0 || index(i-1) <= index(i))
	}
	if sorted {
		return
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(index(a), index(b)) })
	runs, spans := slices.Clone(ln.Runs), slices.Clone(ln.Source)
	for i, o := range order {
		ln.Runs[i], ln.Source[i] = runs[o], spans[o]
	}
}

// strut returns the ascent and (negative) descent of the primary font of
// the given default style of a text, the font of its family for Latin
// text, which every line of the text has in its bounds, as the strut of
// CSS (see [Shaper.LinesBounds]), or zeros if it has no font. The mutex
// should already be locked.
func (sh *Shaper) strut(defSty *rich.Style, tsty *text.Style) (asc, desc fixed.Int26_6) {
	sh.fontMap.SetQuery(sh.query(defSty, tsty))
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

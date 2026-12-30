// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedgt

import (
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

// maxShapeCache is the number of texts that the shape cache holds at most.
const maxShapeCache = 8192

// shapeCache caches the shaped outputs of texts. The layout of a text wraps
// it several times (sizing up and then down, in more than one iteration), at
// different sizes, and pages repeat texts (such as the cells of a table), but
// the shaping of a text does not depend on the size it is wrapped to. Shaping
// is the main cost of wrapping, so the cache saves most of it.
//
// When the cache is full, the least recently used text is dropped, so the
// texts that are in use, such as those of the rest of a window while an
// editor scrolls through a long text, are kept.
type shapeCache struct {

	// entries are the cached texts by hash, with hash collisions chained.
	entries map[uint32]*shapeEntry

	// n is the number of entries.
	n int

	// newest and oldest are the most and least recently used entries,
	// the ends of the list of entries in the order of their use.
	newest, oldest *shapeEntry

	// settings are the [rich.Settings] that the entries were shaped with.
	settings rich.SettingsData
}

// shapeEntry is the shaped outputs of one text in a [shapeCache].
type shapeEntry struct {

	// tx is a copy of the source text.
	tx rich.Text

	// fontSize, direction and customFont are the [text.Style] values that
	// shaping depends on.
	fontSize   float32
	direction  rich.Directions
	customFont rich.FontName

	// outs are the shaped outputs, which callers get copies of.
	outs []shaping.Output

	// maths are the shaped math spans of the text by span index (see
	// [Shaper.shapeMaths]), which are not changed once made.
	maths map[int]*shaped.Math

	// wraps are the most recent wrappings of the outputs.
	wraps []wrapEntry

	// hash is the hash of the text and style.
	hash uint32

	// seg has the line and grapheme break opportunities of the text,
	// which the line wrapper uses for every wrapping of the text that
	// is not cached; it is made by the first one (see [shapeEntry.segmenter]).
	seg *segmenter.Segmenter

	// next is the next entry with the same hash.
	next *shapeEntry

	// newer and older are the next entries in the order of their use.
	newer, older *shapeEntry
}

// maxWraps is the number of wrappings of a text that a [shapeEntry] holds.
const maxWraps = 4

// wrapEntry is the lines of a text wrapped with a configuration and size.
type wrapEntry struct {
	maxSize       int
	direction     di.Direction
	truncateAfter int
	policy        shaping.LineBreakPolicy
	noTrim        bool
	truncator     bool // whether the lines end with an ellipsis when cut
	indents       lineIndents
	lines         []shaping.Line
	truncated     int

	// oneLine is whether the outputs fit on one line (see [fitsOneLine]), of
	// the given total advance, with which they are the same for all sizes
	// that they fit in: a text is sized and laid out in many of them.
	oneLine bool
	advance fixed.Int26_6

	// bounds are the most recent lines with bounds of the wrapped lines.
	bounds []boundsEntry
}

// maxBounds is the number of lines with bounds that a [wrapEntry] holds.
const maxBounds = 2

// boundsKey has the values other than those of the [shapeEntry] and the
// [wrapEntry] that [Shaper.LinesBounds] depends on, except for the colors,
// which are set on each copy.
type boundsKey struct {
	width      float32 // the exact width, of which the wrap size is the integer part
	defSize    float32 // the size of the default style
	lineHeight float32
	whiteSpace text.WhiteSpaces
	align      text.Aligns
	indents    lineIndents
}

// boundsEntry is the lines with bounds of wrapped lines for a [boundsKey].
type boundsEntry struct {
	key   boundsKey
	lines *shaped.Lines
}

// ResetCache empties the cache of shaped and wrapped texts, as when the
// fonts that they are measured with change.
// This should already have the mutex lock.
func (sh *Shaper) ResetCache() {
	sh.shapes.reset()
}

// ForgetTexts removes the cached texts for which forget returns true, given
// the text and the custom font of its style, as when the fonts of some of
// their runes have changed, and returns how many it removed.
// This should already have the mutex lock, and is used by shapedjs.
func (sh *Shaper) ForgetTexts(forget func(tx rich.Text, customFont rich.FontName) bool) int {
	return sh.shapes.forget(forget)
}

// forget removes the entries for which forget returns true (see [Shaper.ForgetTexts]).
func (sc *shapeCache) forget(forget func(tx rich.Text, customFont rich.FontName) bool) int {
	removed := 0
	for h, se := range sc.entries {
		// The chain of the hash keeps the other entries, in order.
		var kept, last *shapeEntry
		for ; se != nil; se = se.next {
			if forget(se.tx, se.customFont) {
				sc.unlink(se)
				removed++
				continue
			}
			if last == nil {
				kept = se
			} else {
				last.next = se
			}
			last = se
		}
		if last != nil {
			last.next = nil
		}

		// A hash without entries is deleted.
		if kept == nil {
			delete(sc.entries, h)
		} else {
			sc.entries[h] = kept
		}
	}
	sc.n -= removed
	return removed
}

// reset empties the cache.
func (sc *shapeCache) reset() {
	sc.entries = nil
	sc.n = 0
	sc.newest, sc.oldest = nil, nil
}

// hashText returns the hash of the text and the style values that shaping
// depends on (FNV-1a).
func hashText(tx rich.Text, tsty *text.Style) uint32 {
	h := uint32(2166136261)
	for _, s := range tx {
		h = (h ^ uint32(len(s))) * 16777619
		for _, r := range s {
			h = (h ^ uint32(r)) * 16777619
		}
	}
	h = (h ^ math.Float32bits(tsty.FontSize.Dots)) * 16777619
	return (h ^ uint32(tsty.Direction)) * 16777619
}

// matches returns whether the entry is for the given text and style.
func (se *shapeEntry) matches(tx rich.Text, tsty *text.Style) bool {
	if se.fontSize != tsty.FontSize.Dots || se.direction != tsty.Direction || se.customFont != tsty.CustomFont || len(se.tx) != len(tx) {
		return false
	}
	for i, s := range tx {
		if !slices.Equal(se.tx[i], s) {
			return false
		}
	}
	return true
}

// get returns the cache entry for the given text and style, with its hash,
// or nil if it is not cached.
func (sc *shapeCache) get(tx rich.Text, tsty *text.Style) (*shapeEntry, uint32) {
	// Entries shaped with other global settings no longer apply.
	if sc.settings != rich.Settings {
		sc.reset()
		sc.settings = rich.Settings
	}

	// The entry for the text, if any, is in the chain of its hash.
	h := hashText(tx, tsty)
	for se := sc.entries[h]; se != nil; se = se.next {
		if se.matches(tx, tsty) {
			if se != sc.newest {
				sc.unlink(se)
				sc.pushNewest(se)
			}
			return se, h
		}
	}
	return nil, h
}

// add adds an entry with a copy of the outputs of the given text and style,
// with the hash that get returned.
func (sc *shapeCache) add(tx rich.Text, tsty *text.Style, h uint32, outs []shaping.Output) *shapeEntry {
	// A full cache drops its least recently used entry.
	if sc.entries == nil {
		sc.entries = make(map[uint32]*shapeEntry)
	}
	if sc.n >= maxShapeCache {
		sc.remove(sc.oldest)
	}

	// The entry has its own copies of the text and the outputs.
	se := &shapeEntry{tx: make(rich.Text, len(tx)), fontSize: tsty.FontSize.Dots, direction: tsty.Direction, customFont: tsty.CustomFont, hash: h}
	for i, s := range tx {
		se.tx[i] = slices.Clone(s)
	}
	se.outs = copyOutputs(outs)
	se.next = sc.entries[h]
	sc.entries[h] = se
	sc.pushNewest(se)
	sc.n++
	return se
}

// remove removes the entry from the cache.
func (sc *shapeCache) remove(se *shapeEntry) {
	// The entry is taken out of the chain of its hash.
	var prev *shapeEntry
	for e := sc.entries[se.hash]; e != se; e = e.next {
		prev = e
	}
	switch {
	case prev != nil:
		prev.next = se.next
	case se.next != nil:
		sc.entries[se.hash] = se.next
	default:
		delete(sc.entries, se.hash)
	}
	sc.unlink(se)
	sc.n--
}

// pushNewest adds the entry to the list of entries in the order of their
// use as the most recently used one.
func (sc *shapeCache) pushNewest(se *shapeEntry) {
	se.older = sc.newest
	se.newer = nil
	if sc.newest != nil {
		sc.newest.newer = se
	} else {
		sc.oldest = se
	}
	sc.newest = se
}

// unlink removes the entry from the list of entries in the order of their use.
func (sc *shapeCache) unlink(se *shapeEntry) {
	if se.newer != nil {
		se.newer.older = se.older
	} else {
		sc.newest = se.older
	}
	if se.older != nil {
		se.older.newer = se.newer
	} else {
		sc.oldest = se.newer
	}
	se.newer, se.older = nil, nil
}

// copyOutputs returns a copy of the outputs with their own glyphs, as line
// wrapping changes the glyphs at the ends of lines. The glyphs of all of
// them are allocated at once.
func copyOutputs(outs []shaping.Output) []shaping.Output {
	n := 0
	for i := range outs {
		n += len(outs[i].Glyphs)
	}
	glyphs := make([]shaping.Glyph, 0, n)
	cp := slices.Clone(outs)
	for i := range cp {
		if len(cp[i].Glyphs) == 0 {
			continue
		}
		st := len(glyphs)
		glyphs = append(glyphs, cp[i].Glyphs...)
		cp[i].Glyphs = glyphs[st:len(glyphs):len(glyphs)]
	}
	return cp
}

// cacheable returns whether the shaped outputs of the text can be cached,
// which they cannot when the text is empty.
func cacheable(tx rich.Text) bool {
	return tx.Len() > 0
}

// WrapLinesCached returns the lines of the text wrapped to the given size,
// as [Shaper.WrapLinesOutput] wraps the outputs of [Shaper.ShapeTextOutput],
// using a cache of the shaped outputs and wrapped lines of recent texts.
// The adjust function, if non-nil, adjusts the outputs of newly shaped texts
// and of newly wrapped lines, as shapedjs does with the measurements of the
// browser. As it adjusts the outputs of wrapped lines anew, the outputs of
// texts that fit on one line keep their adjustments, without trimming their
// trailing whitespace. The lines are the caller's to change.
// This should already have the mutex lock, and is used by shapedjs but is
// not an end-user call.
func (sh *Shaper) WrapLinesCached(tx rich.Text, defSty *rich.Style, tsty *text.Style, size math32.Vector2, adjust func(outs []shaping.Output)) ([]shaping.Line, int) {
	lines, truncated, we := sh.wrapCached(tx, defSty, tsty, size, adjust)
	if we != nil {
		lines = copyLines(lines)
	}
	return lines, truncated
}

// wrapCached is [Shaper.WrapLinesCached], also returning the cache entry of
// the wrapping, which is nil when it is not cached. Otherwise the lines share
// their glyphs with the entry, and are not the caller's to change, except for
// [FixOutputZeros], which does not change glyphs that it has fixed.
func (sh *Shaper) wrapCached(tx rich.Text, defSty *rich.Style, tsty *text.Style, size math32.Vector2, adjust func(outs []shaping.Output)) ([]shaping.Line, int, *wrapEntry) {
	cfg, maxSize := wrapConfig(defSty, tsty, size)
	ind := newLineIndents(tsty, maxSize)
	if truncates(tsty) {
		cfg.Truncator = sh.truncator(defSty, tsty) // (before the text is shaped)
	}

	// Texts that cannot be cached are shaped and wrapped every time.
	if !cacheable(tx) {
		txt := tx.Join()
		outs := sh.ShapeTextOutput(tx, tsty, txt)
		if adjust != nil {
			adjust(outs)
		}
		lines, truncated := sh.wrapOutputs(outs, txt, cfg, maxSize, ind, adjust, nil)
		return lines, truncated, nil
	}

	// The text is shaped unless it is cached, with its math spans, which its
	// lines use, and its runes are only needed to wrap it.
	var txt []rune
	se, h := sh.shapes.get(tx, tsty)
	if se == nil {
		txt = tx.Join()
		outs := sh.ShapeTextOutput(tx, tsty, txt)
		if adjust != nil {
			adjust(outs)
		}
		se = sh.shapes.add(tx, tsty, h, outs)
		se.maths = sh.maths
	}
	sh.maths = se.maths

	// The text is wrapped unless it is cached wrapped to this size.
	if we := se.wrapEntry(cfg, maxSize, ind); we != nil {
		return we.lines, we.truncated, we
	}
	if txt == nil {
		txt = tx.Join()
	}
	if fitsOneLine(se.outs, txt, cfg, maxSize-ind.first) {
		// A text that fits on one line shares the glyphs of the entry, which
		// is most texts. (Adjusted ones are not fixed by FixOutputZeros yet.)
		var lines []shaping.Line
		if adjust == nil {
			lines = singleLine(slices.Clone(se.outs), !cfg.DisableTrailingWhitespaceTrim)
		} else {
			lines = singleLine(copyOutputs(se.outs), false)
		}
		return lines, 0, se.addOneLine(cfg, maxSize, ind, lines)
	}
	lines, truncated := sh.wrapOutputs(copyOutputs(se.outs), txt, cfg, maxSize, ind, adjust, se)
	return lines, truncated, se.addWrap(cfg, maxSize, ind, lines, truncated)
}

// WrapLinesBoundsCached returns the lines with bounds of the text wrapped to
// the given size, as [Shaper.LinesBounds] makes them from the lines of
// [Shaper.WrapLinesCached], using the cache of recent texts, which also
// keeps the lines with bounds of their recent wrappings. The adjust function
// is as for [Shaper.WrapLinesCached]. The lines are the caller's to change.
// This should already have the mutex lock, and is used by shapedjs but is
// not an end-user call.
func (sh *Shaper) WrapLinesBoundsCached(tx rich.Text, defSty *rich.Style, tsty *text.Style, size math32.Vector2, adjust func(outs []shaping.Output)) *shaped.Lines {
	// Lines of wrappings that are not cached are made every time.
	lines, truncated, we := sh.wrapCached(tx, defSty, tsty, size, adjust)
	if we == nil {
		return sh.LinesBounds(lines, truncated, tx, defSty, tsty, size)
	}

	// Cached lines with bounds are copied. Those of a text on one line are the
	// same for all widths (anyWidth) that its bounds fit in, being limited to
	// smaller ones, which the bounds can exceed even if the advance does not.
	key := boundsKey{width: size.X, defSize: defSty.Size, lineHeight: tsty.LineHeight, whiteSpace: tsty.WhiteSpace, align: tsty.Align, indents: we.indents}
	anyKey := key
	anyKey.width = anyWidth
	for i := range we.bounds {
		be := &we.bounds[i]
		if be.key == key || (be.key == anyKey && be.lines.Lines[0].Bounds.Size().X+float32(we.indents.first) < size.X) {
			return copyBounds(be.lines, tx, tsty)
		}
	}

	// New bounds are kept as a copy, replacing the oldest ones when there are maxBounds.
	lns := sh.LinesBounds(lines, truncated, tx, defSty, tsty, size)
	if we.oneLine && !we.direction.IsVertical() && len(lns.Lines) == 1 && lns.Lines[0].Bounds.Size().X+float32(we.indents.first) < size.X {
		key = anyKey
	}
	be := boundsEntry{key: key, lines: copyBounds(lns, nil, tsty)}
	if len(we.bounds) < maxBounds {
		we.bounds = append(we.bounds, be)
	} else {
		copy(we.bounds, we.bounds[1:])
		we.bounds[maxBounds-1] = be
	}
	return lns
}

// anyWidth is the width of a [boundsKey] for bounds that do not depend on it.
const anyWidth = -1

// lineBounds is a copy of lines with bounds that are one line with one run,
// as most texts are, in one allocation (see [copyBounds]).
type lineBounds struct {
	lines shaped.Lines
	line  [1]shaped.Line
	spans [1][]rune
	runs  [1]shaped.Run
	run   Run
}

// copyBounds returns a copy of the lines with bounds, with their own runs,
// for the given source text and the colors of the given style.
// The lines share the runes of their spans, which are never changed in place
// (only replaced), and the glyphs, which [Run.SetGlyphXAdvance] copies before changing them, the
// only change made to the glyphs of shaped lines.
func copyBounds(lns *shaped.Lines, tx rich.Text, tsty *text.Style) *shaped.Lines {
	var cp *shaped.Lines
	if len(lns.Lines) == 1 && len(lns.Lines[0].Runs) == 1 {
		// One run is copied in one allocation.
		lb := &lineBounds{lines: *lns, run: *lns.Lines[0].Runs[0].(*Run)}
		lb.line[0] = lns.Lines[0]
		lb.runs[0] = &lb.run
		lb.line[0].Runs = lb.runs[:]
		if len(lb.line[0].Source) == 1 {
			lb.spans[0] = lb.line[0].Source[0]
			lb.line[0].Source = lb.spans[:]
		} else {
			lb.line[0].Source = slices.Clone(lb.line[0].Source)
		}
		cp = &lb.lines
		cp.Lines = lb.line[:]
	} else {
		// The runs of all of the lines are allocated at once.
		cp = &shaped.Lines{}
		*cp = *lns
		cp.Lines = slices.Clone(lns.Lines)
		n := 0
		for li := range cp.Lines {
			n += len(cp.Lines[li].Runs)
		}
		runs, lineRuns := make([]Run, n), make([]shaped.Run, n)
		i := 0
		for li := range cp.Lines {
			ln := &cp.Lines[li]
			st := i
			for _, r := range ln.Runs {
				runs[i] = *r.(*Run)
				lineRuns[i] = &runs[i]
				i++
			}
			ln.Runs = lineRuns[st:i:i]
			ln.Source = slices.Clone(ln.Source)
		}
	}
	cp.Source = tx
	cp.Color, cp.SelectionColor, cp.HighlightColor = tsty.Color, tsty.SelectColor, tsty.HighlightColor
	return cp
}

// wrapOutputs wraps the outputs into lines, adjusting the outputs of the
// lines with adjust if non-nil (see [Shaper.WrapLinesCached]). The cache
// entry of the text, if non-nil, keeps its break opportunities. The lines
// are only valid until the next call.
func (sh *Shaper) wrapOutputs(outs []shaping.Output, txt []rune, cfg shaping.WrapConfig, maxSize int, ind lineIndents, adjust func(outs []shaping.Output), se *shapeEntry) ([]shaping.Line, int) {
	// Text that fits on one line does not need the line wrapper.
	if fitsOneLine(outs, txt, cfg, maxSize-ind.first) {
		return singleLine(outs, adjust == nil && !cfg.DisableTrailingWhitespaceTrim), 0
	}

	// Wrapping can cut outputs, which are adjusted again.
	var seg *segmenter.Segmenter
	if se != nil {
		seg = se.segmenter(txt)
	}
	lines, truncated := sh.wrapParagraph(cfg, maxSize, ind, txt, outs, seg)
	if adjust != nil {
		for _, ln := range lines {
			// the truncator (…) that ends a line that is cut is not of the
			// text, whose runes adjust measures (its glyphs indexed it out
			// of range, panicking on the web)
			if n := len(ln); truncated > 0 && n > 0 && isTruncator(ln[n-1], cfg.Truncator) {
				ln = ln[:n-1]
			}
			adjust(ln)
		}
	}
	return lines, truncated
}

// isTruncator returns whether the given output is the given truncator,
// which the line wrapper adds to the end of a line that is cut.
func isTruncator(o, truncator shaping.Output) bool {
	return len(o.Glyphs) > 0 && len(truncator.Glyphs) > 0 && &o.Glyphs[0] == &truncator.Glyphs[0]
}

// segmenter returns the segmenter of the entry, initialized with its text
// (the given runes) the first time.
func (se *shapeEntry) segmenter(txt []rune) *segmenter.Segmenter {
	if se.seg == nil {
		se.seg = &segmenter.Segmenter{}
		se.seg.Init(txt)
	}
	return se.seg
}

// wrapEntry returns the cached wrapping of the entry with the given
// configuration and size, or nil if it is not cached.
func (se *shapeEntry) wrapEntry(cfg shaping.WrapConfig, maxSize int, ind lineIndents) *wrapEntry {
	for i := range se.wraps {
		if we := &se.wraps[i]; we.matches(cfg, maxSize, ind) {
			return we
		}
	}
	return nil
}

// addWrap adds a copy of the lines (sharing their glyphs) of the entry wrapped with the given
// configuration and size, replacing the oldest one when it has maxWraps,
// and returns it, or nil when wrappings with the configuration are not cached.
func (se *shapeEntry) addWrap(cfg shaping.WrapConfig, maxSize int, ind lineIndents, lines []shaping.Line, truncated int) *wrapEntry {
	we := wrapEntry{maxSize: maxSize, direction: cfg.Direction, truncateAfter: cfg.TruncateAfterLines, policy: cfg.BreakPolicy, noTrim: cfg.DisableTrailingWhitespaceTrim, truncator: len(cfg.Truncator.Glyphs) > 0, indents: ind, lines: shareLines(lines), truncated: truncated}
	return se.addWrapEntry(we, cfg, maxSize, ind)
}

// addOneLine is [shapeEntry.addWrap] for the outputs of the entry as one line
// from [singleLine], which are not shared with the line wrapper.
func (se *shapeEntry) addOneLine(cfg shaping.WrapConfig, maxSize int, ind lineIndents, lines []shaping.Line) *wrapEntry {
	we := wrapEntry{maxSize: maxSize, direction: cfg.Direction, truncateAfter: cfg.TruncateAfterLines, policy: cfg.BreakPolicy, noTrim: cfg.DisableTrailingWhitespaceTrim, truncator: len(cfg.Truncator.Glyphs) > 0, indents: ind, lines: lines, oneLine: true}
	for i := range se.outs {
		we.advance += se.outs[i].Advance
	}
	return se.addWrapEntry(we, cfg, maxSize, ind)
}

// addWrapEntry adds the given wrapping, as for [shapeEntry.addWrap].
func (se *shapeEntry) addWrapEntry(we wrapEntry, cfg shaping.WrapConfig, maxSize int, ind lineIndents) *wrapEntry {
	if !we.matches(cfg, maxSize, ind) {
		return nil
	}
	if len(se.wraps) < maxWraps {
		se.wraps = append(se.wraps, we)
		return &se.wraps[len(se.wraps)-1]
	}
	copy(se.wraps, se.wraps[1:])
	se.wraps[maxWraps-1] = we
	return &se.wraps[maxWraps-1]
}

// matches returns whether the wrapped lines are for the given configuration and size.
func (we *wrapEntry) matches(cfg shaping.WrapConfig, maxSize int, ind lineIndents) bool {
	if we.indents != ind {
		return false
	}
	if we.oneLine {
		// as checked by fitsOneLine for another size: the number of lines and
		// the truncator do not matter, and the policy only for more than one run
		return !cfg.TextContinues && we.direction == cfg.Direction && we.noTrim == cfg.DisableTrailingWhitespaceTrim &&
			(we.policy == cfg.BreakPolicy || (we.policy != shaping.Always && cfg.BreakPolicy != shaping.Always)) &&
			we.advance <= maxLineWidth(maxSize-ind.first)
	}
	return we.maxSize == maxSize && we.direction == cfg.Direction && we.truncateAfter == cfg.TruncateAfterLines && we.policy == cfg.BreakPolicy && we.noTrim == cfg.DisableTrailingWhitespaceTrim && !cfg.TextContinues && we.truncator == (len(cfg.Truncator.Glyphs) > 0)
}

// shareLines returns a copy of the lines with their own outputs, which share
// their glyphs, as the outputs of the line wrapper are only valid until the
// next wrapping, but their glyphs are not used again.
func shareLines(lines []shaping.Line) []shaping.Line {
	n := 0
	for _, ln := range lines {
		n += len(ln)
	}
	outs := make([]shaping.Output, 0, n)
	cp := make([]shaping.Line, len(lines))
	for i, ln := range lines {
		st := len(outs)
		outs = append(outs, ln...)
		cp[i] = outs[st:len(outs):len(outs)]
	}
	return cp
}

// copyLines returns a copy of the lines with their own outputs and glyphs.
func copyLines(lines []shaping.Line) []shaping.Line {
	cp := make([]shaping.Line, len(lines))
	for i, ln := range lines {
		cp[i] = copyOutputs(ln)
	}
	return cp
}

// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package shapedgt shapes text with the HarfBuzz shaper of go-text, and wraps
// it into lines.
package shapedgt

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/text/fonts"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"github.com/cogentcore/typesetting/di"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/fontscan"
	"github.com/cogentcore/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// Shaper is the text shaper and wrapper, from go-text/shaping.
type Shaper struct {
	shaper   shaping.HarfbuzzShaper
	wrapper  shaping.LineWrapper
	fontMap  fontMap
	splitter shaping.Segmenter
	maths    map[int]*shaped.Math

	// outBuff is the output buffer to avoid excessive memory consumption.
	outBuff []shaping.Output

	// shapes caches the shaped outputs of recent texts for wrapping.
	shapes shapeCache

	// webFonts is the number of the web fonts of [fonts.WebFonts]
	// that have been added to the font map.
	webFonts int

	// SimpleSpans is whether spans of simple text (Latin, Greek and Cyrillic
	// scripts, common punctuation and symbols) are shaped without the go-text
	// shaper, as a glyph for each rune with its nominal glyph,
	// for a shaper whose outputs are measured again after shaping, as those
	// of shapedjs are measured by the browser.
	SimpleSpans bool

	// families are the lists of font families of [Shaper.query],
	// for the familySettings.
	families       map[familyKey][]string
	familySettings rich.SettingsData

	sync.Mutex
}

// maxFamilies is the number of lists of font families that a [Shaper] keeps
// before it starts over.
const maxFamilies = 256

// familyKey is the key of a list of font families: the family of a style,
// and the names of the custom font for the custom one.
type familyKey struct {
	family rich.Family
	custom rich.FontName
}

type nilLogger struct{}

func (nl *nilLogger) Printf(format string, args ...any) {}

// NewShaper returns a new text shaper.
func NewShaper() shaped.Shaper {
	sh := &Shaper{}
	sh.fontMap.FontMap = fontscan.NewFontMap(&nilLogger{})
	// TODO(text): figure out cache dir situation (especially on mobile and web)
	str, err := os.UserCacheDir()
	errors.Log(err) // (the system fonts are not loaded then)
	// fmt.Println("cache dir:", str)
	// the error is expected on the js platform, which has no system fonts
	_ = sh.fontMap.UseSystemFonts(str)
	errors.Log(fonts.UseEmbeddedInMap(sh.fontMap.FontMap))
	sh.shaper.SetFontCacheSize(32)
	return sh
}

// NewShaperWithFonts returns a new text shaper using
// given filesystem with fonts.
func NewShaperWithFonts(fss []fs.FS) shaped.Shaper {
	sh := &Shaper{}
	sh.fontMap.FontMap = fontscan.NewFontMap(&nilLogger{})
	errors.Log(fonts.UseInMap(sh.fontMap.FontMap, fss))
	sh.shaper.SetFontCacheSize(32)
	return sh
}

// FontMap returns the font map used for this shaper.
func (sh *Shaper) FontMap() *fontscan.FontMap {
	// The caller may set the query or script of the map, or add fonts,
	// which can change how texts are shaped.
	sh.Lock()
	defer sh.Unlock()
	sh.fontMap.forget()
	sh.shapes.reset()
	return sh.fontMap.FontMap
}

// Shape turns given input spans into [Runs] of rendered text,
// using given context needed for complete styling.
// The results are only valid until the next call to Shape or WrapParagraph:
// use slices.Clone if needed longer than that.
// This is called under a mutex lock, so it is safe for parallel use.
func (sh *Shaper) Shape(tx rich.Text, tsty *text.Style) []shaped.Run {
	sh.Lock()
	defer sh.Unlock()
	sh.addWebFonts()
	return sh.ShapeText(tx, tsty, tx.Join())
}

// ShapeText shapes the spans in the given text using given style and settings,
// returning [shaped.Run] results.
// This should already have the mutex lock, and is used by shapedjs but is
// not an end-user call.
func (sh *Shaper) ShapeText(tx rich.Text, tsty *text.Style, txt []rune) []shaped.Run {
	outs := sh.ShapeTextOutput(tx, tsty, txt)
	runs := make([]shaped.Run, len(outs))
	for i := range outs {
		run := &Run{Output: outs[i]}
		si, _, _ := tx.Index(run.Runes().Start)
		sty, _ := tx.Span(si)
		run.SetFromStyle(sty, tsty)
		if sty.IsMath() {
			mt := sh.maths[si]
			if mt != nil {
				run.Math = *mt
				run.MaxBounds = mt.BBox
				run.Output.Advance = math32.ToFixed(mt.BBox.Size().X)
			}
		}
		runs[i] = run
	}
	return runs
}

// ShapeTextOutput shapes the spans in the given text using given style and settings,
// returning raw go-text [shaping.Output].
// This should already have the mutex lock, and is used by shapedjs but is
// not an end-user call.
func (sh *Shaper) ShapeTextOutput(tx rich.Text, tsty *text.Style, txt []rune) []shaping.Output {
	if tx.Len() == 0 {
		return nil
	}
	sh.shapeMaths(tx, tsty)
	sty := rich.NewStyle()
	sh.outBuff = sh.outBuff[:0]
	for si, s := range tx {
		in := shaping.Input{}
		start, end := tx.Range(si)
		stx := sty.FromRunes(s) // sets sty, returns runes for span
		if len(stx) == 0 {
			continue
		}
		if sty.IsMath() {
			mt := sh.maths[si]
			o := shaping.Output{}
			o.Runes.Offset = start
			o.Runes.Count = end - start
			if mt != nil {
				o.Advance = math32.ToFixed(mt.BBox.Size().X)
			}
			sh.outBuff = append(sh.outBuff, o)
			continue // (the end special, next, has no text)
		}
		sh.fontMap.SetQuery(sh.query(sty, tsty))

		in.Text = txt
		in.RunStart = start
		in.RunEnd = end
		in.Direction = shaped.GoTextDirection(sty.Direction, tsty)
		fsz := tsty.FontHeight(sty)
		in.Size = math32.ToFixed(fsz)
		in.Script = rich.Settings.Script
		in.Language = rich.Settings.Language

		// Simple text that is measured again after shaping is not shaped.
		if sh.SimpleSpans {
			if o, ok := sh.simpleOutput(&in); ok {
				sh.outBuff = append(sh.outBuff, o)
				continue
			}
		}

		ins := sh.splitter.Split(in, &sh.fontMap) // this is essential
		for _, in := range ins {
			if in.Face == nil {
				fmt.Println("nil face in input", len(stx), string(stx))
				// fmt.Printf("nil face for in: %#v\n", in)
				continue
			}
			o := sh.shaper.Shape(in)
			FixOutputZeros(&o)
			sh.outBuff = append(sh.outBuff, o)
		}
	}
	return sh.outBuff
}

// shapeMaths runs TeX on all Math specials, saving results in maths
// map indexed by the span index.
func (sh *Shaper) shapeMaths(tx rich.Text, tsty *text.Style) {
	sh.maths = make(map[int]*shaped.Math)
	if shaped.ShapeMath == nil {
		return
	}
	for si := range tx {
		sty, stx := tx.Span(si)
		if sty.IsMath() {
			mt := sh.shapeMath(sty, tsty, stx)
			sh.maths[si] = mt // can be nil if error
		}
	}
}

// shapeMath runs tex math to get path for math special
func (sh *Shaper) shapeMath(sty *rich.Style, tsty *text.Style, stx []rune) *shaped.Math {
	if shaped.ShapeMath == nil {
		return nil
	}
	mstr := string(stx)
	if sty.Special == rich.MathDisplay {
		mstr = "$" + mstr + "$"
	}
	p := errors.Log1(shaped.ShapeMath(mstr, tsty.FontHeight(sty)))
	if p != nil {
		bb := p.FastBounds()
		bb.Max.X += 5 // extra space
		return &shaped.Math{Path: p, BBox: bb}
	}
	return nil
}

// todo: do the paragraph splitting!  write fun in rich.Text

// DirectionAdvance advances given position based on given direction.
func DirectionAdvance(dir di.Direction, pos fixed.Point26_6, adv fixed.Int26_6) fixed.Point26_6 {
	if dir.IsVertical() {
		pos.Y += -adv
	} else {
		pos.X += adv
	}
	return pos
}

// StyleToQuery translates the rich.Style to go-text fontscan.Query parameters.
func StyleToQuery(sty *rich.Style, tsty *text.Style) fontscan.Query {
	q := fontscan.Query{}
	fam := tsty.FontFamily(sty)
	q.Families = rich.FamiliesToList(fam)
	q.Aspect = StyleToAspect(sty)
	return q
}

// query returns [StyleToQuery] of the styles, with the list of the font
// families kept for each family, as it is needed for every span and wrapping.
func (sh *Shaper) query(sty *rich.Style, tsty *text.Style) fontscan.Query {
	// The names of the families are from the settings.
	if sh.families == nil || sh.familySettings != rich.Settings || len(sh.families) >= maxFamilies {
		sh.families = make(map[familyKey][]string)
		sh.familySettings = rich.Settings
	}

	// The custom font only matters for the custom family.
	key := familyKey{family: sty.Family}
	if sty.Family == rich.Custom {
		key.custom = tsty.CustomFont
	}
	fams, ok := sh.families[key]
	if !ok {
		fams = rich.FamiliesToList(tsty.FontFamily(sty))
		sh.families[key] = fams
	}
	return fontscan.Query{Families: fams, Aspect: StyleToAspect(sty)}
}

// StyleToAspect translates the rich.Style to go-text font.Aspect parameters.
func StyleToAspect(sty *rich.Style) font.Aspect {
	as := font.Aspect{}
	as.Style = font.Style(1 + sty.Slant)
	as.Weight = font.Weight(sty.Weight.ToFloat32())
	as.Stretch = font.Stretch(sty.Stretch.ToFloat32())
	return as
}

// FixOutputZeros fixes zero values in output, which can happen with emojis.
func FixOutputZeros(o *shaping.Output) {
	for gi := range o.Glyphs {
		g := &o.Glyphs[gi]
		// (only set if changed, as the glyphs of cached texts are shared
		// with those being rendered, once they are fixed)
		if g.Width == 0 && g.XAdvance != 0 {
			g.Width = g.XAdvance
		}
		if g.Height == 0 && o.Size != 0 {
			g.Height = o.Size
		}
	}
}

// addWebFonts adds the web fonts of [fonts.WebFonts] that have been added
// since it was last called to the font map (with the lock held).
func (sh *Shaper) addWebFonts() {
	wfs, n := fonts.WebFonts(sh.webFonts)
	if len(wfs) == 0 {
		return
	}
	for i, wf := range wfs {
		id := fmt.Sprintf("web-font-%d-%s", sh.webFonts+i, wf.Family)
		errors.Log(sh.fontMap.AddFont(bytes.NewReader(wf.Data), id, wf.Family))
	}
	sh.webFonts = n
	sh.fontMap.forget()
	sh.shapes.reset()
}

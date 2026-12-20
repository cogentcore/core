// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
)

// showText shows a string with the current font, as glyph outlines.
func (r *renderer) showText(o Object) {
	s, ok := o.(String)
	if !ok {
		return
	}
	gs := &r.gs
	f := gs.font
	if f == nil {
		f = r.doc.newFont(nil)
		gs.font = f
	}
	mode := gs.textRender
	var path ppath.Path
	for _, g := range f.decode([]byte(s)) {
		trm := r.tm.Mul(math32.Matrix2{XX: gs.fontSize * gs.hscale, YY: gs.fontSize, Y0: gs.rise})
		if f.charProcs != nil {
			if mode != 3 && mode != 7 {
				r.type3Glyph(f, g, trm)
			}
		} else if mode != 3 {
			if gp := f.glyphPath(g.gid); !gp.Empty() {
				m := trm
				if sx := f.fallbackScale(g); sx != 1 {
					m = m.Mul(math32.Scale2D(sx, 1))
				}
				path = path.Append(gp.Clone().Transform(m))
			}
		}
		tx := float32(g.w)*gs.fontSize + gs.charSpace
		if g.space {
			tx += gs.wordSpace
		}
		r.tm = r.tm.Mul(math32.Translate2D(tx*gs.hscale, 0))
	}
	if path.Empty() {
		return
	}
	fill := mode == 0 || mode == 2 || mode == 4 || mode == 6
	stroke := mode == 1 || mode == 2 || mode == 5 || mode == 6
	if fill || stroke {
		r.setStyle(fill, stroke, false)
		r.pc.State.Path = path
		r.pc.Draw()
	}
	if mode >= 4 {
		r.textClip = r.textClip.Append(path.Transform(r.transform()))
	}
}

// showTextArray shows the strings of a TJ array, with their
// positioning adjustments.
func (r *renderer) showTextArray(arr Array) {
	gs := &r.gs
	for _, v := range arr {
		if n, ok := Float(v); ok {
			tx := -float32(n) / 1000 * gs.fontSize * gs.hscale
			r.tm = r.tm.Mul(math32.Translate2D(tx, 0))
			continue
		}
		r.showText(v)
	}
}

// clipText intersects the clip with the text of the clipping text
// render modes, at the end of the text object.
func (r *renderer) clipText() {
	r.clipPath(r.textClip, math32.Identity2(), false)
	r.textClip = nil
}

// type3Glyph renders a glyph of a Type3 font, by running its glyph
// procedure.
func (r *renderer) type3Glyph(f *font, g glyph, trm math32.Matrix2) {
	if r.depth >= maxDepth {
		return
	}
	st, ok := r.doc.File.Resolve(f.charProcs[Name(g.name)]).(*Stream)
	if !ok {
		return
	}
	data, err := r.doc.File.Decode(st)
	if err != nil {
		return
	}
	r.depth++
	saved := r.gs
	savedStack := len(r.stack)
	savedTm, savedTlm := r.tm, r.tlm
	r.stack = append(r.stack, r.gs)
	r.gs.stackDepth = len(r.pc.Stack)
	r.gs.ctm = r.gs.ctm.Mul(trm).Mul(f.fontMatrix)
	if f.resources != nil {
		r.resources = append(r.resources, f.resources)
	}
	r.endPath()
	r.run(data)
	if f.resources != nil {
		r.resources = r.resources[:len(r.resources)-1]
	}
	for len(r.stack) > savedStack+1 {
		r.restore()
	}
	r.restore()
	r.gs = saved
	r.tm, r.tlm = savedTm, savedTlm
	r.depth--
}

// fallbackScale returns the horizontal scale of a glyph of a fallback
// font that makes its advance the width of the glyph in the PDF,
// so that the text keeps its extent with a font of other metrics.
func (f *font) fallbackScale(g glyph) float32 {
	if !f.fallback || g.gid <= 0 || g.w <= 0 {
		return 1
	}
	adv := f.prog.advance(g.gid)
	if adv <= 0 {
		return 1
	}
	return float32(max(0.75, min(1.25, g.w/adv)))
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"errors"
	"image"
	"strings"

	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/text/rich"
)

// The functions of CSS fonts and images for the scripts of pages, as for
// their canvases.

// ParseFont parses the given value of the font property of CSS, returning
// the style of its text, with the names of its font for the Custom family,
// and its size in px, and false if it is not valid. Sizes in em are
// relative to the given size in px. With webFonts, the family can be a web
// font that is loaded (see [Context.WebFonts]).
func ParseFont(font string, em float32, webFonts bool) (sty *rich.Style, custom rich.FontName, size float32, ok bool) {
	font = strings.TrimSpace(font)
	switch strings.ToLower(font) {
	case "", "inherit", "initial", "unset", "revert", "revert-layer":
		return nil, "", 0, false
	}
	if !css.FontShorthandValid(font) {
		return nil, "", 0, false
	}
	st := &cssState{env: css.DefaultLengthEnv()}
	st.env.Em = float64(em)
	s := styles.NewStyle()
	s.Font.Size = units.Dp(em)
	family := setFont(st, s, nil, font)
	if family == "" { // (a system font)
		s.Font.Size = units.Dp(13)
	}
	c := &Context{WebFonts: webFonts}
	c.setFontFamily(s, family, s.Font.Family)
	size = s.Font.Size.Value
	switch s.Font.Size.Unit {
	case units.UnitDp:
	case units.UnitEm:
		size *= em
	default:
		uc := units.NewContext()
		uc.DPI = 160 // (a dot is a px)
		size = s.Font.Size.ToDots(uc)
	}
	if !(size >= 0) {
		return nil, "", 0, false
	}
	sty = rich.NewStyle()
	sty.Family, sty.Slant, sty.Weight = s.Font.Family, s.Font.Slant, s.Font.Weight
	return sty, s.Font.CustomFont, size, true
}

// maxSVGPixels is the number of pixels of the largest image made of an
// SVG document by [DecodeImage].
const maxSVGPixels = 1 << 25

// DecodeImage decodes the given image data of any of the formats of web
// pages, including SVG documents, which are rendered at their size.
func DecodeImage(data []byte) (image.Image, error) {
	if !looksLikeSVG(data) {
		return decodeImage(bytes.NewReader(data))
	}
	w, h, ok := svgSize(data)
	if !ok {
		w, h = VideoDefaultWidth, VideoDefaultHeight // (as any replaced element)
	}
	if w*h > maxSVGPixels {
		return nil, errors.New("the svg image is too large")
	}
	sv := svg.NewSVG(math32.Vec2(math32.Ceil(w), math32.Ceil(h)))
	if err := sv.ReadXML(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	return sv.RenderImage(), nil
}

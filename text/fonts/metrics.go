// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fonts

import (
	"bytes"
	"slices"

	"github.com/cogentcore/typesetting/font/opentype"
)

// MetricsTables are the tables of a font that [MetricsOnly] keeps: the
// metrics, with the advance widths of the glyphs (hmtx), the mapping of
// runes to glyphs (cmap), and, for variable fonts, the variation axes
// (fvar, avar) and the variations of the advance widths (HVAR). The glyph
// outlines (glyf and loca, which needs glyf) are dropped.
var MetricsTables = []string{"head", "hhea", "hmtx", "maxp", "name", "cmap", "fvar", "avar", "HVAR"}

// MetricsOnly returns a font with only the [MetricsTables] of the given
// font, which is enough to lay out text on web, where the browser renders
// the text with the font itself, at a small fraction of its size.
func MetricsOnly(font []byte) ([]byte, error) {
	ld, err := opentype.NewLoader(bytes.NewReader(font))
	if err != nil {
		return nil, err
	}
	var tables []opentype.Table
	for _, tag := range ld.Tables() {
		if !slices.Contains(MetricsTables, tag.String()) {
			continue
		}
		content, err := ld.RawTable(tag)
		if err != nil {
			return nil, err
		}
		tables = append(tables, opentype.Table{Tag: tag, Content: content})
	}
	return opentype.WriteOpentype(tables, opentype.TrueType), nil
}

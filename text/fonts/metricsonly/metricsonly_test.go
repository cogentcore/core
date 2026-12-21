// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cogentcore/typesetting/font"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loadFace loads the face of the given font file.
func loadFace(t *testing.T, fname string) *font.Face {
	t.Helper()
	f, err := os.Open(fname)
	require.NoError(t, err)
	defer f.Close()
	faces, err := font.ParseTTC(f)
	require.NoError(t, err)
	return faces[0]
}

// TestExtractMetrics tests that the metrics of a font keep the advance
// widths of its glyphs and the mapping of runes to them, without the
// outlines, and that the font file is not overwritten.
func TestExtractMetrics(t *testing.T) {
	src := "../noto/NotoSans-Regular.ttf"
	out := filepath.Join(t.TempDir(), "NotoSans-Regular.ttf")
	require.NoError(t, ExtractMetrics(src, out, false))
	sinfo, _ := os.Stat(src)
	oinfo, _ := os.Stat(out)
	assert.Less(t, oinfo.Size(), sinfo.Size()/10, "without the outlines")

	sf, of := loadFace(t, src), loadFace(t, out)
	for _, r := range "Hamburg 0123" {
		sg, ok := sf.NominalGlyph(r)
		require.True(t, ok)
		og, ok := of.NominalGlyph(r)
		require.True(t, ok, "the rune %q is mapped", r)
		assert.Equal(t, sf.HorizontalAdvance(sg), of.HorizontalAdvance(og), "the advance of %q", r)
	}
	se, _ := sf.FontHExtents()
	oe, _ := of.FontHExtents()
	assert.Equal(t, se, oe, "the line metrics")

	assert.Error(t, ExtractMetrics(out, out, false), "not over the font file")
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fonts

import (
	"bytes"
	"os"
	"testing"

	"cogentcore.org/core/base/goscript"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/opentype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMetricsOnlyVariable tests that the metrics of a variable font keep
// the advances of its glyphs at each weight, without the outlines.
func TestMetricsOnlyVariable(t *testing.T) {
	goscript.Skip(t, "the file system of fonts")
	b, err := os.ReadFile("../shaped/shapers/shapedgt/testdata/variable/STIXTwoText-subset.ttf")
	require.NoError(t, err)
	m, err := MetricsOnly(b)
	require.NoError(t, err)
	assert.Less(t, len(m), len(b)/2)

	load := func(b []byte) *font.Font {
		f, err := font.ParseTTF(bytes.NewReader(b))
		require.NoError(t, err)
		return f.Font
	}
	sf, mf := load(b), load(m)
	assert.Equal(t, sf.VariationAxes(), mf.VariationAxes())
	advance := func(f *font.Font, weight float32) []float32 {
		face := font.NewFace(f)
		face.SetVariations([]font.Variation{{Tag: opentype.MustNewTag("wght"), Value: weight}})
		var advs []float32
		for _, r := range "Hamburg" {
			g, ok := face.NominalGlyph(r)
			require.True(t, ok)
			advs = append(advs, face.HorizontalAdvance(g))
		}
		return advs
	}
	for _, w := range []float32{400, 550, 700} {
		assert.Equal(t, advance(sf, w), advance(mf, w), "weight %g", w)
	}
	assert.NotEqual(t, advance(mf, 400), advance(mf, 700))
}

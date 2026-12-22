// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedgt

import (
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"cogentcore.org/core/text/fonts"
	"cogentcore.org/core/text/rich"
	"github.com/cogentcore/typesetting/font"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/math/fixed"
)

// variableAdvance returns the advance of the given text in the given
// custom font, with the given weight and stretch, and the number of
// variation coordinates of its face.
func variableAdvance(t *testing.T, sh *Shaper, family, txt string, weight rich.Weights, stretch rich.Stretch) (fixed.Int26_6, int) {
	t.Helper()
	sty := rich.NewStyle()
	sty.Family = rich.Custom
	sty.Weight = weight
	sty.Stretch = stretch
	tsty := testStyle()
	tsty.CustomFont = rich.FontName(family)
	tx := rich.NewText(sty, []rune(txt))
	outs := sh.ShapeTextOutput(tx, tsty, tx.Join())
	require.Len(t, outs, 1)
	assert.Equal(t, family, outs[0].Face.Describe().Family)
	return outs[0].Advance, len(outs[0].Face.Coords())
}

// TestVariableFontWeight tests that a variable font with a weight axis,
// a subset of STIX Two Text (in a directory with its license, which is
// skipped), is shaped with the weights of the styles, as instances of the
// font (wider as they are bolder), each with its own advances, although
// the shaper caches the shaping data of the font. The weights past the
// axis (400 to 700) are those of its ends.
func TestVariableFontWeight(t *testing.T) {
	sh := NewShaperWithFonts([]fs.FS{os.DirFS("testdata/variable")}).(*Shaper)
	family := "STIX Two Text"
	advs := map[rich.Weights]fixed.Int26_6{}
	var prev fixed.Int26_6
	for _, w := range []rich.Weights{rich.Normal, rich.Medium, rich.Semibold, rich.Bold} {
		adv, coords := variableAdvance(t, sh, family, "Hamburgefonstiv", w, rich.StretchNormal)
		assert.Equal(t, 1, coords, "%v: an instance of the weight axis", w)
		assert.Greater(t, adv, prev, "%v: wider than the lighter weight", w)
		advs[w] = adv
		prev = adv
	}
	black, _ := variableAdvance(t, sh, family, "Hamburgefonstiv", rich.Black, rich.StretchNormal)
	assert.Equal(t, advs[rich.Bold], black, "black is bold, the end of the axis")
	light, _ := variableAdvance(t, sh, family, "Hamburgefonstiv", rich.Light, rich.StretchNormal)
	assert.Equal(t, advs[rich.Normal], light, "light is normal, the start of the axis")

	// The weights are shaped the same again, in another order.
	for _, w := range []rich.Weights{rich.Bold, rich.Normal, rich.Semibold, rich.Medium} {
		adv, _ := variableAdvance(t, sh, family, "Hamburgefonstiv", w, rich.StretchNormal)
		assert.Equal(t, advs[w], adv, "%v again", w)
	}
}

// TestVariableFontWidth tests that a variable font with a width axis is
// shaped with the stretch of the styles. It uses the system font of macOS,
// which has width and weight axes, and is skipped where it is not found.
func TestVariableFontWidth(t *testing.T) {
	data, err := os.ReadFile("/System/Library/Fonts/SFNS.ttf")
	if err != nil {
		t.Skip("the macOS system font is not found")
	}
	sh := NewShaperWithFonts([]fs.FS{fstest.MapFS{"SFNS.ttf": {Data: data}}}).(*Shaper)
	family := "System Font"
	normal, coords := variableAdvance(t, sh, family, "Hamburgefonstiv", rich.Normal, rich.StretchNormal)
	assert.Greater(t, coords, 0)
	condensed, _ := variableAdvance(t, sh, family, "Hamburgefonstiv", rich.Normal, rich.Condensed)
	assert.Less(t, condensed, normal, "condensed")
	boldCondensed, _ := variableAdvance(t, sh, family, "Hamburgefonstiv", rich.Bold, rich.Condensed)
	assert.Greater(t, boldCondensed, condensed, "bold and condensed")
}

// variableFace returns the face that the given text is shaped with in the
// given custom font, with the given weight and slant.
func variableFace(t *testing.T, sh *Shaper, family, txt string, weight rich.Weights, slant rich.Slants) *font.Face {
	t.Helper()
	sty := rich.NewStyle()
	sty.Family = rich.Custom
	sty.Weight = weight
	sty.Slant = slant
	tsty := testStyle()
	tsty.CustomFont = rich.FontName(family)
	tx := rich.NewText(sty, []rune(txt))
	outs := sh.ShapeTextOutput(tx, tsty, tx.Join())
	require.Len(t, outs, 1)
	return outs[0].Face
}

// TestVariableFontItalic tests that the italic style of a variable font
// without an italic file uses its slant axis, Commissioner (-12 to 0
// degrees), and that a font with an italic file uses that file, as is.
func TestVariableFontItalic(t *testing.T) {
	sh := NewShaperWithFonts([]fs.FS{os.DirFS("testdata/variable")}).(*Shaper)
	family := "Commissioner"
	slnt := -1
	for i, a := range variableFace(t, sh, family, "Hamburg", rich.Normal, rich.SlantNormal).Font.VariationAxes() {
		if a.Tag == slntTag {
			slnt = i
		}
	}
	require.GreaterOrEqual(t, slnt, 0, "the slant axis")

	upright := variableFace(t, sh, family, "Hamburg", rich.Normal, rich.SlantNormal)
	assert.Zero(t, upright.Coords()[slnt])
	for _, w := range []rich.Weights{rich.Normal, rich.Bold} {
		italic := variableFace(t, sh, family, "Hamburg", w, rich.Italic)
		require.Len(t, italic.Coords(), 4)
		assert.Equal(t, italic.Font.NormalizeVariations([]float32{0, -12, 0, 0})[slnt], italic.Coords()[slnt], "%v: the most slanted, -12 > -14", w)
	}
	bold := variableFace(t, sh, family, "Hamburg", rich.Bold, rich.SlantNormal)
	boldItalic := variableFace(t, sh, family, "Hamburg", rich.Bold, rich.Italic)
	assert.Equal(t, bold.Coords()[0], boldItalic.Coords()[0], "the same weight")

	noto := NewShaperWithFonts([]fs.FS{fonts.Default}).(*Shaper)
	italic := variableFace(t, noto, "Noto Sans", "Hamburg", rich.Normal, rich.Italic)
	assert.Equal(t, font.StyleItalic, italic.Describe().Aspect.Style, "the italic file")
	assert.Empty(t, italic.Coords())
}

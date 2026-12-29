// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"cogentcore.org/core/text/fonts/noto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stream returns the stream object with the given entries and data.
func stream(dict, data string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data)
}

// assertSame tests that two images are the same, within the rounding of
// the antialiasing, and that something is drawn.
func assertSame(t *testing.T, a, b image.Image, msg string) {
	t.Helper()
	diff, ink := 0, 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			ca, cb := rgbaAt(a, x, y), rgbaAt(b, x, y)
			if !near(ca, cb) {
				diff++
			}
			if !near(cb, white) {
				ink++
			}
		}
	}
	assert.Zero(t, diff, "%s: pixels that differ", msg)
	assert.Positive(t, ink, "%s: nothing is drawn", msg)
}

// TestRotate tests the clockwise rotation of a page, with a red square
// that is at its bottom left without it.
func TestRotate(t *testing.T) {
	for _, tt := range []struct{ rotate, w, h, x, y int }{{0, 100, 50, 5, 45}, {90, 50, 100, 5, 5}, {180, 100, 50, 95, 5}, {270, 50, 100, 45, 95}} {
		img := renderPDF(t, makePDF(100, 50, "1 0 0 rg 0 0 20 20 re f", fmt.Sprintf("<< >> /Rotate %d", tt.rotate)))
		assert.Equal(t, image.Pt(tt.w, tt.h), img.Bounds().Size(), tt.rotate)
		assertColor(t, img, tt.x, tt.y, red, fmt.Sprint(tt.rotate))
		assertColor(t, img, tt.w/2, tt.h/2, white, fmt.Sprint(tt.rotate))
	}
}

// TestPathOperators tests the operators that are short for others.
func TestPathOperators(t *testing.T) {
	const res = "<< /ExtGState << /G << /LW 9 /LC 1 /LJ 2 /ML 3 /D [[12 6] 3] >> >> >>"
	for _, tt := range [][2]string{
		{"10 10 m 20 90 80 90 v S", "10 10 m 10 10 20 90 80 90 c S"},
		{"10 10 m 20 90 80 90 y S", "10 10 m 20 90 80 90 80 90 c S"},
		{"10 10 m 90 10 l 50 90 l s", "10 10 m 90 10 l 50 90 l h S"},
		{"5 w 1 0 0 rg 10 10 m 90 10 l 50 90 l b", "5 w 1 0 0 rg 10 10 m 90 10 l 50 90 l h B"},
		{"5 w 1 0 0 rg 10 10 m 90 10 l 50 90 l b*", "5 w 1 0 0 rg 10 10 m 90 10 l 50 90 l h B*"},
		{"/G gs 10 10 m 90 10 l 50 90 l S", "9 w 1 J 2 j 3 M [12 6] 3 d 10 10 m 90 10 l 50 90 l S"},
		{"5 w [10] 0 d 10 50 m 90 50 l S", "5 w [10 10] 0 d 10 50 m 90 50 l S"},
		{"5 w [0 0] 0 d 10 50 m 90 50 l S", "5 w 10 50 m 90 50 l S"},
	} {
		assertSame(t, renderPDF(t, makePDF(100, 100, tt[0], res)), renderPDF(t, makePDF(100, 100, tt[1], res)), tt[0])
	}
	// the caps of a line of 20 wide
	for caps, want := range map[string][2]color.RGBA{"0 J": {white, white}, "1 J": {black, white}, "2 J": {black, black}} {
		img := renderPDF(t, makePDF(100, 100, caps+" 20 w 20 50 m 80 50 l S", "<< >>"))
		assertColor(t, img, 14, 50, want[0], caps+": past the end")
		assertColor(t, img, 11, 42, want[1], caps+": the corner")
	}
	img := renderPDF(t, makePDF(100, 100, "10 w [20 10] 0 d 0 50 m 100 50 l S", "<< >>"))
	assertColor(t, img, 10, 50, black, "a dash")
	assertColor(t, img, 25, 50, white, "a gap")
	assertColor(t, img, 40, 50, black, "the next dash")
}

// TestEvenOdd tests the even-odd rule for filling and clipping, with a
// square in another of the same direction, which is a hole only with it.
func TestEvenOdd(t *testing.T) {
	const path = "1 0 0 rg 10 10 80 80 re 30 30 40 40 re "
	for op, want := range map[string]color.RGBA{
		"f": red, "f*": white, "B": red, "B*": white,
		"W n 0 0 100 100 re f": red, "W* n 0 0 100 100 re f": white,
	} {
		img := renderPDF(t, makePDF(100, 100, path+op, "<< >>"))
		assertColor(t, img, 50, 50, want, op+": the inner square")
		assertColor(t, img, 20, 50, red, op+": the outer square")
		assertColor(t, img, 4, 50, white, op+": outside")
	}
}

func TestAlpha(t *testing.T) {
	img := renderPDF(t, makePDF(100, 100, "/G gs 1 0 0 rg 0 0 1 RG 20 w 0 0 50 100 re f 75 0 m 75 100 l S",
		"<< /ExtGState << /G << /ca 0.5 /CA 0.25 >> >> >>"))
	assertColor(t, img, 25, 50, color.RGBA{255, 128, 128, 255}, "fill")
	assertColor(t, img, 75, 50, color.RGBA{191, 191, 255, 255}, "stroke")
}

// TestColorSpaces tests the colors of the color spaces.
func TestColorSpaces(t *testing.T) {
	const tint = "<< /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [1 0 0] /N 1 >>"
	objs := []string{
		stream("/N 4", ""),                        // 4
		stream("/N 1", ""),                        // 5
		stream("/N 3 /Alternate /DeviceCMYK", ""), // 6
		stream("", "\x00\xff\x00\x00\x00\xff"),    // 7
		stream("/FunctionType 4 /Domain [0 1 0 1] /Range [0 1 0 1 0 1]", "{ 0 }"), // 8
	}
	gray := color.RGBA{128, 128, 128, 255}
	for _, tt := range []struct {
		cs, comps string
		want      color.RGBA
	}{
		{"/DeviceGray", "0.5", gray}, {"[/CalGray << >>]", "0.5", gray},
		{"/DeviceRGB", "0 0 1", blue}, {"[/CalRGB << >>]", "0 0 1", blue},
		{"/DeviceCMYK", "0 1 1 0", red}, {"/DeviceCMYK", "0 0 0 0.5", gray},
		{"[/Lab << >>]", "100 0 0", white}, {"[/Lab << >>]", "53.24 80.09 67.2", red}, {"[/Lab << >>]", "0 0 0", black},
		{"[/ICCBased 4 0 R]", "0 1 1 0", red}, {"[/ICCBased 5 0 R]", "0.5", gray}, {"[/ICCBased 6 0 R]", "0 1 1 0", red},
		{"[/Indexed /DeviceRGB 1 <FF00000000FF>]", "1", blue}, {"[/Indexed /DeviceRGB 1 <FF00000000FF>]", "9", blue},
		{"[/Indexed /DeviceRGB 1 7 0 R]", "0", green},
		{"[/Separation /Spot /DeviceRGB " + tint + "]", "1", red}, {"[/Separation /Spot /DeviceRGB " + tint + "]", "0", white},
		{"[/Separation /None /DeviceRGB " + tint + "]", "1", white},
		{"[/Separation /Spot /DeviceRGB null]", "1", black},
		{"[/DeviceN [/A /B] /DeviceRGB 8 0 R]", "1 0", red}, {"[/DeviceN [/A /B] /DeviceRGB 8 0 R]", "0 1", green},
		{"[/Indexed]", "0.5", gray}, {"[/Separation]", "0.5", gray}, {"[]", "0.5", gray},
	} {
		res := "<< /ColorSpace << /C " + tt.cs + " >> >>"
		img := renderPDF(t, makePDF(20, 10, "/C cs "+tt.comps+" scn 0 0 10 10 re f /C CS "+tt.comps+" SCN 10 w 15 0 m 15 10 l S", res, objs...))
		assertColor(t, img, 5, 5, tt.want, tt.cs+" "+tt.comps)
		assertColor(t, img, 15, 5, tt.want, "stroke, "+tt.cs+" "+tt.comps)
	}
	// the initial colors
	for cs, want := range map[string]color.RGBA{
		"/DeviceGray": black, "/DeviceRGB": black, "/DeviceCMYK": black, "[/Lab << >>]": black,
		"[/Indexed /DeviceRGB 1 <FF00000000FF>]": red, "[/Separation /Spot /DeviceRGB " + tint + "]": red,
	} {
		img := renderPDF(t, makePDF(10, 10, "/C cs 0 0 10 10 re f", "<< /ColorSpace << /C "+cs+" >> >>"))
		assertColor(t, img, 5, 5, want, "initial, "+cs)
	}
	// the operators of the device color spaces
	img := renderPDF(t, makePDF(30, 10, "0 1 1 0 k 0 0 10 10 re f 10 w 0 1 1 0 K 15 0 m 15 10 l S 0.5 G 25 0 m 25 10 l S", "<< >>"))
	assertColor(t, img, 5, 5, red, "k")
	assertColor(t, img, 15, 5, red, "K")
	assertColor(t, img, 25, 5, gray, "G")
}

// TestPatterns tests tiling patterns, and shadings as patterns and alone.
func TestPatterns(t *testing.T) {
	const fn = "/Function << /FunctionType 2 /Domain [0 1] /C0 [1 0 0] /C1 [0 0 1] /N 1 >>"
	const res = "<< /ColorSpace << /U [/Pattern /DeviceRGB] >> /Pattern << /Tile 4 0 R /Uncolored 5 0 R " +
		"/Axial << /PatternType 2 /Matrix [1 0 0 1 20 0] /Shading << /ShadingType 2 /ColorSpace /DeviceRGB /Coords [0 0 60 0] /Extend [true true] " + fn + " >> >> " +
		"/Mesh << /PatternType 2 /Shading << /ShadingType 1 >> >> >> " +
		"/Shading << /Radial << /ShadingType 3 /ColorSpace /DeviceRGB /Coords [50 50 0 50 50 50] " + fn + " >> " +
		"/Box << /ShadingType 2 /ColorSpace /DeviceRGB /BBox [0 0 50 50] /Coords [0 0 100 0] " + fn + " >> >> >>"
	const tile = " /PatternType 1 /TilingType 1 /BBox [0 0 10 10] /XStep 20 /YStep 20 /Resources << >>"
	render := func(content string) image.Image {
		return renderPDF(t, makePDF(100, 100, content, res,
			stream("/PaintType 1"+tile, "1 0 0 rg 0 0 10 5 re f 0 0 1 rg 0 5 10 5 re f"), stream("/PaintType 2"+tile, "0 0 10 10 re f")))
	}
	purple := color.RGBA{128, 0, 128, 255}

	img := render("/Pattern cs /Tile scn 0 0 100 100 re f")
	for _, off := range []int{0, 20, 80} { // (y is up in the page)
		assertColor(t, img, off+5, 97-off, red, "the bottom of a tile")
		assertColor(t, img, off+5, 92-off, blue, "the top of a tile")
		assertColor(t, img, off+15, 95-off, white, "between the tiles")
		assertColor(t, img, off+5, 85-off, white, "above a tile")
	}
	img = render("/U cs 0 1 0 /Uncolored scn 0 0 100 100 re f")
	assertColor(t, img, 5, 95, green, "the color of an uncolored tile")
	assertColor(t, img, 15, 95, white, "between uncolored tiles")

	img = render("/Pattern CS /Axial SCN 20 w 0 50 m 100 50 l S")
	assertColor(t, img, 2, 50, red, "before the start of the gradient")
	assertColor(t, img, 21, 50, red, "the start")
	assertColor(t, img, 79, 50, blue, "the end")
	assertColor(t, img, 50, 50, purple, "the middle")

	img = render("/Pattern cs /Mesh scn 0 0 100 100 re f")
	assertColor(t, img, 50, 50, color.RGBA{128, 128, 128, 255}, "not supported: gray")

	img = render("/Radial sh")
	assertColor(t, img, 50, 50, red, "the center")
	assertColor(t, img, 98, 50, blue, "the edge")
	assertColor(t, img, 50, 25, purple, "halfway")

	img = render("/Box sh")
	assertColor(t, img, 2, 98, red, "in the bounding box")
	assertColor(t, img, 60, 98, white, "right of the bounding box")
	assertColor(t, img, 2, 40, white, "above the bounding box")
}

// TestTextOperators tests the operators that move and scale text, by the
// moves that they are by definition. H is 0.8 wide, and a space 0.5.
func TestTextOperators(t *testing.T) {
	const res = "<< /Font << /F 4 0 R >> /ExtGState << /G << /Font [4 0 R 20] >> >> >>"
	const font = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding /FirstChar 72 /LastChar 72 /Widths [800] /FontDescriptor << /MissingWidth 500 >> >>"
	render := func(content string) image.Image {
		return renderPDF(t, makePDF(100, 100, "BT /F 20 Tf "+content+" ET", res, font))
	}
	at := func(pts ...int) string { // an H at each of the points
		s := ""
		for i := 0; i < len(pts); i += 2 {
			s += fmt.Sprintf("1 0 0 1 %d %d Tm (H) Tj ", pts[i], pts[i+1])
		}
		return s
	}
	for _, tt := range [][2]string{
		{"10 50 Td (HH) Tj", at(10, 50, 26, 50)},
		{"10 50 Td (H H) Tj", at(10, 50, 36, 50)},
		{"10 50 Td [(H) -1000 (H)] TJ", at(10, 50, 46, 50)},
		{"10 50 Td 20 TL (H) Tj T* (H) Tj", at(10, 50, 10, 30)},
		{"10 50 Td 20 TL (H) Tj (H) '", at(10, 50, 10, 30)},
		{"10 70 TD 0 -30 TD (H) Tj T* (H) Tj", at(10, 40, 10, 10)},
		{"10 50 Td 20 TL (H) Tj 5 2 (H H) \"", at(10, 50, 10, 30, 45, 30)},
		{"10 50 Td 2 Tc (HH) Tj", at(10, 50, 28, 50)},
		{"10 50 Td 3 Tw (H H) Tj", at(10, 50, 39, 50)},
		{"10 50 Td 5 Ts (H) Tj", at(10, 55)},
		{"50 Tz 10 50 Td (HH) Tj", "0.5 0 0 1 10 50 Tm (HH) Tj"},
		{"/F 1 Tf /G gs 10 50 Td (H) Tj", at(10, 50)},
		{"10 50 Td <48> Tj", at(10, 50)},
	} {
		assertSame(t, render(tt[0]), render(tt[1]), tt[0])
	}
	// clipping to the text, and filling all
	assertSame(t, render("7 Tr 5 40 Td /F 60 Tf (H) Tj ET 1 0 0 rg 0 0 100 100 re f BT"), render("1 0 0 rg 5 40 Td /F 60 Tf (H) Tj"), "clip")
	// the outline of an H: two lines for each of its stems
	assert.Equal(t, 2, darkRuns(render("5 40 Td /F 60 Tf (H) Tj"), 50), "filled")
	assert.Equal(t, 4, darkRuns(render("1 Tr 2 w 5 40 Td /F 60 Tf (H) Tj"), 50), "stroked")
}

// TestType3 tests a font whose glyphs are content streams: a square.
func TestType3(t *testing.T) {
	const font = "<< /Type /Font /Subtype /Type3 /FontBBox [0 0 1000 1000] /FontMatrix [0.001 0 0 0.001 0 0] /FirstChar 65 /LastChar 65 /Widths [1000] " +
		"/Encoding << /Differences [65 /square] >> /CharProcs << /square 5 0 R >> /Resources << >> >>"
	img := renderPDF(t, makePDF(100, 100, "1 0 0 rg BT /F 40 Tf 10 10 Td (AA) Tj ET", "<< /Font << /F 4 0 R >> >>", font, stream("", "1000 0 d0 0 0 750 750 re f")))
	for _, x := range []int{10, 50} { // 30 of each 40
		assertColor(t, img, x+2, 88, red, "the bottom left of the glyph")
		assertColor(t, img, x+28, 62, red, "the top right")
		assertColor(t, img, x+35, 75, white, "right of it")
		assertColor(t, img, x+15, 55, white, "above it")
	}
}

// TestEmbeddedFonts tests that the kinds of fonts with the same program
// draw the same text.
func TestEmbeddedFonts(t *testing.T) {
	ttf, err := noto.Embedded.ReadFile("NotoSans-Regular.ttf")
	require.NoError(t, err)
	prog := newTTProg(ttf)
	require.NotNil(t, prog)
	h, ok := prog.byRune('H')
	require.True(t, ok)
	g, ok := prog.byRune('g')
	require.True(t, ok)
	width := func(gid int) float64 { return 1000 * prog.advance(gid) }

	objs := []string{
		stream("", string(ttf)),            // 4
		"<< /Flags 32 /FontFile2 4 0 R >>", // 5
		stream("", string([]byte{0, 0, byte(h >> 8), byte(h), byte(g >> 8), byte(g)})),                            // 6: CIDs 1 and 2
		stream("", "1 begincodespacerange <0000> <FFFF> endcodespacerange 1 beginbfchar <0001> <0048> endbfchar"), // 7
	}
	render := func(font, text string) image.Image {
		return renderPDF(t, makePDF(100, 50, "BT /F 40 Tf 5 15 Td "+text+" Tj ET", "<< /Font << /F "+font+" >> >>", objs...))
	}
	want := render("<< /Type /Font /Subtype /TrueType /BaseFont /ABCDEF+Noto /Encoding /WinAnsiEncoding /FontDescriptor 5 0 R >>", "(Hg)")

	cid := func(entries string) string {
		return "<< /Type /Font /Subtype /Type0 /BaseFont /Noto /Encoding /Identity-H /DescendantFonts [<< /Subtype /CIDFontType2 /FontDescriptor 5 0 R " + entries + " >>] >>"
	}
	gids := fmt.Sprintf("<%04X%04X>", h, g)
	assertSame(t, render(cid(fmt.Sprintf("/W [%d [%g] %d %d %g]", h, width(h), g, g, width(g))), gids), want, "glyph IDs")
	assertSame(t, render(cid(fmt.Sprintf("/DW %g", width(h))), gids), want, "the default width")
	assertSame(t, render(cid(fmt.Sprintf("/DW %g /CIDToGIDMap 6 0 R", width(h))), "<00010002>"), want, "a map of the CIDs")
	assertSame(t, render("<< /Type /Font /Subtype /TrueType /BaseFont /Noto /Encoding << /BaseEncoding /WinAnsiEncoding /Differences [1 /H /uni0067] >> /FontDescriptor 5 0 R >>", "<0102>"),
		want, "names of the glyphs")

	// without the font program, by the characters
	assertSame(t, render("<< /Type /Font /Subtype /Type0 /BaseFont /Helvetica /Encoding /Identity-H /ToUnicode 7 0 R /DescendantFonts [<< /DW 722 /W [1 [722]] >>] >>", "<0001>"),
		render("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", "(H)"), "the fallback font")
}

func TestFontNames(t *testing.T) {
	for name, want := range map[string]string{
		"Arial": "Helvetica", "ABCDEF+Arial-BoldItalicMT": "Helvetica-BoldOblique", "Helvetica-Oblique": "Helvetica-Oblique",
		"TimesNewRoman": "Times-Roman", "TimesNewRoman,Bold": "Times-Bold", "TimesNewRomanPS-BoldItalicMT": "Times-BoldItalic", "Times-Italic": "Times-Italic",
		"Courier New": "Courier", "CourierNew,Bold": "Courier-Bold", "Symbol": "Symbol", "ZapfDingbats": "ZapfDingbats", "Georgia": "",
	} {
		assert.Equal(t, want, standardFont(name), name)
	}
	for name, want := range map[string]rune{"A": 'A', "eacute": 'é', "uni0416": 'Ж', "u1F600": 0x1F600, "a.sc": 'a'} {
		r, ok := glyphRune(name)
		assert.True(t, ok, name)
		assert.Equal(t, want, r, name)
	}
	_, ok := glyphRune("cid12")
	assert.False(t, ok)
}

// TestImageMasks tests the kinds of images and the ways that parts of them
// are not painted. The images are 2x1.
func TestImageMasks(t *testing.T) {
	const im = "/Subtype /Image /Width 2 /Height 1 "
	const rgb = im + "/BitsPerComponent 8 /ColorSpace /DeviceRGB "
	const pixels = "\xff\x00\x00\x00\x00\xff" // red and blue
	mask := stream(im+"/ImageMask true /BitsPerComponent 1", "\x40")
	for _, tt := range []struct {
		name, image string
		left, right color.RGBA
	}{
		{"no mask", stream(rgb, pixels), red, blue},
		{"decode", stream(rgb+"/Decode [1 0 1 0 1 0]", pixels), color.RGBA{0, 255, 255, 255}, color.RGBA{255, 255, 0, 255}},
		{"color key", stream(rgb+"/Mask [0 10 0 10 250 255]", pixels), red, white},
		{"mask, of 1 for not painted", stream(rgb+"/Mask 5 0 R", pixels), red, white},
		{"stencil, of 0 for painted", stream(im+"/ImageMask true", "\x40"), green, white},
		{"stencil, decoded", stream(im+"/ImageMask true /Decode [1 0]", "\x40"), white, green},
		{"16 bits", stream(im+"/BitsPerComponent 16 /ColorSpace /DeviceGray", "\x00\x00\xff\xff"), black, white},
		{"indexed, 1 bit", stream(im+"/BitsPerComponent 1 /ColorSpace [/Indexed /DeviceRGB 1 <FF00000000FF>]", "\x40"), red, blue},
		{"filters", stream(rgb+"/Filter [/ASCIIHexDecode /RunLengthDecode] /DecodeParms [null null]", "05FF00000000FF80>"), red, blue},
	} {
		img := renderPDF(t, makePDF(100, 50, "0 1 0 rg 100 0 0 50 0 0 cm /Im Do", "<< /XObject << /Im 4 0 R >> >>", tt.image, mask))
		assertColor(t, img, 20, 25, tt.left, tt.name+": left")
		assertColor(t, img, 80, 25, tt.right, tt.name+": right")
	}
}

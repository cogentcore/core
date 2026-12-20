// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	_ "cogentcore.org/core/paint/renderers"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rgbaAt returns the color of an image at a point.
func rgbaAt(img image.Image, x, y int) color.RGBA {
	return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
}

// near returns whether two colors are within a tolerance.
func near(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) < 24 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

func assertColor(t *testing.T, img image.Image, x, y int, want color.RGBA, msg string) {
	t.Helper()
	got := rgbaAt(img, x, y)
	assert.True(t, near(got, want), "%s: at %d,%d: got %v, want %v", msg, x, y, got, want)
}

var (
	white = color.RGBA{255, 255, 255, 255}
	red   = color.RGBA{255, 0, 0, 255}
	green = color.RGBA{0, 255, 0, 255}
	blue  = color.RGBA{0, 0, 255, 255}
	black = color.RGBA{0, 0, 0, 255}
)

// render renders the first page of a document at 72 dpi.
func renderPDF(t *testing.T, data []byte) image.Image {
	t.Helper()
	doc, err := NewDocument(data)
	require.NoError(t, err)
	return doc.Pages[0].RenderImage(1)
}

func TestLexer(t *testing.T) {
	lx := newLexer([]byte(`<< /Name#20x (a\(b\)\n\101) /Hex <48 65 6C 6C 6F> /A [1 -2.5 +3 .5 true null /N] /R 12 0 R >>`), 0)
	o, err := lx.object()
	require.NoError(t, err)
	d := o.(Dict)
	assert.Equal(t, String("a(b)\nA"), d["Name x"])
	assert.Equal(t, String("Hello"), d["Hex"])
	a := d["A"].(Array)
	require.Len(t, a, 7)
	for i, want := range []float64{1, -2.5, 3, 0.5} {
		v, ok := Float(a[i])
		assert.True(t, ok)
		assert.Equal(t, want, v)
	}
	assert.Equal(t, true, a[4])
	assert.Nil(t, a[5])
	assert.Equal(t, Name("N"), a[6])
	assert.Equal(t, Ref{12, 0}, d["R"])
}

func TestFilters(t *testing.T) {
	out, err := decodeFilter([]byte("87cURD]i,\"Ebo80~>"), "ASCII85Decode", nil)
	require.NoError(t, err)
	assert.Equal(t, "Hello World!", string(out))

	out, err = decodeFilter([]byte("48656c6C6f>"), "ASCIIHexDecode", nil)
	require.NoError(t, err)
	assert.Equal(t, "Hello", string(out))

	out, err = decodeFilter([]byte{2, 'a', 'b', 'c', 254, 'x', 128}, "RunLengthDecode", nil)
	require.NoError(t, err)
	assert.Equal(t, "abcxxx", string(out))

	// flate with the PNG up predictor: 2 rows of 3 columns
	var b bytes.Buffer
	zw := zlib.NewWriter(&b)
	zw.Write([]byte{2, 1, 2, 3, 2, 1, 1, 1})
	zw.Close()
	out, err = decodeFilter(b.Bytes(), "FlateDecode", Dict{"Predictor": 12, "Columns": 3})
	require.NoError(t, err)
	assert.Equal(t, []byte{1, 2, 3, 2, 3, 4}, out)

	// LZW of "-----A---B" from the PDF reference
	out, err = decodeFilter([]byte{0x80, 0x0B, 0x60, 0x50, 0x22, 0x0C, 0x0C, 0x85, 0x01}, "LZWDecode", nil)
	require.NoError(t, err)
	assert.Equal(t, "-----A---B", string(out))
}

func TestFunctions(t *testing.T) {
	f := &File{cache: map[int]Object{}}
	exp := f.function(Dict{"FunctionType": 2, "Domain": Array{0, 1}, "C0": Array{0, 0}, "C1": Array{1, 0.5}, "N": 1})
	assert.InDeltaSlice(t, []float64{0.5, 0.25}, exp.eval([]float64{0.5}), 1e-6)

	ps := &psFunc{domain: []float64{0, 1}, rng: []float64{0, 1}, code: parsePS([]byte("{ dup 0.5 gt { 1 exch sub } if dup mul }"))}
	assert.InDeltaSlice(t, []float64{0.25 * 0.25, 0.25 * 0.25}, []float64{ps.eval([]float64{0.75})[0], ps.eval([]float64{0.25})[0]}, 1e-6)

	st := &stitchFunc{domain: []float64{0, 1}, bounds: []float64{0.5}, encode: []float64{0, 1, 0, 1},
		funcs: []function{exp, &expFunc{domain: []float64{0, 1}, c0: []float64{1}, c1: []float64{0}, n: 1}}}
	assert.InDelta(t, 0.5, st.eval([]float64{0.25})[0], 1e-6)
	assert.InDelta(t, 0.5, st.eval([]float64{0.75})[0], 1e-6)
}

func TestCMap(t *testing.T) {
	cm := parseCMap([]byte(`1 begincodespacerange <00> <7F> <8000> <FFFF> endcodespacerange
2 beginbfchar <41> <0042> <8001> <00660069> endbfchar
1 beginbfrange <61> <63> <0041> endbfrange
1 begincidrange <8000> <80FF> 100 endcidrange`))
	codes := cm.codes([]byte{0x41, 0x80, 0x01, 0x62}, 1)
	require.Len(t, codes, 3)
	assert.Equal(t, code{0x8001, 2}, codes[1])
	s, _ := cm.unicode(codes[0])
	assert.Equal(t, "B", s)
	s, _ = cm.unicode(codes[1])
	assert.Equal(t, "fi", s)
	s, _ = cm.unicode(codes[2])
	assert.Equal(t, "B", s)
	assert.Equal(t, 101, cm.cid(codes[1]))
}

func TestDocument(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := []int{}
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 /MediaBox [0 0 300 200] /Rotate 90 >>")
	obj("<< /Type /Page /Parent 2 0 R >>")
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 50] /CropBox [10 10 60 40] /Rotate 0 >>")
	// no xref table: the objects are found by scanning
	fmt.Fprintf(&b, "trailer\n<< /Root 1 0 R >>\n%%%%EOF\n")
	doc, err := NewDocument(b.Bytes())
	require.NoError(t, err)
	require.Equal(t, 2, doc.NumPages())
	p := doc.Pages[0]
	assert.Equal(t, 90, p.Rotate)
	assert.Equal(t, math32.Vec2(200, 300), p.Size(), "rotated")
	p = doc.Pages[1]
	assert.Equal(t, math32.Vec2(50, 30), p.Size(), "the crop box")

	_, err = NewDocument([]byte("not a pdf"))
	assert.Error(t, err)
}

func TestPaths(t *testing.T) {
	img := renderPDF(t, makePDF(100, 100, `
1 0 0 rg 10 10 30 30 re f
0 0 1 RG 4 w 60 10 m 90 10 l 90 40 l S
q 0 1 0 rg 1 0 0 -1 0 100 cm
10 10 m 40 10 l 40 40 l 10 40 l h W n
0 0 100 100 re f Q
q 50 50 40 40 re W n 0 0 0 rg 60 60 m 120 120 l 60 120 l f Q`, "<< >>"))
	imagex.Assert(t, img, "paths")
	assertColor(t, img, 25, 75, red, "the filled rectangle (y up)")
	assertColor(t, img, 75, 90, blue, "the stroked line")
	assertColor(t, img, 25, 25, green, "the clipped fill")
	assertColor(t, img, 45, 25, white, "outside the clip")
	assertColor(t, img, 80, 30, white, "outside the triangle")
	assertColor(t, img, 70, 25, black, "the clipped triangle")
	assertColor(t, img, 95, 5, white, "the triangle outside the clip")
}

func TestText(t *testing.T) {
	img := renderPDF(t, makePDF(200, 60, `BT /F1 40 Tf 10 15 Td (Hello) Tj ET
BT /F1 40 Tf 3 Tr 10 15 Td (Hidden) Tj ET`,
		"<< /Font << /F1 4 0 R >> >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"))
	imagex.Assert(t, img, "text")
	dark := 0
	for y := 0; y < 60; y++ {
		for x := 0; x < 200; x++ {
			if rgbaAt(img, x, y).R < 128 {
				dark++
				assert.True(t, x >= 10 && x < 10+110 && y < 50, "the text is in its box: %d,%d", x, y)
			}
		}
	}
	assert.Greater(t, dark, 200, "the text is drawn")
}

func TestImages(t *testing.T) {
	// a 2x2 RGB inline image, and an image XObject with a soft mask
	img := renderPDF(t, makePDF(100, 100, `q 50 0 0 50 0 50 cm BI /W 2 /H 2 /CS /RGB /BPC 8 ID
`+"\xff\x00\x00\x00\xff\x00\x00\x00\xff\xff\xff\xff"+`
EI Q q 50 0 0 50 50 0 cm /Im1 Do Q`,
		"<< /XObject << /Im1 4 0 R >> >>",
		"<< /Type /XObject /Subtype /Image /Width 2 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /SMask 5 0 R /Length 2 >>\nstream\n\x00\x00\nendstream",
		"<< /Type /XObject /Subtype /Image /Width 2 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 2 >>\nstream\n\xff\x00\nendstream"))
	imagex.Assert(t, img, "images")
	assertColor(t, img, 12, 12, red, "top left pixel")
	assertColor(t, img, 37, 12, green, "top right pixel")
	assertColor(t, img, 12, 37, blue, "bottom left pixel")
	assertColor(t, img, 62, 75, black, "the opaque part of the masked image")
	assertColor(t, img, 87, 75, white, "the transparent part of the masked image")
}

func TestShading(t *testing.T) {
	img := renderPDF(t, makePDF(100, 20, `q 0 0 100 20 re W n /Sh1 sh Q`,
		"<< /Shading << /Sh1 4 0 R >> >>",
		"<< /ShadingType 2 /ColorSpace /DeviceRGB /Coords [0 0 100 0] /Function << /FunctionType 2 /Domain [0 1] /C0 [1 0 0] /C1 [0 0 1] /N 1 >> >>"))
	imagex.Assert(t, img, "shading")
	assertColor(t, img, 1, 10, red, "the start")
	assertColor(t, img, 98, 10, blue, "the end")
	mid := rgbaAt(img, 50, 10)
	assert.True(t, mid.R > 80 && mid.B > 80, "the middle is blended: %v", mid)
}

// TestRoundTrip renders a painting to a PDF with the paint PDF renderer,
// and renders that PDF back.
func TestRoundTrip(t *testing.T) {
	pc := paint.NewPainter(math32.Vec2(200, 100))
	pc.Fill.Color = colors.Uniform(red)
	pc.Rectangle(10, 10, 80, 80)
	pc.Draw()
	pc.Fill.Color = colors.Uniform(blue)
	pc.Circle(150, 50, 40)
	pc.Draw()
	un := units.NewContext()
	un.DPI = 72
	data := paint.NewPDFRenderer(pc.Size, un).Render(pc.RenderDone()).Source()
	require.True(t, bytes.HasPrefix(data, []byte("%PDF")))

	doc, err := NewDocument(data)
	require.NoError(t, err)
	require.Equal(t, 1, doc.NumPages())
	assert.Equal(t, math32.Vec2(200, 100), doc.Pages[0].Size())
	img := doc.Pages[0].RenderImage(1)
	imagex.Assert(t, img, "roundtrip")
	assertColor(t, img, 50, 50, red, "the rectangle")
	assertColor(t, img, 150, 50, blue, "the circle")
	assertColor(t, img, 105, 50, white, "between them")

	// to SVG and to PDF again
	svg := string(doc.Pages[0].RenderSVG(1))
	assert.Contains(t, svg, "<svg")
	assert.Contains(t, svg, "<path")
	pdf2 := doc.Pages[0].RenderPDF()
	doc2, err := NewDocument(pdf2)
	require.NoError(t, err)
	img2 := doc2.Pages[0].RenderImage(1)
	assertColor(t, img2, 50, 50, red, "the rectangle, rendered twice")
	assertColor(t, img2, 150, 50, blue, "the circle, rendered twice")
	assert.True(t, strings.HasPrefix(string(pdf2), "%PDF"))
}

// TestFormXObject tests that a form XObject is drawn with its matrix
// and clipped to its bounding box.
func TestFormXObject(t *testing.T) {
	form := "1 0 0 rg 0 0 100 100 re f"
	img := renderPDF(t, makePDF(100, 100, `q 1 0 0 1 20 20 cm /Fm1 Do Q`, "<< /XObject << /Fm1 4 0 R >> >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [10 10 50 50] /Matrix [1 0 0 1 0 0] /Length %d >>\nstream\n%s\nendstream", len(form), form)))
	assertColor(t, img, 50, 50, red, "inside the bounding box")
	assertColor(t, img, 25, 75, white, "left of the bounding box")
	assertColor(t, img, 80, 20, white, "right of and above the bounding box")
}

// TestSeparationJPEG tests that the samples of a JPEG image in a
// Separation color space are the tints of the colorant, not gray levels:
// 0 is no ink (white).
func TestSeparationJPEG(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := 8; x < 16; x++ {
			gray.Pix[y*16+x] = 255
		}
	}
	var jb bytes.Buffer
	require.NoError(t, jpeg.Encode(&jb, gray, &jpeg.Options{Quality: 100}))
	cs := "[/Separation /Black /DeviceCMYK << /FunctionType 2 /Domain [0 1] /C0 [0 0 0 0] /C1 [0 0 0 1] /N 1 >>]"
	img := renderPDF(t, makePDF(100, 100, `q 100 0 0 100 0 0 cm /Im1 Do Q`, "<< /XObject << /Im1 4 0 R >> >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 16 /Height 16 /BitsPerComponent 8 /ColorSpace %s /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", cs, jb.Len(), jb.String())))
	assertColor(t, img, 20, 50, white, "no ink")
	assertColor(t, img, 80, 50, black, "full ink")
}

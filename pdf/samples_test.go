// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"image"
	"os"
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/renderers/rasterx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sample returns the name of the given sample file. The samples are made
// by Ghostscript (rc4-40, rc4-128, password, type1c, fax) and by XeTeX
// (aes-128, aes-256, cidtype0c, which have object streams and
// cross-reference streams), so that the tests are not only of files that
// are made here.
func sample(name string) string { return "testdata/samples/" + name + ".pdf" }

// TestEncrypted tests the files that are encrypted with an empty user
// password, by each of the methods. Each has a red and a blue square.
func TestEncrypted(t *testing.T) {
	for _, name := range []string{"rc4-40", "rc4-128", "aes-128", "aes-256"} {
		doc, err := Open(sample(name))
		if !assert.NoError(t, err, name) {
			continue
		}
		require.NotNil(t, doc.File.crypt, name)
		img := doc.Pages[0].RenderImage(1)
		assertColor(t, img, 25, 75, red, name)
		assertColor(t, img, 75, 25, blue, name)
		assertColor(t, img, 25, 25, white, name)
	}
	_, err := Open(sample("password"))
	assert.ErrorIs(t, err, ErrPassword)

	// the strings of objects that are not in object streams
	doc, err := Open(sample("rc4-128"))
	require.NoError(t, err)
	info, ok := doc.File.Resolve(doc.File.Trailer()["Info"]).(Dict)
	require.True(t, ok)
	assert.Contains(t, asString(info["Producer"]), "Ghostscript")
}

func TestEncryptErrors(t *testing.T) {
	f := &File{cache: map[int]Object{}}
	for _, o := range []Object{
		nil,
		Dict{"Filter": Name("Other")},
		Dict{"Filter": Name("Standard"), "V": 5, "R": 6, "U": String("short")},
	} {
		_, err := newCrypt(f, o, nil)
		assert.Error(t, err)
	}
	c := &crypt{key: make([]byte, 16)}
	assert.Equal(t, []byte("abc"), c.decrypt("None", Ref{}, []byte("abc")))
	assert.Nil(t, c.decrypt("AESV2", Ref{}, []byte("not blocks")))
}

// darkRuns returns the number of runs of dark pixels in the given row.
func darkRuns(img image.Image, y int) int {
	n, was := 0, false
	for x := range img.Bounds().Dx() {
		dark := rgbaAt(img, x, y).R < 128
		if dark && !was {
			n++
		}
		was = dark
	}
	return n
}

// darkRows returns the first and last rows with dark pixels.
func darkRows(img image.Image) (top, bottom int) {
	top, bottom = -1, -1
	for y := range img.Bounds().Dy() {
		if darkRuns(img, y) == 0 {
			continue
		}
		if top < 0 {
			top = y
		}
		bottom = y
	}
	return
}

// TestCFFFonts tests the files with embedded CFF fonts, simple and
// CID-keyed, whose text is HIH in Latin Modern Roman, at 30 points.
func TestCFFFonts(t *testing.T) {
	for _, name := range []string{"type1c", "cidtype0c"} {
		doc, err := Open(sample(name))
		require.NoError(t, err, name)
		img := doc.Pages[0].RenderImage(4)
		top, bottom := darkRows(img)
		h := bottom - top + 1
		assert.InDelta(t, 4*0.683*30, h, 4, "%s: the cap height of the font", name)
		assert.Equal(t, 5, darkRuns(img, top+h/4), "%s: the stems of HIH", name)
		runs := 5
		for y := top + h/3; y < bottom-h/3; y++ {
			runs = min(runs, darkRuns(img, y))
		}
		assert.Equal(t, 3, runs, "%s: the bars of the letters H", name)
	}
}

// TestFax tests an image with the CCITT encoding: a checkerboard of 2x2.
func TestFax(t *testing.T) {
	doc, err := Open(sample("fax"))
	require.NoError(t, err)
	img := doc.Pages[0].RenderImage(1)
	assertColor(t, img, 25, 25, black, "top left")
	assertColor(t, img, 75, 25, white, "top right")
	assertColor(t, img, 25, 75, white, "bottom left")
	assertColor(t, img, 75, 75, black, "bottom right")
}

func TestOpen(t *testing.T) {
	_, err := Open(sample("none"))
	assert.Error(t, err)
	_, err = OpenFS(os.DirFS("testdata"), "samples/none.pdf")
	assert.Error(t, err)
	doc, err := OpenFS(os.DirFS("testdata"), "samples/fax.pdf")
	require.NoError(t, err)
	assert.Equal(t, 1, doc.NumPages())
	data, err := os.ReadFile(sample("fax"))
	require.NoError(t, err)
	doc, err = Read(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, math32.Vec2(100, 100), doc.Pages[0].Size())
}

// TestRenderFit tests that a page is scaled to fit in a box, centered.
func TestRenderFit(t *testing.T) {
	doc, err := NewDocument(makePDF(100, 50, "1 0 0 rg 0 0 100 50 re f", "<< >>"))
	require.NoError(t, err)
	size := math32.Vec2(200, 200)
	pc := paint.NewPainter(size)
	doc.Pages[0].RenderFit(pc, math32.B2(100, 100, 200, 200))
	img := rasterx.New(size).Render(pc.RenderDone()).Image()
	assertColor(t, img, 102, 150, red, "the left of the page")
	assertColor(t, img, 197, 127, red, "the top right of the page")
	assert.Zero(t, rgbaAt(img, 150, 120).A, "above the page")
	assert.Zero(t, rgbaAt(img, 150, 180).A, "below the page")
	assert.Zero(t, rgbaAt(img, 90, 150).A, "left of the box")
}

// TestBrokenXref tests that the objects of a file whose cross-reference
// table has wrong offsets, or none, are found.
func TestBrokenXref(t *testing.T) {
	data := makePDF(100, 100, "1 0 0 rg 0 0 100 100 re f", "<< >>")
	xref := bytes.LastIndex(data, []byte("xref\n0 "))
	trailer := bytes.LastIndex(data, []byte("trailer"))
	require.Positive(t, xref)
	broken := string(data[:xref]) + "xref\n0 5\n0000000000 65535 f \n0000000020 00000 n \n0000000030 00000 n \n0000000040 00000 n \n0000000050 00000 n \n" + string(data[trailer:])
	assertColor(t, renderPDF(t, []byte(broken)), 50, 50, red, "the page")

	// object streams, without the offset of the cross-reference stream
	data, err := os.ReadFile(sample("cidtype0c"))
	require.NoError(t, err)
	doc, err := NewDocument(data[:bytes.LastIndex(data, []byte("startxref"))])
	require.NoError(t, err)
	top, bottom := darkRows(doc.Pages[0].RenderImage(4))
	assert.Greater(t, bottom-top, 70, "the text is drawn")
}

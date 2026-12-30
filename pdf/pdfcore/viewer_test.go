// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdfcore

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/pdf"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// twoPages returns a PDF document with two pages: a red square,
// and a blue one.
func twoPages() []byte {
	var b bytes.Buffer
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	b.WriteString("%PDF-1.7\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 /MediaBox [0 0 200 100] >>")
	obj("<< /Type /Page /Parent 2 0 R /Contents 5 0 R >>")
	obj("<< /Type /Page /Parent 2 0 R /Contents 6 0 R >>")
	for _, c := range []string{"1 0 0 rg 20 20 60 60 re f", "0 0 1 rg 120 20 60 60 re f"} {
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(c), c))
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, x)
	return b.Bytes()
}

func TestViewer(t *testing.T) {
	doc, err := pdf.NewDocument(twoPages())
	require.NoError(t, err)
	b := core.NewBody()
	vw := NewViewer(b).SetDocument(doc)
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(vw.MakeToolbar)
	})
	core.AssertRender(t, b, "viewer", core.Locked(b, func() {
		assert.Equal(t, 2, vw.NumPages())
		vw.PreviousPage()
		assert.Equal(t, 0, vw.Page)
		vw.NextPage()
		vw.NextPage()
		assert.Equal(t, 1, vw.Page)
	}))
}

// TestPages tests that the pages of a document are in a column, no wider than
// the widget, that those in view and next to them are rendered to images, and
// that it scrolls to a page and is zoomed.
func TestPages(t *testing.T) {
	doc, err := pdf.NewDocument(twoPages()) // of 200 by 100 points
	require.NoError(t, err)
	for range 2 {
		doc.Pages = append(doc.Pages, doc.Pages...)
	}
	b := core.NewBody()
	fr := core.NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.Set(units.Dp(216), units.Dp(150))
		s.Max = s.Min
		s.Overflow.Y = styles.OverflowAuto
	})
	pp := NewPages(fr).SetDocument(doc)
	box := func(i int) *pageBox { return pp.Child(i).(*pageBox) }
	rendered := func(i int) func() {
		return func() {
			assert.Eventually(t, func() bool {
				b.AsyncLock()
				defer b.AsyncUnlock()
				return box(i).hasImage() && !pp.IsRendering()
			}, 5*time.Second, time.Millisecond)
		}
	}
	var width int
	core.RenderImage(b, rendered(1), core.Locked(b, func() {
		require.Equal(t, 8, pp.NumChildren())
		dp := b.Styles.UnitContext.Dots(units.UnitDp)
		sz := box(0).dots()
		width = sz.X
		assert.LessOrEqual(t, float32(sz.X), 200*dp+1, "in the width of the widget")
		assert.InDelta(t, sz.X, 2*sz.Y, 2)
		assert.True(t, box(0).hasImage())
		assert.True(t, box(1).hasImage())
		assert.Nil(t, box(7).image, "out of view")
		r, g, bl, _ := box(0).image.At(sz.X/4, sz.Y/2).RGBA()
		assert.Equal(t, [3]uint32{0xffff, 0, 0}, [3]uint32{r, g, bl})
		assert.True(t, pp.ScrollToPage(7))
		assert.False(t, pp.ScrollToPage(8))
	}), rendered(7), core.Locked(b, func() {
		assert.True(t, box(7).IsVisible())
		assert.True(t, box(7).hasImage())
		fr.ScrollDimToStart(math32.Y, int(box(4).Geom.Pos.Total.Y)+width/4)
	}), rendered(4), core.Locked(b, func() {
		pp.UpdateZoom(2)
	}), rendered(4), core.Locked(b, func() {
		assert.InDelta(t, 2*width, box(0).dots().X, 2)
		assert.InDelta(t, width/2, float32(fr.Geom.ContentBBox.Min.Y)-box(4).Geom.Pos.Total.Y, 4, "still at the middle of the page")
	}))
	r, g, bl, _ := renderPage(doc.Pages[1], image.Pt(400, 200)).At(300, 100).RGBA()
	assert.Equal(t, [3]uint32{0, 0, 0xffff}, [3]uint32{r, g, bl})
}

// TestPagesLarge tests that a page that is too large for an image is
// rendered in the scene.
func TestPagesLarge(t *testing.T) {
	doc, err := pdf.NewDocument(twoPages())
	require.NoError(t, err)
	doc.Pages = doc.Pages[:1]
	b := core.NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300)); s.Max = s.Min })
	fr := core.NewFrame(b)
	fr.Styler(func(s *styles.Style) { s.Grow.Set(1, 1); s.Overflow.Set(styles.OverflowAuto) })
	pp := NewPages(fr).SetDocument(doc).SetZoom(60)
	var center image.Point
	img := core.RenderImage(b, core.Locked(b, func() {
		pb := pp.Child(0).(*pageBox)
		sz := pb.dots()
		require.Greater(t, sz.X*sz.Y, maxPageDots)
		// the red square is from 0.1 to 0.4 of the width, and 0.2 to 0.8 of the height
		fr.ScrollDimToStart(math32.X, pb.Geom.Pos.Content.ToPoint().X+sz.X/4)
		fr.ScrollDimToStart(math32.Y, pb.Geom.Pos.Content.ToPoint().Y+sz.Y/2)
		center = pb.Geom.ContentBBox.Min.Add(pb.Geom.ContentBBox.Max).Div(2)
	}), core.Locked(b, func() { assert.Nil(t, pp.Child(0).(*pageBox).image) }))
	r, g, bl, _ := img.At(center.X, center.Y).RGBA()
	assert.Equal(t, [3]uint32{0xffff, 0, 0}, [3]uint32{r, g, bl})
}

// TestPagesOpen tests opening a file, scrolled to its start, and zooming in
// and out.
func TestPagesOpen(t *testing.T) {
	file := filepath.Join(t.TempDir(), "two.pdf")
	require.NoError(t, os.WriteFile(file, twoPages(), 0o644))
	b := core.NewBody()
	fr := core.NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.Set(units.Dp(216), units.Dp(100))
		s.Max = s.Min
		s.Overflow.Set(styles.OverflowAuto)
	})
	pp := NewPages(fr)
	require.NoError(t, pp.Open(core.Filename(file)), "before it is shown")
	b.AddTopBar(func(bar *core.Frame) { core.NewToolbar(bar).Maker(pp.MakeToolbar) })
	core.RenderImage(b, core.Locked(b, func() {
		assert.Error(t, pp.Open("none.pdf"))
	}), core.Locked(b, func() {
		require.Equal(t, 2, pp.NumChildren())
		pp.ScrollToPage(1)
		pp.ZoomIn()
		assert.InDelta(t, 1.25, pp.Zoom, 0.001)
		pp.ZoomOut()
		assert.InDelta(t, 1, pp.Zoom, 0.001)
	}), core.Locked(b, func() {
		assert.False(t, pp.Child(0).(*pageBox).IsVisible())
		require.NoError(t, pp.Open(core.Filename(file)))
	}), core.Locked(b, func() {
		assert.True(t, pp.Child(0).(*pageBox).IsVisible())
	}))
}

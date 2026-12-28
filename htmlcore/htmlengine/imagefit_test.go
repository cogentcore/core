// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestImageFitStable tests that an image in a box sized by it (as a table
// cell or an inline block) keeps its size when it is laid out again (it
// shrank by 5% on each layout, as the logo at the top of an email did, as
// it was shown), and that a fixed max-width limits its size.
func TestImageFitStable(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 530, 80))))
	img := func(style string) string {
		return `<img id="i" style="` + style + `" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `">`
	}
	for _, src := range []string{
		`<div style="width: 300px"><table><tr><td>` + img("") + `</td></tr></table></div>`,
		`<center><table style="width: auto"><tr><td><a style="display: inline-block" href="x">` +
			img("max-width: 265px; width: auto; height: auto; display: block") + `</a></td></tr></table></center>`,
	} {
		bd := core.NewBody()
		require.NoError(t, ReadHTMLString(NewContext(), bd, src))
		var im *core.WidgetBase
		bd.WalkDown(func(k tree.Node) bool {
			if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "i" {
				im = wb
			}
			return tree.Continue
		})
		require.NotNil(t, im)
		core.RenderImage(bd, func() {}, func() {
			bd.AsyncLock()
			defer bd.AsyncUnlock()
			dp := bd.Styles.UnitContext.Dots(units.UnitDp)
			first := im.Geom.Size.Actual.Total
			assert.LessOrEqual(t, first.X, 300*dp+1, "no wider than its box or max-width")
			assert.Greater(t, first.X, 250*dp, "nearly as wide")
			for range 4 {
				bd.Scene.LayoutScene()
			}
			assert.Equal(t, first, im.Geom.Size.Actual.Total, "the same size after layouts")
		})
	}
}

// TestImageMaxPercentInTable tests that an image of a fixed width and a
// max-width of 100% (a responsive image) in a table cell is narrowed to fit
// the table, and the cell with it, as in CSS, where its min-content width
// is nothing: as the ad of width="970" atop a newsletter, in a table of
// 600px, which overflowed it, as wide as the image, and the email scrolled
// sideways.
func TestImageMaxPercentInTable(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 970, 250))))
	src := `<div style="max-width:600px; margin:0 auto;"><table id="table" cellpadding="0" cellspacing="0" style="max-width:600px; width:100%"><tr><td id="cell" style="text-align: center; padding:5px 15px 15px;">
<a href="x"><img id="img" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `" width="970" height="250" style="display:block; max-width:100%; height:auto; margin:0 auto;"></a>
</td></tr></table></div>`
	bd := core.NewBody()
	sc := core.NewFrame(bd)
	sc.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.Set(units.Dp(700), units.Dp(500))
		s.Max.Set(units.Dp(700), units.Dp(500))
		s.Overflow.Set(styles.OverflowAuto)
	})
	fr := core.NewFrame(sc)
	fr.Styler(func(s *styles.Style) { s.Direction = styles.Column; s.Grow.Set(1, 0) })
	require.NoError(t, ReadHTMLString(NewContext(), fr, src))
	byID := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				byID[id] = wb
			}
		}
		return tree.Continue
	})
	table, cell, img := byID["table"], byID["cell"], byID["img"]
	require.NotNil(t, table)
	require.NotNil(t, cell)
	require.NotNil(t, img)
	core.RenderImage(bd, func() {}, func() {
		bd.AsyncLock()
		defer bd.AsyncUnlock()
		dp := bd.Styles.UnitContext.Dots(units.UnitDp)
		tw := table.Geom.Size.Actual.Total.X
		assert.LessOrEqual(t, tw, 601*dp, "the table")
		assert.LessOrEqual(t, cell.Geom.Size.Actual.Total.X, tw, "the cell within it")
		isz := img.Geom.Size.Actual.Content
		assert.InDelta(t, cell.Geom.Size.Actual.Content.X, isz.X, 1, "the image as wide as the cell")
		assert.InDelta(t, isz.X*250/970, isz.Y, 1.5, "with its aspect")
		assert.False(t, sc.HasScroll[0], "no scrolling sideways")
	})
}

// TestImageBlockAutoInWideCell tests an image of a newsletter in a table:
// a block image of width: auto !important (over its width="550") and
// max-width: 100%, in a cell of width="1456" in a table of width 100% in a
// column of 550px. The width of the cell is its preferred width, narrowed
// to fit the table, as in CSS (it widened the table to 1456px), and the
// image is as wide as its image, up to its max-width, with its aspect
// ratio (it filled the cell, at the height of its image: stretched).
func TestImageBlockAutoInWideCell(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1100, 780))))
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	img := `<img id="i" width="550" height="390" src="` + uri + `" style="display:block; height:auto; width:auto !important; max-width:100% !important; margin:0 auto">`
	for _, tc := range []struct {
		name, src string
		maxW      float32 // the most width of the image, in px
	}{
		{"cell", `<div style="max-width:550px"><table width="100%"><tr><td></td><td id="cell" width="1456" style="text-align:center"><a style="display:block" href="x">` + img + `</a></td><td></td></tr></table></div>`, 550},
		{"wide", `<div style="width:1600px">` + strings.Replace(img, "max-width:100% !important;", "", 1) + `</div>`, 1100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bd := core.NewBody()
			sc := core.NewFrame(bd)
			sc.Styler(func(s *styles.Style) {
				s.Direction = styles.Column
				s.Min.Set(units.Dp(800), units.Dp(600))
				s.Max.Set(units.Dp(800), units.Dp(600))
				s.Overflow.Set(styles.OverflowAuto)
			})
			require.NoError(t, ReadHTMLString(NewContext(), sc, tc.src))
			byID := func(id string) *core.WidgetBase {
				var w *core.WidgetBase
				sc.WalkDown(func(k tree.Node) bool {
					if wb := core.AsWidget(k); wb != nil && wb.Property("id") == id {
						w = wb
					}
					return tree.Continue
				})
				return w
			}
			im := byID("i")
			require.NotNil(t, im)
			core.RenderImage(bd, func() {}, func() {
				bd.AsyncLock()
				defer bd.AsyncUnlock()
				dp := bd.Styles.UnitContext.Dots(units.UnitDp)
				sz := im.Geom.Size.Actual.Total.DivScalar(dp)
				assert.LessOrEqual(t, sz.X, tc.maxW+1, "within its max-width or as wide as its image")
				assert.Greater(t, sz.X, 0.9*tc.maxW, "nearly as wide")
				assert.InDelta(t, 780.0/1100.0, sz.Y/sz.X, 0.01, "its aspect ratio")
				if cell := byID("cell"); cell != nil {
					assert.LessOrEqual(t, cell.Geom.Size.Actual.Total.X/dp, float32(551), "the cell fits its table")
				}
			})
		})
	}
}

// TestPercentImageWidth tests the size of images of a percentage width, up
// to a max-width, in containers of a set width and those sized by the image:
// they are as in browsers, with the aspect ratio of the image unless its
// height is set.
func TestPercentImageWidth(t *testing.T) {
	var pb bytes.Buffer
	require.NoError(t, png.Encode(&pb, image.NewRGBA(image.Rect(0, 0, 300, 150))))
	src := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pb.Bytes())
	block := `<div style="width:400px">%s</div>`
	inline := `<div style="width:400px"><div style="display:inline-block">%s</div></div>`
	cell := `<table width="400" cellpadding="0" cellspacing="0"><tr><td>%s</td><td>some text</td></tr></table>`
	for _, tt := range []struct {
		in, attrs string
		w, h      float32
	}{
		{block, `width="200" height="200" style="width:100%;max-width:200px"`, 200, 200},
		{block, `style="width:100%;max-width:200px"`, 200, 100},
		{block, `style="width:100%;max-width:600px"`, 400, 200},
		{block, `style="width:100%"`, 400, 200},
		{block, `style="width:50%;max-width:100%"`, 200, 100},
		{block, `style="width:100%;max-width:50%"`, 200, 100},
		{block, `style="width:10%;min-width:100px;max-width:200px"`, 100, 50},
		{block, `style="width:10%;min-width:100px"`, 100, 50},
		{inline, `style="width:100%;max-width:200px"`, 200, 100},
		{inline, `style="width:100%"`, 300, 150},
		{cell, `style="width:100%;max-width:200px"`, 200, 100},
		{cell, `height="75" style="width:100%;max-width:150px"`, 150, 75},
	} {
		b := core.NewBody()
		b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(700), units.Dp(400)) })
		require.NoError(t, ReadHTMLString(NewContext(), b, fmt.Sprintf(tt.in, `<img src="`+src+`" `+tt.attrs+`>`)))
		core.RenderImage(b, core.Locked(b, func() {
			n := 0
			for w := range b.AllWidgets() {
				if im, ok := w.(*core.Image); ok {
					n++
					dp := im.Styles.UnitContext.Dots(units.UnitDp)
					sz := im.Geom.Size.Actual.Content.DivScalar(dp)
					assert.InDelta(t, tt.w, sz.X, 1.5, "width of %s in %s", tt.attrs, tt.in)
					assert.InDelta(t, tt.h, sz.Y, 1.5, "height of %s in %s", tt.attrs, tt.in)
				}
			}
			assert.Equal(t, 1, n)
		}))
	}
}

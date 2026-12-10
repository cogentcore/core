// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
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

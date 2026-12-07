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

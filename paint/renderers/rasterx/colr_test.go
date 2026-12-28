// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rasterx_test

import (
	"image"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"cogentcore.org/core/base/goscript"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	. "cogentcore.org/core/paint/renderers/rasterx"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/shaped/shapers/shapedgt"
	"cogentcore.org/core/text/text"
	"github.com/stretchr/testify/assert"
)

// notoColorEmoji returns the data of the COLRv1 Noto Color Emoji font,
// skipping the test if it is not installed.
func notoColorEmoji(t testing.TB) []byte {
	t.Helper()
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		"/Library/Fonts/NotoColorEmoji-Regular.ttf",
		filepath.Join(home, "Library/Fonts/NotoColorEmoji-Regular.ttf"),
		"/usr/share/fonts/google-noto-color-emoji-fonts/Noto-COLRv1.ttf",
		"/usr/share/fonts/noto/NotoColorEmoji.ttf",
		"/system/fonts/NotoColorEmoji.ttf",
	} {
		if b, err := os.ReadFile(p); err == nil {
			return b
		}
	}
	t.Skip("the COLRv1 Noto Color Emoji font is not installed")
	return nil
}

// colrEmojis are emojis drawn by the tests: faces with gradients,
// flags, multi-layer and composite (skin tones, ZWJ sequences) ones,
// and glyphs with scales around a center.
var colrEmojis = []string{
	"😀", "😍", "🥳", "😎", "🤩", "😱",
	"🇺🇸", "🇯🇵", "🇬🇧", "🇧🇷", "🏳️‍🌈", "🇰🇷",
	"👍🏽", "👋🏿", "👩‍👩‍👧‍👦", "🧑🏻‍🤝‍🧑🏾", "🌈", "🔥",
	"🌠", "🎑", "☠", "🦜", "🍕", "🌍",
}

// renderColrEmojis draws colrEmojis in a grid of cells of the
// given size, with only the Noto Color Emoji font available,
// so the system emoji font (Apple Color Emoji on macOS) is not used.
func renderColrEmojis(t *testing.T, cell float32, cols int) (*image.RGBA, []*shaped.Lines) {
	pc, all := drawEmojis(notoColorEmoji(t), "NotoColorEmoji.ttf", cell, cols)
	return renderPainter(t, pc), all
}

// drawEmojis draws colrEmojis in a grid of cells of the given size,
// using only the given font.
func drawEmojis(data []byte, name string, cell float32, cols int) (*paint.Painter, []*shaped.Lines) {
	return drawEmojisScaled(data, name, cell, cols, 1)
}

// drawEmojisScaled draws colrEmojis as drawEmojis, with a
// transform that scales them by the given factor.
func drawEmojisScaled(data []byte, name string, cell float32, cols int, scale float32) (*paint.Painter, []*shaped.Lines) {
	return drawEmojisTransform(data, name, cell, cols, scale, math32.Scale2D(scale, scale))
}

// drawEmojisTransform draws colrEmojis as drawEmojis, with the given
// transform, in an image whose size is scaled by the given factor.
func drawEmojisTransform(data []byte, name string, cell float32, cols int, scale float32, xf math32.Matrix2) (*paint.Painter, []*shaped.Lines) {
	sh := shapedgt.NewShaperWithFonts([]fs.FS{fstest.MapFS{name: {Data: data}}})
	uc := units.Context{}
	uc.Defaults()
	tsty := text.NewStyle()
	tsty.ToDots(&uc)
	tsty.FontSize.Dots = cell * 0.75
	sty := rich.NewStyle()
	rows := (len(colrEmojis) + cols - 1) / cols
	pc := newPainter(scale*cell*float32(cols), scale*cell*float32(rows))
	pc.Paint.Transform = xf
	var all []*shaped.Lines
	for i, e := range colrEmojis {
		tx := rich.NewText(sty, []rune(e))
		lns := sh.WrapLines(tx, sty, tsty, math32.Vec2(cell*2, cell*2))
		x, y := float32(i%cols)*cell, float32(i/cols)*cell
		pc.DrawText(lns, math32.Vec2(x+cell*0.06, y+cell*0.06))
		all = append(all, lns)
	}
	return pc, all
}

// TestColrEmojis draws emojis from the COLRv1 Noto Color Emoji font.
func TestColrEmojis(t *testing.T) {
	const cell, cols = 64, 6
	img, lns := renderColrEmojis(t, cell, cols)
	imagex.Assert(t, img, "colr-emojis")
	for i, ln := range lns {
		run := ln.Lines[0].Runs[0].(*shapedgt.Run)
		assert.Equal(t, "Noto Color Emoji", run.Face.Describe().Family, colrEmojis[i])
		for _, g := range run.Glyphs {
			_, ok := run.Face.GlyphDataColor(g.GlyphID)
			assert.True(t, ok, colrEmojis[i])
		}
		// each cell has many colored pixels
		x, y := (i%cols)*cell, (i/cols)*cell
		colored := 0
		for py := y; py < y+cell; py++ {
			for px := x; px < x+cell; px++ {
				c := img.RGBAAt(px, py)
				if c != colors.White {
					colored++
				}
			}
		}
		assert.Greater(t, colored, cell*cell/8, colrEmojis[i])
	}
	// known colors: the grinning face is yellow in the middle of its forehead
	// and the US flag has its blue canton at the top left
	c := img.RGBAAt(cell/2, cell/4)
	assert.Greater(t, int(c.R), 200)
	assert.Greater(t, int(c.G), 150)
	assert.Less(t, int(c.B), 100)
	c = img.RGBAAt(cell/5, cell+cell*2/5)
	assert.Less(t, int(c.R), 100)
	assert.Greater(t, int(c.B), 100)
}

// TestColrEmojisTransformed tests drawing emojis with a transform that
// scales them, which draws them as vectors at the scaled size (uncached).
func TestColrEmojisTransformed(t *testing.T) {
	const cell, cols = 64, 6
	img, _ := renderColrEmojis(t, cell, cols)
	pc, _ := drawEmojisScaled(notoColorEmoji(t), "NotoColorEmoji.ttf", cell/2, cols, 2)
	simg := renderPainter(t, pc)
	imagex.Assert(t, simg, "colr-emojis-scaled")
	for i, e := range colrEmojis {
		cr := image.Rect(0, 0, cell, cell).Add(image.Pt((i%cols)*cell, (i/cols)*cell))
		best := math.Inf(1)
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				best = min(best, cellDiff(img, simg, cr, dx, dy))
			}
		}
		// the text is laid out at half the size, and then positioned to
		// subpixels, which shifts fine detail (flag stripes) by half a pixel
		assert.Less(t, best, 10.0, e)
	}
}

// TestColrEmojisChrome compares the emojis to a reference image drawn by
// Chrome, which renders COLRv1 glyphs (with Skia), if it is in testdata:
// testdata/colr-chrome.png is a screenshot (384x256, device scale 1) of a page
// with the same font file as a web font, drawing each emoji at 48px in an
// absolutely positioned div at (col*64+3.84, row*64+3.84) with line-height 1:
//
//	chrome --headless --force-device-scale-factor=1 --allow-file-access-from-files \
//		--screenshot=colr-chrome.png --window-size=384,256 file:///path/colr.html
//
// Each cell is compared at the best alignment within 12 pixels, as
// the baselines of the two layouts differ slightly.
func TestColrEmojisChrome(t *testing.T) {
	ref, _, err := imagex.Open("testdata/colr-chrome.png")
	if err != nil {
		t.Skip("no Chrome reference image in testdata")
	}
	const cell, cols = 64, 6
	img, _ := renderColrEmojis(t, cell, cols)
	for i, e := range colrEmojis {
		cr := image.Rect(0, 0, cell, cell).Add(image.Pt((i%cols)*cell, (i/cols)*cell))
		best, bx, by := cellDiff(img, ref, cr, 0, 0), 0, 0
		for dy := -12; dy <= 12; dy++ {
			for dx := -6; dx <= 6; dx++ {
				if d := cellDiff(img, ref, cr, dx, dy); d < best {
					best, bx, by = d, dx, dy
				}
			}
		}
		t.Logf("%s mean difference %.2f at offset %d,%d", e, best, bx, by)
		assert.Less(t, best, 4.0, e)
	}
}

// cellDiff returns the mean absolute difference per channel (0-255)
// between img and ref in the given rectangle, with ref offset by dx, dy.
func cellDiff(img *image.RGBA, ref image.Image, r image.Rectangle, dx, dy int) float64 {
	sum, n := 0.0, 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !image.Pt(x+dx, y+dy).In(ref.Bounds()) {
				continue
			}
			c := img.RGBAAt(x, y)
			rr, rg, rb, _ := ref.At(x+dx, y+dy).RGBA()
			sum += math.Abs(float64(c.R)-float64(rr>>8)) + math.Abs(float64(c.G)-float64(rg>>8)) + math.Abs(float64(c.B)-float64(rb>>8))
			n += 3
		}
	}
	if n == 0 {
		return math.Inf(1)
	}
	return sum / float64(n)
}

// BenchmarkEmojis draws colrEmojis at 48px with the COLR glyphs of Noto Color
// Emoji, its SVG glyphs, and the sbix bitmap glyphs of Apple Color Emoji,
// with the glyph caches cleared each time (uncached) or not.
func BenchmarkEmojis(b *testing.B) {
	noto := notoColorEmoji(b)
	apple, _ := os.ReadFile("/System/Library/Fonts/Apple Color Emoji.ttc")
	fonts := []struct {
		name, file string
		data       []byte
		svg        bool
	}{
		{"COLR", "NotoColorEmoji.ttf", noto, false},
		{"SVG", "NotoColorEmoji.ttf", noto, true},
		{"Bitmap", "AppleColorEmoji.ttc", apple, false},
	}
	for _, f := range fonts {
		if f.data == nil {
			continue
		}
		for _, cached := range []bool{false, true} {
			nm := f.name + "/uncached"
			if cached {
				nm = f.name + "/cached"
			}
			b.Run(nm, func(b *testing.B) {
				SetNoColrGlyphs(f.svg)
				defer SetNoColrGlyphs(false)
				pc, _ := drawEmojis(f.data, f.file, 64, 6)
				items := pc.RenderDone()
				rs := New(pc.Size).(*Renderer)
				ResetGlyphCaches()
				rs.Render(items)
				b.ResetTimer()
				for range b.N {
					if !cached {
						ResetGlyphCaches()
					}
					rs.Render(items)
				}
				b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N*len(colrEmojis)), "µs/emoji")
			})
		}
	}
}

// TestGlyphImagesTransformed tests drawing bitmap (sbix) and SVG emoji
// glyphs with transforms: scaled by 2, which draws them at the scaled size,
// and rotated by 180 degrees.
func TestGlyphImagesTransformed(t *testing.T) {
	const cell, cols = 64, 6
	noto := notoColorEmoji(t)
	apple, _ := os.ReadFile("/System/Library/Fonts/Apple Color Emoji.ttc")
	fonts := []struct {
		name, file string
		data       []byte
		svg        bool
	}{
		{"svg", "NotoColorEmoji.ttf", noto, true},
		{"bitmap", "AppleColorEmoji.ttc", apple, false},
	}
	for _, f := range fonts {
		t.Run(f.name, func(t *testing.T) {
			if f.data == nil {
				t.Skip("Apple Color Emoji is not installed")
			}
			if f.svg {
				goscript.Skip(t, "SVG glyphs use the text shaper of the web, which needs a browser canvas")
			}
			SetNoColrGlyphs(f.svg)
			defer SetNoColrGlyphs(false)
			pc, _ := drawEmojis(f.data, f.file, cell, cols)
			img := renderPainter(t, pc)
			imagex.Assert(t, img, "glyph-images-"+f.name)

			pc, _ = drawEmojisScaled(f.data, f.file, cell/2, cols, 2)
			simg := renderPainter(t, pc)
			imagex.Assert(t, simg, "glyph-images-"+f.name+"-scaled")

			sz := img.Bounds().Size()
			rot := math32.Rotate2DAround(math32.Pi, math32.Vec2(float32(sz.X)/2, float32(sz.Y)/2))
			pc, _ = drawEmojisTransform(f.data, f.file, cell, cols, 1, rot)
			rimg := renderPainter(t, pc)
			imagex.Assert(t, rimg, "glyph-images-"+f.name+"-rotated")
			// the rotated image, rotated back
			back := image.NewRGBA(rimg.Bounds())
			for y := range sz.Y {
				for x := range sz.X {
					back.SetRGBA(x, y, rimg.RGBAAt(sz.X-1-x, sz.Y-1-y))
				}
			}
			for i, e := range colrEmojis {
				cr := image.Rect(0, 0, cell, cell).Add(image.Pt((i%cols)*cell, (i/cols)*cell))
				best, rbest := math.Inf(1), math.Inf(1)
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						best = min(best, cellDiff(img, simg, cr, dx, dy))
						rbest = min(rbest, cellDiff(img, back, cr, dx, dy))
					}
				}
				// rotated images are resampled bilinearly, which blurs
				// fine detail (flag stripes) a little
				assert.Less(t, best, 10.0, "scaled "+e)
				assert.Less(t, rbest, 14.0, "rotated "+e)
			}
		})
	}
}

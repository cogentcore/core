// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

// katexCSS has the rules of the style sheet of KaTeX that the tests need.
const katexCSS = `<style>.katex-html, .katex-display, .katex-display > .katex { display: block }
.katex-display > .katex > .katex-html { position: relative }
.tag { position: absolute; right: 0 }
.base { display: inline-block; position: relative; white-space: nowrap; width: min-content }
.strut { display: inline-block }
.vlist-t { display: inline-table; table-layout: fixed }
.vlist-r { display: table-row }
.vlist { display: table-cell; vertical-align: bottom; position: relative }
.vlist > span { display: block; height: 0; position: relative }
.vlist > span > span { display: inline-block }
.vlist > span > .pstrut { overflow: hidden; width: 0 }
.vlist-t2 { margin-right: -2px }
.vlist-s { display: table-cell; min-width: 2px; width: 2px }
.mfrac > span > span { text-align: center }
.mfrac .frac-line { display: inline-block; width: 100%; border-bottom-style: solid }
.svg-align svg { position: absolute; width: 100%; height: inherit }</style>`

// katexFraction is a fraction of x over yyyy, as made by KaTeX.
const katexFraction = `<span class="mfrac"><span class="vlist-t vlist-t2"><span class="vlist-r"><span class="vlist" style="height:1.1076em;">` +
	`<span style="top:-2.314em;"><span class="pstrut" style="height:3em;"></span><span class="mord">yyyy</span></span>` +
	`<span style="top:-3.23em;"><span class="pstrut" style="height:3em;"></span><span class="frac-line" style="border-bottom-width:0.04em;"></span></span>` +
	`<span style="top:-3.677em;"><span class="pstrut" style="height:3em;"></span><span class="mord">x</span></span>` +
	`</span><span class="vlist-s">&#8203;</span></span><span class="vlist-r"><span class="vlist" style="height:0.8804em;"><span></span></span></span></span></span>`

func TestKatex(t *testing.T) {
	src := katexCSS + `<div style="width: 400px; font-size: 20px"><span class="katex-display"><span class="katex"><span class="katex-html">` +
		`<span class="base" id="frac"><span class="strut" style="height:1.988em;vertical-align:-0.8804em;"></span>` + katexFraction + `</span>` +
		`<span class="base" id="after"><span class="strut" style="height:0.43em;"></span><span class="mord">x</span></span>` +
		`<span class="tag" id="tag"><span class="strut" style="height:1.988em;vertical-align:-0.8804em;"></span><span class="mord">1</span></span>` +
		`</span></span></span></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		frac, after, tag := ws["frac"].This.(*MathBox), ws["after"].This.(*MathBox), ws["tag"].This.(*MathBox)
		assert.Empty(t, frac.Children) // it has no widgets for its elements
		em := frac.Styles.Font.Size.Dots
		base := frac.Baseline()
		assert.InDelta(t, 1.1076*em, base, 0.3*float64(em))

		// the denominator, line, and numerator, relative to the baseline
		items := frac.laid.items
		if !assert.Len(t, items, 3) {
			return
		}
		den, line, num := items[0], items[1], items[2]
		textBase := func(it mathItem) float32 { return it.pos.Y + it.lines.Lines[0].Offset.Y }
		assert.InDelta(t, 0.686*em, textBase(den), 0.1)
		assert.InDelta(t, -0.677*em, textBase(num), 0.1)
		assert.InDelta(t, -0.23*em, line.pos.Y+line.size.Y, 0.1*float64(em))

		// the line is as wide as the fraction, in which the numerator is centered
		width := func(it mathItem) float32 { return it.lines.Lines[0].Bounds.Size().X }
		assert.InDelta(t, width(den), line.size.X, 0.1)
		assert.InDelta(t, (width(den)-width(num))/2, num.pos.X+num.lines.Lines[0].Offset.X, 0.1)
		assert.InDelta(t, width(den), frac.laid.width, 0.1)

		// all of them are on the same baseline, and the number is at the end
		baseline := func(mb *MathBox) float32 { return mb.Geom.Pos.Total.Y + mb.Baseline() }
		assert.InDelta(t, baseline(frac), baseline(after), 1)
		assert.InDelta(t, baseline(frac), baseline(tag), 1)
		outer := core.AsWidget(tag.Parent.(core.Widget))
		assert.Greater(t, tag.Geom.Pos.Total.X, after.Geom.Pos.Total.X+after.Geom.Size.Actual.Total.X)
		assert.LessOrEqual(t, tag.Geom.Pos.Total.X+tag.Geom.Size.Actual.Total.X, outer.Geom.Pos.Total.X+outer.Geom.Size.Actual.Total.X+1)
	})
}

// TestKatexOther tests that what is not made of the elements that KaTeX uses
// has widgets for its elements.
func TestKatexOther(t *testing.T) {
	widgetsByID(t, katexCSS+`<span class="katex"><span class="katex-html"><span class="base" id="b"><img id="i" width="10" height="10"></span></span></span>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.IsType(t, &core.Frame{}, ws["b"].This)
			assert.NotNil(t, ws["i"])
		})
}

func TestProgress(t *testing.T) {
	src := `<progress id="none"></progress><progress id="half" value="30" max="60"></progress><progress id="over" value="3"></progress>
<meter id="meter" value="6" min="2" max="10"></meter><meter id="low" value="1" low="3" max="10" high="8" optimum="9"></meter>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		for id, want := range map[string]float32{"half": 0.5, "over": 1, "meter": 0.5, "low": 0.1} {
			assert.InDelta(t, want, ws[id].This.(*ProgressBox).value, 0.001, id)
		}
		size := ws["half"].Geom.Size.Actual.Total
		assert.InDelta(t, 10, size.X/size.Y, 0.2)
		assert.Equal(t, meterLowColor, ws["low"].This.(*ProgressBox).fill.At(0, 0))
	})
}

// TestFlexAutoMargins tests that the auto margins of flex items take the
// extra space of the container (as a loading bar at the end of a toolbar).
func TestFlexAutoMargins(t *testing.T) {
	src := `<div style="display: flex; width: 300px; height: 60px; align-items: center"><div id="a" style="width: 50px; height: 20px"></div>
<div id="b" style="margin-left: auto; width: 50px; height: 20px"></div></div>
<div style="display: flex; width: 300px; height: 60px"><div id="c" style="margin: auto; width: 50px; height: 20px"></div></div>
<div style="display: flex; flex-direction: column; width: 300px; height: 60px"><div id="d" style="margin-top: auto; height: 20px"></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		rel := func(id string) math32.Vector2 {
			return ws[id].Geom.RelPos.DivScalar(dp).Round()
		}
		assert.Equal(t, math32.Vec2(0, 20), rel("a"))
		assert.Equal(t, math32.Vec2(250, 20), rel("b"))
		assert.Equal(t, math32.Vec2(125, 20), rel("c"))
		assert.Equal(t, math32.Vec2(0, 40), rel("d"))
	})
}

// TestNestedSVG tests that an svg without a view box shows the svg that is
// in it, in all of its size (as the icons of the buttons of tohtml).
func TestNestedSVG(t *testing.T) {
	src := `<svg id="s" style="width: 20px; height: 20px; fill: red"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 -960 960 960"><path d="M0-960h960V0H0z"/></svg></svg>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		sv := ws["s"].This.(*core.SVG)
		assert.Equal(t, math32.Vec2(0, -960), sv.SVG.Root.ViewBox.Min)
		assert.Equal(t, math32.Vec2(960, 960), sv.SVG.Root.ViewBox.Size)
		assert.Len(t, sv.SVG.Root.Children, 1)
	})
}

// TestSVGCurrentColor tests that the fill of the current color from a style
// sheet is the color of what the svg is in (as the arrows of a tree).
func TestSVGCurrentColor(t *testing.T) {
	src := `<style>svg { fill: currentColor }</style><p style="color: red"><svg id="s" width="20" height="20" viewBox="0 0 10 10"><path d="M0 0h10v10H0z"/></svg></p>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		sv := ws["s"].This.(*core.SVG)
		assert.Equal(t, "currentColor", sv.SVG.Root.Properties["fill"])
	})
}

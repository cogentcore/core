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

// mathJaxCSS has the rules of the style sheets of MathJax that the tests
// need, with characters of a given size, for versions 4 and 3 (of which the
// characters are of ::before).
const mathJaxCSS = `<style>
mjx-container { font-size: 20px }
mjx-container[display] { display: block; text-align: center }
mjx-math { display: inline-block; line-height: 0; text-align: left }
mjx-math[width="full"], mjx-mtable[width="full"] { width: 100% }
mjx-mi, mjx-mo, mjx-mrow, mjx-script, mjx-c, mjx-box, mjx-sqrt { display: inline-block }
mjx-surd { display: inline-block; vertical-align: top }
mjx-c { width: 0; padding: 0.5em 0.6em 0.1em 0 }
mjx-c.v3 { width: auto; padding: 0 }
mjx-c.v3::before { display: block; width: 0; content: "x"; padding: 0.5em 0.6em 0.1em 0 }
mjx-frac { display: inline-block; vertical-align: .04em; padding: 0 .22em }
mjx-num, mjx-den { display: block; text-align: center }
mjx-nstrut { display: inline-block; height: .217em; width: 0; vertical-align: -.217em }
mjx-dstrut { display: inline-block; height: .726em; width: 0 }
mjx-dbox { display: block; font-size: 5% }
mjx-dtable { display: inline-table; width: 100% }
mjx-dtable > * { font-size: 2000% }
mjx-line { display: block; box-sizing: border-box; min-height: 1px; height: .06em; border-top: .06em solid; margin: .18em -.1em; overflow: hidden }
mjx-row { display: table-row }
mjx-row > * { display: table-cell }
mjx-mtable { display: inline-block; text-align: center; vertical-align: .25em; position: relative }
mjx-table { display: inline-block; vertical-align: -.5ex }
mjx-table > mjx-itable { vertical-align: middle }
mjx-itable { display: inline-table }
mjx-mtr { display: table-row }
mjx-mtd { display: table-cell; text-align: center }
mjx-labels { position: absolute; left: 0; top: 0; min-width: 100% }
mjx-labels > mjx-itable { position: absolute; top: 0 }
mjx-stretchy-v { display: inline-block; text-align: center }
mjx-ext { display: block; box-sizing: border-box; height: 100%; width: .333em; border: 0.1px solid transparent }
mjx-spacer { display: block }
mjx-mark { display: inline-block; height: 0 }
</style>`

func TestMathJax(t *testing.T) {
	c := `<mjx-c>x</mjx-c>`
	cc := func(n string) string { return `<mjx-mi>` + n + `</mjx-mi>` }
	formula := func(id, src string) string {
		return `<div><mjx-container jax="CHTML"><mjx-math id="` + id + `">` + src + `</mjx-math></mjx-container></div>`
	}
	frac := `<mjx-frac><mjx-num><mjx-nstrut></mjx-nstrut>` + cc(c) + `</mjx-num><mjx-dbox><mjx-dtable><mjx-line></mjx-line>` +
		`<mjx-row><mjx-den><mjx-dstrut></mjx-dstrut>` + cc(c) + cc(c) + `</mjx-den></mjx-row></mjx-dtable></mjx-dbox></mjx-frac>`
	src := mathJaxCSS + `<div style="width: 400px">` +
		formula("chars", cc(c)+`<mjx-script style="vertical-align: 0.4em">`+cc(c)+`</mjx-script>`) +
		formula("v3", cc(`<mjx-c class="v3"></mjx-c>`)) +
		formula("frac", frac) +
		formula("rows", `<mjx-box><mjx-row><mjx-base>`+c+`</mjx-base></mjx-row><mjx-row><mjx-under>`+c+`</mjx-under></mjx-row></mjx-box>`) +
		formula("bar", `<mjx-stretchy-v style="height: 4em; vertical-align: -1.75em"><mjx-ext><mjx-spacer>|</mjx-spacer></mjx-ext><mjx-mark></mjx-mark></mjx-stretchy-v>`) +
		formula("nan", `<mjx-mtable><mjx-table><mjx-itable><mjx-mtr style="height: NaNem"><mjx-mtd>`+c+`</mjx-mtd></mjx-mtr></mjx-itable></mjx-table></mjx-mtable>`) +
		`<mjx-container jax="CHTML" display="true"><mjx-math id="tag" width="full"><mjx-mtable width="full"><mjx-table><mjx-itable><mjx-mtr><mjx-mtd>` + c +
		`</mjx-mtd></mjx-mtr></mjx-itable></mjx-table><mjx-labels><mjx-itable style="right: 0px"><mjx-mtr><mjx-mtd>` + c + `</mjx-mtd></mjx-mtr></mjx-itable></mjx-labels></mjx-mtable></mjx-math></mjx-container></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		get := func(id string) (*MathBox, float32) {
			mb, ok := ws[id].This.(*MathBox)
			if !assert.True(t, ok, id) {
				t.FailNow()
			}
			assert.Empty(t, mb.Children, id) // it has no widgets for its elements
			return mb, mb.Styles.Font.Size.Dots
		}
		const tol = 0.05
		// texts returns the starts of the baselines of the texts, and boxes
		// those that are filled
		texts := func(mb *MathBox) (at []math32.Vector2, boxes []mathItem) {
			for _, it := range mb.laid.items {
				if it.lines == nil {
					boxes = append(boxes, it)
					continue
				}
				at = append(at, it.pos.Add(it.lines.Lines[0].Offset))
			}
			return
		}

		// characters are of the size of their padding, on the baseline
		mb, em := get("chars")
		at, _ := texts(mb)
		assert.InDelta(t, 1.2*em, mb.laid.width, tol)
		assert.InDelta(t, 0.9*em, mb.laid.ascent, tol)
		assert.InDelta(t, 0.1*em, mb.laid.descent, tol)
		if assert.Len(t, at, 2) {
			assert.InDelta(t, 0, at[0].Y, tol)
			assert.InDelta(t, 0.6*em, at[1].X, tol)
			assert.InDelta(t, -0.4*em, at[1].Y, tol)
		}

		mb, em = get("v3")
		at, _ = texts(mb)
		assert.InDelta(t, 0.6*em, mb.laid.width, tol)
		assert.InDelta(t, 0.5*em, mb.laid.ascent, tol)
		assert.Len(t, at, 1)

		// the line of a fraction is on the axis, with the numerator
		// centered over it and the denominator under it
		mb, em = get("frac")
		at, boxes := texts(mb)
		if assert.Len(t, at, 3) && assert.Len(t, boxes, 1) {
			line := boxes[0]
			assert.InDelta(t, (1.2+0.44)*em, mb.laid.width, tol)
			assert.InDelta(t, 1.4*em, line.size.X, tol)
			assert.InDelta(t, -0.25*em, line.pos.Y+line.size.Y/2, 0.05*float64(em))
			assert.InDelta(t, (0.22+0.3)*em, at[0].X, tol)
			assert.InDelta(t, line.pos.Y-(0.18+0.217)*em, at[0].Y, tol)
			assert.InDelta(t, 0.22*em, at[1].X, tol)
			assert.Greater(t, at[1].Y, line.pos.Y+0.18*em)
			assert.InDelta(t, at[1].Y, at[2].Y, tol)
		}

		// rows that are not in a table have the baseline of the first
		mb, em = get("rows")
		at, _ = texts(mb)
		if assert.Len(t, at, 2) {
			assert.InDelta(t, 0, at[0].Y, tol)
			assert.InDelta(t, 0.6*em, at[1].Y, tol)
		}

		// a stretched character is cut to its height
		mb, em = get("bar")
		assert.InDelta(t, 2.25*em, mb.laid.ascent, tol)
		assert.InDelta(t, 1.75*em, mb.laid.descent, tol)
		if assert.Len(t, mb.laid.items, 1) {
			clip := mb.laid.items[0].clip
			assert.InDelta(t, -2.25*em, clip.Min.Y, 1)
			assert.InDelta(t, 1.75*em, clip.Max.Y, 1)
		}

		mb, em = get("nan") // (as scripts can make)
		assert.InDelta(t, 0.6*em, mb.laid.ascent+mb.laid.descent, tol)

		// a numbered equation is as wide as the page, with the number at
		// the end
		mb, em = get("tag")
		at, _ = texts(mb)
		assert.InDelta(t, 400*dp, mb.laid.width, 1)
		if assert.Len(t, at, 2) {
			assert.InDelta(t, (400*dp-0.6*em)/2, at[0].X, 1)
			assert.InDelta(t, 400*dp-0.6*em, at[1].X, 1)
		}
	})
}

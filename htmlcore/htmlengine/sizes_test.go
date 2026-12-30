// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

// widgetsByID reads the given HTML and returns the widgets of its elements
// with ids, by id, after it is rendered.
func widgetsByID(t *testing.T, src string, fun func(ws map[string]*core.WidgetBase, dp float32)) {
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	ws := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				ws[id] = wb
			}
		}
		return tree.Continue
	})
	core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		fun(ws, bd.Styles.UnitContext.Dots(units.UnitDp))
	}))
}

// TestTableContentWidth tests that a table (with the automatic layout) is at
// least as wide as its cells need to be, over its width (as an infobox with
// a photo wider than it), and that one with the fixed layout keeps its
// width.
func TestTableContentWidth(t *testing.T) {
	widgetsByID(t, `<table id="auto" style="width: 100px"><tr><td><div style="width: 150px; height: 10px"></div></td><td><div style="width: 150px; height: 10px"></div></td></tr></table>`+
		`<table id="narrow" style="width: 100px"><tr><td>a</td></tr></table>`+
		`<table id="fixed" style="width: 100px; table-layout: fixed"><tr><td><div style="width: 150px; height: 10px"></div></td></tr></table>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.GreaterOrEqual(t, ws["auto"].Geom.Size.Actual.Total.X, 300*dp, "as wide as its cells")
			assert.InDelta(t, 100*dp, ws["narrow"].Geom.Size.Actual.Total.X, 8, "its width (with its spacing), for narrower cells")
			assert.InDelta(t, 100*dp, ws["fixed"].Geom.Size.Actual.Total.X, 8, "the fixed layout keeps its width")
		})
}

// TestWidthMaxWidth tests a fixed width with a max-width: a percentage
// max-width (as max-width: 100%) does not make the box fill its parent (as
// percentage bars did), and a smaller fixed one applies.
func TestWidthMaxWidth(t *testing.T) {
	widgetsByID(t, `<div style="width: 400px"><div id="bar" style="width: 100px; max-width: 100%; height: 10px; background: green"></div>`+
		`<div id="smaller" style="width: 100px; max-width: 60px; height: 10px; background: green"></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 100*dp, ws["bar"].Geom.Size.Actual.Total.X, 2)
			assert.InDelta(t, 60*dp, ws["smaller"].Geom.Size.Actual.Total.X, 2)
		})
}

// TestVisibilityHidden tests that an element with visibility: hidden (as
// closed menus, which are over the page) and the elements in it are not
// rendered and get no events (not even a box that scrolls), and keep their
// space.
func TestVisibilityHidden(t *testing.T) {
	widgetsByID(t, `<div id="menu" style="visibility: hidden; overflow: auto; height: 50px"><p id="item"><a href="/a">Recent changes</a></p></div><p id="after">after</p>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			for _, id := range []string{"menu", "item"} {
				assert.Zero(t, ws[id].Styles.Opacity, id)
				// no abilities, and no events (but the children that are
				// visible get them; see TestVisibleInHidden)
				hidden := abilities.Defaults               // (inherited by the visible ones)
				hidden.SetFlag(false, abilities.Translate) // as all of the page
				hidden.SetFlag(true, abilities.NoPointerEvents)
				assert.Equal(t, hidden, ws[id].Styles.Abilities, id)
			}
			assert.Greater(t, ws["after"].Geom.Pos.Total.Y, ws["menu"].Geom.Pos.Total.Y+40*dp, "it keeps its space")
		})
}

// TestBoxShadowColor tests that a CSS box shadow has its color (as a line
// under a toolbar, a shadow of 1px without blur, which was half as opaque as
// in core, so very faint).
func TestBoxShadowColor(t *testing.T) {
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, `<div style="padding: 20px"><div id="bar" style="width: 100px; height: 20px; box-shadow: 0 4px 0 0 rgb(200, 0, 0)"></div></div>`))
	var bar *core.WidgetBase
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "bar" {
			bar = wb
		}
		return tree.Continue
	})
	var bb image.Rectangle
	img := core.RenderImage(bd, func() {}, core.Locked(bd, func() { bb = bar.Geom.TotalBBox }))
	r, g, b, _ := img.At(bb.Min.X+10, bb.Max.Y+1).RGBA()
	assert.Equal(t, [3]uint32{200, 0, 0}, [3]uint32{r >> 8, g >> 8, b >> 8}, "below the box, in its color")
}

// TestPseudoBox tests ::before and ::after that are boxes without text (as a
// line under a title, an absolute ::after of 1px at the bottom of the title
// bar, and icons with masks): they are rendered with their background,
// position, size, and mask.
func TestPseudoBox(t *testing.T) {
	icon := `url('data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 20 20"><rect width="20" height="20" fill="%23000"/></svg>')`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, `<style>.bar { position: relative; width: 200px; height: 40px } .bar::after { content: ""; position: absolute; left: 0; right: 0; bottom: 0; height: 2px; background-color: rgb(162, 169, 177) }`+
		`.icon::before { content: ""; display: inline-block; width: 20px; height: 20px; background-color: rgb(0, 0, 200); mask-image: `+icon+` } .text::after { content: "text" }</style>`+
		`<div class="bar" id="bar">Title</div><p class="icon" id="icon">x</p><p class="text">plain </p>`))
	var bar, ic *core.WidgetBase
	texts := 0
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			switch wb.Property("id") {
			case "bar":
				bar = wb
			case "icon":
				ic = wb
			}
		}
		if tx, ok := k.(*core.Text); ok && tx.Text == "plain text" {
			texts++
		}
		return tree.Continue
	})
	require.NotNil(t, bar)
	require.NotNil(t, ic)
	var bb, ib image.Rectangle
	img := core.RenderImage(bd, func() {}, core.Locked(bd, func() { bb, ib = bar.Geom.TotalBBox, ic.Geom.TotalBBox }))
	r, g, b, _ := img.At(bb.Min.X+50, bb.Max.Y-1).RGBA()
	assert.Equal(t, [3]uint32{162, 169, 177}, [3]uint32{r >> 8, g >> 8, b >> 8}, "the line at the bottom")
	r, g, b, _ = img.At(ib.Min.X+5, ib.Min.Y+(ib.Dy()/2)).RGBA()
	assert.Equal(t, [3]uint32{0, 0, 200}, [3]uint32{r >> 8, g >> 8, b >> 8}, "the icon")
	assert.Equal(t, 1, texts, "the text of a pseudo-element with text is in the text of its element")
}

// TestBackgroundImage tests background images (as icons in a sprite and
// repeated chevrons): an image placed at an offset (as in a sprite) and
// repeated on one axis, and its url() in a linked style sheet, which is
// relative to the style sheet.
func TestBackgroundImage(t *testing.T) {
	// a 4x4 image: red on its top half, blue on its bottom half
	img := `<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"><rect width="4" height="2" fill="red"/><rect y="2" width="4" height="2" fill="blue"/></svg>`
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "css"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "css", "icon.svg"), []byte(img), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "css", "style.css"), []byte(`#sprite { background: url(icon.svg) 0 -2px repeat-x }`), 0644))
	ctx := NewContext()
	ctx.PageURL = "file://" + dir + "/page.html"
	ctx.GetURL = func(u string) (*http.Response, error) {
		pu, _ := url.Parse(u)
		b, err := os.ReadFile(pu.Path)
		if err != nil {
			return &http.Response{StatusCode: 404, Status: "404", Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Request: &http.Request{URL: pu}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	}
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(ctx, bd, `<link rel="stylesheet" href="css/style.css"><div id="sprite" style="width: 40px; height: 20px"></div>`))
	var sp *core.WidgetBase
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "sprite" {
			sp = wb
		}
		return tree.Continue
	})
	require.NotNil(t, sp)
	var bb image.Rectangle
	rendered := core.RenderImage(bd, func() {}, core.Locked(bd, func() { bb = sp.Geom.TotalBBox }))
	at := func(x, y int) [3]uint32 {
		r, g, b, _ := rendered.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	dp := int(sp.Styles.UnitContext.Dots(units.UnitDp) + 0.5)
	assert.Equal(t, [3]uint32{0, 0, 255}, at(1, 0), "the bottom half of the image, moved up by the offset")
	assert.Equal(t, [3]uint32{0, 0, 255}, at(30*dp, 0), "repeated on x")
	assert.Equal(t, [3]uint32{255, 255, 255}, at(1, 10*dp), "not repeated on y")
}

// TestTableFixedLayout tests a table with the fixed layout and col widths
// (as the diffs of revisions): the cells are in their columns (the colgroup
// is not a cell), with the widths of the columns, and the long lines in them
// do not make them wider; the marker text of an empty cell, from its
// ::before, is shown.
func TestTableFixedLayout(t *testing.T) {
	long := strings.Repeat("word ", 200)
	widgetsByID(t, `<style>.m::before { content: attr(data-marker) }</style><div style="width: 500px"><table id="t" style="table-layout: fixed; width: 100%"><colgroup><col style="width: 2%"> <col style="width: 48%"> <col style="width: 2%"> <col style="width: 48%"></colgroup>`+
		`<tr><td colspan="2" id="ot">old</td><td colspan="2" id="nt">new</td></tr>`+
		`<tr><td class="m" id="m" data-marker="−"></td><td id="a">`+long+`</td><td class="m" data-marker="+"></td><td id="b">b</td></tr></table></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			tw := ws["t"].Geom.Size.Actual.Total.X
			assert.InDelta(t, 500*dp, tw, float64(4*dp), "the width of the table")
			assert.InDelta(t, 0.48*tw, ws["a"].Geom.Size.Actual.Total.X, float64(8*dp), "48% (the long line wraps), less the spacing")
			assert.Less(t, ws["m"].Geom.Size.Actual.Total.X, 0.05*tw, "2%")
			assert.InDelta(t, ws["nt"].Geom.Pos.Total.X, ws["m"].Geom.Pos.Total.X+0.5*tw, float64(6*dp), "the titles span two columns each")
			text := ""
			ws["m"].WalkDown(func(k tree.Node) bool {
				if tx, ok := k.(*core.Text); ok {
					text += tx.Text
				}
				return tree.Continue
			})
			assert.Contains(t, text, "−", "the marker of the empty cell")
		})
}

// TestUniqueNames tests that the names of the children of each widget are
// unique, as tree updates require (the inspector crashed with a duplicate
// name of the fillers of a grid, and an id can be on more than one
// element of a page).
func TestUniqueNames(t *testing.T) {
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, `<div style="display: grid; grid-template-areas: 'a a b' 'c . .'"><div style="grid-area: a">a</div><div style="grid-area: c">c</div></div>`+
		`<p id="dup">one</p><p id="dup">two</p><style>.e::before { content: "x" }</style><div><span class="e"></span><span class="e"></span></div>`))
	bd.WalkDown(func(k tree.Node) bool {
		names := map[string]bool{}
		for _, c := range k.AsTree().Children {
			name := c.AsTree().Name
			assert.False(t, names[name], "duplicate name %q in %s", name, k.AsTree().Path())
			names[name] = true
		}
		return tree.Continue
	})
}

// TestTableShortRows tests that a row of a table with fewer cells than the
// table has columns leaves the rest of its row empty (as a header row with
// fewer cells than the columns), so that the cells of the next row are in
// the next row, also below cells with row spans.
func TestTableShortRows(t *testing.T) {
	widgetsByID(t, `<table><tr><th rowspan="3" id="date">Date</th><th colspan="3">Participants</th></tr>`+
		`<tr><th id="p1">A</th><th id="p2">B</th></tr><tr><th id="s1">a</th><th id="s2">b</th></tr>`+
		`<tr><td>1</td><td id="d1">x</td><td>y</td><td>z</td></tr></table>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			cell := func(id string) image.Point { return ws[id].Geom.Cell }
			assert.Equal(t, image.Pt(1, 1), cell("p1"))
			assert.Equal(t, image.Pt(2, 1), cell("p2"))
			assert.Equal(t, image.Pt(1, 2), cell("s1"), "in its own row, beside the row span")
			assert.Equal(t, image.Pt(1, 3), cell("d1"))
		})
}

// TestWrapRowInBlock tests that a flex row that wraps, in a block in a flex
// item (as social icons in a footer), is as wide as its content on one line
// when there is room (it was a column of one icon).
func TestWrapRowInBlock(t *testing.T) {
	icon := `<li><a href="#" style="display: inline-flex; width: 24px; height: 24px"></a></li>`
	widgetsByID(t, `<div style="display: flex; justify-content: space-between; width: 800px"><nav>legal links</nav>`+
		`<div style="display: flex; flex-wrap: wrap; gap: 32px"><nav><ul id="icons" style="display: flex; flex-wrap: wrap; gap: 16px; list-style: none; margin: 0; padding: 0">`+
		strings.Repeat(icon, 5)+`</ul></nav><button>English</button></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			ic := ws["icons"].Geom.Size.Actual.Total
			assert.Greater(t, ic.X, 5*24*dp, "the icons in one row")
			assert.Less(t, ic.Y, 30*dp)
		})
}

// TestTableSpanFixedWidth tests that a cell that spans columns, with a fixed
// width, in a table narrower than its content (as a column of names in a
// wide table of data) shrinks with its columns, as in Chrome: its row was
// wider than the others, which made the page wider than its window.
func TestTableSpanFixedWidth(t *testing.T) {
	notes := strings.Repeat("Notes about the donations of the party. ", 20)
	widgetsByID(t, `<div style="width: 500px"><table id="table"><tr><th id="party" colspan="2" style="width:150px">Party</th><th id="amount">Amount</th><th id="notes">Notes</th></tr>`+
		`<tr><td style="width: 2px; background-color: blue"></td><td id="name">New Zealand National Party</td><td>$1</td><td id="note">`+notes+`</td></tr></table></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			right := func(id string) float32 {
				g := ws[id].Geom
				return g.Pos.Total.X + g.Size.Actual.Total.X
			}
			assert.InDelta(t, right("name"), right("party"), 1, "the party cell over its columns")
			assert.InDelta(t, right("note"), right("notes"), 1)
			assert.LessOrEqual(t, ws["table"].Geom.Size.Actual.Total.X, 500*dp+2)
		})
}

// TestMaxWidthNarrower tests that a block with a max-width that is wider
// than its parent, and long text in it, is as wide as its parent (as a page
// container, which was its max-width, wider than the window, after the
// window was widened).
func TestMaxWidthNarrower(t *testing.T) {
	text := strings.Repeat("The text of the footer of the page. ", 40)
	widgetsByID(t, `<div id="outer" style="width: 800px"><div id="container" style="max-width: 1000px; margin: 0 auto; padding: 0 24px; box-sizing: border-box">`+
		`<div><footer><ul><li id="text">`+text+`</li></ul></footer></div></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 800*dp, ws["container"].Geom.Size.Actual.Total.X, 1)
			assert.LessOrEqual(t, ws["text"].Geom.Size.Actual.Total.X, 800*dp)
		})
	// in a grid with areas, with the text in an area over both columns
	widgetsByID(t, `<style>.inner { display: grid; column-gap: 24px; grid-template: min-content 1fr min-content / 196px minmax(0, 1fr); `+
		`grid-template-areas: "notice notice" "start content" "footer footer" }</style>`+
		`<div id="outer" style="width: 800px"><div id="container" style="max-width: 1000px; margin: 0 auto; padding: 0 24px; box-sizing: border-box">`+
		`<div class="inner"><div style="grid-area: notice">notice</div><div style="grid-area: start">start</div><main style="grid-area: content">content</main>`+
		`<div style="grid-area: footer"><footer><ul><li id="text">`+text+`</li></ul></footer></div></div></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 800*dp, ws["container"].Geom.Size.Actual.Total.X, 2)
			assert.LessOrEqual(t, ws["text"].Geom.Size.Actual.Total.X, 800*dp)
		})
}

// TestScrollContentWidth tests that a box that scrolls in width, in a flex
// row, is as wide as its content when there is room (as a scrolling list of
// the chapters of a video, which was not shown), and narrower, scrolling its
// content, when there is not.
func TestScrollContentWidth(t *testing.T) {
	item := `<li style="flex-shrink: 0; display: flex"><button style="padding: 8px 16px"><span style="display: block">Review changes</span></button></li>`
	page := func(width string) string {
		return `<div style="display: flex; justify-content: center; gap: 8px; width: ` + width + `">` +
			`<div id="chapters" style="min-width: 0"><div id="viewport" style="overflow-x: auto"><ul id="list" style="gap: 12px; width: max-content; margin: 0 auto; padding: 0; list-style: none; display: flex">` +
			item + item + item + `</ul></div></div><button>play</button></div>`
	}
	widgetsByID(t, page("1000px"), func(ws map[string]*core.WidgetBase, dp float32) {
		list := ws["list"].Geom.Size.Actual.Total.X
		assert.Greater(t, list, 300*dp)
		assert.InDelta(t, list, ws["chapters"].Geom.Size.Actual.Total.X, 1, "as wide as its content")
	})
	widgetsByID(t, page("200px"), func(ws map[string]*core.WidgetBase, dp float32) {
		assert.Less(t, ws["chapters"].Geom.Size.Actual.Total.X, 200*dp, "narrowed to fit")
		assert.True(t, core.AsFrame(ws["viewport"].This).HasScroll[math32.X], "its content scrolls")
	})
	// a button that hides its overflow, in a flex item, is as wide as its
	// label (as chapter buttons, which were empty pills)
	widgetsByID(t, `<div style="display: flex; width: 600px"><button id="button" style="padding: 8px 16px; overflow: hidden"><span id="label" style="display: block">Review changes</span></button></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.Greater(t, ws["button"].Geom.Size.Actual.Total.X, ws["label"].Geom.Size.Actual.Total.X+30*dp)
		})
}

// TestWidthMaxContent tests a width of max-content (as the track of a
// ticker, a grid of items in one row in a box that hides its overflow): it
// is as wide as its content on one line, over the width of its parent, and
// its items are not wrapped.
func TestWidthMaxContent(t *testing.T) {
	item := `<li style="display: grid; overflow-wrap: anywhere; border-right: 1px solid gray"><a href="#" style="padding: 24px">repo forked from someone-somewhere</a></li>`
	widgetsByID(t, `<div style="width: 400px; overflow: hidden"><ul id="track" style="width: max-content; display: grid; grid-auto-flow: column; margin: 0; padding: 0; list-style: none">`+
		strings.Replace(item, "<li ", `<li id="first" `, 1)+item+item+`</ul></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			first := ws["first"].Geom.Size.Actual.Total
			assert.Greater(t, first.X, 200*dp, "an item on one line")
			assert.Less(t, first.Y, 80*dp)
			assert.Greater(t, ws["track"].Geom.Size.Actual.Total.X, 3*200*dp, "over the width of its parent")
		})
}

// TestTransformZeroScale tests that an element that a transform scales to
// nothing is not shown (as a progress bar over the label of the current
// chapter button of a video, before it plays), and that a later transform
// that does not undoes that.
func TestTransformZeroScale(t *testing.T) {
	widgetsByID(t, `<style>.bar { transform: scaleX(0) } .bar.on { transform: scaleX(1) }</style>`+
		`<div id="off" class="bar">a</div><div id="on" class="bar on">b</div><div id="both" style="transform: translateY(-50%) scale(0, 1)">c</div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.Equal(t, float32(0), ws["off"].Styles.Opacity)
			assert.Equal(t, float32(1), ws["on"].Styles.Opacity)
			assert.Equal(t, float32(0), ws["both"].Styles.Opacity)
		})
}

// TestGridStack tests a grid whose children are all in its first cell (as a
// counter with a hidden copy of its value under it, which keeps its width):
// they are over each other, not in rows.
func TestGridStack(t *testing.T) {
	widgetsByID(t, `<div style="font-size: 40px"><span id="value" style="display: inline-grid">`+
		`<span style="grid-area: 1 / 1; opacity: 0">225M+</span><span style="grid-area: 1 / 1">225M+</span></span></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.Less(t, ws["value"].Geom.Size.Actual.Total.Y, 60*dp, "one line high")
			assert.Greater(t, ws["value"].Geom.Size.Actual.Total.X, 80*dp, "with its value shown")
		})
	// the copy that is not shown is last (as names stacked so in cards,
	// which were hidden)
	widgetsByID(t, `<p id="name" style="display: grid"><span id="shown" style="grid-area: 1 / 1">hyprwm / Hyprland</span>`+
		`<span id="copy" style="grid-area: 1 / 1; opacity: 0">hyprwm / Hyprland</span></p>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.Equal(t, 0, core.AsFrame(ws["name"].This).StackTop, "the copy that is shown")
		})
}

// TestAspectRatio tests the aspect-ratio property: the height of a box
// follows its width (as feature illustrations, which were as high as their
// content), unless its height is set, and its content can make it higher.
func TestAspectRatio(t *testing.T) {
	widgetsByID(t, `<div style="width: 400px"><div id="box" style="aspect-ratio: 16 / 15; position: relative"><div id="child" style="height: 100%"></div></div>`+
		`<div id="set" style="aspect-ratio: 2; height: 50px"></div><div id="tall" style="aspect-ratio: 4"><div style="height: 300px"></div></div>`+
		`<div id="border" style="aspect-ratio: 1; box-sizing: border-box; padding: 20px; width: 100px"></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			box := ws["box"].Geom.Size.Actual.Total
			assert.InDelta(t, 400*dp, box.X, 1)
			assert.InDelta(t, 375*dp, box.Y, 2, "from its width")
			assert.InDelta(t, 375*dp, ws["child"].Geom.Size.Actual.Total.Y, 2, "a percentage of that height")
			assert.InDelta(t, 50*dp, ws["set"].Geom.Size.Actual.Total.Y, 1, "its height")
			assert.GreaterOrEqual(t, ws["tall"].Geom.Size.Actual.Total.Y, 300*dp, "its content")
			b := ws["border"].Geom.Size.Actual.Total
			assert.InDelta(t, b.X, b.Y, 1, "of its border box")
		})
}

// TestContainerUnits tests the container query units (cqw, cqh), of the size
// of the nearest container (container-type: size or inline-size), as
// screenshots whose width is a min() of calc()s of the width and height of
// their container, which were empty boxes.
func TestContainerUnits(t *testing.T) {
	widgetsByID(t, `<div style="width: 400px"><div id="container" style="container-type: size; aspect-ratio: 16 / 15; position: relative">`+
		`<div style="display: flex; padding: 10px"><div id="half" style="width: 50cqw; height: 10px"></div></div>`+
		`<div id="content" style="inline-size: min(calc(100cqw - 32px), calc((100cqh - 64px) * 984 / 840)); aspect-ratio: 984 / 840"></div></div>`+
		`<div style="container-type: inline-size; width: 200px"><div id="inline" style="width: 50cqw; height: 50cqh"></div></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 375*dp, ws["container"].Geom.Size.Actual.Total.Y, 2)
			assert.InDelta(t, 200*dp, ws["half"].Geom.Size.Actual.Total.X, 2, "50% of the width of its container, not of its parent")
			// min(400 - 32, (375 - 64) * 984 / 840 = 364.3)
			content := ws["content"].Geom.Size.Actual.Total
			assert.InDelta(t, 364.3*dp, content.X, 3, "of the height of its container")
			assert.InDelta(t, 364.3*840/984*dp, content.Y, 3)
			assert.InDelta(t, 100*dp, ws["inline"].Geom.Size.Actual.Total.X, 2)
		})
}

// TestKeepContainerSizes tests that the containers of a page that is read
// again with the sizes of those of its last reading (see
// [Context.KeepContainerSizes]) style the elements in them for those sizes
// before they are laid out, not for the viewport, as panels of font-size:
// 1cqw, which were shown much larger each time that the scripts of the page
// changed it.
func TestKeepContainerSizes(t *testing.T) {
	src := `<div style="container-type: inline-size; width: 200px"><div id="text" style="font-size: 10cqw">text</div></div>`
	ctx := NewContext()
	doc, err := ParseHTML(ctx, strings.NewReader(src))
	require.NoError(t, err)
	fontSize := func(bd *core.Body) float32 {
		var size float32
		bd.WalkDown(func(k tree.Node) bool {
			if wb := core.AsWidget(k); wb != nil && wb.Property("id") == "text" {
				size = wb.Styles.Font.Size.Dots
			}
			return tree.Continue
		})
		return size
	}
	bd := core.NewBody()
	require.NoError(t, ReadDocument(ctx, bd, doc))
	var want float32
	core.RenderImage(bd, func() {}, core.Locked(bd, func() { want = fontSize(bd) }))
	require.NotZero(t, want)

	again := ctx.NewPage()
	again.KeepContainerSizes(ctx)
	bd2 := core.NewBody()
	require.NoError(t, ReadDocument(again, bd2, doc))
	bd2.StyleTree() // before it is laid out
	assert.InDelta(t, want, fontSize(bd2), 0.5, "10% of the width of its container, before it is laid out")
}

// TestSVGHeightAspect tests that an svg with a height and no width is as
// wide as the aspect ratio of its view box makes it (as logos, which were as
// wide as their container).
func TestSVGHeightAspect(t *testing.T) {
	widgetsByID(t, `<div style="display: flex; width: 800px"><svg id="logo" viewBox="0 0 400 94" style="height: 32px"><rect width="400" height="94"/></svg></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			sz := ws["logo"].Geom.Size.Actual.Content
			assert.InDelta(t, 32*dp, sz.Y, 1)
			assert.InDelta(t, 32*400/94.0*dp, sz.X, 2)
		})
}

// TestSVGEmHeightAspect tests that an svg in a heading with a height in em
// and width: auto is as wide as its height and view box make it, before the
// text (as quotation marks before headlines, which were as wide as the
// headline, above it).
func TestSVGEmHeightAspect(t *testing.T) {
	widgetsByID(t, `<div style="width: 400px"><h4 id="h" style="font-size: 20px; margin: 0"><svg id="q" viewBox="0 0 22 14" style="height: 0.7em; width: auto; margin-right: 4px"><path d="M0 0h22v14H0z"/></svg><span id="t">Trump is angry</span></h4></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			sz := ws["q"].Geom.Size.Actual.Content
			assert.InDelta(t, 14*dp, sz.Y, 1)
			assert.InDelta(t, 22*dp, sz.X, 2)
		})
}

// TestVisibilityInherit tests that visibility: inherit overrides a
// visibility of hidden (as panels that a script shows with visibility:
// inherit, over the hidden of their class).
func TestVisibilityInherit(t *testing.T) {
	widgetsByID(t, `<style>.p { visibility: hidden }</style><div><div id="shown" class="p" style="visibility: inherit">a</div><div id="hidden" class="p">b</div></div>`+
		`<div style="visibility: hidden"><div id="inh" style="visibility: inherit">c</div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.Equal(t, float32(1), ws["shown"].Styles.Opacity)
			assert.Equal(t, float32(0), ws["hidden"].Styles.Opacity)
			assert.Equal(t, float32(0), ws["inh"].Styles.Opacity, "the hidden of its parent")
		})
}

// TestPseudoElementMarked tests that the widget of the box of a
// pseudo-element is marked as one (PseudoElement), as for an app that
// gives the elements their clicks, and that no selector matches it.
func TestPseudoElementMarked(t *testing.T) {
	widgetsByID(t, `<style>.s::before { content: ""; display: inline-block; width: 10px; height: 10px; background: red } [title] { background: blue }</style><div id="s" class="s">text</div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			var kind string
			var box *core.WidgetBase
			ws["s"].WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
				if k := PseudoElement(NodeOf(cw)); k != "" {
					kind, box = k, cwb
				}
				return true
			})
			assert.Equal(t, "before", kind)
			if assert.NotNil(t, box) {
				assert.Equal(t, color.RGBA{255, 0, 0, 255}, colors.AsRGBA(colors.ToUniform(box.Styles.Background)))
			}
			assert.Equal(t, "", PseudoElement(NodeOf(ws["s"].This.(core.Widget))))
		})
}

// TestCalcPercentLength tests a width of a calc() with a percentage and a
// length (as calc(100% - 256px) of a grid, which was taken to be 100%), and
// a max-width of a min() of them, which are computed with the width of the
// parent in the layout.
func TestCalcPercentLength(t *testing.T) {
	widgetsByID(t, `<div style="width: 800px"><div id="calc" style="width: calc(100% - 200px); height: 10px"></div></div>`+
		`<div style="width: 400px"><div id="min" style="max-width: min(100%, 600px)">`+strings.Repeat("text that is long ", 20)+`</div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 600*dp, ws["calc"].Geom.Size.Actual.Total.X, 2)
			assert.LessOrEqual(t, ws["min"].Geom.Size.Actual.Total.X, 400*dp+1)
		})
}

// TestGridPercentTrack tests a grid column of a percentage (as a navigation
// column of 21.5%), with padding, beside a column of wide content: the
// column is that percentage of the grid, which the content beside it does
// not narrow, and the padding is within it (with border-box).
func TestGridPercentTrack(t *testing.T) {
	src := `<div id="grid" style="display: grid; grid-template: min-content / 20% minmax(0, auto); grid-template-areas: 'nav article'; width: 500px">` +
		`<nav id="nav" style="grid-area: nav; padding-left: 24px; box-sizing: border-box"><a href="#">Index</a></nav>` +
		`<article style="grid-area: article; overflow: auto"><pre>` + strings.Repeat("wide content ", 30) + `</pre></article></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.InDelta(t, 100*dp, ws["nav"].Geom.Size.Actual.Total.X, 2, "20% of the grid")
	})
}

// TestGridJustifyItemsStacked tests the items of a grid with justify-items:
// center that are in the same cell (as a logo, and a hidden alternative
// image over it): the one that is shown is as wide as its content, and
// centered in the cell.
func TestGridJustifyItemsStacked(t *testing.T) {
	src := `<div id="grid" style="display: grid; justify-items: center; width: 600px">` +
		`<div id="logo" style="grid-area: 1 / 1"><div style="width: 200px; height: 50px; background: blue"></div></div>` +
		`<div style="grid-area: 1 / 1; opacity: 0; visibility: hidden"><div style="width: 100px; height: 50px"></div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		g, logo := ws["grid"].Geom.TotalBBox, ws["logo"].Geom.TotalBBox
		assert.InDelta(t, 200*dp, float32(logo.Dx()), 2, "as wide as its content")
		assert.InDelta(t, float32(g.Min.X+g.Max.X)/2, float32(logo.Min.X+logo.Max.X)/2, 2, "centered")
	})
}

// TestFlexOrder tests the order property of flex items (as the images of
// stories, before their titles by an order of -1).
func TestFlexOrder(t *testing.T) {
	src := `<div style="display: flex; flex-direction: column; width: 300px"><div id="title" style="height: 20px">Title</div>` +
		`<div id="image" style="order: -1; height: 50px; background: blue"></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.Less(t, ws["image"].Geom.TotalBBox.Min.Y, ws["title"].Geom.TotalBBox.Min.Y, "the image is first")
	})
}

// TestGridRowSpanLastRow tests a grid of auto rows and a last row of 1fr,
// with an item that spans all of its rows (1 / -1) beside the others, all of
// which span columns (as stories, with their image beside their topic and
// title): the rows of the others stay together, and the extra height of the
// image is in the last row; the image is in its columns.
func TestGridRowSpanLastRow(t *testing.T) {
	src := `<div id="card" style="display: grid; grid-template-columns: repeat(12, 1fr); grid-template-rows: repeat(2, auto) 1fr; width: 600px">` +
		`<div id="topic" style="grid-column: 1 / span 8; height: 20px">Congress</div>` +
		`<div id="title" style="grid-column: 1 / span 8; height: 40px">Title</div>` +
		`<div id="image" style="grid-area: 1 / 9 / -1 / span 4; height: 200px; background: blue"></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		topic, title, img, card := ws["topic"].Geom.TotalBBox, ws["title"].Geom.TotalBBox, ws["image"].Geom.TotalBBox, ws["card"].Geom.TotalBBox
		assert.InDelta(t, float32(topic.Max.Y), float32(title.Min.Y), 2, "the title is below the topic")
		assert.Greater(t, img.Min.X, card.Min.X+int(390*dp), "the image is in its columns")
		assert.Equal(t, topic.Min.Y, img.Min.Y, "beside the topic")
	})
}

// TestPercentHeightChain tests heights of 100% in a box of a specified
// height, down to a text field (as a search box): they are of its height,
// and it is not higher, where the text field was as high as the window.
func TestPercentHeightChain(t *testing.T) {
	src := `<form><div id="box" style="height: 48px; position: relative"><div style="height: 100%; display: flex; align-items: center">` +
		`<div style="height: 100%; display: flex; align-items: center"><input id="in" style="height: 100%; box-sizing: border-box; display: block" value="cogent core"></div></div></div></form>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.InDelta(t, 48*dp, float32(ws["box"].Geom.TotalBBox.Dy()), 2, "the box is as high as specified")
		assert.InDelta(t, 48*dp, float32(ws["in"].Geom.TotalBBox.Dy()), 2, "the text field is as high as it")
	})
}

// TestBlockFlexFlowFloats tests a block with a flex-flow of column wrap (for
// a flex display of narrow screens, as the body of a listing page), which
// only applies to flex containers: its floats are laid out, side by side,
// below its centered body of 100% up to a max-width (which is not narrowed
// to its content).
func TestBlockFlexFlowFloats(t *testing.T) {
	src := `<style>figure, section, div { margin: 0; padding: 0 }
		.body { width: 100%; max-width: 600px; margin: 0 auto; box-sizing: border-box }
		.userbody { display: block; flex-flow: column wrap }
		.iw { width: 100%; max-width: 300px; float: left }
		.attrs { float: right; width: 200px }
		#text { clear: left }</style>
		<div style="width: 800px"><section class="body" id="body"><section class="userbody"><figure class="iw" id="iw"><div style="height: 100px">photo</div></figure>
		<div class="attrs" id="attrs"><p>bicycle type</p></div><section id="text">Heybike Explore</section></section></section></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		body, iw, attrs, tx := ws["body"].Geom.TotalBBox, ws["iw"].Geom.TotalBBox, ws["attrs"].Geom.TotalBBox, ws["text"].Geom.TotalBBox
		assert.InDelta(t, 600*dp, float32(body.Dx()), 2, "the body is its max-width")
		assert.InDelta(t, 300*dp, float32(iw.Dx()), 2, "the figure is its max-width")
		assert.Equal(t, iw.Min.Y, attrs.Min.Y, "the floats are side by side")
		assert.Greater(t, attrs.Min.X, iw.Max.X, "at the right")
		assert.GreaterOrEqual(t, tx.Min.Y, iw.Max.Y-1, "the text clears the figure")
	})
}

// TestWebkitTransform tests a -webkit-transform, which is the transform (as
// with which a slider of photos moves its slides, which were all on each
// other).
func TestWebkitTransform(t *testing.T) {
	widgetsByID(t, `<div id="d" style="-webkit-transform: translate(50px, 0)">slide</div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.InDelta(t, 50, ws["d"].Styles.Translate.X.Value, 0.1)
	})
}

// TestFloatOfBlockOfFloats tests a float whose content is a block of floats
// (as breadcrumbs in a header, a floating nav of a list of floating crumbs):
// it is as wide as its floats, side by side, so that the header has one
// line.
func TestFloatOfBlockOfFloats(t *testing.T) {
	src := `<style>* { margin: 0; padding: 0 } ul { list-style: none }
.global-header { background: #eee; height: 1.925em; line-height: 1.925em }
.header-logo { display: block; float: left; margin-top: 3px }
.breadcrumbs-container { float: left; font-size: 0.9375em; min-height: 1.3em; position: relative }
.breadcrumbs { margin-top: 4px; columns: 1 }
.crumb { float: left; line-height: 1.5em; margin: 0 5px 0 0 }
@media (orientation: landscape) { .breadcrumbs { columns: 2; margin-top: 1px } .breadcrumbs .section { break-before: column } }
@media only screen and (min-width: 840px) { .breadcrumbs { columns: 1; margin-top: 4px } }
.userlinks { float: right; font-size: 0.9em }
.user-actions { float: right; margin-left: 5px; margin-top: 5px }
.user-actions li { float: left; line-height: 1.4em; margin-right: 5px }</style>
<div style="width: 1000px"><header class="global-header" id="h"><a class="header-logo" href="/">CL</a>
<nav class="breadcrumbs-container" id="nav"><ul class="breadcrumbs" id="ul">
<li class="crumb" id="c1"><p><a href="/a">boulder</a> <span>&gt;</span></p></li>
<li class="crumb section" id="c2"><p><a href="/b">for sale by owner</a> <span>&gt;</span></p></li>
<li class="crumb" id="c3"><p><a href="/c">bicycles</a></p></li></ul></nav>
<div class="userlinks" id="ul2"><ul class="user-actions"><li><a href="/p">post</a></li><li><a href="/acc">account</a></li></ul></div></header>
<p id="after">reply</p></div>`
	ctx := NewContext()
	ctx.MediaWidth = 1290
	bd := core.NewBody()
	ReadHTMLString(ctx, bd, src)
	ws := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				ws[id] = wb
			}
		}
		return tree.Continue
	})
	core.RenderImage(bd, func() {}, func() {
		// laid out again, as a page is when its scripts change it
		bd.AsyncLock()
		bd.Scene.LayoutScene()
		bd.AsyncUnlock()
		nav, c1, c3, h := ws["nav"].Geom.TotalBBox, ws["c1"].Geom.TotalBBox, ws["c3"].Geom.TotalBBox, ws["h"].Geom.TotalBBox
		assert.Equal(t, c1.Min.Y, c3.Min.Y, "the crumbs are on one line")
		assert.GreaterOrEqual(t, nav.Max.X, c3.Max.X-1, "the nav is as wide as its crumbs")
		assert.Less(t, h.Dy(), 45, "the header is one line")
	})
}

// TestImageNaturalSizeDp tests that an image with no size is its size in
// pixels in CSS px (dp), not in dots, so that it is as large as in browsers
// on a screen with more dots per dp (as photos of listings, which were half
// their size on retina screens).
func TestImageNaturalSizeDp(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 100, 50))))
	src := `<div style="width: 400px"><img id="i" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"></div>`
	// at a zoom of 2, as for a screen of two dots per dp
	ctx := NewContext()
	ctx.Zoom = 2
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(ctx, bd, src))
	var img *core.Image
	bd.WalkDown(func(k tree.Node) bool {
		if im, ok := k.(*core.Image); ok {
			img = im
		}
		return tree.Continue
	})
	require.NotNil(t, img)
	core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		dp := img.Styles.UnitContext.Dots(units.UnitDp)
		assert.Greater(t, dp, float32(1.5))
		assert.InDelta(t, 100*dp, img.Geom.Size.Actual.Content.X, 2, "100 pixels in dp")
	}))
}

// firstElement returns the first element of the given tag in the given HTML.
func firstElement(t *testing.T, src, tag string) *html.Node {
	doc, err := html.Parse(strings.NewReader(src))
	require.NoError(t, err)
	var found *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == tag {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	require.NotNil(t, found)
	return found
}

func TestImageSrcset(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		zoom    float32
		url     string
		density float32
	}{
		{"src is 1x", `<img src="a.png" srcset="b.png 2x">`, 0, "a.png", 1},
		{"src is 1x, 2x screen", `<img src="a.png" srcset="b.png 2x">`, 2, "b.png", 2},
		{"srcset only", `<img srcset="s.png 1x, l.png 2x">`, 0, "s.png", 1},
		{"no descriptor", `<img srcset="s.png">`, 0, "s.png", 1},
		{"commas in url", `<img srcset="a.jpg?w=1,2 1x, b.jpg 2x">`, 0, "a.jpg?w=1,2", 1},
		{"widths and sizes", `<img src="f.jpg" srcset="w300.jpg 300w, w600.jpg 600w, w1200.jpg 1200w" sizes="(max-width: 500px) 100vw, 400px">`, 0, "w600.jpg", 1.5},
		{"picture", `<picture><source media="(max-width: 412px)" srcset="small.jpg"><source type="image/avif" srcset="x.avif"><source srcset="big.jpg 1x"><img src="fb.jpg"></picture>`, 0, "big.jpg", 1},
		{"picture fallback", `<picture><source media="(max-width: 412px)" srcset="small.jpg"><img src="fb.jpg"></picture>`, 0, "fb.jpg", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewContext()
			ctx.MediaWidth = 1280
			ctx.Zoom = tt.zoom
			url, density := ctx.imageSource(firstElement(t, tt.src, "img"))
			assert.Equal(t, tt.url, url)
			assert.InDelta(t, tt.density, density, 0.001)
		})
	}
}

func TestImageSrcsetDensity(t *testing.T) {
	// an image of only a srcset of 2x is shown at half its size in pixels
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 100, 50))))
	src := `<div style="width: 400px"><img srcset="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + ` 2x"></div>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	var img *core.Image
	bd.WalkDown(func(k tree.Node) bool {
		if im, ok := k.(*core.Image); ok {
			img = im
		}
		return tree.Continue
	})
	require.NotNil(t, img, "an img of only a srcset is shown")
	core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		dp := img.Styles.UnitContext.Dots(units.UnitDp)
		assert.InDelta(t, 50*dp, img.Geom.Size.Actual.Content.X, 2, "100 pixels of 2x in dp")
	}))
}

func TestZeroAreaClip(t *testing.T) {
	for _, tt := range []struct {
		prop, val string
		zero      bool
	}{
		{"clip", "rect(0 0 0 0)", true},
		{"clip", "rect(1px, 1px, 1px, 1px)", true},
		{"clip", "rect(0px 10px 10px 0px)", false},
		{"clip", "rect(0 auto auto 0)", false},
		{"clip", "auto", false},
		{"clip-path", "inset(50%)", true},
		{"clip-path", "inset(100% 0 0 0)", true},
		{"clip-path", "inset(10%)", false},
		{"clip-path", "circle(40%)", false},
	} {
		assert.Equal(t, tt.zero, css.ZeroAreaClip(tt.prop, tt.val), tt.prop+": "+tt.val)
	}
}

// TestClippedOutHidden tests that an element clipped to nothing (as visually
// hidden skip links) is not rendered and gets no events, and is shown again
// when the clip is unset (as on its focus).
func TestClippedOutHidden(t *testing.T) {
	src := `<style>.skip { position: absolute; clip: rect(0 0 0 0) } .shown { clip: unset }</style>
<div><div id="hidden" class="skip">Skip</div></div><div><div id="shown" class="skip shown">Shown</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		require.NotNil(t, ws["hidden"])
		require.NotNil(t, ws["shown"])
		assert.Equal(t, float32(0), ws["hidden"].Styles.Opacity, "clipped to nothing")
		assert.Equal(t, abilities.Abilities(0), ws["hidden"].Styles.Abilities, "no events")
		assert.Equal(t, float32(1), ws["shown"].Styles.Opacity, "the clip unset")
	})
}

// TestGridLonghandsAndColumnStart tests the grid of an article layout: a 12
// column grid (of repeat(var(--grid-cols), 1fr)) in the middle column of 1fr
// 1024px 1fr, whose children span columns by grid-column-end (span var(),
// span 8), one starting at column 10 by grid-column-start, in the order of
// their order. Their columns were not read, so they were all in one row, and
// the space of the empty third column of the outer grid went to the first.
func TestGridLonghandsAndColumnStart(t *testing.T) {
	src := `<div style="width: 1280px"><style>
.outer { display: grid; grid-template-columns: 1fr 1024px 1fr }
.outer > * { grid-column: 2/2 }
.inner { --grid-cols: 12; column-gap: 20px; display: grid; grid-template-columns: repeat(var(--grid-cols), 1fr); grid-column-start: 2 }
.inner > * { grid-column-end: span var(--grid-cols) }
.s3 { grid-column-end: span 3 } .c10 { grid-column-start: 10 } .s8 { grid-column-end: span 8 }
</style><div class="outer"><div id="inner" class="inner">
<div id="head">The Best Ebike for Commuters</div>
<div id="side" class="s3 c10" style="order: 3">sidebar</div>
<div id="intro" class="s8" style="order: 2">Live at the top of a steep hill? No problem.</div>
<div id="wide" style="order: 4">wide</div>
</div></div></div>`
	ctx := NewContext()
	ctx.MediaWidth = 1280
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(ctx, bd, src))
	ws := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				ws[id] = wb
			}
		}
		return tree.Continue
	})
	core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		dp := bd.Styles.UnitContext.Dots(units.UnitDp)
		box := func(id string) image.Rectangle { return ws[id].Geom.TotalBBox }
		inner := box("inner")
		assert.InDelta(t, 1024*dp, float32(inner.Dx()), float64(3*dp), "the middle column")
		assert.InDelta(t, float32(box("head").Dx()), float32(inner.Dx()), 2, "the head spans 12 columns")
		col := (1024 - 11*20) / 12.0 // the width of a column, in dp
		assert.InDelta(t, float32(8*col+7*20)*dp, float32(box("intro").Dx()), float64(3*dp), "the intro spans 8 columns")
		assert.Equal(t, box("intro").Min.Y, box("side").Min.Y, "the sidebar is beside the intro")
		assert.InDelta(t, float32(inner.Min.X)+float32(9*(col+20))*dp, float32(box("side").Min.X), float64(3*dp), "the sidebar starts at column 10")
		assert.Greater(t, box("wide").Min.Y, box("intro").Min.Y, "below them")
	}))
}

// TestImageMaxWidthPercentCaps tests that an image with a width attribute
// and a max-width of 100% (the common responsive images) is no wider than
// its container, with the height of its aspect at that width, as product
// photos (width="399" in boxes of 200px of aspect-ratio 1/1), which
// overflowed onto their titles.
func TestImageMaxWidthPercentCaps(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 399, 266))))
	src := `<style>img { display: block; height: auto; max-width: 100% } .box { aspect-ratio: 1/1; width: 200px }</style>
<div style="display: flex; gap: 20px; align-items: center; width: 800px"><div class="box" id="box"><a href="#x"><img id="im" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `" width="399" height="266"></a></div><div id="txt">Our pick for most commuters</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		box, im, txt := ws["box"], ws["im"], ws["txt"]
		require.NotNil(t, im)
		assert.InDelta(t, 200*dp, im.Geom.Size.Actual.Total.X, 2, "as wide as the box")
		assert.InDelta(t, 200*dp*266/399, im.Geom.Size.Actual.Total.Y, 5, "of its aspect at that width")
		assert.InDelta(t, 200*dp, box.Geom.Size.Actual.Total.Y, 2, "the box is of its aspect ratio")
		assert.GreaterOrEqual(t, txt.Geom.TotalBBox.Min.X, box.Geom.TotalBBox.Max.X+int(20*dp)-1, "the text after the box")
	})
}

// TestNegativeMarginOverlapShown tests that a block that overlaps the one
// before it by a negative margin does not paint the background of its parent
// over it, as in comment threads whose headers (with a margin-bottom of
// -10px, followed by a br) were cut off.
func TestNegativeMarginOverlapShown(t *testing.T) {
	src := `<div style="background: #f6f6ef; font-size: 10pt"><div id="head" style="margin-top: 2px; margin-bottom: -10px"><span style="font-size: 8pt">rzk 4 hours ago | next</span></div><br>
<div style="font-size: 9pt">It seems to be an A/B testing experiment</div></div>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	var head *core.WidgetBase
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil && head == nil {
			if id, ok := wb.Property("id").(string); ok && id == "head" {
				head = wb
			}
		}
		return tree.Continue
	})
	var bb image.Rectangle
	img := core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		require.NotNil(t, head)
		bb = head.Geom.ContentBBox
	}))
	// the text is dark in the lower half of the box of the header
	dark := 0
	for y := (bb.Min.Y + bb.Max.Y) / 2; y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0xc000 {
				dark++
			}
		}
	}
	assert.Greater(t, dark, 20, "the lower half of the header is shown")
}

// TestPseudoPaddingBox tests that a ::before or ::after with only padding
// (and content "") is a box, as boxes that give images their aspect ratio
// (of padding-bottom: 56.25%), in which the image is absolute, which were of
// no height, so the images were slits.
func TestPseudoPaddingBox(t *testing.T) {
	src := `<style>.media { display: flex; flex-direction: column; position: relative; overflow: hidden; width: 320px }
.media::after { content: ""; padding-bottom: 56.25%; display: block }
.media img { position: absolute; top: 0; left: 0; width: 100%; height: 100% }</style>
<div class="media" id="media"><picture><img src="x.png"></picture></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		require.NotNil(t, ws["media"])
		assert.InDelta(t, 180*dp, ws["media"].Geom.Size.Actual.Total.Y, 2, "of its ::after, of 56.25% of its width")
	})
}

// TestFlexBasisZero tests flex items of a basis of 0 (as flex: 3 1 0), which
// overrides their width of 100%, as columns (in a row that wraps), which
// were each in a row of its own: they are in one row, as wide as their
// shares of its grow.
func TestFlexBasisZero(t *testing.T) {
	src := `<style>.row { display: flex; flex-wrap: wrap; justify-content: space-between; column-gap: 24px; width: 1024px }
.row > div { width: 100% } .row > div:first-child { flex: 3 1 0 } .row > div:nth-child(2) { flex: 4 1 0 } .row > div:nth-child(3) { flex: 3 1 0 }</style>
<div class="row"><div id="a">Gunman who killed at least 6 in Kraków mass shooting has died in hospital</div><div id="b">Trump says deportation policy was too tough, and other 60 Minutes interview takeaways</div><div id="c">Catch up on today's global news</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		a, b, c := ws["a"], ws["b"], ws["c"]
		require.NotNil(t, c)
		w := (1024 - 48) * dp / 10
		// (they are up to 3% narrower than in Chrome)
		assert.InEpsilon(t, 3*w, a.Geom.Size.Actual.Total.X, 0.04)
		assert.InEpsilon(t, 4*w, b.Geom.Size.Actual.Total.X, 0.04)
		assert.InEpsilon(t, 3*w, c.Geom.Size.Actual.Total.X, 0.04)
		assert.Equal(t, a.Geom.TotalBBox.Min.Y, c.Geom.TotalBBox.Min.Y, "in one row")
	})
}

// TestPictureSourcesHidden tests that the source elements of a picture have
// no box, as in browsers: they were a line of text, as high as the pictures
// (of absolute images), which clipped them.
func TestPictureSourcesHidden(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 160, 90))))
	u := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	src := `<div style="width: 320px"><picture id="pic" style="display: block"><source media="(min-width: 1280px)" srcset="` + u + ` 1x" type="image/png"><source media="(max-width: 479px)" srcset="` + u + ` 1x"><img id="im" src="` + u + `" style="display: block"></picture></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		pic, im := ws["pic"], ws["im"]
		require.NotNil(t, im)
		assert.InDelta(t, im.Geom.Size.Actual.Total.Y, pic.Geom.Size.Actual.Total.Y, 1, "only the image")
	})
}

// TestAbsoluteOverInFlow tests that an absolute image (of no z-index) is
// rendered over the widgets in the flow of its positioned ancestor after the
// one that it is in, as in CSS: images in a picture before the ::after that
// gives their box its height, were painted over by it.
func TestAbsoluteOverInFlow(t *testing.T) {
	var buf bytes.Buffer
	red := image.NewRGBA(image.Rect(0, 0, 160, 90))
	draw.Draw(red, red.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	require.NoError(t, png.Encode(&buf, red))
	u := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	src := `<style>.media { display: flex; flex-direction: column; position: relative; width: 320px }
.media::after { content: ""; padding-bottom: 56.25%; display: block }
.media img { position: absolute; top: 0; left: 0; width: 100%; height: 100% }</style>
<div class="media"><picture><img src="` + u + `"></picture></div>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	img := core.RenderImage(bd)
	n := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if r, g, _, _ := img.At(x, y).RGBA(); r > 0xf000 && g < 0x1000 {
				n++
			}
		}
	}
	dp := bd.Styles.UnitContext.Dots(units.UnitDp)
	assert.InEpsilon(t, 320*180*dp*dp, float32(n), 0.05, "the image fills its box")
}

// TestFlexWrapPercentWidth tests that items of width: 100% in a row that
// wraps are each on a line of their own, as in CSS, as containers of stacks
// of stories, which were all side by side.
func TestFlexWrapPercentWidth(t *testing.T) {
	src := `<div style="display: flex; flex-wrap: wrap; justify-content: space-between; width: 300px">
<div id="a" style="width: 100%">Nvidia CEO admits affair</div><div id="b" style="width: 100%">US and Iran are negotiating</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		a, b := ws["a"], ws["b"]
		require.NotNil(t, b)
		assert.InDelta(t, 300*dp, a.Geom.Size.Actual.Total.X, 2)
		assert.InDelta(t, 300*dp, b.Geom.Size.Actual.Total.X, 2)
		assert.Greater(t, b.Geom.TotalBBox.Min.Y, a.Geom.TotalBBox.Min.Y, "on the next line")
	})
}

// TestGridAutoFit tests the tracks of repeat(auto-fit, minmax(25%, 1fr)), as
// many as fit and as there are items, as 3 cards in a grid, which were in
// one column.
func TestGridAutoFit(t *testing.T) {
	src := `<div style="width: 561px"><div style="display: grid; gap: 32px 24px; grid-template-columns: repeat(auto-fit, minmax(25%, 1fr))">
<div id="a">Hegseth impeachment drama</div><div id="b">Blanche: The Constitution</div><div id="c">Congress returns</div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		a, b, c := ws["a"], ws["b"], ws["c"]
		require.NotNil(t, c)
		assert.Equal(t, a.Geom.TotalBBox.Min.Y, c.Geom.TotalBBox.Min.Y, "in one row")
		assert.InDelta(t, (561-48)*dp/3, b.Geom.Size.Actual.Total.X, 4)
	})
}

// TestContainerQuery tests the conditions of @container rules, of the width
// of the named container: as the image boxes of cards, of aspect-ratio 3/2
// in a container of 537px (width <= 799px), not the 2/3 of a later rule
// (width <= 382px), which all applied.
func TestContainerQuery(t *testing.T) {
	src := `<style>.card { container: spotlight / inline-size; width: 537px }
@container spotlight (width <= 799px) { .box { aspect-ratio: 3/2 } }
@container spotlight (width <= 382px) { .box { aspect-ratio: 2/3 } }</style>
<div class="card"><div class="box" id="box"></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		require.NotNil(t, ws["box"])
		assert.InDelta(t, 537*dp*2/3, ws["box"].Geom.Size.Actual.Total.Y, 3, "of aspect 3/2")
	})
}

// TestNestedContainerQueries tests the conditions of @container rules of
// elements in many nested containers, each with @container rules of its own,
// whose declarations were found again for each element in them and each of
// their properties (reading a large news page took 30s), and that the
// innermost element has those of its nearest container.
func TestNestedContainerQueries(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<style>.c { container-type: inline-size; padding-left: 4px }
@container (width > 100px) { .c { color: blue } .box { height: 20px } }
@container (width <= 100px) { .box { height: 40px } }</style><div style="width: 600px">`)
	for range 40 {
		b.WriteString(`<div class="c">`)
	}
	b.WriteString(`<div class="box" id="wide"></div>`)
	for range 40 {
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div>`)
	start := time.Now()
	widgetsByID(t, b.String(), func(ws map[string]*core.WidgetBase, dp float32) {
		require.NotNil(t, ws["wide"])
		assert.InDelta(t, 20*dp, ws["wide"].Geom.Size.Actual.Total.Y, 1, "in a container of more than 100px")
	})
	assert.Less(t, time.Since(start), 5*time.Second)
}

// TestFloatIntoNextSectionWithUniversalRule tests that a float in a section
// is beside the content of the next section, also with a rule for all
// elements that does not change their boxes (as a rule for reduced motion,
// of animations and transitions), with which the heading of the next section
// was below the infobox at the full width.
func TestFloatIntoNextSectionWithUniversalRule(t *testing.T) {
	src := `<style>*,::before,::after{animation-delay:-0.01ms !important;transition-duration:0ms !important;scroll-behavior:auto !important}</style>
<div style="width: 737px"><section><div style="float: right; width: 300px; height: 600px">infobox</div><p>Intro text that is beside the box.</p></section>
<section><div id="h" style="display: flow-root"><h2 style="display: inline; margin: 0">Syntax</h2></div></section></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		h := ws["h"]
		require.NotNil(t, h)
		assert.Less(t, h.Geom.Pos.Total.Y, 300*dp, "beside the float, not below it")
		assert.Less(t, h.Geom.Size.Actual.Total.X, 450*dp, "narrowed by the float")
	})
}

// TestImageWidthAndPercentMaxWidth tests that an image of a width and a
// percentage max-width is the smaller of the two: an icon (width: 2rem, with
// img { max-width: 100% }), absolute in a track as wide as the page, was as
// wide as it.
func TestImageWidthAndPercentMaxWidth(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 100, 96))))
	u := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	src := `<style>img { max-width: 100% } .ducky { width: 2rem; aspect-ratio: 25/24; height: auto; position: absolute; right: 0; top: 0 }</style>
<div style="width: 1000px; position: relative; height: 8px"><div style="position: absolute; inset: 0"><img id="d" class="ducky" src="` + u + `"></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		d := ws["d"]
		require.NotNil(t, d)
		assert.InDelta(t, 32*dp, d.Geom.Size.Actual.Total.X, 2)
		assert.Less(t, d.Geom.Size.Actual.Total.Y, 40*dp)
	})
}

// TestSVGPercentWidthHeight tests that an svg of a percentage width and no
// height is as high as its aspect makes that width, as an illustration of
// width: 20% in an article footer, which was as high as the width of the
// footer.
func TestSVGPercentWidthHeight(t *testing.T) {
	src := `<div style="width: 600px; position: relative"><svg id="s" style="position: absolute; right: 0; top: 0; width: 20%; height: auto" width="162" height="162" viewBox="0 0 162 162"><circle cx="81" cy="81" r="60"/></svg></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		s := ws["s"]
		require.NotNil(t, s)
		assert.InDelta(t, 120*dp, s.Geom.Size.Actual.Total.X, 2)
		assert.InDelta(t, 120*dp, s.Geom.Size.Actual.Total.Y, 2)
	})
}

// TestFlexBasisWrapRow tests items of a definite flex-basis that grow and
// shrink in a row that wraps (as a list of events beside a calendar, of
// flex: 100 1 200px and 1 100 250px): they start from their bases, so they
// are on one line, and the events grow into the rest of it, beside the
// calendar at its content width. They were 200px wide, and then each on a
// line of its own.
func TestFlexBasisWrapRow(t *testing.T) {
	src := `<style>.m { display: flex; flex-flow: wrap } .e { flex: 100 1 200px } .c { flex: 1 100 250px }</style>
<div style="width: 960px"><div class="m"><div class="e" id="e"><p>` + strings.Repeat("The man who opened fire in the square dies at a hospital. ", 6) + `</p></div>
<div class="c" id="c"><table style="width: 360px"><tr><td>calendar</td></tr></table></div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		e, c := ws["e"], ws["c"]
		require.NotNil(t, c)
		assert.Equal(t, e.Geom.TotalBBox.Min.Y, c.Geom.TotalBBox.Min.Y, "on one line")
		assert.InDelta(t, 960*dp, e.Geom.Size.Actual.Total.X+c.Geom.Size.Actual.Total.X, 4, "filling it")
		assert.Greater(t, e.Geom.Size.Actual.Total.X, 500*dp, "the events grow")
	})
}

// TestGridNamedLines tests the placement of grid items by the names of the
// lines of the tracks (as page sections, of a title in grid-area: headline
// / title and the content in content-toggleable / content), the width of
// items that span tracks of lengths (whose content widened the tracks), an
// empty item over the others (a decoration of grid-area: 1 / decoration /
// -1, which took their cells), and the fallback of @supports not (display:
// grid), which applied.
func TestGridNamedLines(t *testing.T) {
	src := `<style>.g { display: grid; column-gap: 20px; grid-template-rows: [headline-start content-start] auto [content-toggleable-start] auto [headline-end content-end];
grid-template-columns: minmax(0px, 1fr) [decoration-start title-start] repeat(2, 60px) [title-end content-start] repeat(4, 60px) [decoration-end content-end] minmax(0px, 1fr) }
@supports not (display: grid) { .g { width: 300px; margin: 0 auto } }
.deco { grid-area: 1 / decoration / -1 } .title { grid-area: headline / title } .content { grid-area: content-toggleable / content }</style>
<div style="width: 800px"><section class="g" id="g"><div class="deco"></div><div class="title" id="title">News</div>
<div class="content" id="content">A story with a long line of text that is wider than the tracks of the content of the section</div></section></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		g, title, content := ws["g"], ws["title"], ws["content"]
		require.NotNil(t, content)
		assert.InDelta(t, 800*dp, g.Geom.Size.Actual.Total.X, 2, "the grid, not the fallback")
		// 800 = 2 fr + 6*60 + 7 gaps of 20 → fr = 150
		assert.InDelta(t, (150+20)*dp, title.Geom.Pos.Total.X-g.Geom.Pos.Total.X, 3, "title at decoration-start")
		assert.InDelta(t, 140*dp, title.Geom.Size.Actual.Total.X, 3, "title over 2 tracks")
		assert.InDelta(t, (150+20+140+20)*dp, content.Geom.Pos.Total.X-g.Geom.Pos.Total.X, 3, "content at content-start")
		assert.InDelta(t, 300*dp, content.Geom.Size.Actual.Total.X, 3, "content over 4 tracks, not its text")
	})
}

// TestFlexRowReverse tests that the items of a flex container of
// flex-direction: row-reverse are from the right (as the image of a lead
// story, on the right of its text).
func TestFlexRowReverse(t *testing.T) {
	src := `<div style="display: flex; flex-direction: row-reverse; width: 600px"><div id="img" style="width: 400px; height: 10px"></div><div id="text" style="flex-grow: 1">Text</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		text, img := ws["text"], ws["img"]
		require.NotNil(t, img)
		assert.Greater(t, img.Geom.Pos.Total.X, text.Geom.Pos.Total.X, "the image on the right")
	})
}

// TestFlexBasisPercentNoGrow tests that a flex item of a percentage
// flex-basis that does not grow is as wide as its basis, beside an item that
// grows (as the images of cards, of flex-basis: 50%, which were a few px
// wide beside their text).
func TestFlexBasisPercentNoGrow(t *testing.T) {
	src := `<style>.row { display: flex; column-gap: 20px; width: 100% }
.img { flex-basis: 50%; position: relative; align-self: flex-start }
.pic { display: block; padding-top: 80%; position: relative } .pic > * { position: absolute; top: 0; left: 0; width: 100%; height: 100% }
.text { display: flex; flex-direction: column; flex-grow: 1; flex-basis: 50% }</style>
<div style="width: 460px"><div class="row"><div class="img" id="img"><div class="pic"><img style="width: 100%; display: block" src="data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw=="></div></div>
<div class="text" id="text"><h3>Polish prosecutors say too early to tell if Krakow gunman was motivated by political ideology</h3></div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		img, text := ws["img"], ws["text"]
		require.NotNil(t, text)
		assert.InDelta(t, 220*dp, img.Geom.Size.Actual.Total.X, 3, "the image at its basis")
		assert.InDelta(t, 220*dp, text.Geom.Size.Actual.Total.X, 3, "the text in the rest")
	})
}

// TestGridMinmaxFrAfterItem tests that the last track of minmax(0px, 1fr)
// after an item placed by its column lines takes its share of the width (as
// the top bar of a masthead, between margins of minmax(0px, 1fr), which was
// moved right by the width of the last one).
func TestGridMinmaxFrAfterItem(t *testing.T) {
	src := `<div style="width: 800px"><div id="g" style="display: grid; column-gap: 20px; grid-template-columns: [viewport-start] minmax(0px, 1fr) [content-start] repeat(4, 100px) [content-end] minmax(0px, 1fr) [viewport-end]">
<div id="bar" style="grid-column: content-start / content-end">bar</div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		g, bar := ws["g"], ws["bar"]
		require.NotNil(t, bar)
		// 800 = 2 fr + 400 + 5 gaps of 20 → fr = 150
		assert.InDelta(t, 170*dp, bar.Geom.Pos.Total.X-g.Geom.Pos.Total.X, 3)
		assert.InDelta(t, 460*dp, bar.Geom.Size.Actual.Total.X, 3)
	})
}

// TestGridAutoFlowColumnRows tests that the items of a grid of
// grid-auto-flow: column with row tracks fill each column before the next
// (as two lists of the most popular stories, of display: contents sections
// in 2 columns, which were interleaved).
func TestGridAutoFlowColumnRows(t *testing.T) {
	src := `<div style="width: 400px"><div style="display: grid; grid-auto-flow: column; grid-template-columns: 1fr 1fr; grid-template-rows: repeat(3, auto)">
<section style="display: contents"><h3 id="h1" style="margin: 0">One</h3><ol style="display: contents"><li id="a1">a1</li><li id="a2">a2</li></ol></section>
<section style="display: contents"><h3 id="h2" style="margin: 0">Two</h3><ol style="display: contents"><li id="b1">b1</li></ol></section>
</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		for _, id := range []string{"h1", "a1", "a2", "h2", "b1"} {
			require.NotNil(t, ws[id], id)
		}
		x := func(id string) float32 { return ws[id].Geom.Pos.Total.X }
		y := func(id string) float32 { return ws[id].Geom.Pos.Total.Y }
		// the first list is in the first column, the second in the second
		assert.InDelta(t, x("h1"), x("a1"), 1)
		assert.InDelta(t, x("h1"), x("a2"), 1)
		assert.Greater(t, x("h2"), x("h1")+150*dp)
		assert.InDelta(t, x("h2"), x("b1"), 1)
		// in their rows
		assert.InDelta(t, y("h1"), y("h2"), 1)
		assert.InDelta(t, y("a1"), y("b1"), 1)
		assert.Greater(t, y("a2"), y("a1"))
	})
}

// TestIframeBox tests the box of an iframe: 300 by 150 by default with a
// border, of its width and height attributes, without a border for
// frameborder="0", and of its styles, and that its children (for browsers
// without frames) are not shown, and a percentage width with a height in its
// style (as captcha frames). It had no box (as an inline element without
// content), so the captchas of bot checks were not shown.
func TestIframeBox(t *testing.T) {
	src := `<div style="width: 800px"><iframe id="a" src="https://example.com/"></iframe><br>` +
		`<iframe id="b" width="400" height="200" frameborder="0" src="x"></iframe><br>` +
		`<iframe id="c" style="width: 500px; height: 100px; border: 0" src="y"><p>no frames</p></iframe><br>` +
		`<iframe id="d" width="100%" height="100%" style="height: 300px" frameborder="0" src="z"></iframe></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		for _, id := range []string{"a", "b", "c", "d"} {
			require.NotNil(t, ws[id], id)
		}
		size := func(id string) math32.Vector2 { return ws[id].Geom.Size.Actual.Total }
		assert.InDelta(t, 304*dp, size("a").X, 1)
		assert.InDelta(t, 154*dp, size("a").Y, 1)
		assert.InDelta(t, 400*dp, size("b").X, 1)
		assert.InDelta(t, 200*dp, size("b").Y, 1)
		assert.InDelta(t, 500*dp, size("c").X, 1)
		assert.InDelta(t, 100*dp, size("c").Y, 1)
		assert.Equal(t, 0, ws["c"].NumChildren(), "its children are not shown")
		// a percentage width (as captcha frames), and a height that is not
		// only a minimum
		assert.InDelta(t, 800*dp, size("d").X, 1)
		assert.InDelta(t, 300*dp, size("d").Y, 1)
	})
}

// TestInvalidDeclarationDropped tests that a declaration that is invalid (a
// keyword of another engine's vendor prefix, or a size of
// -webkit-fill-available, which is not laid out) is dropped, so that the
// declaration of the same property before it applies, as in browsers (as the
// height: 100vh of captcha frames for Safari, followed by height:
// -webkit-fill-available, which were of no height).
func TestInvalidDeclarationDropped(t *testing.T) {
	widgetsByID(t, `<div style="width: 800px"><div id="a" style="height: 300px; height: -webkit-fill-available">x</div>`+
		`<div id="b" style="width: 300px; width: -moz-available">y</div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 300*dp, ws["a"].Geom.Size.Actual.Total.Y, 4)
			assert.InDelta(t, 300*dp, ws["b"].Geom.Size.Actual.Total.X, 4)
		})
}

// TestViewportHeight tests that the percentage heights of the viewport (html
// and body of height: 100%, in a flex column of height: 100%, as on pages
// with a footer at the bottom of the window) are of [Context.MediaHeight],
// not of the scene, which in a browser is higher than the viewport of the
// page (with its toolbar and tabs), so that its footer was below the
// viewport, with a scrollbar; and that the context says that the page used
// the height of the viewport, for it to be read again for another one, and
// not for a page that does not.
func TestViewportHeight(t *testing.T) {
	src := `<html style="height: 100%; margin: 0"><body style="height: 100%; margin: 0"><div id="col" style="display: flex; flex-direction: column; height: 100%">` +
		`<div style="height: 60px; flex-shrink: 0">head</div><div id="mid" style="height: calc(100% - 560px); min-height: 150px; flex-shrink: 0"></div>` +
		`<div style="flex-grow: 1">main</div><div style="height: 40px; flex-shrink: 0">foot</div></div></body></html>`
	ctx := NewContext()
	ctx.MediaHeight = 500
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(ctx, bd, src))
	ws := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				ws[id] = wb
			}
		}
		return tree.Continue
	})
	core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		dp := bd.Styles.UnitContext.Dots(units.UnitDp)
		assert.InDelta(t, 500*dp, ws["col"].Geom.Size.Actual.Total.Y, 2)
		assert.InDelta(t, 150*dp, ws["mid"].Geom.Size.Actual.Total.Y, 2, "calc(100% - 560px) of 500, at least 150")
	}))
	assert.True(t, ctx.ViewportHeightUsed())

	plain := NewContext()
	plain.MediaHeight = 500
	require.NoError(t, ReadHTMLString(plain, core.NewBody(), `<p style="height: 20px">text</p>`))
	assert.False(t, plain.ViewportHeightUsed())
}

// TestGridAutoFillMinmax tests the tracks of repeat(auto-fill, minmax(180px,
// 1fr)) (as of the cards of the example of htmlcore): as many as fit in the
// width that the grid has (in a body of max-width: 720px, not the width of
// the page), and all of the same width, also those that have no items, as
// in CSS (the columns were as wide as their content).
func TestGridAutoFillMinmax(t *testing.T) {
	widgetsByID(t, `<div style="width: 800px"><div style="max-width: 720px">`+
		`<div style="display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 12px">`+
		`<div id="a">The cards are in a grid, with one column in a narrow window.</div><div id="b">Short</div><div id="c">Medium text</div></div>`+
		`<div style="display: grid; grid-template-columns: repeat(4, minmax(100px, 1fr)); gap: 12px">`+
		`<div id="d">The cards are in a grid, with one column in a narrow window.</div><div id="e">Short</div></div></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			w := (720 - 2*12) / 3.0 * dp // 3 tracks
			for _, id := range []string{"a", "b", "c"} {
				assert.InDelta(t, w, ws[id].Geom.Size.Actual.Total.X, 2, id)
			}
			w = (720 - 3*12) / 4.0 * dp // 4 tracks, 2 of them empty
			for _, id := range []string{"d", "e"} {
				assert.InDelta(t, w, ws[id].Geom.Size.Actual.Total.X, 2, id)
			}
		})
}

// TestFormControlSizes tests the sizes of form controls that their CSS gives
// none, as in Chrome: a text input is as wide as its size in average
// characters (20 by default; 153px for its font of 13.333px), and does not
// grow in a row of controls (it was as wide as 40ch); a textarea is in a
// monospace font, as wide as its cols; and a color input is a swatch of 50
// by 27px (it was a large button with a label). An input that its CSS makes
// grow (as by flex-grow: 1, as a search field in a header) fills its row.
func TestFormControlSizes(t *testing.T) {
	widgetsByID(t, `<div style="display: flex; align-items: center; gap: 8px; width: 800px">`+
		`<input id="text" type="text"><input id="small" type="text" size="5"><input id="num" type="number" value="42">`+
		`<input id="color" type="color" value="#008080"></div><textarea id="area" cols="30">a b</textarea>`+
		`<div style="display: flex; width: 400px"><input id="grow" style="flex-grow: 1"></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			// 20 (or its size) characters of 0.55em of its font (of 13.333px)
			chars := func(id string) float32 {
				w := ws[id]
				return w.Geom.Size.Actual.Content.X / (0.55 * w.Styles.UnitContext.FontEm)
			}
			assert.InDelta(t, 20, chars("text"), 0.5, "text")
			assert.InDelta(t, 5, chars("small"), 0.5, "size 5")
			assert.InDelta(t, 20, chars("num"), 0.5, "number")
			assert.InDelta(t, 13.333*dp, ws["text"].Styles.Font.Size.Dots, 1, "the font of controls")
			c := ws["color"].Geom.Size.Actual.Total
			assert.InDelta(t, 50*dp, c.X, 2, "color")
			assert.InDelta(t, 27*dp, c.Y, 2, "color")
			assert.InDelta(t, 400*dp, ws["grow"].Geom.Size.Actual.Total.X, 3, "flex-grow")
			a := ws["area"]
			assert.Equal(t, rich.Monospace, a.Styles.Font.Family, "textarea font")
			assert.InDelta(t, 30*0.6+1.15, a.Geom.Size.Actual.Content.X/a.Styles.UnitContext.FontEm, 0.5, "textarea cols")
		})
}

// pngDataURL returns a data URL of a PNG image of the given size.
func pngDataURL(w, h int) string {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var b bytes.Buffer
	png.Encode(&b, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// TestImageTilePercentages tests an image in a run of inline content (in the
// anonymous frame of the run) with a percentage height and top, which are of
// its containing block (the block that the run is in), not of the frame of
// the run, and that it is stretched to its box (object-fit: fill, the
// default of CSS), as the tiles of image captcha challenges, images of 300%
// by 300% at -100% in wrappers of 126px (of which only the first row showed,
// with the wrong parts of the image).
func TestImageTilePercentages(t *testing.T) {
	src := pngDataURL(200, 100)
	widgetsByID(t, `<div id="w" style="width: 126px; height: 126px; overflow: hidden; position: relative">`+
		`<img id="i" src="`+src+`" style="position: relative; width: 300%; height: 300%; top: -100%; left: -200%"></div>`+
		`<img id="contain" src="`+src+`" style="width: 50px; height: 50px; object-fit: contain">`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			w, i := ws["w"], ws["i"]
			assert.InDelta(t, 378*dp, i.Geom.Size.Actual.Content.Y, 2, "300% of the height of the wrapper")
			assert.InDelta(t, 378*dp, i.Geom.Size.Actual.Content.X, 2, "300% of its width")
			assert.InDelta(t, -126*dp, i.Geom.Pos.Total.Y-w.Geom.Pos.Content.Y, 2, "top: -100% of the wrapper")
			assert.InDelta(t, -252*dp, i.Geom.Pos.Total.X-w.Geom.Pos.Content.X, 2, "left: -200% of the wrapper")
			assert.Equal(t, styles.FitFill, i.Styles.ObjectFit, "stretched to its box")
			assert.Equal(t, styles.FitContain, ws["contain"].Styles.ObjectFit, "object-fit: contain")
		})
}

// TestFlexWrapPercentBasis tests the items of a row that wraps with
// percentage bases that do not grow (as the columns of Bootstrap, flex: 0 0
// 25% and 75%, with box-sizing: border-box and padding), which are on one
// line, as wide as their bases, not as their content (the column of 75%, of
// cards that are wide on one line, wrapped below that of 25%).
func TestFlexWrapPercentBasis(t *testing.T) {
	cards := strings.Repeat(`<div style="width: 300px; flex: none">card</div>`, 4)
	widgetsByID(t, `<div style="width: 800px"><div style="display: flex; flex-wrap: wrap">`+
		`<div id="a" style="box-sizing: border-box; width: 100%; padding: 0 30px; flex: 0 0 25%; max-width: 25%">filters</div>`+
		`<div id="b" style="box-sizing: border-box; width: 100%; padding: 0 30px; flex: 0 0 75%; max-width: 75%"><div style="display: flex; flex-wrap: wrap">`+cards+`</div></div>`+
		`</div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			a, b := ws["a"], ws["b"]
			assert.InDelta(t, a.Geom.Pos.Total.Y, b.Geom.Pos.Total.Y, 1, "on one line")
			assert.InDelta(t, 200*dp, a.Geom.Size.Actual.Total.X, 2, "25%")
			assert.InDelta(t, 600*dp, b.Geom.Size.Actual.Total.X, 2, "75%")
		})
}

// TestPercentHeightInInsetAbsolute tests that a percentage height in an
// absolute box whose height is set by its top and bottom insets is of that
// height, as in CSS (as an embedded video player, of height: 100% in its
// container of inset 0 over a box of a padding of the aspect of the video,
// which was of no height, so that its video was not shown).
func TestPercentHeightInInsetAbsolute(t *testing.T) {
	src := `<div style="width: 400px"><div id="inner" style="position: relative; padding-top: 50%">
<div id="abs" style="position: absolute; top: 0; right: 0; bottom: 0; left: 0">
<div id="player" style="display: block; width: 100%; height: 100%"><div id="container" style="position: relative; height: 100%">
<div id="video" style="position: absolute; width: 100%; height: 100%"></div></div></div></div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		for _, id := range []string{"abs", "player", "container", "video"} {
			require.NotNil(t, ws[id], id)
			assert.InDelta(t, 200*dp, ws[id].Geom.Size.Actual.Total.Y, 2, id)
			assert.InDelta(t, 400*dp, ws[id].Geom.Size.Actual.Total.X, 2, id)
		}
	})
}

// TestScrollInHiddenBody tests that a fixed box that scrolls in a body of
// overflow: hidden has scrollbars and scrolls, as the width of scrollbars is
// not inherited in CSS (as a dialog whose page body is hidden while it is
// open, and which did not scroll).
func TestScrollInHiddenBody(t *testing.T) {
	src := `<body style="overflow: hidden"><div id="overlay" style="position: fixed; top: 0; right: 0; bottom: 0; left: 0; overflow: auto">
<div style="height: 3000px">tall</div></div></body>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		ov := ws["overlay"]
		require.NotNil(t, ov)
		assert.Greater(t, ov.Styles.ScrollbarWidth.Dots, float32(0), "it has scrollbars")
		fr := core.AsFrame(ov.This.(core.Widget))
		require.True(t, fr.HasScroll[math32.Y])
		assert.Greater(t, fr.Scrolls[math32.Y].Max, float32(2000*dp), "it scrolls its content")
	})
}

// TestScrollWrappingRowNoScroll tests that a box that scrolls does not
// scroll in width for a row of items that wraps them, deeper in it, which is
// wider than the box before it wraps them, which it only does after the box
// decides whether to scroll (the content then fits it): a footer of this
// kind (as here) made its page scroll by less than a pixel, at any width.
func TestScrollWrappingRowNoScroll(t *testing.T) {
	items := ""
	for _, l := range []string{"Copyright", "Terms of Service", "Privacy Policy", "Report an Issue", "Theme Toggle", "Shortcuts Modal"} {
		items += `<li class="go-Footer-listItem"><a href="#">` + l + `</a></li>`
	}
	src := `<html><head><style>
*,:before,:after{box-sizing:border-box}
ul{list-style:none;margin:0;padding:0}
.go-Footer-bottom{align-items:center;border-top:1px solid gray;display:flex;margin:0 1.5rem;min-height:4.125rem}
.go-Footer-listRow{display:flex;flex:1;flex-wrap:wrap;list-style:none;margin:0;padding:0;text-align:center}
.go-Footer-listItem{align-items:center;display:flex;flex:1 100%;justify-content:center;margin:.4rem 0;padding:0 1rem}
.go-Footer-listItem{flex:initial}
.go-Footer-listItem+.go-Footer-listItem{border-left:1px solid gray}
.go-Footer-googleLogo{align-self:flex-end;height:1.5rem;margin-bottom:1.3rem;text-align:right}
.go-Footer-googleLogoImg{height:1.5rem;width:4.529rem}
</style></head><body><div id="scroller" style="overflow: auto; width: 700px; height: 300px"><p>` + strings.Repeat("Some text of the page. ", 400) + `</p>` +
		`<div class="go-Footer-bottom"><ul class="go-Footer-listRow">` + items + `</ul>` +
		`<a class="go-Footer-googleLogo" href="#"><img class="go-Footer-googleLogoImg" height="24" width="72" src="data:image/gif;base64,R0lGODlhAQABAAAAACw="></a></div></div></body></html>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		fr := core.AsFrame(ws["scroller"].This.(core.Widget))
		require.True(t, fr.HasScroll[math32.Y])
		mx, vis, _ := fr.ScrollValues(math32.X)
		assert.LessOrEqual(t, mx, vis, "its content fits its width")
		assert.False(t, fr.HasScroll[math32.X], "no horizontal scrolling")
	})
}

// TestFlexFlowColumnNowrap tests that a flex-flow with a direction and a
// wrap keeps the direction (as election results, a column nowrap of sections
// that are containers, which were laid out in a row with no width, drawn
// over each other), and that the parts that are omitted are initial.
func TestFlexFlowColumnNowrap(t *testing.T) {
	widgetsByID(t, `<div style="width: 600px"><div id="wrap" style="display: flex; flex-flow: column nowrap">`+
		`<section id="first" style="container-type: inline-size"><div style="display: flex; flex-flow: row nowrap; gap: 30px">`+
		`<a id="senate" style="flex: 1">Senate 55 44</a><a id="house" style="flex: 1">House 256 169</a></div></section>`+
		`<section id="last" style="container-type: inline-size">Key races</section></div>`+
		`<div id="reset" style="display: flex; flex-direction: column; flex-flow: wrap"><span>a</span><span>b</span></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			first, last := ws["first"].Geom, ws["last"].Geom
			assert.InDelta(t, 600*dp, first.Size.Actual.Total.X, 1, "first section as wide as the column")
			assert.InDelta(t, 600*dp, last.Size.Actual.Total.X, 1, "last section as wide as the column")
			assert.GreaterOrEqual(t, last.Pos.Total.Y, first.Pos.Total.Y+first.Size.Actual.Total.Y-1, "sections in a column")
			senate, house := ws["senate"].Geom, ws["house"].Geom
			assert.GreaterOrEqual(t, house.Pos.Total.X, senate.Pos.Total.X+senate.Size.Actual.Total.X, "chambers side by side")
			assert.Equal(t, styles.Row, ws["reset"].Styles.Direction, "flex-flow of only a wrap is a row")
			assert.True(t, ws["reset"].Styles.Wrap, "flex-flow of wrap wraps")
		})
}

// TestPercentBars tests bars of percentage widths in a flex row (as the bars
// of the parties of election results): a width of 0% is no width, the bars
// are their percentages of the row, whatever the others can take, and the
// margin of the line of a marker over them (an absolute element with no
// background) is not painted with the gray of the row, which is not under
// it.
func TestPercentBars(t *testing.T) {
	src := `<style>
.bars { display: flex; position: relative; justify-content: space-between; background: #808080; height: 12px }
.bar { height: 100% }
.marker { position: absolute; left: 50%; top: 0; height: 200%; width: 100px; transform: translate(-50%) }
.marker:before { display: block; content: ""; width: 1px; height: 75%; background: black; margin-left: 49px }
</style><div style="width: 400px; background: white"><div class="bars"><div id="marker" class="marker"></div>` +
		`<span id="dem" class="bar" style="width: 55%; background: blue"></span><span id="oth" class="bar" style="width: 0%; background: yellow"></span>` +
		`<span id="gop" class="bar" style="width: 44%; background: red"></span></div></div>`
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, src))
	ws := map[string]*core.WidgetBase{}
	bd.WalkDown(func(k tree.Node) bool {
		if wb := core.AsWidget(k); wb != nil {
			if id, ok := wb.Property("id").(string); ok {
				ws[id] = wb
			}
		}
		return tree.Continue
	})
	img := core.RenderImage(bd)
	dp := bd.Styles.UnitContext.Dots(units.UnitDp)
	assert.InDelta(t, 220*dp, ws["dem"].Geom.Size.Actual.Total.X, 2, "55%")
	assert.InDelta(t, 0, ws["oth"].Geom.Size.Actual.Total.X, 0.5, "0%")
	assert.InDelta(t, 176*dp, ws["gop"].Geom.Size.Actual.Total.X, 2, "44%")
	// under the row, in the left half of the marker, where its line has its margin
	mk := ws["marker"].Geom.TotalBBox
	x, y := mk.Min.X+mk.Dx()/4, mk.Min.Y+mk.Dy()*5/8
	r, g, b, _ := img.At(x, y).RGBA()
	assert.Equal(t, [3]uint32{0xffff, 0xffff, 0xffff}, [3]uint32{r, g, b}, "white under the marker, below the row")
}

// TestFlexColumnMaxHeightShrink tests that a flex item of a column with a
// max-height that scrolls its content (whose minimum height is not that of
// its content) shrinks to fit the column, and scrolls, so that the items
// after it are in the column (as the buttons of a cookie dialog, below its
// content, which were below the dialog).
func TestFlexColumnMaxHeightShrink(t *testing.T) {
	for _, mh := range []string{"max-height: 300px", "max-height: inherit", "height: 100%; max-height: inherit"} {
		widgetsByID(t, `<div style="max-height: 300px; width: 200px; display: flex; flex-direction: column"><div id="c" style="display: flex; flex-direction: column; `+mh+`">`+
			`<div id="a" style="flex: 1 1; overflow-y: auto"><div style="height: 600px">long</div></div>`+
			`<div id="f" style="height: 50px">footer</div></div></div>`,
			func(ws map[string]*core.WidgetBase, dp float32) {
				c, a, f := ws["c"].Geom, ws["a"].Geom, ws["f"].Geom
				assert.InDelta(t, 300*dp, c.Size.Actual.Total.Y, float64(dp), mh)
				assert.InDelta(t, 250*dp, a.Size.Actual.Total.Y, float64(dp), mh)
				assert.InDelta(t, 250*dp, f.Pos.Total.Y-c.Pos.Total.Y, float64(dp), mh)
				assert.True(t, core.AsFrame(ws["a"].This).HasScroll[math32.Y], mh)
			})
	}
}

// TestButtonContentCentered tests that the content of a button that is a
// block is centered in its height, whatever its text-align, as in browsers
// (as audio play buttons, of text-align: left, whose labels were at their
// tops).
func TestButtonContentCentered(t *testing.T) {
	widgetsByID(t, `<button id="b" style="display: inline-block; text-align: left; min-height: 40px"><b id="t" style="display: inline-block">3:41</b></button>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			b, tx := ws["b"].Geom, ws["t"].Geom
			mid := b.Pos.Content.Y + b.Size.Actual.Content.Y/2
			assert.InDelta(t, mid, tx.Pos.Total.Y+tx.Size.Actual.Total.Y/2, float64(dp), "centered")
		})
}

// TestTableAlignCenter tests that a table with align="center" and no width
// is centered in its container, alone in it, as in the body or in a block of
// a max-width (as emails whose tables were at the left).
func TestTableAlignCenter(t *testing.T) {
	widgetsByID(t, `<div style="width: 800px"><div id="d" style="max-width: 420px"><table id="in" align="center"><tr><td>Hello there</td></tr></table></div>`+
		`<div id="d2"><table id="in2" align="center"><tr><td>Hello there</td></tr></table></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			for _, p := range [][2]string{{"d", "in"}, {"d2", "in2"}} {
				d, tb := ws[p[0]].Geom, ws[p[1]].Geom
				mid := d.Pos.Content.X + d.Size.Actual.Content.X/2
				assert.InDelta(t, mid, tb.Pos.Total.X+tb.Size.Actual.Total.X/2, float64(2*dp), p[1])
			}
		})
}

// TestCellAlignCenterTable tests that a table of a fixed width in a cell
// with align="center" is centered in the cell, as in newsletter emails whose
// content was at the right.
func TestCellAlignCenterTable(t *testing.T) {
	widgetsByID(t, `<div style="width: 1000px"><table width="100%" cellpadding="0" cellspacing="0"><tbody><tr><td id="c" align="center" valign="top"><br><table id="in" width="600" cellpadding="0" cellspacing="0"><tbody><tr><td><div style="text-align: center"><h1>A title</h1></div><div><p>Some text of the post, which is long enough to wrap in the table.</p></div></td></tr></tbody></table></td></tr></tbody></table></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			c, tb := ws["c"].Geom, ws["in"].Geom
			mid := c.Pos.Content.X + c.Size.Actual.Content.X/2
			assert.InDelta(t, mid, tb.Pos.Total.X+tb.Size.Actual.Total.X/2, float64(2*dp), "centered")
		})
}

// TestCellAlignCenterFixedTable tests that a table of a fixed width
// centered in a cell that is centered (as the 600px bodies of many emails)
// is centered in it, not off to its end, by the centering of both.
func TestCellAlignCenterFixedTable(t *testing.T) {
	widgetsByID(t, `<div style="width: 1000px"><table width="100%" cellspacing="0" cellpadding="0" style="width: 100%"><tr><td valign="top" style="padding: 0"><table cellspacing="0" cellpadding="0" align="center" style="table-layout: fixed !important; width: 100%"><tr><td id="c" align="center" style="padding: 0"><table id="in" cellspacing="0" cellpadding="0" align="center" style="width: 600px"><tr><td align="left" style="padding: 40px 20px">A logo</td></tr></table></td></tr></table></td></tr></table></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			c, tb := ws["c"].Geom, ws["in"].Geom
			mid := c.Pos.Content.X + c.Size.Actual.Content.X/2
			assert.InDelta(t, mid, tb.Pos.Total.X+tb.Size.Actual.Total.X/2, float64(2*dp), "centered")
		})
}

// TestFloatCellInRow tests that a cell of a table row that floats (as the
// #bodyCell of templated emails, with float:left) stays in the row with all
// of its content, as in browsers, which make it a block in an anonymous
// cell, instead of the row being as high as its first child.
func TestFloatCellInRow(t *testing.T) {
	widgetsByID(t, `<style>#c { float: left; height: 100%; width: 100% }</style><div style="width: 800px"><table id="t" width="100%" cellpadding="0" cellspacing="0"><tr><td id="c" align="center"><div style="height: 20px; width: 600px"></div><table width="600"><tr><td><div style="height: 300px">The body</div></td></tr></table></td></tr></table></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.GreaterOrEqual(t, ws["c"].Geom.Size.Actual.Total.Y, 320*dp, "the cell with all of its content")
			assert.GreaterOrEqual(t, ws["t"].Geom.Size.Actual.Total.Y, 320*dp, "the table too")
		})
}

// TestWrapPercentWidth tests that items of a percentage width in a row that
// wraps need that much room in their line, as for the hypothetical main size
// of a flex item in CSS (their Basis): two items of width: 100%, with short
// content, are each on a line of their own (as containers of stories, which
// were all on one line).
func TestWrapPercentWidth(t *testing.T) {
	src := `<div style="display: flex; flex-wrap: wrap; width: 400px">` +
		`<div id="a" style="width: 100%">A</div><div id="b" style="width: 100%">B</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		a, b := ws["a"], ws["b"]
		require.NotNil(t, a)
		require.NotNil(t, b)
		assert.Greater(t, b.Geom.Pos.Total.Y, a.Geom.Pos.Total.Y, "b is on the line below a")
		assert.InDelta(t, 400*dp, a.Geom.Size.Actual.Total.X, float64(2*dp), "a fills its line")
	})
}

// TestUnitlessLength tests that a length without a unit is only valid in
// the attributes of HTML, and in style sheets in quirks mode.
func TestUnitlessLength(t *testing.T) {
	page := `<body style="margin:0"><div id="out" style="width:400px"><div id="a" style="width:50px;width:220">a</div><table id="b" width="150" cellspacing="0" cellpadding="0"><tr><td>b</td></tr></table><div id="c" style="width:calc(100% - 2 * 50px)">c</div></div></body>`
	for doctype, want := range map[string]float32{
		"<!DOCTYPE html>": 50,
		"":                220,
		`<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN">`:                                        220,
		`<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN" "http://www.w3.org/TR/html4/loose.dtd">`: 50,
	} {
		widgetsByID(t, doctype+page, func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, want, ws["a"].Geom.Size.Actual.Total.X/dp, 1, doctype)
			assert.InDelta(t, 150, ws["b"].Geom.Size.Actual.Total.X/dp, 1, doctype)
			assert.InDelta(t, 300, ws["c"].Geom.Size.Actual.Total.X/dp, 2, doctype)
		})
	}
}

// TestTableSpanOverlap tests that a cell that spans columns can overlap one
// that spans rows from above, and that the height of a cell that spans rows
// goes to the rows that are not empty.
func TestTableSpanOverlap(t *testing.T) {
	src := `<!DOCTYPE html><body style="margin:0"><table cellspacing="0" cellpadding="0"><tr><td id="a"></td>
<td id="b" rowspan="2"><div style="width:44px;height:50px"></div></td></tr>
<tr><td id="c" colspan="2"><div style="width:44px;height:30px"></div></td></tr>
<tr><td id="d">d</td></tr></table></body>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		y := func(id string) float32 { return (ws[id].Geom.Pos.Total.Y - ws["b"].Geom.Pos.Total.Y) / dp }
		assert.InDelta(t, 0, y("c"), 1)
		assert.InDelta(t, 50, y("d"), 1)
		assert.InDelta(t, 0, (ws["c"].Geom.Pos.Total.X-ws["a"].Geom.Pos.Total.X)/dp, 1)
	})
}

// TestCalcMaxWidth tests that a max-width that is a calc() of a percentage
// and a length only limits the width, for boxes in and out of the flow.
func TestCalcMaxWidth(t *testing.T) {
	for _, pos := range []string{"static", "absolute"} {
		box := func(id, style string) string {
			return `<div id="` + id + `" style="position: ` + pos + `; height: 10px; ` + style + `"></div>`
		}
		widgetsByID(t, `<div style="width: 400px; height: 200px; position: relative">`+
			box("fixed", "width: 100px; max-width: calc(100% - 20px)")+
			box("wide", "width: 900px; max-width: calc(100% - 20px)")+
			box("half", "width: 50%; max-width: calc(100% - 20px)")+
			box("max", "width: calc(100% - 20px); max-width: 300px")+
			box("min", "width: calc(100% - 350px); min-width: 80px")+`</div>`,
			func(ws map[string]*core.WidgetBase, dp float32) {
				for id, w := range map[string]float32{"fixed": 100, "wide": 380, "half": 200, "max": 300, "min": 80} {
					assert.InDelta(t, w*dp, ws[id].Geom.Size.Actual.Total.X, 2, pos+" "+id)
				}
			})
	}
}

// TestFrColumnsWideItems tests that fr columns have their fractions of the
// width of the page when their items would rather be wider than all of it.
func TestFrColumnsWideItems(t *testing.T) {
	text := strings.Repeat("some long text ", 80)
	widgetsByID(t, `<body style="margin: 0; display: grid; grid-template-columns: 3fr 1fr">`+
		`<div id="a"><p>`+text+`</p></div><div id="b"><p>`+text+`</p></div></body>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			a, b := ws["a"].Geom.Size.Actual.Total.X, ws["b"].Geom.Size.Actual.Total.X
			assert.Greater(t, b, 50*dp)
			assert.InDelta(t, 3*b, a, float64(4*dp))
		})
}

// TestThumbnailMinHeight tests that an image that fills a box of a given
// aspect, with a min-height of 1px, is as high as the box.
func TestThumbnailMinHeight(t *testing.T) {
	const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	widgetsByID(t, `<div style="width: 320px"><div style="position: relative; padding-top: 56.25%">`+
		`<img id="img" src="`+pixel+`" style="position: absolute; top: 0; left: 0; width: 100%; height: 100%; min-height: 1px; min-width: 1px"></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 320*dp, ws["img"].Geom.Size.Actual.Total.X, 2)
			assert.InDelta(t, 180*dp, ws["img"].Geom.Size.Actual.Total.Y, 2)
		})
}

// TestDisabledStyleLink tests that a disabled link to a style sheet does not
// apply.
func TestDisabledStyleLink(t *testing.T) {
	ctx := NewContext()
	for attrs, applies := range map[string]bool{`rel="stylesheet"`: true, `rel="stylesheet" disabled`: false, `rel="icon"`: false} {
		doc, err := html.Parse(strings.NewReader(`<link ` + attrs + ` href="a.css">`))
		require.NoError(t, err)
		n := doc.FirstChild.FirstChild.FirstChild
		assert.Equal(t, applies, ctx.styleLinkApplies(n), attrs)
	}
}

// TestGridAlignContentEnd tests that the rows of a grid with an
// align-content other than stretch are as high as their items, and are
// placed in its extra height, while the items of a row are still as high as
// it (as the hint at the end of the first screen of kaioreilly.com, which
// was as high as the rest of it, taking the clicks on the canvas).
func TestGridAlignContentEnd(t *testing.T) {
	for _, tt := range []struct {
		content     string
		top, height float32
	}{{"end", 200, 50}, {"center", 100, 50}, {"start", 0, 50}, {"stretch", 0, 150}} {
		widgetsByID(t, `<style>*{margin:0;padding:0}#g{display:grid;grid-template-columns:1fr 1fr;height:300px;align-content:`+tt.content+`}</style>
<div id="g"><div id="a" style="min-height:50px"></div><div id="b" style="min-height:20px"></div><div id="c" style="min-height:50px"></div><div></div></div>`,
			func(ws map[string]*core.WidgetBase, dp float32) {
				g, a, b := ws["g"], ws["a"], ws["b"]
				assert.InDelta(t, tt.top*dp, a.Geom.Pos.Total.Y-g.Geom.Pos.Content.Y, 2, tt.content)
				assert.InDelta(t, tt.height*dp, a.Geom.Size.Actual.Total.Y, 2, tt.content)
				assert.InDelta(t, tt.height*dp, b.Geom.Size.Actual.Total.Y, 2, tt.content)
			})
	}
}

// TestHiddenInline tests that a hidden element does not break the line of
// text that it is in.
func TestHiddenInline(t *testing.T) {
	b := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), b, `<p><span>Click</span><span style="display:none">Tap</span> anywhere</p>`))
	var texts []string
	b.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		if tx, ok := cw.(*core.Text); ok {
			texts = append(texts, tx.Text)
		}
		return tree.Continue
	})
	assert.Equal(t, []string{"<span>Click</span> anywhere"}, texts)
}

// TestFlexGrowFromWidth tests that a flex item with a width and a grow
// grows from it, as its flex-basis is auto (as the search field of
// craigslist.org, of width: 1em, which was 1em wide), up to its max-width.
func TestFlexGrowFromWidth(t *testing.T) {
	src := `<div style="width: 400px"><div id="row" style="display: flex; width: 100%"><span>find</span>
<input id="in" style="width: 1em; flex-grow: 1; margin: 0; padding: 0; border: 0"></div>
<div style="display: flex"><div id="a" style="width: 50px; flex-grow: 1">a</div><div id="b" style="width: 50px; flex-grow: 1; max-width: 80px">b</div><div id="c" style="width: 50px">c</div></div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		row, in := ws["row"], ws["in"]
		require.NotNil(t, in)
		assert.Greater(t, in.Geom.Size.Actual.Total.X, 340*dp)
		assert.InDelta(t, row.Geom.Pos.Total.X+400*dp, in.Geom.Pos.Total.X+in.Geom.Size.Actual.Total.X, 3)
		assert.InDelta(t, 270*dp, ws["a"].Geom.Size.Actual.Total.X, 3)
		assert.InDelta(t, 80*dp, ws["b"].Geom.Size.Actual.Total.X, 3)
		assert.InDelta(t, 50*dp, ws["c"].Geom.Size.Actual.Total.X, 3)
	})
}

// TestInlineSpaces tests the white space of text that is in elements, which
// collapses with that before them, and that no-break spaces do not.
func TestInlineSpaces(t *testing.T) {
	for in, want := range map[string]string{
		"a <b> c</b>":                        "a <b>c</b>",
		"<b> a </b> c ":                      "<b>a </b>c|lead|trail",
		"<i>a <br> </i> b":                   "<i>a<br></i>b",
		"\u00a0 \u00a0a":                     "\u00a0 \u00a0a",
		`x<a href="u"> y </a><span> </span>`: `x<a href="u"> y</a><span></span>||trail`,
		" <br> x":                            "<br>x|lead",
	} {
		got, lead, trail := collapseMarkup(in)
		text, flags, _ := strings.Cut(want, "|")
		assert.Equal(t, text, got, in)
		assert.Equal(t, strings.Contains(flags, "lead"), lead, in)
		assert.Equal(t, strings.Contains(flags, "trail"), trail, in)
	}
	for in, want := range map[string]string{
		"a<br>": "a", "a<br><br>": "a<br>\u00a0", "<br>": "\u00a0", "<b>a<br></b>": "<b>a</b>", "a<br>b": "a<br>b", "<br><br>": "<br>\u00a0",
	} {
		assert.Equal(t, want, finalBreak(in), in)
	}
}

// TestEmailTable tests the layout of an email (of a store): its line height
// is not valid, with a conditional comment in it, its columns are tables
// with an align of left, a cell with an align of right has an image that is
// a block, and a text ends with two line breaks.
func TestEmailTable(t *testing.T) {
	widgetsByID(t, `<table width="600" cellpadding="0" cellspacing="0"><tr>
		<td id="cell" style="font-size:25px;line-height:3<!--[if !mso]><!-- -->0<!--<![endif]-->px;"><span id="s">One</span><br>two</td></tr>
		<tr><td align="center"><table id="a" align="left" width="300" cellpadding="0" cellspacing="0"><tr><td height="50">a</td></tr></table><table id="b" align="left" width="275" cellpadding="0" cellspacing="0"><tr><td>b</td></tr></table></td></tr>
		<tr><td align="right"><a href="x"><div id="r" style="width:112px;height:46px"></div></a></td></tr></table>
		<div id="one" style="font-size:20px;line-height:20px">x<br></div><div id="two" style="font-size:20px;line-height:20px">x<br><br> </div>
		<div style="width:600px"><span id="n1" style="display:inline-block">a&nbsp; &nbsp; &nbsp;b</span> <span id="n2" style="display:inline-block">a b</span></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		size := func(id string) math32.Vector2 { return ws[id].Geom.Size.Actual.Total.DivScalar(dp) }
		pos := func(id string) math32.Vector2 { return ws[id].Geom.Pos.Total.DivScalar(dp) }
		assert.Greater(t, size("cell").Y, float32(50))
		assert.Equal(t, pos("a").Y, pos("b").Y)
		assert.InDelta(t, 300, pos("b").X-pos("a").X, 1)
		assert.InDelta(t, 600-112, pos("r").X-pos("cell").X, 1)
		assert.InDelta(t, 20, size("one").Y, 1)
		assert.InDelta(t, 40, size("two").Y, 1)
		assert.Greater(t, size("n1").X, size("n2").X+10)
	})
}

// TestWiderThanParent tests a block of a width of calc(100% + 16px), in a
// scrolling panel (as the current item of the contents of Wikipedia), which
// is as much wider than its parent, and does not make it wider.
func TestWiderThanParent(t *testing.T) {
	widgetsByID(t, `<div style="width:200px"><div style="overflow:hidden auto;max-height:300px;padding:0 10px"><ul id="p" style="margin:0;padding:0"><li style="list-style:none;padding-left:12px"><a id="a" style="display:block"><div id="w" style="width:calc(100% + 16px)">Top</div></a></li></ul></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			width := func(id string) float32 { return ws[id].Geom.Size.Actual.Content.X / dp }
			assert.InDelta(t, 180, width("p"), 1) // (of their content boxes)
			assert.InDelta(t, 168, width("a"), 1)
			assert.InDelta(t, 184, width("w"), 1)
		})
}

// TestFigureVideo tests a floated figure displayed as a table, with a caption
// under a video, which is as wide as the video (as those of Wikipedia), so
// that the text after it is beside it.
func TestFigureVideo(t *testing.T) {
	widgetsByID(t, `<div style="width:600px"><figure id="f" style="display:table;float:right;margin:0"><span><video width="250" height="141"></video></span><figcaption style="display:table-caption;caption-side:bottom">`+strings.Repeat("A long caption. ", 10)+`</figcaption></figure><p id="p">`+strings.Repeat("Some text. ", 40)+`</p></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 250, ws["f"].Geom.Size.Actual.Total.X/dp, 12)
			assert.InDelta(t, 350, ws["p"].Geom.Size.Actual.Total.X/dp, 12)
		})
}

// TestGridOverlapEnd has a title over all of the columns of a grid with a
// button in the last of them, and content below both.
func TestGridOverlapEnd(t *testing.T) {
	widgetsByID(t, `<div style="display:grid;width:300px;grid-template-rows:[head-start] auto [head-end body-start] auto [body-end];grid-template-columns:repeat(3,100px)">
<div id="title" style="grid-row:head;grid-column:1/4">Title</div>
<div id="button" style="grid-row:head;grid-column:3/4">Hide</div>
<div id="body" style="grid-row:body;grid-column:1/4">Content</div></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		title, button, body := ws["title"].Geom, ws["button"].Geom, ws["body"].Geom
		assert.InDelta(t, title.Pos.Total.Y, button.Pos.Total.Y, 1, "in the same row")
		assert.InDelta(t, title.Pos.Total.X+200*dp, button.Pos.Total.X, 2, "in the last column")
		assert.InDelta(t, title.Pos.Total.X, body.Pos.Total.X, 1, "at the start")
		assert.Greater(t, body.Pos.Total.Y, title.Pos.Total.Y, "below the title")
		assert.InDelta(t, 300*dp, body.Size.Actual.Total.X, 2)
	})
}

// TestAbsoluteWidthNoScroll has long text in absolute boxes as wide as their
// block, and a box centered by a translation, in a frame that they fit in.
func TestAbsoluteWidthNoScroll(t *testing.T) {
	text := strings.Repeat("long text of a link ", 40)
	widgetsByID(t, `<div id="scroll" style="width:300px;height:400px;overflow:auto"><div style="position:relative;height:300px">
<div style="position:absolute;inset:0">`+text+`</div><div style="position:absolute;top:0;left:0;width:100%">`+text+`</div>
<div style="position:absolute;top:0;left:50%;width:200px;transform:translateX(-50%)">centered</div></div></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.False(t, core.AsFrame(ws["scroll"].This).HasScroll[math32.X])
	})
}

// widgetsInFrame is [widgetsByID] with the HTML in a frame of 400 by 300
// that does not scroll, which contains the absolute elements in it.
func widgetsInFrame(t *testing.T, src string, fun func(ws map[string]*core.WidgetBase, dp float32)) {
	bd := core.NewBody()
	fr := core.NewFrame(bd)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Min.Set(units.Dp(400), units.Dp(300))
		s.Max = s.Min
	})
	require.NoError(t, ReadHTMLString(NewContext(), fr, src))
	core.RenderImage(bd, func() {}, core.Locked(bd, func() {
		ws := map[string]*core.WidgetBase{}
		fr.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
			if id, ok := cwb.Property("id").(string); ok {
				ws[id] = cwb
			}
			return tree.Continue
		})
		fun(ws, bd.Styles.UnitContext.Dots(units.UnitDp))
	}))
}

// TestAbsoluteTakesNoSpace tests that an absolute element that is wider and
// higher than the content of the page takes no space from it.
func TestAbsoluteTakesNoSpace(t *testing.T) {
	for _, abs := range []string{"", `<div style="position:absolute;top:0;left:0;width:350px;height:250px"></div>`} {
		widgetsInFrame(t, `<style>body{margin:0}</style>`+abs+`<div id="a" style="min-width:0;height:20px"></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 400*dp, ws["a"].Geom.Size.Actual.Total.X, 2, abs)
		})
	}
}

// TestTopPercentHeight tests that the percentage height of an absolute
// element at the top of a page is of its containing block, not the window.
func TestTopPercentHeight(t *testing.T) {
	widgetsInFrame(t, `<div id="a" style="position:absolute;top:0;width:10px;height:50%"></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.InDelta(t, 150*dp, ws["a"].Geom.Size.Actual.Total.Y, 2)
	})
}

// TestFitHeightNotDefinite tests that the height of an element out of flow
// that is as high as its content is not that of its insets, of which a
// percentage would be the height of a child.
func TestFitHeightNotDefinite(t *testing.T) {
	widgetsByID(t, `<div style="position:relative;width:200px;height:300px"><div id="fit" style="position:absolute;inset:0;height:fit-content;overflow:auto">`+
		`<div id="kid" style="height:50%"><div style="height:40px"></div></div></div></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		assert.InDelta(t, 40*dp, ws["kid"].Geom.Size.Actual.Total.Y, 2)
		assert.InDelta(t, 40*dp, ws["fit"].Geom.Size.Actual.Total.Y, 2)
	})
}

// TestGridAlignContentRows tests the rows of a grid with an align-content of
// start that has an item that spans rows, and one with a row of 1fr, which
// takes the extra height in any case.
func TestGridAlignContentRows(t *testing.T) {
	const grid = `<style>*{margin:0;padding:0}</style><div style="display:grid;grid-template-columns:1fr 1fr;height:300px;align-content:start;`
	widgetsByID(t, grid+`"><div id="span" style="grid-row:span 2"></div><div style="min-height:50px"></div><div style="min-height:30px"></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 80*dp, ws["span"].Geom.Size.Actual.Total.Y, 3, "as high as its rows")
		})
	widgetsByID(t, grid+`grid-template-rows:auto 1fr"><div id="a" style="min-height:50px"></div><div></div><div id="b" style="min-height:30px"></div><div></div></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.InDelta(t, 300*dp, ws["a"].Geom.Size.Actual.Total.Y+ws["b"].Geom.Size.Actual.Total.Y, 3, "the row of 1fr is the rest")
		})
}

// TestMinHeights tests a min-height with a height of a percentage, and one
// that is a percentage.
func TestMinHeights(t *testing.T) {
	const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	widgetsByID(t, `<div style="position:relative;width:100px;height:200px">
<div id="tiny" style="height:100%;min-height:1px"></div>
<img id="img" src="`+pixel+`" style="position:absolute;top:0;left:0;width:50px;height:100%;min-height:20px"></div>
<div style="position:relative;width:100px;height:200px"><img id="full" src="`+pixel+`" style="position:absolute;top:0;left:0;width:50px;height:10%;min-height:100%"></div>
<div style="width:100px;height:200px"><div id="half" style="min-height:50%"></div></div>`, func(ws map[string]*core.WidgetBase, dp float32) {
		for id, h := range map[string]float32{"tiny": 200, "img": 200, "full": 200, "half": 100} {
			assert.InDelta(t, h*dp, ws[id].Geom.Size.Actual.Total.Y, 2, id)
		}
	})
}

// TestSpacesBesideWidgets tests that the spaces of text beside inline
// widgets are kept, but not those at the ends of the line, and that a
// paragraph of only a no-break space has a line.
func TestSpacesBesideWidgets(t *testing.T) {
	bd := core.NewBody()
	require.NoError(t, ReadHTMLString(NewContext(), bd, `<p> before <button>x</button> after </p><p>&nbsp;</p>`))
	var texts []string
	bd.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		if tx, ok := cw.(*core.Text); ok {
			texts = append(texts, tx.Text)
		}
		return tree.Continue
	})
	assert.Equal(t, []string{"before\u00a0", "x", "\u00a0after", "\u00a0"}, texts)
	res, lead, trail := collapseMarkup(" a  b<b")
	assert.Equal(t, "a b<b", res, "an unclosed tag ends")
	assert.True(t, lead)
	assert.False(t, trail)
}

// TestCenteredTableText tests that a table in a center element is centered,
// but not the text in it.
func TestCenteredTableText(t *testing.T) {
	widgetsByID(t, `<div style="width:400px"><center><table id="table"><tr><td id="cell" style="width:200px">text</td></tr></table></center></div>`,
		func(ws map[string]*core.WidgetBase, dp float32) {
			assert.Equal(t, text.Start, ws["cell"].Styles.Text.Align)
			assert.Greater(t, ws["table"].Geom.Pos.Total.X, 80*dp)
		})
}

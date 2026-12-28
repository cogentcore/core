// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSpaceBetweenInlineBlocks tests that the white space between inline
// blocks (as the words of a heading, each in an inline block for
// animating them) is a space, as in browsers, but not the white
// space at the start and end of the line.
func TestSpaceBetweenInlineBlocks(t *testing.T) {
	b := core.NewBody()
	ctx := NewContext()
	assert.NoError(t, ReadHTMLString(ctx, b, "<h1> <span style=\"display: inline-block\">Software</span> <span style=\"display: inline-block\">still</span> </h1>"))
	var items []string
	var sp *core.WidgetBase
	b.WalkDown(func(n tree.Node) bool {
		if tx, ok := n.(*core.Text); ok {
			items = append(items, tx.Text)
		} else if strings.HasPrefix(n.AsTree().Name, "space") {
			items = append(items, "space")
			sp = core.AsWidget(n)
		}
		return tree.Continue
	})
	assert.Equal(t, []string{"Software", "space", "still"}, items)
	if sp == nil {
		return
	}
	core.RenderImage(b, core.Locked(b, func() {
		assert.Greater(t, sp.Geom.Size.Actual.Total.X, float32(5), "as wide as a space")
	}))
}

// TestInlineBoxes tests the inline elements that are boxes of their own in
// their lines: a tag with a border that does not wrap (as the tags of
// lobste.rs) has its border, and links with horizontal padding and no text
// beside them (as the footer of lobste.rs) have their padding, while code
// with padding in a paragraph is text in it.
func TestInlineBoxes(t *testing.T) {
	src := `<p id="story">A story <a id="tag" href="#t" style="border: 1px solid #cc0; border-radius: 5px; white-space: nowrap; padding: 0 4px">rust</a> example.com</p>` +
		`<nav id="nav"><a id="about" href="/about" style="padding-left: 12px">About</a> <a href="/tags" style="padding-left: 12px">Tags</a></nav>` +
		`<p id="para">Some <code id="code" style="padding: 0 4px">code</code> in text.</p>` +
		`<div id="side" style="font-size: 16px; line-height: 20px"><a id="pad" href="/a" style="padding: 8px 2px">Archive</a></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		require.NotNil(t, ws["tag"], "the tag is a box")
		assert.InDelta(t, 1*dp, ws["tag"].Styles.Border.Width.Top.Dots, 0.5, "with its border")
		require.NotNil(t, ws["about"], "the padded link is a box")
		assert.InDelta(t, 12*dp, ws["about"].Styles.Padding.Left.Dots, 1, "with its padding")
		assert.Nil(t, ws["code"], "the code in text is text")
		require.NotNil(t, ws["pad"])
		assert.Less(t, float32(ws["side"].Geom.TotalBBox.Dy()), 26*dp, "its vertical padding does not make its line higher")
	})
}

// TestInlineRunWithAbsolute tests an absolutely positioned element between
// inline blocks (as reply info between a reply button and the actions
// of a posting): it is out of the flow, and
// does not break the line, so the inline blocks are on one line.
func TestInlineRunWithAbsolute(t *testing.T) {
	src := `<div style="width: 600px"><button id="reply">reply</button>` +
		`<div style="position: absolute"></div>` +
		`<div id="fav" style="display: inline-block; width: 60px">favorite</div><div id="hide" style="display: inline-block; width: 60px">hide</div></div>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		reply, fav, hide := ws["reply"].Geom.TotalBBox, ws["fav"].Geom.TotalBBox, ws["hide"].Geom.TotalBBox
		assert.Less(t, fav.Min.Y, reply.Max.Y, "the actions are on the line of the button")
		assert.Greater(t, fav.Min.X, reply.Max.X-1, "after it")
		assert.Equal(t, fav.Min.Y, hide.Min.Y)
	})
}

// TestBlockInInline tests that a block in an inline element is laid out in
// the width of the block that the element is in, so that auto margins
// center it, and gets the inherited styles and the opacity of the element,
// as does the text beside it.
func TestBlockInInline(t *testing.T) {
	src := `<!DOCTYPE html><body style="margin:0"><div id="out" style="width:400px">
<a href="x"><table id="tab" cellspacing="0" cellpadding="0" style="margin:0 auto"><tr><td><div style="width:60px;height:10px"></div></td></tr></table></a>
<span><a href="x"><img id="im" style="display:block;margin:0 auto" width="100" height="20"></a></span>
<span style="font-size:10px;opacity:0"><div id="in">one</div>, two</span></div></body>`
	widgetsByID(t, src, func(ws map[string]*core.WidgetBase, dp float32) {
		x := ws["out"].Geom.Pos.Total.X
		assert.InDelta(t, 170, (ws["tab"].Geom.Pos.Total.X-x)/dp, 1)
		assert.InDelta(t, 150, (ws["im"].Geom.Pos.Total.X-x)/dp, 1)
		n := 0
		ws["out"].WalkDown(func(k tree.Node) bool {
			if tx, ok := k.(*core.Text); ok {
				n++
				assert.InDelta(t, 10, tx.Styles.Font.Size.Dots/dp, 0.1, tx.Text)
			}
			return tree.Continue
		})
		assert.Equal(t, 2, n)
		assert.Equal(t, float32(0), ws["in"].Styles.Opacity)
		last := ws["out"].Children[len(ws["out"].Children)-1].(core.Widget).AsWidget()
		assert.Equal(t, float32(0), last.Styles.Opacity)
	})
}

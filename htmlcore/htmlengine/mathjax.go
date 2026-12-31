// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/text/shaped"
	"golang.org/x/net/html"
)

// The math that MathJax typesets as HTML (its CHTML output, of version 3 and
// 4) is made of elements of its own (mjx-*), nested deeply: each character
// is a box with no width and no height, with the size of the character as
// its padding, and boxes, tables, and struts place them, with lines of no
// height. The whole of a formula (an mjx-math) is one [MathBox], which places
// what is in it by the rules of CSS for the kinds of boxes that are used:
// inline, inline-block, block, and table, without breaking any lines.

// mathJaxXHeight is the height of an x that is used for ex and the middle
// alignment, relative to the font size.
const mathJaxXHeight = 0.43

// mathJaxDisplay is the kind of box that an element of MathJax is.
type mathJaxDisplay int32

const (
	mathJaxInline mathJaxDisplay = iota // inline, inline-block, or a text
	mathJaxBlock
	mathJaxTable
	mathJaxRow
	mathJaxCell
)

// mathJaxNode is an element or a text of a formula of MathJax.
type mathJaxNode struct {
	mathFont

	name     string
	text     string
	children []*mathJaxNode

	display mathJaxDisplay

	// inLine is whether it is in a line, also if it is a table.
	inLine bool

	width, minWidth, height, minHeight mathLength
	spacing                            mathLength // letter-spacing
	lineHeight                         string
	valign                             string

	// the sides are from the top, clockwise
	margin, padding, border, inset [4]mathLength
	marginAuto                     bool // centered
	noBorder                       [4]bool

	absolute, borderBox, clipped bool

	// rotate is the angle that it is turned by, around its left end.
	rotate float32

	// clip is the direction in which what is in it is cut to its box, as
	// the part of a stretched character that is repeated, if any, and repeat
	// is whether its character is repeated to fill it.
	clip   math32.Dims
	isClip bool
	repeat bool

	// the font, height of the lines, and preferred width in the layout
	st     mathStyle
	lh     float32
	pref   float32
	lines  []*shaped.Lines
	hasPre bool
}

// isMathJax returns whether the given element is a formula of MathJax that
// has a [MathBox].
func isMathJax(n *html.Node) bool {
	return n.Type == html.ElementNode && n.Data == "mjx-math" && n.Parent != nil &&
		n.Parent.Data == "mjx-container" && strings.EqualFold(GetAttr(n.Parent, "jax"), "CHTML")
}

// handleMathJax handles a formula of MathJax.
func handleMathJax(ctx *Context) core.Widget {
	root := ctx.mathJaxNode(ctx.Node)
	if root == nil {
		return nil
	}
	// what applies to the box itself is of its widget
	root = &mathJaxNode{mathFont: mathFont{scale: 1, align: root.align}, children: root.children, width: root.width, display: mathJaxBlock}
	mb := New[MathBox](ctx)
	mb.ctx, mb.mathJax = ctx, root
	return mb
}

// mathJaxNode returns the given node of a formula with those in it, or nil
// if it is not rendered.
func (c *Context) mathJaxNode(n *html.Node) *mathJaxNode {
	switch n.Type {
	case html.TextNode:
		if strings.Trim(n.Data, " \n\t\r") == "" {
			return nil
		}
		return &mathJaxNode{mathFont: mathFont{scale: 1}, text: n.Data, inLine: true}
	case html.ElementNode:
	default:
		return nil
	}
	mn := &mathJaxNode{name: n.Data}
	mn.mathFont = c.mathFont(n)
	mn.hidden = mn.hidden || c.declaration(n, "visibility") == "hidden"
	if !c.mathJaxBox(mn, func(props ...string) (string, string) { return c.lastDeclaration(n, props...) }) {
		return nil
	}
	if n.Data == "mjx-break" { // (a space, made narrower)
		ls := parseMathLength(c.declaration(n, "letter-spacing"))
		mn.width = mathLength{em: 1 + ls.em, set: true}
		return mn
	}
	if t := c.pseudoContent(n, "before"); t != "" && n.Data == "mjx-c" { // (version 3)
		win := c.pseudoDecls(n, "before")
		bn := &mathJaxNode{mathFont: mathFont{scale: 1}, name: "before"}
		c.mathJaxBox(bn, func(props ...string) (string, string) {
			var last *cssDecl
			for _, p := range props {
				if d := win[p]; d != nil && (last == nil || d.rank() > last.rank() || d.rank() == last.rank() &&
					(d.specificity > last.specificity || d.specificity == last.specificity && d.order > last.order)) {
					last = d
				}
			}
			if last == nil {
				return "", ""
			}
			return last.Property, last.Value
		})
		bn.children = []*mathJaxNode{{mathFont: mathFont{scale: 1}, text: t, inLine: true}}
		mn.children = append(mn.children, bn)
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if k := c.mathJaxNode(ch); k != nil {
			if k.text != "" && mn.spacing.set {
				// (the characters of a line that is stretched overlap)
				for _, r := range k.text {
					rn := &mathJaxNode{mathFont: mathFont{scale: 1}, text: string(r), inLine: true}
					rn.margin[1] = mn.spacing
					mn.children = append(mn.children, rn)
				}
				continue
			}
			mn.children = append(mn.children, k)
		}
	}
	mn.wrapRows()
	if n.Data == "mjx-ext" && n.Parent != nil {
		mn.isClip = true
		mn.clip = math32.X
		if n.Parent.Data == "mjx-stretchy-v" {
			mn.clip = math32.Y
		}
		mn.repeat = len(mn.children) > 0 && mn.children[0].name == "mjx-c"
	}
	return mn
}

// wrapRows puts the table rows in the element that are not in a table in
// one, as CSS does.
func (mn *mathJaxNode) wrapRows() {
	if mn.display == mathJaxTable || !slices.ContainsFunc(mn.children, func(k *mathJaxNode) bool { return k.display == mathJaxRow }) {
		return
	}
	var children []*mathJaxNode
	var table *mathJaxNode
	for _, k := range mn.children {
		if k.display != mathJaxRow {
			children = append(children, k)
			table = nil
			continue
		}
		if table == nil {
			table = &mathJaxNode{mathFont: mathFont{scale: 1}, display: mathJaxTable, inLine: mn.inLine}
			children = append(children, table)
		}
		table.children = append(table.children, k)
	}
	mn.children = children
}

// mathJaxBox sets the properties of the box of the given element, from the
// given function for the last declaration of any of the given properties. It
// returns false if it is not displayed.
func (c *Context) mathJaxBox(mn *mathJaxNode, last func(props ...string) (prop, value string)) bool {
	value := func(props ...string) string {
		_, v := last(props...)
		return strings.TrimSpace(strings.ToLower(v))
	}
	length := func(p string) mathLength { return parseMathLength(value(p)) }
	switch value("display") {
	case "none":
		return false
	case "block", "flex":
		mn.display = mathJaxBlock
	case "table":
		mn.display = mathJaxTable
	case "inline-table":
		mn.display, mn.inLine = mathJaxTable, true
	case "table-row":
		mn.display = mathJaxRow
	case "table-cell":
		mn.display = mathJaxCell
	default:
		mn.inLine = true
	}
	mn.absolute = value("position") == "absolute"
	mn.borderBox = value("box-sizing") == "border-box"
	mn.clipped = value("overflow") == "hidden"
	mn.width, mn.minWidth, mn.height, mn.minHeight = length("width"), length("min-width"), length("height"), length("min-height")
	mn.spacing = length("letter-spacing")
	mn.lineHeight, mn.valign = value("line-height"), value("vertical-align")
	if a, ok := strings.CutPrefix(value("transform"), "rotate("); ok {
		if f, err := strconv.ParseFloat(strings.TrimSuffix(a, "rad)"), 32); err == nil {
			mn.rotate = float32(f)
		}
	}
	for i, side := range []string{"top", "right", "bottom", "left"} {
		sides := func(name string) mathLength {
			p, v := last(name, name+"-"+side)
			if p == name {
				return sideLength(v, i)
			}
			return parseMathLength(v)
		}
		mn.margin[i], mn.padding[i], mn.inset[i] = sides("margin"), sides("padding"), length(side)
		if i == 3 {
			p, v := last("margin", "margin-left")
			fs := strings.Fields(v)
			mn.marginAuto = p == "margin" && len(fs) > 1 && fs[1] == "auto" || p == "margin-left" && v == "auto"
		}
		p, v := last("border", "border-width", "border-"+side, "border-"+side+"-width")
		if p == "border-width" {
			mn.border[i] = sideLength(v, i)
		} else {
			for _, f := range strings.Fields(v) {
				if l := parseMathLength(f); l.set {
					mn.border[i] = l
					break
				}
			}
		}
		mn.noBorder[i] = strings.Contains(value("border", "border-color", "border-"+side, "border-"+side+"-color"), "transparent")
	}
	return true
}

// mathJaxLaid is an element of MathJax, placed: its border box, and what to
// render, relative to its top left corner.
type mathJaxLaid struct {
	mathLayout
	height float32

	// base is the baseline, from the top, if it has any lines.
	base    float32
	hasBase bool
}

// mathJax places the given formula, in the given width, if it depends on it.
func (lt *mathLayouter) mathJax(root *mathJaxNode, st mathStyle, avail float32) mathLayout {
	lt.resolve(root, st, 0)
	w := avail
	if w <= 0 {
		w = lt.prefer(root)
	}
	in := lt.content(root, w, -1)
	base := in.height
	if in.hasBase {
		base = in.base
	}
	ml := mathLayout{width: w, ascent: base, descent: in.height - base}
	ml.add(&in.mathLayout, 0, -base)
	return ml
}

// resolve sets the fonts and heights of the lines of the given element and
// those in it, and shapes the texts.
func (lt *mathLayouter) resolve(mn *mathJaxNode, st mathStyle, lh float32) {
	mn.st = st.with(lt.mb.ctx, &mn.mathFont)
	mn.lh, mn.hasPre = lh, false
	if v := mn.lineHeight; v != "" && v != "normal" && v != "inherit" {
		if f, err := strconv.ParseFloat(v, 32); err == nil {
			mn.lh = float32(f) * mn.st.size
		} else if l := parseMathLength(v); l.set {
			mn.lh = lt.dots(l, &mn.st, mn.st.size)
		}
	}
	mn.lines = nil
	if mn.text != "" {
		for t := range strings.SplitSeq(mn.text, "\n") {
			mn.lines = append(mn.lines, lt.shape(strings.Trim(t, "\t\r"), mn.st))
		}
	}
	for _, k := range mn.children {
		lt.resolve(k, mn.st, mn.lh)
	}
}

// len returns the given length of the element, in the given width.
func (lt *mathLayouter) len(mn *mathJaxNode, l mathLength, avail float32) float32 {
	return lt.dots(l, &mn.st, avail)
}

// space returns the padding and border of the given side of the element.
func (lt *mathLayouter) space(mn *mathJaxNode, side int) float32 {
	return lt.len(mn, mn.padding[side], 0) + lt.len(mn, mn.border[side], 0)
}

// margins returns the left and right margins of the element.
func (lt *mathLayouter) margins(mn *mathJaxNode) (left, right float32) {
	return lt.len(mn, mn.margin[3], 0), lt.len(mn, mn.margin[1], 0)
}

// prefer returns the preferred width of the border box of the given
// element, for what is in it.
func (lt *mathLayouter) prefer(mn *mathJaxNode) float32 {
	if mn.hasPre {
		return mn.pref
	}
	mn.hasPre = true
	mn.pref = 0
	if mn.text != "" {
		for _, ls := range mn.lines {
			if ls != nil {
				mn.pref = max(mn.pref, ls.Lines[0].Bounds.Size().X)
			}
		}
		return mn.pref
	}
	space := lt.space(mn, 1) + lt.space(mn, 3)
	switch {
	case mn.width.set && mn.width.pct == 0 && mn.display != mathJaxCell: // (a cell is not less wide than what is in it)
		mn.pref = lt.len(mn, mn.width, 0)
		if !mn.borderBox {
			mn.pref += space
		}
	case mn.display == mathJaxTable:
		for _, w := range lt.columns(lt.rows(mn)) {
			mn.pref += w
		}
		mn.pref += space
	default:
		var line float32
		for _, k := range mn.children {
			if k.absolute {
				continue
			}
			l, r := lt.margins(k)
			w := l + lt.prefer(k) + r
			if !k.inLine {
				line = 0
				mn.pref = max(mn.pref, w)
				continue
			}
			line += w
			mn.pref = max(mn.pref, line)
		}
		mn.pref += space
	}
	mn.pref = max(mn.pref, lt.minWidth(mn, 0))
	return mn.pref
}

// minWidth returns the minimum width of the border box of the element.
func (lt *mathLayouter) minWidth(mn *mathJaxNode, avail float32) float32 {
	if !mn.minWidth.set {
		return 0
	}
	w := lt.len(mn, mn.minWidth, avail)
	if !mn.borderBox {
		w += lt.space(mn, 1) + lt.space(mn, 3)
	}
	return w
}

// used returns the width of the border box of the element in one with the
// given width.
func (lt *mathLayouter) used(mn *mathJaxNode, avail float32) float32 {
	w := float32(0)
	switch {
	case mn.width.set:
		w = lt.len(mn, mn.width, avail)
		if !mn.borderBox && mn.display != mathJaxTable {
			w += lt.space(mn, 1) + lt.space(mn, 3)
		}
		if mn.display == mathJaxTable {
			w = max(w, lt.prefer(mn))
		}
	case mn.inLine || mn.absolute || mn.display == mathJaxTable:
		w = lt.prefer(mn)
	default:
		l, r := lt.margins(mn)
		w = avail - l - r
	}
	return max(w, lt.minWidth(mn, avail), 0)
}

// box places the given element with the given width of its border box, in
// one with the given height, if it is not negative.
func (lt *mathLayouter) place(mn *mathJaxNode, width, availHeight float32) mathJaxLaid {
	if mn.text != "" {
		return lt.texts(mn)
	}
	var out mathJaxLaid
	out.width = width
	top, right, bottom, left := lt.space(mn, 0), lt.space(mn, 1), lt.space(mn, 2), lt.space(mn, 3)
	height := float32(-1) // of the content
	if mn.height.set && (mn.height.pct == 0 || availHeight >= 0) {
		height = lt.len(mn, mn.height, availHeight)
		if mn.borderBox {
			height = max(height-top-bottom, 0)
		}
	}
	in := lt.content(mn, width-left-right, height)
	if height < 0 {
		height = in.height
	}
	if mn.minHeight.set {
		mh := lt.len(mn, mn.minHeight, 0)
		if mn.borderBox {
			mh -= top + bottom
		}
		height = max(height, mh)
	}
	out.height = top + height + bottom
	out.base, out.hasBase = top+in.base, in.hasBase && !mn.clipped
	lt.paint(&out, mn, out.width, out.height)
	if mn.isClip {
		lt.cut(&in, mn, left, top, right, height)
	}
	out.add(&in.mathLayout, left, top)
	lt.absolutes(&out, mn)
	return out
}

// cut cuts what is in the given element to its box, in the direction that
// it is stretched in, and repeats the character to fill it, if it is.
func (lt *mathLayouter) cut(in *mathJaxLaid, mn *mathJaxNode, left, top, right, height float32) {
	big := 20 * mn.st.size
	pl, pr, pt, pb := lt.len(mn, mn.padding[3], 0), lt.len(mn, mn.padding[1], 0), lt.len(mn, mn.padding[0], 0), lt.len(mn, mn.padding[2], 0)
	clip := math32.B2(-pl, -big, in.width+pr, big)
	if mn.clip == math32.Y {
		clip = math32.B2(-big, -pt, big, height+pb)
	}
	start, end, step := clip.Min.X, clip.Max.X, 0.3*mn.st.size
	if mn.clip == math32.Y {
		start, end = clip.Min.Y, clip.Max.Y
	}
	if mn.repeat && len(in.items) > 0 && end-start < 1000*step {
		it := in.items[0]
		in.items = nil
		if it.lines != nil && end > start {
			off := -it.lines.Lines[0].Offset.Y // (at the baseline)
			for p := start - step; p < end+2*step; p += step {
				if mn.clip == math32.Y {
					it.pos.Y = p + off
				} else {
					it.pos.X = p
				}
				in.items = append(in.items, it)
			}
		}
	}
	if clip.Max.X <= clip.Min.X || clip.Max.Y <= clip.Min.Y {
		in.items = nil
		return
	}
	for i := range in.items {
		in.items[i].clip = clip
	}
}

// texts places a text: its lines, with the baseline of the last.
func (lt *mathLayouter) texts(mn *mathJaxNode) mathJaxLaid {
	var out mathJaxLaid
	out.width, out.hasBase = lt.prefer(mn), true
	for i, ls := range mn.lines {
		out.base = mn.lh * (float32(i) + 0.5)
		if ls != nil && !mn.st.hidden {
			ln := &ls.Lines[0]
			out.items = append(out.items, mathItem{pos: math32.Vec2(-ln.Offset.X, out.base-ln.Offset.Y), lines: ls})
		}
	}
	out.height = mn.lh * float32(len(mn.lines))
	return out
}

// paint adds the background and borders of the given element, with a border
// box of the given size.
func (lt *mathLayouter) paint(out *mathJaxLaid, mn *mathJaxNode, w, h float32) {
	if mn.background != nil {
		lt.box(&out.mathLayout, mn.st, mn.background, 0, 0, w, h)
	}
	clr := mn.st.color
	if mn.borderColor != nil {
		clr = mn.borderColor
	}
	for i := range mn.border {
		b := lt.len(mn, mn.border[i], 0)
		if b <= 0 || mn.noBorder[i] {
			continue
		}
		if mn.rotate != 0 { // (a strike)
			lt.strike(out, mn, clr, w, b)
			return
		}
		b = max(b, 1)
		switch i {
		case 0:
			lt.box(&out.mathLayout, mn.st, clr, 0, 0, w, b)
		case 1:
			lt.box(&out.mathLayout, mn.st, clr, w-b, 0, b, h)
		case 2:
			lt.box(&out.mathLayout, mn.st, clr, 0, h-b, w, b)
		case 3:
			lt.box(&out.mathLayout, mn.st, clr, 0, 0, b, h)
		}
	}
}

// strike adds a line of the given length and thickness, turned around its
// left end.
func (lt *mathLayouter) strike(out *mathJaxLaid, mn *mathJaxNode, clr image.Image, w, b float32) {
	if mn.st.hidden {
		return
	}
	p := ppath.Path{}
	p.MoveTo(0, 0)
	p.LineTo(w, 0)
	p.LineTo(w, b)
	p.LineTo(0, b)
	p.Close()
	p = p.Transform(math32.Rotate2D(mn.rotate))
	big := w + 2*b
	out.items = append(out.items, mathItem{path: p, fill: clr, clip: math32.B2(-big, -big, big, big)})
}

// content places what is in the given element, in its content box of the
// given width, and height, if that is not negative.
func (lt *mathLayouter) content(mn *mathJaxNode, width, height float32) mathJaxLaid {
	if mn.display == mathJaxTable {
		return lt.table(mn, width)
	}
	var out mathJaxLaid
	out.width = width
	var y, margin float32 // (margin is that below the last block)
	var line []*mathJaxNode
	endLine := func() {
		if len(line) == 0 {
			return
		}
		y += margin
		margin = 0
		ln := lt.lineOf(mn, line, width, height)
		out.add(&ln.mathLayout, 0, y)
		out.base, out.hasBase = y+ln.base, true
		y += ln.height
		line = nil
	}
	for _, k := range mn.children {
		if k.absolute {
			continue
		}
		if k.inLine {
			line = append(line, k)
			continue
		}
		endLine()
		mt, mb := lt.len(k, k.margin[0], 0), lt.len(k, k.margin[2], 0)
		y += max(margin, mt, 0) + min(margin, mt, 0) // (they collapse)
		margin = mb
		w := lt.used(k, width)
		x := lt.len(k, k.margin[3], 0)
		if k.marginAuto {
			x = max((width-w)/2, 0)
		}
		kl := lt.place(k, w, height)
		out.add(&kl.mathLayout, x, y)
		if kl.hasBase {
			out.base, out.hasBase = y+kl.base, true
		}
		y += kl.height
	}
	endLine()
	out.height = y + margin
	return out
}

// lineOf places the given elements of the given one in a line.
func (lt *mathLayouter) lineOf(mn *mathJaxNode, line []*mathJaxNode, width, height float32) mathJaxLaid {
	type entry struct {
		mathJaxLaid
		x, up, down float32 // the extent above and below the baseline
	}
	var out mathJaxLaid
	up, down := mn.lh/2, mn.lh/2
	es := make([]entry, len(line))
	var x, tall float32
	for i, k := range line {
		e := &es[i]
		e.mathJaxLaid = lt.place(k, lt.used(k, width), height)
		l, r := lt.margins(k)
		mt, mb := lt.len(k, k.margin[0], 0), lt.len(k, k.margin[2], 0)
		e.x = x + l
		x += l + e.width + r
		base := e.height + mb
		if e.hasBase {
			base = e.base
		}
		e.up, e.down = base+mt, e.height+mb-base
		full := e.up + e.down
		switch k.valign {
		case "top", "bottom":
			tall = max(tall, full)
			continue
		case "middle":
			mid := mathJaxXHeight * mn.st.size / 2
			e.up, e.down = full/2+mid, full/2-mid
		default:
			raise := lt.len(k, parseMathLength(k.valign), 0)
			if ex, ok := strings.CutSuffix(k.valign, "ex"); ok {
				f, _ := strconv.ParseFloat(ex, 32)
				raise = float32(f) * mathJaxXHeight * k.st.size
			}
			e.up, e.down = e.up+raise, e.down-raise
		}
		up, down = max(up, e.up), max(down, e.down)
	}
	down = max(down, tall-up)
	off := float32(0)
	switch mn.st.align {
	case "center":
		off = max((width-x)/2, 0)
	case "right":
		off = max(width-x, 0)
	}
	for i, k := range line {
		e := &es[i]
		y := up - e.up
		switch k.valign {
		case "top":
			y = 0
		case "bottom":
			y = up + down - e.up - e.down
		}
		out.add(&e.mathLayout, off+e.x, y+lt.len(k, k.margin[0], 0))
	}
	out.width, out.height, out.base, out.hasBase = x, up+down, up, true
	return out
}

// absolutes adds the elements in the given one that are positioned in it.
func (lt *mathLayouter) absolutes(out *mathJaxLaid, mn *mathJaxNode) {
	bt, br, bb, bl := lt.len(mn, mn.border[0], 0), lt.len(mn, mn.border[1], 0), lt.len(mn, mn.border[2], 0), lt.len(mn, mn.border[3], 0)
	width, height := out.width-bl-br, out.height-bt-bb
	for _, k := range mn.children {
		if !k.absolute {
			continue
		}
		in := k.inset
		w := lt.used(k, width)
		if !k.width.set && in[1].set && in[3].set {
			w = width - lt.len(k, in[1], width) - lt.len(k, in[3], width)
		}
		kl := lt.place(k, w, height)
		if !k.height.set && in[0].set && in[2].set && len(k.children) == 0 {
			kl = mathJaxLaid{height: height - lt.len(k, in[0], height) - lt.len(k, in[2], height)}
			lt.paint(&kl, k, w, kl.height)
		}
		x, y := lt.len(k, in[3], width), lt.len(k, in[0], height)
		if !in[3].set && in[1].set {
			x = width - lt.len(k, in[1], width) - w
		}
		if !in[0].set && in[2].set {
			y = height - lt.len(k, in[2], height) - kl.height
		}
		out.add(&kl.mathLayout, bl+x, bt+y)
	}
}

// mathJaxTableRow is a row of a table, with its cells, and the element that
// it is, if it is not one made for others.
type mathJaxTableRow struct {
	node  *mathJaxNode
	cells []*mathJaxNode
}

// rows returns the rows of the given table, with the rows and cells that
// are needed around the elements in it that are not.
func (lt *mathLayouter) rows(mn *mathJaxNode) []mathJaxTableRow {
	cells := func(p *mathJaxNode, nodes []*mathJaxNode) []*mathJaxNode {
		var cs []*mathJaxNode
		var made *mathJaxNode
		for _, k := range nodes {
			switch {
			case k.absolute:
			case k.display == mathJaxCell:
				cs = append(cs, k)
				made = nil
			case made == nil:
				made = &mathJaxNode{display: mathJaxCell, st: p.st, lh: p.lh}
				cs = append(cs, made)
				fallthrough
			default:
				made.children = append(made.children, k)
			}
		}
		return cs
	}
	var rows []mathJaxTableRow
	var other []*mathJaxNode
	end := func() {
		if len(other) > 0 {
			rows = append(rows, mathJaxTableRow{cells: cells(mn, other)})
			other = nil
		}
	}
	for _, k := range mn.children {
		if k.display == mathJaxRow {
			end()
			rows = append(rows, mathJaxTableRow{node: k, cells: cells(k, k.children)})
		} else if !k.absolute {
			other = append(other, k)
		}
	}
	end()
	return rows
}

// columns returns the preferred widths of the columns of the given rows.
func (lt *mathLayouter) columns(rows []mathJaxTableRow) []float32 {
	var ws []float32
	for _, r := range rows {
		for i, c := range r.cells {
			if i == len(ws) {
				ws = append(ws, 0)
			}
			ws[i] = max(ws[i], lt.prefer(c))
		}
	}
	return ws
}

// table places the rows of the given table in the given width.
func (lt *mathLayouter) table(mn *mathJaxNode, width float32) mathJaxLaid {
	var out mathJaxLaid
	out.width = width
	rows := lt.rows(mn)
	ws := lt.columns(rows)
	// the space left is of the columns with a part of the width of the
	// table, if any, or else of those without a width
	share := make([]float32, len(ws))
	var total float32
	extra := width
	for i, w := range ws {
		extra -= w
		for _, r := range rows {
			if i < len(r.cells) {
				share[i] = max(share[i], r.cells[i].width.pct)
			}
		}
		total += share[i]
	}
	if total == 0 {
		copy(share, ws)
		total = width - extra
	}
	if extra > 0 && total > 0 {
		for i := range ws {
			ws[i] += extra * share[i] / total
		}
	}
	var y float32
	for ri, r := range rows {
		laid := make([]mathJaxLaid, len(r.cells))
		var base, height float32
		for i, c := range r.cells {
			bare := *c // (its borders are of the height of the row)
			bare.background = nil
			bare.noBorder = [4]bool{true, true, true, true}
			cl := lt.place(&bare, ws[i], -1)
			if !cl.hasBase {
				cl.base = cl.height - lt.space(c, 2)
			}
			laid[i] = cl
			height = max(height, cl.height)
			if !slices.Contains([]string{"top", "middle", "bottom"}, c.valign) {
				base = max(base, cl.base)
			}
		}
		for i, c := range r.cells {
			if !slices.Contains([]string{"top", "middle", "bottom"}, c.valign) {
				height = max(height, base-laid[i].base+laid[i].height)
			}
		}
		if r.node != nil {
			height = max(height, lt.len(r.node, r.node.height, 0))
			if r.node.background != nil {
				lt.box(&out.mathLayout, r.node.st, r.node.background, 0, y, width, height)
			}
		}
		var x float32
		for i, c := range r.cells {
			var frame mathJaxLaid
			lt.paint(&frame, c, ws[i], height)
			out.add(&frame.mathLayout, x, y)
			dy := float32(0)
			switch c.valign {
			case "top":
			case "middle":
				dy = (height - laid[i].height) / 2
			case "bottom":
				dy = height - laid[i].height
			default:
				dy = base - laid[i].base
			}
			out.add(&laid[i].mathLayout, x, y+dy)
			x += ws[i]
		}
		if ri == 0 {
			out.base, out.hasBase = base, true
		}
		y += height
	}
	out.height = y
	return out
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/types"
	"golang.org/x/net/html"
)

// The math that KaTeX typesets is made of many nested elements, which are
// placed relative to the baselines of the lines that they are in: struts,
// tables of rows with no height that are moved from the baseline (vlists, as
// for fractions and scripts), and pieces of SVG that are cut to a size (as
// for roots). The box of each part of a formula that a line does not break
// (the elements of class base) is one widget, a [MathBox], which places and
// renders all of what is in it by the rules that KaTeX uses, instead of a
// widget for each element.

// MathBox is the box of a part of a formula typeset by KaTeX, or of a
// formula typeset by MathJax (see mathjax.go).
type MathBox struct {
	core.WidgetBase

	// ctx is the context that the elements were read with, and root is
	// the content of the box, or mathJax if it is typeset by MathJax.
	ctx     *Context
	root    *katexNode
	mathJax *mathJaxNode

	// avail is the width that mathJax was placed in, if it depends on it.
	avail float32

	// laid is the content as it is placed, for the font size and color.
	laid  mathLayout
	size  float32
	color image.Image
}

var _ = types.AddType(&types.Type{Name: "cogentcore.org/core/htmlcore/htmlengine.MathBox", IDName: "math-box",
	Doc: "MathBox is the box of a part of a formula typeset by KaTeX.", Embeds: []types.Field{{Name: "WidgetBase"}}, Instance: &MathBox{}})

// mathLength is a CSS length, as the sum of its parts in each unit.
type mathLength struct {
	em, px, pct float32
	set         bool
}

// katexNode is an element or a text of a formula, with what applies to it of
// its styles.
type katexNode struct {
	text     string
	class    []string
	children []*katexNode

	mathFont

	width, minWidth, height, valign mathLength
	top, bottom, left, right        mathLength
	margin, padding, border         [2]mathLength // left and right
	borderTop, borderBottom         mathLength
	absolute                        bool

	// svg is the element, if it is an svg, with its paths.
	svg   *html.Node
	paths []ppath.Path

	// lines is the text, shaped for the size and color of the layout.
	lines *shaped.Lines
}

// mathFont is the change of the font of an element of a formula from that
// of its parent, with its other colors.
type mathFont struct {
	scale  float32
	family string
	slant  *rich.Slants
	weight rich.Weights
	color  image.Image
	hidden bool
	align  string // text-align, if set

	borderColor, background image.Image
}

// mathStyle is the font that is inherited in a formula.
type mathStyle struct {
	size   float32
	font   styles.Font
	color  image.Image
	align  string
	hidden bool
}

// mathItem is something to render, relative to the start of the baseline.
type mathItem struct {
	pos   math32.Vector2
	lines *shaped.Lines

	// fill is a filled path, or a box of the given size if it is nil,
	// which is cut to clip, if that is not empty (as a text is too).
	fill image.Image
	path ppath.Path
	size math32.Vector2
	clip math32.Box2
}

// mathLayout is what is in an element, placed: its width, its extent above
// and below the baseline, and what to render.
type mathLayout struct {
	width, ascent, descent float32
	items                  []mathItem
}

// add adds what is in the other layout, moved by the given amount.
func (ml *mathLayout) add(o *mathLayout, x, y float32) {
	d := math32.Vec2(x, y)
	for _, it := range o.items {
		it.pos = it.pos.Add(d)
		if it.clip != (math32.Box2{}) {
			it.clip = it.clip.Translate(d)
		}
		ml.items = append(ml.items, it)
	}
}

// isMathBase returns whether the given element is a part of a formula
// typeset by KaTeX that has a [MathBox]: one that a line does not break, or
// the number of an equation.
func isMathBase(n *html.Node) bool {
	if isMathJax(n) {
		return true
	}
	if n.Type != html.ElementNode || n.Data != "span" || !hasClass(n, "base") && !hasClass(n, "tag") {
		return false
	}
	p := n.Parent
	return p != nil && p.Type == html.ElementNode && hasClass(p, "katex-html")
}

// inMathBase returns whether the given element is in one that has a
// [MathBox], and so has no widget of its own.
func inMathBase(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if isMathBase(p) {
			return true
		}
	}
	return false
}

// hasClass returns whether the given element has the given class.
func hasClass(n *html.Node, class string) bool {
	v := GetAttr(n, "class")
	return strings.Contains(v, class) && slices.Contains(strings.Fields(v), class)
}

// handleMath handles a part of a formula: a [MathBox], or nil if it has
// elements that it does not render (as images).
func handleMath(ctx *Context) core.Widget {
	if isMathJax(ctx.Node) {
		return handleMathJax(ctx)
	}
	root, ok := ctx.katexNode(ctx.Node)
	if !ok {
		return nil
	}
	// what applies to the box itself is of its widget
	root = &katexNode{mathFont: mathFont{scale: 1}, children: root.children}
	mb := New[MathBox](ctx)
	mb.ctx, mb.root = ctx, root
	return mb
}

// katexNode returns the given node of a formula with those in it, and false
// if it has any that are not rendered.
func (c *Context) katexNode(n *html.Node) (*katexNode, bool) {
	if n.Type == html.TextNode {
		// (KaTeX has no other white space than no-break spaces, and
		// zero-width spaces for browsers to make lines)
		t := strings.ReplaceAll(strings.Trim(n.Data, " \n\t\r"), "\u200b", "")
		return &katexNode{text: t, mathFont: mathFont{scale: 1}}, true
	}
	mn := &katexNode{mathFont: mathFont{scale: 1}}
	if n.Type != html.ElementNode {
		return mn, true
	}
	if n.Data == "svg" {
		mn.svg = n
		for p := n.FirstChild; p != nil; p = p.NextSibling {
			if p.Data == "path" {
				if pt, err := ppath.ParseSVGPath(GetAttr(p, "d")); err == nil {
					mn.paths = append(mn.paths, pt)
				}
			}
		}
		return mn, true
	}
	if n.Data != "span" && n.Data != "a" {
		return nil, false
	}
	mn.class = strings.Fields(GetAttr(n, "class"))
	decl := func(p string) string { return strings.TrimSpace(c.declaration(n, p)) }
	length := func(props ...string) mathLength {
		for _, p := range props {
			if l := parseMathLength(decl(p)); l.set {
				return l
			}
		}
		return mathLength{}
	}
	mn.mathFont = c.mathFont(n)
	mn.width, mn.minWidth, mn.height, mn.valign = length("width"), length("min-width"), length("height"), length("vertical-align")
	mn.top, mn.bottom, mn.left, mn.right = length("top"), length("bottom"), length("left"), length("right")
	mn.absolute = decl("position") == "absolute"
	for i, side := range []string{"left", "right"} {
		mn.margin[i] = length("margin-" + side)
		mn.padding[i] = length("padding-" + side)
		if !mn.padding[i].set {
			mn.padding[i] = sideLength(decl("padding"), 3-2*i)
		}
		mn.border[i] = length("border-"+side+"-width", "border-"+side, "border-width", "border")
	}
	mn.borderTop = length("border-top-width", "border-top", "border-width", "border")
	mn.borderBottom = length("border-bottom-width", "border-bottom", "border-width", "border")
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		k, ok := c.katexNode(ch)
		if !ok {
			return nil, false
		}
		mn.children = append(mn.children, k)
	}
	return mn, true
}

// mathFont returns the font of the given element of a formula, relative to
// that of its parent.
func (c *Context) mathFont(n *html.Node) mathFont {
	mn := mathFont{scale: 1}
	decl := func(p string) string { return strings.TrimSpace(c.declaration(n, p)) }
	if f := c.fontSizePx(n) / c.fontSizePx(n.Parent); f > 0 {
		mn.scale = f
	}
	mn.family = decl("font-family")
	switch decl("font-style") {
	case "italic", "oblique":
		sl := rich.Italic
		mn.slant = &sl
	case "normal":
		sl := rich.SlantNormal
		mn.slant = &sl
	}
	switch v := decl("font-weight"); v {
	case "":
	case "bold":
		mn.weight = rich.Bold
	case "normal":
		mn.weight = rich.Normal
	default:
		if f, err := strconv.ParseFloat(v, 32); err == nil {
			mn.weight = rich.Normal
			if f >= 600 {
				mn.weight = rich.Bold
			}
		}
	}
	clr, bg := decl("color"), decl("background-color")
	mn.hidden = clr == "transparent"
	if !mn.hidden && (clr != "" || bg != "") {
		fc, fb := clr, bg
		if c.DarkMode {
			fc, fb = c.darkMarkup(n, clr, bg)
		}
		if clr != "" && fc != "" {
			mn.color = css.ParseColor(fc)
		}
		if bg != "" && fb != "" {
			mn.background = css.ParseColor(fb)
		}
	}
	if v := decl("border-color"); v != "" && !strings.EqualFold(v, "currentcolor") {
		mn.borderColor = css.ParseColor(v)
	}
	mn.align = decl("text-align")
	return mn
}

// parseMathLength returns the given length, the first of its values if it
// has more (as the width of a border).
func parseMathLength(v string) mathLength {
	fs := strings.Fields(v)
	if len(fs) == 0 {
		return mathLength{}
	}
	v = fs[0]
	for _, suffix := range []string{"em", "px", "%", ""} {
		num, ok := strings.CutSuffix(v, suffix)
		if !ok {
			continue
		}
		f, err := strconv.ParseFloat(num, 32)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) { // (as NaNem, made by a script)
			return mathLength{}
		}
		l := mathLength{set: true}
		switch suffix {
		case "em":
			l.em = float32(f)
		case "%":
			l.pct = float32(f) / 100
		default:
			l.px = float32(f)
		}
		return l
	}
	return mathLength{}
}

// sideLength returns the length of the given side (0 to 3, from the top,
// clockwise) of the given value for all of the sides.
func sideLength(v string, side int) mathLength {
	fs := strings.Fields(v)
	switch len(fs) {
	case 0:
		return mathLength{}
	case 1:
		side = 0
	case 2:
		side %= 2
	case 3:
		if side == 3 {
			side = 1
		}
	}
	return parseMathLength(fs[min(side, len(fs)-1)])
}

// has returns whether the element has the given class.
func (mn *katexNode) has(class string) bool { return slices.Contains(mn.class, class) }

// isSVGPart returns whether the element has a part of the SVG of the one
// that it is in, as each half of a brace.
func (mn *katexNode) isSVGPart() bool {
	return mn.absolute && slices.ContainsFunc(mn.children, func(k *katexNode) bool { return k.svg != nil })
}

// mathLayouter places the content of a box.
type mathLayouter struct {
	mb *MathBox

	// px is the size of a CSS px in dots.
	px float32
}

// layout places the content of the box, if its font or color has changed.
func (mb *MathBox) layout() {
	s := &mb.Styles
	if (mb.root == nil && mb.mathJax == nil) || mb.Scene == nil || mb.Scene.TextShaper() == nil || s.Font.Size.Dots == 0 {
		return
	}
	var avail float32
	if mb.mathJax != nil && mb.mathJax.width.pct > 0 {
		avail = mb.Geom.Size.Actual.Content.X
	}
	if mb.size == s.Font.Size.Dots && mb.color == s.Color && mb.avail == avail {
		return
	}
	mb.size, mb.color, mb.avail = s.Font.Size.Dots, s.Color, avail
	px := units.Dp(1)
	lt := &mathLayouter{mb: mb, px: px.ToDots(&s.UnitContext)}
	st := mathStyle{size: mb.size, font: s.Font, color: s.Color}
	if s.Text.Align == text.Center {
		st.align = "center"
	}
	if mb.mathJax != nil {
		mb.laid = lt.mathJax(mb.mathJax, st, avail)
		return
	}
	mb.root.clearLines()
	mb.laid = lt.line(mb.root.children, st, 0)
	// the line of its font, which it is in
	if ls := lt.shape("x", st); ls != nil {
		lh := 1.2 * mb.size
		asc, desc := -ls.Lines[0].Bounds.Min.Y, ls.Lines[0].Bounds.Max.Y
		lead := (lh - asc - desc) / 2
		mb.laid.ascent = max(mb.laid.ascent, asc+lead)
		mb.laid.descent = max(mb.laid.descent, desc+lead)
	}
}

// clearLines forgets the texts as they were shaped.
func (mn *katexNode) clearLines() {
	mn.lines = nil
	for _, k := range mn.children {
		k.clearLines()
	}
}

// with returns the font in the given element.
func (st mathStyle) with(c *Context, mn *mathFont) mathStyle {
	st.size *= mn.scale
	if mn.family != "" {
		s := styles.Style{Font: st.font}
		c.setFontFamily(&s, mn.family, css.FontFamily(mn.family))
		st.font = s.Font
	}
	if mn.slant != nil {
		st.font.Slant = *mn.slant
	}
	if mn.weight != 0 {
		st.font.Weight = mn.weight
	}
	if mn.color != nil {
		st.color = mn.color
	}
	if mn.align != "" {
		st.align = mn.align
	}
	st.hidden = st.hidden || mn.hidden
	return st
}

// dots returns the given length in dots in the given font, in the given
// width.
func (lt *mathLayouter) dots(l mathLength, st *mathStyle, avail float32) float32 {
	return l.em*st.size + l.px*lt.px + l.pct*avail
}

// shape returns the given text shaped in the given font.
func (lt *mathLayouter) shape(t string, st mathStyle) *shaped.Lines {
	s := lt.mb.Styles
	s.Font = st.font
	s.Font.Size.Dots = st.size
	s.Color = st.color
	s.Text.WhiteSpace = text.WhiteSpacePre
	s.Text.Align, s.Text.AlignV = text.Start, text.Start
	s.Text.Indent.Zero()
	sty, tsty := s.NewRichText()
	ls := lt.mb.Scene.TextShaper().WrapLines(rich.NewText(sty, []rune(t)), sty, tsty, math32.Vec2(1e6, 0))
	if ls == nil || len(ls.Lines) == 0 {
		return nil
	}
	return ls
}

// line places the given nodes one after another on a baseline, in the
// given width (for those that are as wide as what they are in).
func (lt *mathLayouter) line(nodes []*katexNode, st mathStyle, avail float32) mathLayout {
	var ml mathLayout
	for _, n := range nodes {
		k := lt.node(n, st, avail)
		ml.add(&k, ml.width, 0)
		ml.width += k.width
		ml.ascent, ml.descent = max(ml.ascent, k.ascent), max(ml.descent, k.descent)
	}
	return ml
}

// node places the given node.
func (lt *mathLayouter) node(mn *katexNode, st mathStyle, avail float32) mathLayout {
	if mn.text != "" {
		if mn.lines == nil {
			mn.lines = lt.shape(mn.text, st)
		}
		ml := mathLayout{}
		if mn.lines != nil {
			ln := &mn.lines.Lines[0]
			ml.width = ln.Bounds.Size().X
			if !st.hidden {
				ml.items = []mathItem{{pos: math32.Vec2(-ln.Offset.X, -ln.Offset.Y), lines: mn.lines}}
			}
		}
		return ml
	}
	if mn.svg != nil {
		return mathLayout{} // (in its box)
	}
	st = st.with(lt.mb.ctx, &mn.mathFont)
	dots := func(l mathLength) float32 { return lt.dots(l, &st, avail) }
	var ml mathLayout
	switch {
	case mn.has("vlist-t"):
		ml = lt.vlist(mn, st)
	case mn.has("rule"):
		w, h := dots(mn.border[1]), dots(mn.borderTop)
		ml.width, ml.ascent = w, h
		lt.box(&ml, st, st.color, 0, -h, w, h)
	default:
		ml = lt.element(mn, st, avail)
	}
	// moved, without what is around it
	x, y := dots(mn.left), dots(mn.top)
	if !mn.top.set {
		y = -dots(mn.bottom)
	}
	out := mathLayout{ascent: ml.ascent, descent: ml.descent}
	if mn.absolute { // (out of the line, as in an llap or rlap)
		if mn.right.set && !mn.left.set {
			x = -ml.width
		}
		out.add(&ml, x, y)
		return out
	}
	left := dots(mn.margin[0])
	out.add(&ml, left+x, y)
	out.width = left + ml.width + dots(mn.margin[1])
	if mn.has("clap") && len(mn.children) > 0 { // its content is centered
		out = mathLayout{ascent: ml.ascent, descent: ml.descent}
		for _, k := range mn.children {
			if k.has("inner") {
				in := lt.line(k.children, st.with(lt.mb.ctx, &k.mathFont), 0)
				out.add(&in, -in.width/2, 0)
			}
		}
	}
	return out
}

// element places the given element: what is in it, in its padding, and its
// borders and SVG, if it has a height.
func (lt *mathLayouter) element(mn *katexNode, st mathStyle, avail float32) mathLayout {
	dots := func(l mathLength) float32 { return lt.dots(l, &st, avail) }
	in := mn.children
	if slices.ContainsFunc(in, (*katexNode).isSVGPart) { // (see svgs)
		in = slices.DeleteFunc(slices.Clone(in), (*katexNode).isSVGPart)
	}
	inner := lt.line(in, st, avail)
	pl := dots(mn.padding[0])
	ml := mathLayout{ascent: inner.ascent, descent: inner.descent}
	ml.width = pl + inner.width + dots(mn.padding[1])
	if mn.width.set {
		ml.width = dots(mn.width)
	}
	ml.width = max(ml.width, dots(mn.minWidth))

	bt, bb := dots(mn.borderTop), dots(mn.borderBottom)
	height := dots(mn.height)
	shift := dots(mn.valign)
	if !mn.height.set && len(mn.children) == 0 && bb > 0 { // a line, as of a fraction
		if mn.width.pct == 0 && mn.width.set {
			ml.width = dots(mn.width)
		}
		bb = max(bb, 1)
		ml.ascent = bb + lt.px
		height = bb
	} else if mn.height.set {
		ml.ascent, ml.descent = max(height+shift, 0), max(-shift, 0)
	}
	if (mn.height.set || height > 0) && height > 0 {
		clr := st.color
		if mn.borderColor != nil {
			clr = mn.borderColor
		}
		y := -height - shift
		if mn.background != nil {
			lt.box(&ml, st, mn.background, 0, y, ml.width, height)
		}
		if bt > 0 {
			lt.box(&ml, st, clr, 0, y, ml.width, max(bt, 1))
		}
		if bb > 0 {
			lt.box(&ml, st, clr, 0, y+height-max(bb, 1), ml.width, max(bb, 1))
		}
		for i, b := range mn.border {
			if bw := dots(b); bw > 0 {
				bw = max(bw, 1)
				if mn.has("vertical-separator") {
					ml.width = max(ml.width, bw)
				}
				lt.box(&ml, st, clr, float32(i)*(ml.width-bw), y, bw, height)
			}
		}
		w := ml.width
		if !mn.width.set && len(mn.children) > 0 && mn.children[0].svg != nil {
			w = avail // (that of the row of the list, as it is absolute)
		}
		lt.svgs(&ml, mn, st, math32.B2(0, y, w, y+height))
	}
	ml.add(&inner, pl, 0)
	return ml
}

// box adds a filled box to the given layout.
func (lt *mathLayouter) box(ml *mathLayout, st mathStyle, clr image.Image, x, y, w, h float32) {
	if !st.hidden && w > 0 && h > 0 {
		ml.items = append(ml.items, mathItem{pos: math32.Vec2(x, y), size: math32.Vec2(w, h), fill: clr})
	}
}

// vlist places a table of KaTeX: elements over each other, each of which is
// moved from the baseline by its top and the height of the strut in it. The
// first row has the height above the baseline, and the second below it.
func (lt *mathLayouter) vlist(mn *katexNode, st mathStyle) mathLayout {
	var ml mathLayout
	var list *katexNode
	var lst mathStyle  // the font of the list
	var spacer float32 // the width of the cell beside it, for some browsers
	for i, r := range mn.children {
		if !r.has("vlist-r") {
			continue
		}
		rst := st.with(lt.mb.ctx, &r.mathFont)
		for _, v := range r.children {
			if !v.has("vlist") {
				if v.has("vlist-s") {
					spacer = lt.dots(v.minWidth, &rst, 0)
				}
				continue
			}
			vst := rst.with(lt.mb.ctx, &v.mathFont)
			if h := lt.dots(v.height, &vst, 0); i == 0 {
				ml.ascent, list, lst = h, v, vst
			} else {
				ml.descent = h
			}
		}
	}
	if list == nil {
		return ml
	}
	type entry struct {
		mathLayout
		left, right, y float32
		align          string
	}
	place := func(avail float32) []entry {
		var es []entry
		for _, k := range list.children {
			kst := lst.with(lt.mb.ctx, &k.mathFont)
			e := entry{align: kst.align, y: lt.dots(k.top, &kst, 0)}
			e.left, e.right = lt.dots(k.margin[0], &kst, 0), lt.dots(k.margin[1], &kst, 0)
			in := k.children
			if len(in) > 0 && in[0].has("pstrut") {
				pst := kst.with(lt.mb.ctx, &in[0].mathFont)
				e.y += lt.dots(in[0].height, &pst, 0)
				in = in[1:]
			}
			e.mathLayout = lt.line(in, kst, max(avail-e.left-e.right, 0))
			es = append(es, e)
		}
		return es
	}
	es := place(0)
	for _, e := range es {
		ml.width = max(ml.width, e.left+e.width+e.right)
	}
	for _, e := range place(ml.width) { // (with those as wide as the list)
		x := e.left
		space := max(ml.width-e.left-e.width-e.right, 0)
		switch e.align {
		case "center":
			x += space / 2
		case "right":
			x += space
		}
		ml.add(&e.mathLayout, x, e.y)
	}
	ml.width += spacer
	return ml
}

// svgs adds the SVG in the given element, which has the given box, and in
// the elements in it that are parts of it (as the halves of a brace).
func (lt *mathLayouter) svgs(ml *mathLayout, mn *katexNode, st mathStyle, box math32.Box2) {
	if st.hidden {
		return
	}
	for _, k := range mn.children {
		if k.svg != nil {
			lt.svg(ml, k, st, box)
			continue
		}
		if !k.isSVGPart() {
			continue
		}
		kst := st.with(lt.mb.ctx, &k.mathFont)
		size := box.Size()
		w := lt.dots(k.width, &kst, size.X)
		kb := box
		if k.right.set && !k.left.set {
			kb.Min.X = box.Max.X - lt.dots(k.right, &kst, size.X) - w
		} else {
			kb.Min.X = box.Min.X + lt.dots(k.left, &kst, size.X)
		}
		kb.Max.X = kb.Min.X + w
		lt.svgs(ml, k, kst, kb)
	}
}

// svg adds the given svg in the given box, which it is cut to.
func (lt *mathLayouter) svg(ml *mathLayout, mn *katexNode, st mathStyle, box math32.Box2) {
	size := box.Size()
	add := func(p ppath.Path) {
		ml.items = append(ml.items, mathItem{pos: box.Min, path: p, fill: st.color, clip: box})
	}
	for l := mn.svg.FirstChild; l != nil; l = l.NextSibling {
		if l.Data != "line" { // (of a cancel)
			continue
		}
		pt := func(x, y string) math32.Vector2 {
			return math32.Vec2(lt.dots(parseMathLength(GetAttr(l, x)), &st, size.X), lt.dots(parseMathLength(GetAttr(l, y)), &st, size.Y))
		}
		a, b := pt("x1", "y1"), pt("x2", "y2")
		w := max(lt.dots(parseMathLength(GetAttr(l, "stroke-width")), &st, 0), 1)
		d := b.Sub(a)
		if d.Length() == 0 {
			continue
		}
		o := math32.Vec2(-d.Y, d.X).MulScalar(w / 2 / d.Length())
		p := ppath.Path{}
		p.MoveTo(a.X+o.X, a.Y+o.Y)
		p.LineTo(b.X+o.X, b.Y+o.Y)
		p.LineTo(b.X-o.X, b.Y-o.Y)
		p.LineTo(a.X-o.X, a.Y-o.Y)
		p.Close()
		add(p)
	}
	var vb [4]float32
	vs := strings.Fields(strings.ReplaceAll(foldedAttr(mn.svg, "viewBox"), ",", " "))
	if len(vs) != 4 {
		return
	}
	for i, v := range vs {
		f, err := strconv.ParseFloat(v, 32)
		if err != nil {
			return
		}
		vb[i] = float32(f)
	}
	if vb[2] <= 0 || vb[3] <= 0 {
		return
	}
	par := foldedAttr(mn.svg, "preserveAspectRatio")
	sc := math32.Vec2(size.X/vb[2], size.Y/vb[3])
	if !strings.Contains(par, "none") {
		f := min(sc.X, sc.Y)
		if strings.Contains(par, "slice") {
			f = max(sc.X, sc.Y)
		}
		sc.Set(f, f)
	}
	align := func(min, max string, space float32) float32 {
		switch {
		case strings.Contains(par, min):
			return 0
		case strings.Contains(par, max):
			return space
		}
		return space / 2
	}
	off := math32.Vec2(align("xMin", "xMax", size.X-vb[2]*sc.X), align("YMin", "YMax", size.Y-vb[3]*sc.Y))
	for _, p := range mn.paths {
		add(p.Clone().Transform(math32.Translate2D(off.X-vb[0]*sc.X, off.Y-vb[1]*sc.Y).Scale(sc.X, sc.Y)))
	}
}

// foldedAttr returns the given attribute of an svg element, whose case the
// reader of HTML can have changed.
func foldedAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func (mb *MathBox) SizeUp() {
	mb.WidgetBase.SizeUp()
	mb.layout()
	sz := &mb.Geom.Size
	sz.FitSizeMax(&sz.Actual.Content, math32.Vec2(mb.laid.width, mb.laid.ascent+mb.laid.descent).Ceil())
	sz.SetTotalFromContent(&sz.Actual)
	sz.MinWidth, sz.PrefWidth = sz.Actual.Total.X, sz.Actual.Total.X
}

func (mb *MathBox) SizeFinal() {
	mb.WidgetBase.SizeFinal()
	mb.layout() // (for its width, if it depends on it)
}

// Baseline returns the distance from the top of the box to its baseline
// (see [core.Baseliner]).
func (mb *MathBox) Baseline() float32 {
	return mb.Styles.BoxSpace().Top + mb.laid.ascent
}

func (mb *MathBox) Render() {
	mb.WidgetBase.Render()
	mb.layout() // (for another color)
	pc := &mb.Scene.Painter
	org := mb.Geom.Pos.Content.Add(math32.Vec2(0, mb.laid.ascent))
	for i := range mb.laid.items {
		it := &mb.laid.items[i]
		pos := org.Add(it.pos)
		switch {
		case it.lines != nil && it.clip != (math32.Box2{}):
			c := it.clip.Translate(org)
			sz := c.Size()
			pc.PushContext(nil, render.NewBounds(c.Min.X, c.Min.Y, sz.X, sz.Y, sides.Floats{}))
			pc.DrawText(it.lines, pos)
			pc.PopContext()
		case it.lines != nil:
			pc.DrawText(it.lines, pos)
		case it.path != nil:
			c := it.clip.Translate(org)
			sz := c.Size()
			pc.PushContext(nil, render.NewBounds(c.Min.X, c.Min.Y, sz.X, sz.Y, sides.Floats{}))
			pc.Fill.Color = it.fill
			pc.Stroke.Color = nil
			pc.State.Path = it.path.Translate(pos.X, pos.Y)
			pc.Draw()
			pc.PopContext()
		default:
			// on whole dots, so that lines are sharp
			p := pos.Round()
			pc.FillBox(p, math32.Vec2(max(math32.Round(it.size.X), 1), max(math32.Round(it.size.Y), 1)), it.fill)
		}
	}
}

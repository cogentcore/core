// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"image"
	"image/color"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
)

// maxDepth is the maximum nesting of form XObjects, patterns, and
// Type3 glyphs.
const maxDepth = 24

// gstate is the graphics state.
type gstate struct {
	ctm math32.Matrix2

	fillSpace, strokeSpace colorSpace
	fill, stroke           []float64

	// fillPattern and strokePattern are the patterns of the Pattern
	// color space, if any.
	fillPattern, strokePattern image.Image

	lineWidth  float32
	cap        ppath.Caps
	join       ppath.Joins
	miterLimit float32
	dash       []float32
	dashPhase  float32

	fillAlpha, strokeAlpha float32

	// text state
	font                                  *font
	fontSize                              float32
	charSpace, wordSpace, hscale, leading float32
	rise                                  float32
	textRender                            int

	// stackDepth is the depth of the painter stack, which clipping
	// increases.
	stackDepth int
}

// renderer renders a content stream to a painter.
type renderer struct {
	doc  *Document
	page *Page
	pc   *paint.Painter

	// base is the transform from the default user space of the page
	// to the painter space.
	base math32.Matrix2

	gs    gstate
	stack []gstate

	// path is the current path, in user space.
	path ppath.Path

	// rect is the rectangle of the path, if it is one rectangle
	// (as for "re W n").
	rect     math32.Box2
	isRect   bool
	pathOps  int
	clipRule int // a pending clip: 1 nonzero, 2 evenodd

	// text matrices
	tm, tlm math32.Matrix2

	// textClip is the clip path of the text of a BT ET, in painter
	// space, for the clipping text render modes.
	textClip ppath.Path
	inText   bool

	// resources is the stack of the resources of the content streams.
	resources []Dict

	depth int
}

// Render renders the page with the given painter, with the given
// transform from the page display space (in points, the origin at the
// top left, y down, the page of [Page.Size]) to the painter space.
func (p *Page) Render(pc *paint.Painter, m math32.Matrix2) {
	r := &renderer{doc: p.doc, page: p, pc: pc}
	saved := pc.Paint.Path
	defer func() { pc.Paint.Path = saved }()
	r.base = m.Mul(p.displayTransform())
	r.initState()
	start := len(pc.Stack)
	// clip to the crop box
	r.path = *ppath.New().Rectangle(p.CropBox.Min.X, p.CropBox.Min.Y, p.CropBox.Size().X, p.CropBox.Size().Y)
	r.rect, r.isRect = p.CropBox, true
	r.clipRule = 1
	r.applyClip()
	r.endPath()
	r.resources = []Dict{p.Resources}
	r.runContents(p.Dict["Contents"])
	for len(pc.Stack) > start {
		pc.PopContext()
	}
}

// RenderFit renders the page with the given painter, scaled to fit
// in the given box of the painter space, centered.
func (p *Page) RenderFit(pc *paint.Painter, box math32.Box2) {
	sz := p.Size()
	bsz := box.Size()
	if sz.X <= 0 || sz.Y <= 0 {
		return
	}
	sc := min(bsz.X/sz.X, bsz.Y/sz.Y)
	off := box.Min.Add(bsz.Sub(sz.MulScalar(sc)).MulScalar(0.5))
	p.Render(pc, math32.Translate2D(off.X, off.Y).Scale(sc, sc))
}

// displayTransform returns the transform from the default user space
// to the display space of the page: of its CropBox, rotated,
// with y down.
func (p *Page) displayTransform() math32.Matrix2 {
	cb := p.CropBox
	w, h := cb.Size().X, cb.Size().Y
	flip := math32.Matrix2{XX: 1, YY: -1, X0: -cb.Min.X, Y0: cb.Max.Y}
	var rot math32.Matrix2
	switch p.Rotate {
	case 90:
		rot = math32.Matrix2{XY: -1, YX: 1, X0: h}
	case 180:
		rot = math32.Matrix2{XX: -1, YY: -1, X0: w, Y0: h}
	case 270:
		rot = math32.Matrix2{XY: 1, YX: -1, Y0: w}
	default:
		rot = math32.Identity2()
	}
	return rot.Mul(flip)
}

// initState sets the initial graphics state.
func (r *renderer) initState() {
	r.gs = gstate{
		ctm:         math32.Identity2(),
		fillSpace:   deviceGray{},
		strokeSpace: deviceGray{},
		fill:        []float64{0},
		stroke:      []float64{0},
		lineWidth:   1,
		miterLimit:  10,
		fillAlpha:   1,
		strokeAlpha: 1,
		hscale:      1,
		stackDepth:  len(r.pc.Stack),
	}
}

// runContents runs the content streams of a page (a stream or an
// array of streams, which are concatenated).
func (r *renderer) runContents(o Object) {
	f := r.doc.File
	var data []byte
	switch x := f.Resolve(o).(type) {
	case *Stream:
		data, _ = f.Decode(x)
	case Array:
		for _, v := range x {
			if st, ok := f.Resolve(v).(*Stream); ok {
				d, _ := f.Decode(st)
				data = append(data, d...)
				data = append(data, '\n')
			}
		}
	}
	r.run(data)
}

// run runs the operators of a content stream.
func (r *renderer) run(data []byte) {
	parseContent(data, func(o *op) bool {
		r.do(o)
		return true
	})
}

// resource returns the named resource of the given category.
func (r *renderer) resource(category Name, name Name) Object {
	f := r.doc.File
	for i := len(r.resources) - 1; i >= 0; i-- {
		if d, ok := f.Resolve(r.resources[i][category]).(Dict); ok {
			if v, ok := d[name]; ok {
				return v
			}
		}
	}
	return nil
}

// num returns the i'th argument as a number.
func num(args []Object, i int) float32 {
	if i < len(args) {
		f, _ := Float(args[i])
		return float32(f)
	}
	return 0
}

// nums returns the arguments as numbers.
func nums(args []Object) []float64 {
	out := make([]float64, 0, len(args))
	for _, a := range args {
		if f, ok := Float(a); ok {
			out = append(out, f)
		}
	}
	return out
}

// matrixArgs returns a matrix of 6 numbers.
func matrixArgs(a []float64) math32.Matrix2 {
	if len(a) < 6 {
		return math32.Identity2()
	}
	return math32.Matrix2{XX: float32(a[0]), YX: float32(a[1]), XY: float32(a[2]), YY: float32(a[3]), X0: float32(a[4]), Y0: float32(a[5])}
}

// do runs an operator.
func (r *renderer) do(o *op) {
	a := o.args
	gs := &r.gs
	switch o.name {
	// graphics state
	case "q":
		gs.stackDepth = len(r.pc.Stack)
		r.stack = append(r.stack, *gs)
	case "Q":
		r.restore()
	case "cm":
		if len(a) >= 6 {
			gs.ctm = gs.ctm.Mul(matrixArgs(nums(a)))
		}
	case "w":
		gs.lineWidth = num(a, 0)
	case "J":
		gs.cap = lineCap(int(num(a, 0)))
	case "j":
		gs.join = lineJoin(int(num(a, 0)))
	case "M":
		gs.miterLimit = num(a, 0)
	case "d":
		if len(a) >= 2 {
			gs.dash = r.dashArray(a[0])
			gs.dashPhase = num(a, 1)
		}
	case "gs":
		if len(a) > 0 {
			if n, ok := a[0].(Name); ok {
				r.extGState(r.resource("ExtGState", n))
			}
		}

	// path construction
	case "m":
		r.path.MoveTo(num(a, 0), num(a, 1))
		r.pathOp(false)
	case "l":
		r.path.LineTo(num(a, 0), num(a, 1))
		r.pathOp(false)
	case "c":
		r.path.CubeTo(num(a, 0), num(a, 1), num(a, 2), num(a, 3), num(a, 4), num(a, 5))
		r.pathOp(false)
	case "v":
		cur := r.path.Pos()
		r.path.CubeTo(cur.X, cur.Y, num(a, 0), num(a, 1), num(a, 2), num(a, 3))
		r.pathOp(false)
	case "y":
		r.path.CubeTo(num(a, 0), num(a, 1), num(a, 2), num(a, 3), num(a, 2), num(a, 3))
		r.pathOp(false)
	case "h":
		if !r.path.Empty() {
			r.path.Close()
		}
	case "re":
		x, y, w, h := num(a, 0), num(a, 1), num(a, 2), num(a, 3)
		r.path.MoveTo(x, y)
		r.path.LineTo(x+w, y)
		r.path.LineTo(x+w, y+h)
		r.path.LineTo(x, y+h)
		r.path.Close()
		r.pathOp(true)
		if r.isRect {
			r.rect = math32.B2(min(x, x+w), min(y, y+h), max(x, x+w), max(y, y+h))
		}

	// path painting
	case "S":
		r.paintPath(false, true, false)
	case "s":
		r.closePath()
		r.paintPath(false, true, false)
	case "f", "F":
		r.paintPath(true, false, false)
	case "f*":
		r.paintPath(true, false, true)
	case "B":
		r.paintPath(true, true, false)
	case "B*":
		r.paintPath(true, true, true)
	case "b":
		r.closePath()
		r.paintPath(true, true, false)
	case "b*":
		r.closePath()
		r.paintPath(true, true, true)
	case "n":
		r.paintPath(false, false, false)
	case "W":
		r.clipRule = 1
	case "W*":
		r.clipRule = 2

	// color
	case "CS":
		if len(a) > 0 {
			gs.strokeSpace = r.colorSpace(a[0])
			gs.stroke = gs.strokeSpace.initial()
			gs.strokePattern = nil
		}
	case "cs":
		if len(a) > 0 {
			gs.fillSpace = r.colorSpace(a[0])
			gs.fill = gs.fillSpace.initial()
			gs.fillPattern = nil
		}
	case "SC", "SCN":
		gs.stroke, gs.strokePattern = r.setColor(gs.strokeSpace, a)
	case "sc", "scn":
		gs.fill, gs.fillPattern = r.setColor(gs.fillSpace, a)
	case "G":
		gs.strokeSpace, gs.stroke, gs.strokePattern = deviceGray{}, nums(a), nil
	case "g":
		gs.fillSpace, gs.fill, gs.fillPattern = deviceGray{}, nums(a), nil
	case "RG":
		gs.strokeSpace, gs.stroke, gs.strokePattern = deviceRGB{}, nums(a), nil
	case "rg":
		gs.fillSpace, gs.fill, gs.fillPattern = deviceRGB{}, nums(a), nil
	case "K":
		gs.strokeSpace, gs.stroke, gs.strokePattern = deviceCMYK{}, nums(a), nil
	case "k":
		gs.fillSpace, gs.fill, gs.fillPattern = deviceCMYK{}, nums(a), nil

	// text
	case "BT":
		r.tm, r.tlm = math32.Identity2(), math32.Identity2()
		r.inText = true
		r.textClip = nil
	case "ET":
		r.inText = false
		if gs.textRender >= 4 {
			r.clipText()
		}
	case "Tc":
		gs.charSpace = num(a, 0)
	case "Tw":
		gs.wordSpace = num(a, 0)
	case "Tz":
		gs.hscale = num(a, 0) / 100
	case "TL":
		gs.leading = num(a, 0)
	case "Tf":
		if len(a) >= 2 {
			if n, ok := a[0].(Name); ok {
				gs.font = r.loadFont(r.resource("Font", n))
			}
			gs.fontSize = num(a, 1)
		}
	case "Tr":
		gs.textRender = int(num(a, 0))
	case "Ts":
		gs.rise = num(a, 0)
	case "Td":
		r.tlm = r.tlm.Mul(math32.Translate2D(num(a, 0), num(a, 1)))
		r.tm = r.tlm
	case "TD":
		gs.leading = -num(a, 1)
		r.tlm = r.tlm.Mul(math32.Translate2D(num(a, 0), num(a, 1)))
		r.tm = r.tlm
	case "Tm":
		if len(a) >= 6 {
			r.tlm = matrixArgs(nums(a))
			r.tm = r.tlm
		}
	case "T*":
		r.nextLine()
	case "Tj":
		if len(a) > 0 {
			r.showText(a[0])
		}
	case "TJ":
		if len(a) > 0 {
			if arr, ok := a[0].(Array); ok {
				r.showTextArray(arr)
			}
		}
	case "'":
		r.nextLine()
		if len(a) > 0 {
			r.showText(a[0])
		}
	case "\"":
		if len(a) >= 3 {
			gs.wordSpace = num(a, 0)
			gs.charSpace = num(a, 1)
			r.nextLine()
			r.showText(a[2])
		}

	// XObjects, images, shadings
	case "Do":
		if len(a) > 0 {
			if n, ok := a[0].(Name); ok {
				r.xobject(r.resource("XObject", n))
			}
		}
	case "BI":
		if o.image != nil {
			r.drawImage(o.image, true)
		}
	case "sh":
		if len(a) > 0 {
			if n, ok := a[0].(Name); ok {
				r.shade(r.resource("Shading", n))
			}
		}
	}
}

// pathOp records a path construction operator, tracking whether
// the path is a single rectangle.
func (r *renderer) pathOp(rect bool) {
	r.pathOps++
	r.isRect = rect && r.pathOps == 1
}

// closePath closes the current subpath.
func (r *renderer) closePath() {
	if !r.path.Empty() {
		r.path.Close()
	}
}

// nextLine moves to the start of the next line of text.
func (r *renderer) nextLine() {
	r.tlm = r.tlm.Mul(math32.Translate2D(0, -r.gs.leading))
	r.tm = r.tlm
}

// restore restores the graphics state saved by q, popping the
// clipping contexts pushed since.
func (r *renderer) restore() {
	if len(r.stack) == 0 {
		return
	}
	saved := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	for len(r.pc.Stack) > saved.stackDepth && len(r.pc.Stack) > 1 {
		r.pc.PopContext()
	}
	r.gs = saved
}

func lineCap(c int) ppath.Caps {
	switch c {
	case 1:
		return ppath.CapRound
	case 2:
		return ppath.CapSquare
	}
	return ppath.CapButt
}

func lineJoin(j int) ppath.Joins {
	switch j {
	case 1:
		return ppath.JoinRound
	case 2:
		return ppath.JoinBevel
	}
	return ppath.JoinMiter
}

// dashArray returns the dash array of the given object.
func (r *renderer) dashArray(o Object) []float32 {
	fs := r.doc.File.floats(o)
	if len(fs) == 0 {
		return nil
	}
	allZero := true
	d := make([]float32, len(fs))
	for i, v := range fs {
		d[i] = float32(v)
		if v != 0 {
			allZero = false
		}
	}
	if allZero {
		return nil
	}
	if len(d)%2 == 1 {
		d = append(d, d...)
	}
	return d
}

// extGState applies a graphics state parameter dictionary.
func (r *renderer) extGState(o Object) {
	f := r.doc.File
	d, ok := f.Resolve(o).(Dict)
	if !ok {
		return
	}
	gs := &r.gs
	for k, v := range d {
		v = f.Resolve(v)
		switch k {
		case "LW":
			if x, ok := Float(v); ok {
				gs.lineWidth = float32(x)
			}
		case "LC":
			if x, ok := Int(v); ok {
				gs.cap = lineCap(x)
			}
		case "LJ":
			if x, ok := Int(v); ok {
				gs.join = lineJoin(x)
			}
		case "ML":
			if x, ok := Float(v); ok {
				gs.miterLimit = float32(x)
			}
		case "D":
			if arr, ok := v.(Array); ok && len(arr) >= 2 {
				gs.dash = r.dashArray(arr[0])
				x, _ := Float(arr[1])
				gs.dashPhase = float32(x)
			}
		case "CA":
			if x, ok := Float(v); ok {
				gs.strokeAlpha = float32(x)
			}
		case "ca":
			if x, ok := Float(v); ok {
				gs.fillAlpha = float32(x)
			}
		case "Font":
			if arr, ok := v.(Array); ok && len(arr) >= 2 {
				gs.font = r.loadFont(arr[0])
				x, _ := Float(arr[1])
				gs.fontSize = float32(x)
			}
		}
	}
}

// setColor returns the color components, or pattern, of the
// arguments of SC, SCN, sc, or scn in the given color space.
func (r *renderer) setColor(cs colorSpace, a []Object) ([]float64, image.Image) {
	if _, ok := cs.(*patternSpace); ok {
		if len(a) > 0 {
			if n, ok := a[len(a)-1].(Name); ok {
				return nums(a), r.pattern(r.resource("Pattern", n), cs, nums(a))
			}
		}
	}
	return nums(a), nil
}

// fillColor returns the current fill color image.
func (r *renderer) fillColor() image.Image {
	if r.gs.fillPattern != nil {
		if pc, ok := r.gs.fillPattern.(*patternColor); ok {
			if img := r.patternImage(pc); img != nil {
				return img
			}
			return colors.Uniform(color.RGBA{128, 128, 128, 255})
		}
		return r.gs.fillPattern
	}
	return colors.Uniform(r.gs.fillSpace.rgba(r.gs.fill))
}

// strokeColor returns the current stroke color image.
func (r *renderer) strokeColor() image.Image {
	if r.gs.strokePattern != nil {
		if pc, ok := r.gs.strokePattern.(*patternColor); ok {
			if img := r.patternImage(pc); img != nil {
				return img
			}
			return colors.Uniform(color.RGBA{128, 128, 128, 255})
		}
		return r.gs.strokePattern
	}
	return colors.Uniform(r.gs.strokeSpace.rgba(r.gs.stroke))
}

// transform returns the current transform from user space to the
// painter space.
func (r *renderer) transform() math32.Matrix2 {
	return r.base.Mul(r.gs.ctm)
}

// setStyle sets the painter style for painting with the given fill
// and stroke.
func (r *renderer) setStyle(fill, stroke, evenOdd bool) {
	pc := r.pc
	gs := &r.gs
	pc.Paint.Path.Defaults()
	pc.VectorEffect = ppath.VectorEffectNone
	pc.Transform = r.transform()
	if fill {
		pc.Fill.Color = r.fillColor()
		pc.Fill.Opacity = gs.fillAlpha
		if evenOdd {
			pc.Fill.Rule = ppath.EvenOdd
		} else {
			pc.Fill.Rule = ppath.NonZero
		}
	} else {
		pc.Fill.Color = nil
	}
	if stroke {
		pc.Stroke.Color = r.strokeColor()
		pc.Stroke.Opacity = gs.strokeAlpha
		w := gs.lineWidth
		if sc := meanScale(pc.Transform); w*sc < 1 && sc > 0 {
			w = 1 / sc // the thinnest line that can be rendered
		}
		pc.Stroke.Width = units.Dot(w)
		pc.Stroke.Cap = gs.cap
		pc.Stroke.Join = gs.join
		pc.Stroke.MiterLimit = gs.miterLimit
		pc.Stroke.Dashes = gs.dash
		pc.Stroke.DashOffset = gs.dashPhase
	} else {
		pc.Stroke.Color = nil
	}
}

func meanScale(m math32.Matrix2) float32 {
	sx, sy := m.ExtractScale()
	return 0.5 * (math32.Abs(sx) + math32.Abs(sy))
}

// paintPath paints the current path and ends it, applying a pending
// clip.
func (r *renderer) paintPath(fill, stroke, evenOdd bool) {
	if (fill || stroke) && !r.path.Empty() {
		r.setStyle(fill, stroke, evenOdd)
		r.pc.State.Path = r.path.Clone()
		r.pc.Draw()
	}
	if r.clipRule != 0 {
		r.applyClip()
	}
	r.endPath()
}

// endPath ends the current path.
func (r *renderer) endPath() {
	r.path = nil
	r.pathOps = 0
	r.isRect = false
	r.clipRule = 0
}

// applyClip intersects the clip with the current path.
func (r *renderer) applyClip() {
	rule := r.clipRule
	r.clipRule = 0
	m := r.transform()
	if r.isRect && (m.XY == 0 && m.YX == 0 || m.XX == 0 && m.YY == 0) {
		p0 := m.MulPoint(r.rect.Min)
		p1 := m.MulPoint(r.rect.Max)
		r.clipRect(math32.B2(min(p0.X, p1.X), min(p0.Y, p1.Y), max(p0.X, p1.X), max(p0.Y, p1.Y)))
		return
	}
	r.clipPath(r.path.Clone(), m, rule == 2)
}

// clipRect intersects the clip with a rectangle in painter space.
func (r *renderer) clipRect(rect math32.Box2) {
	pc := r.pc
	cum := pc.Context().Cumulative
	if !(cum.XY == 0 && cum.YX == 0) {
		p := ppath.New().Rectangle(rect.Min.X, rect.Min.Y, rect.Size().X, rect.Size().Y)
		r.clipPath(*p, math32.Identity2(), false)
		return
	}
	p0 := cum.MulPoint(rect.Min)
	p1 := cum.MulPoint(rect.Max)
	dr := math32.B2(min(p0.X, p1.X), min(p0.Y, p1.Y), max(p0.X, p1.X), max(p0.Y, p1.Y))
	b := pc.Context().Bounds
	b.Rect = b.Rect.Intersect(dr)
	if b.Rect.Size().X < 0 || b.Rect.Size().Y < 0 {
		b.Rect = math32.Box2{}
	}
	pc.PushContext(nil, &b)
}

// clipPath intersects the clip with the given path, with the given
// transform to the painter space, as a clip mask.
func (r *renderer) clipPath(p ppath.Path, m math32.Matrix2, evenOdd bool) {
	pc := r.pc
	b := pc.Context().Bounds
	if !p.Empty() {
		bb := p.FastBounds()
		cum := pc.Context().Cumulative.Mul(m)
		dr := math32.Box2{}
		dr.SetEmpty()
		for _, pt := range []math32.Vector2{bb.Min, bb.Max, math32.Vec2(bb.Min.X, bb.Max.Y), math32.Vec2(bb.Max.X, bb.Min.Y)} {
			dr.ExpandByPoint(cum.MulPoint(pt))
		}
		dr.ExpandByScalar(1)
		b.Rect = b.Rect.Intersect(dr)
	}
	if p.Empty() || b.Rect.Size().X <= 0 || b.Rect.Size().Y <= 0 {
		b.Rect = math32.Box2{}
		pc.PushContext(nil, &b)
		return
	}
	pc.PushContext(nil, &b)
	clip := pc.RenderSeparately(func() {
		sty := styles.NewPaint()
		sty.Fill.Color = colors.Uniform(color.RGBA{255, 255, 255, 255})
		sty.Stroke.Color = nil
		sty.Transform = m
		if evenOdd {
			sty.Fill.Rule = ppath.EvenOdd
		}
		rp := render.NewPath(p, sty, pc.Context())
		pc.Render.Add(rp)
	})
	pc.SetLayer(clip, nil, 0)
}

// fillBox fills the given box in user space with the given image
// (as for a shading).
func (r *renderer) fillPathImage(p ppath.Path, img image.Image) {
	r.setStyle(true, false, false)
	r.pc.Fill.Color = img
	r.pc.State.Path = p
	r.pc.Draw()
}

// pageBoxUser returns the crop box of the page in the current user
// space.
func (r *renderer) pageBoxUser() ppath.Path {
	inv := r.gs.ctm.Inverse()
	cb := r.page.CropBox
	var p ppath.Path
	pts := []math32.Vector2{cb.Min, math32.Vec2(cb.Max.X, cb.Min.Y), cb.Max, math32.Vec2(cb.Min.X, cb.Max.Y)}
	for i, pt := range pts {
		u := inv.MulPoint(pt)
		if i == 0 {
			p.MoveTo(u.X, u.Y)
		} else {
			p.LineTo(u.X, u.Y)
		}
	}
	p.Close()
	return p
}

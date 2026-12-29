// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package render

import (
	"image"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
)

// Bounds represents an optimized rounded rectangle form of clipping,
// which is critical for GUI rendering.
type Bounds struct {
	// Rect is a rectangular bounding box.
	Rect math32.Box2

	// Radius is the border radius for rounded rectangles, can be per corner
	// or one value for all.
	Radius sides.Floats

	// Path is the computed clipping path for the Rect and Radius.
	Path ppath.Path
}

func NewBounds(x, y, w, h float32, radius sides.Floats) *Bounds {
	return &Bounds{Rect: math32.B2(x, y, x+w, y+h), Radius: radius}
}

func NewBoundsRect(rect image.Rectangle, radius sides.Floats) *Bounds {
	return &Bounds{Rect: math32.B2(float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Max.X), float32(rect.Max.Y)), Radius: radius}
}

// Context contains all of the rendering constraints / filters / masks
// that are applied to elements being rendered.
// For SVG compliant rendering, we need a stack of these Context elements
// that apply to all elements in the group.
// Each level always represents the compounded effects of any parent groups,
// with the compounding being performed when a new Context is pushed on the stack.
// https://www.w3.org/TR/SVG2/render.html#Grouping
type Context struct {

	// Style has the accumulated style values.
	// Individual elements inherit from this style.
	Style styles.Paint

	// Transform is the transformation matrix for this stack level.
	Transform math32.Matrix2

	// Cumulative is the accumulated transformation matrix.
	Cumulative math32.Matrix2

	// Bounds is the rounded rectangle clip boundary.
	// This is applied to the effective Path prior to adding to Render.
	Bounds Bounds

	// ClipPath is the current shape-based clipping path,
	// in addition to the Bounds, which is applied to the effective Path
	// prior to adding to Render.
	ClipPath ppath.Path

	// ClipMask, if not empty, clips the rendering within this context
	// (the items between its [ContextPush] and [ContextPop]) to where
	// these items render: by the alpha of their rendering. It is set
	// for this context only (not inherited, as the rendering within
	// this context is clipped as a whole), as for an SVG clipPath,
	// whose shapes render as opaque fills. Its items are in the same
	// (device) coordinates as the other items.
	ClipMask Render

	// Mask, if not empty, masks the rendering within this context by
	// the rendering of these items: by its luminance times its alpha,
	// as for an SVG mask. It is set for this context only, as is the
	// [Context.ClipMask].
	Mask Render

	// Opacity, if > 0 and < 1, is the opacity of the rendering within
	// this context as a whole (group opacity), which is not the same
	// as that of each of its items when they overlap. It is set for
	// this context only, as is the [Context.ClipMask].
	Opacity float32

	// Filter // todo add filtering effects here
}

// NewContext returns a new Context using given paint style, bounds, and
// parent Context. See [Context.Init] for details.
func NewContext(sty *styles.Paint, bounds *Bounds, parent *Context) *Context {
	ctx := &Context{}
	ctx.InitChild(sty, bounds, parent)
	return ctx
}

// InitChild is [Context.Init], also getting the units context of the parent
// if there is no style, as for [NewContext].
func (ctx *Context) InitChild(sty *styles.Paint, bounds *Bounds, parent *Context) {
	ctx.Init(sty, bounds, parent)
	if sty == nil && parent != nil {
		ctx.Style.UnitContext = parent.Style.UnitContext
	}
}

// Init initializes context based on given style, bounds and parent Context.
// If parent is present, then bounds can be nil, in which
// case it gets the bounds from the parent.
// All the values from the style are used to update the Context,
// accumulating anything from the parent.
func (ctx *Context) Init(sty *styles.Paint, bounds *Bounds, parent *Context) {
	if sty != nil {
		ctx.Style = *sty
	} else {
		ctx.Style.Defaults()
	}
	if parent == nil {
		ctx.Transform = sty.Transform
		ctx.Cumulative = sty.Transform
		ctx.SetBounds(bounds)
		ctx.ClipPath = sty.ClipPath
		return
	}
	ctx.Transform = ctx.Style.Transform
	ctx.Cumulative = parent.Cumulative.Mul(ctx.Style.Transform)
	ctx.Style.InheritFields(&parent.Style)
	if bounds == nil {
		bounds = &parent.Bounds
	}
	ctx.SetBounds(bounds)
	// todo: not clear if following are needed:
	// ctx.Bounds.Path = ctx.Bounds.Path.And(parent.Bounds.Path) // intersect
	// ctx.ClipPath = ctx.Style.ClipPath.And(parent.ClipPath)
}

// IsLayer returns whether the rendering within this context is
// composited as a whole (as a layer): if it has a [Context.ClipMask],
// a [Context.Mask], or an [Context.Opacity] < 1.
func (ctx *Context) IsLayer() bool {
	return len(ctx.ClipMask) > 0 || len(ctx.Mask) > 0 || (ctx.Opacity > 0 && ctx.Opacity < 1)
}

// SetBounds sets the context bounds, and updates the Bounds.Path
func (ctx *Context) SetBounds(bounds *Bounds) {
	ctx.Bounds = *bounds
	// bsz := bounds.Rect.Size()
	// ctx.Bounds.Path = *ppath.New().RoundedRectangleSides(bounds.Rect.Min.X, bounds.Rect.Min.Y, bsz.X, bsz.Y, bounds.Radius)
}

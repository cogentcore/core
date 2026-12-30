// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package gradient

import (
	"syscall/js"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
)

// ToJS converts the gradient to a JavaScript canvas gradient, in the
// coordinates of the drawing (after [Linear.Update]); xf is the identity.
func (l *Linear) ToJS(ctx js.Value) (js.Value, math32.Matrix2) {
	start, end := l.Canvas2D()
	grad := ctx.Call("createLinearGradient", start.X, start.Y, end.X, end.Y)
	l.addStopsJS(grad)
	return grad, math32.Identity2()
}

// ToJS converts the gradient to a JavaScript canvas gradient, in the
// coordinates given by xf, which maps them to the drawing (after
// [Radial.Update]): the identity unless the gradient is an ellipse there.
func (r *Radial) ToJS(ctx js.Value) (js.Value, math32.Matrix2) {
	c, f, rad, xf := r.Canvas2D()
	// the start circle is at the focal point, with a radius of 0 (SVG fr)
	grad := ctx.Call("createRadialGradient", f.X, f.Y, 0, c.X, c.Y, rad)
	r.addStopsJS(grad)
	return grad, xf
}

// ToJS converts the gradient to a JavaScript canvas gradient, in the
// coordinates given by xf, which maps them to the drawing (after
// [Conic.Update]): the identity unless its angles are changed there.
// It is the color of the first stop in old browsers without conic gradients.
func (c *Conic) ToJS(ctx js.Value) (js.Value, math32.Matrix2) {
	if !ctx.Get("createConicGradient").Truthy() {
		return js.ValueOf(colors.AsHex(colors.AsRGBA(c.ColorAt(0)))), math32.Identity2()
	}
	ang, ct, xf := c.Canvas2D()
	grad := ctx.Call("createConicGradient", ang, ct.X, ct.Y)
	c.addStopsJS(grad)
	return grad, xf
}

func (b *Base) addStopsJS(grad js.Value) {
	for i := range b.Stops {
		st := &b.Stops[i]
		if math32.IsNaN(st.Pos) {
			continue
		}
		grad.Call("addColorStop", math32.Clamp(st.Pos, 0, 1), colors.AsHex(colors.AsRGBA(st.OpacityColor(b.Opacity, b.ApplyFuncs))))
	}
}

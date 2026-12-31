// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/types"
)

// ProgressBox is the box of a progress or meter element: a bar that is
// filled for its value. The size and the look of the bar are those of the
// styles of the element (see browser.css). Its children, which are for
// browsers without these elements, are not shown.
type ProgressBox struct {
	core.WidgetBase

	// value is the filled part of the bar, from 0 to 1.
	value float32

	// fill is the color of the filled part, or nil for the text color.
	fill image.Image
}

var _ = types.AddType(&types.Type{Name: "cogentcore.org/core/htmlcore/htmlengine.ProgressBox", IDName: "progress-box",
	Doc: "ProgressBox is the box of a progress or meter element.", Embeds: []types.Field{{Name: "WidgetBase"}}, Instance: &ProgressBox{}})

// The colors of the values, as in browsers.
var (
	progressColor     = colors.FromRGB(0, 117, 255)
	meterColor        = colors.FromRGB(16, 124, 16)
	meterAverageColor = colors.FromRGB(255, 185, 0)
	meterLowColor     = colors.FromRGB(216, 59, 1)
)

// handleProgress handles a progress or meter element: a [ProgressBox].
func handleProgress(ctx *Context, tag string) core.Widget {
	pb := New[ProgressBox](ctx)
	n := ctx.Node
	num := func(attr string, def float32) float32 {
		if f, err := strconv.ParseFloat(strings.TrimSpace(GetAttr(n, attr)), 32); err == nil {
			return float32(f)
		}
		return def
	}
	if tag == "meter" {
		lo := num("min", 0)
		hi := max(num("max", 1), lo)
		value := math32.Clamp(num("value", 0), lo, hi)
		if hi > lo {
			pb.value = (value - lo) / (hi - lo)
		}
		pb.fill = colors.Uniform(meterLevel(value, lo, hi, num))
	} else {
		hi := num("max", 1)
		if hi <= 0 {
			hi = 1
		}
		pb.value = math32.Clamp(num("value", 0)/hi, 0, 1)
		pb.fill = colors.Uniform(progressColor)
	}
	// with no appearance, the page colors the value, by a pseudo-element
	// for each kind of browser, for which the color that it gives the
	// element itself stands
	bare := strings.TrimSpace(ctx.declaration(n, "appearance")) == "none" ||
		strings.TrimSpace(ctx.declaration(n, "-webkit-appearance")) == "none"
	switch accent := strings.TrimSpace(ctx.declaration(n, "accent-color")); {
	case accent != "" && accent != "auto" && tag == "progress":
		if c := css.ParseColor(accent); c != nil {
			pb.fill = c
		}
	case bare && ctx.declaration(n, "color") != "":
		pb.fill = nil
	}
	if tag == "progress" && !HasAttr(n, "value") && !bare {
		pb.value = 0.2 // of an unknown value (a page animates its own)
	}
	return pb
}

// meterLevel returns the color of a meter for its value: whether it is in
// the range (below low, above high, or between them) that has its optimum,
// in the one next to it, or in the other.
func meterLevel(value, lo, hi float32, num func(attr string, def float32) float32) color.RGBA {
	low := math32.Clamp(num("low", lo), lo, hi)
	high := math32.Clamp(num("high", hi), low, hi)
	level := func(v float32) int {
		switch {
		case v < low:
			return 0
		case v > high:
			return 2
		}
		return 1
	}
	d := level(value) - level(num("optimum", (lo+hi)/2))
	switch d {
	case 0:
		return meterColor
	case 1, -1:
		return meterAverageColor
	}
	return meterLowColor
}

func (pb *ProgressBox) Render() {
	pb.WidgetBase.Render()
	if pb.value <= 0 {
		return
	}
	s := &pb.Styles
	pos, size := pb.Geom.Pos.Content, pb.Geom.Size.Actual.Content
	fill := pb.fill
	if fill == nil {
		fill = s.Color
	}
	pc := &pb.Scene.Painter
	size.X *= pb.value
	r := min(s.Border.Radius.Dots().Left, size.X/2, size.Y/2)
	pc.Fill.Color = fill
	pc.Stroke.Color = nil
	pc.RoundedRectangle(pos.X, pos.Y, size.X, size.Y, r)
	pc.Draw()
}

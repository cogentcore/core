// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseColor tests colors as in browsers, which give the same values
// for them, within the rounding.
func TestParseColor(t *testing.T) {
	red, green, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 128, 0, 255}, color.RGBA{0, 0, 255, 255}
	for v, want := range map[string]color.RGBA{
		"red": red, "#f00": red, "#ff0000": red, "ff0000": red, "f00": red,
		"rgb(255, 0, 0)": red, "rgb(100% 0% 0%)": red, "RGB(255 0 0 / 1)": red,
		"rgba(255, 0, 0, 0.5)": {128, 0, 0, 128}, "rgb(255 0 0 / 50%)": {128, 0, 0, 128},
		"rgb(300, -5, 0)":   red,
		"hsl(0, 100%, 50%)": red, "hsl(120deg 100% 25.1%)": green, "hsl(240, 100%, 50%)": blue,
		"hsl(-120, 100%, 50%)": blue, "hsl(600 100 50)": blue, "hsla(240, 100%, 50%, 0)": {},
		"hsl(60, 100%, 50%)": {255, 255, 0, 255}, "hsl(0, 0%, 100%)": {255, 255, 255, 255},
		"color(srgb 1 0 0)": red, "color(srgb-linear 1 0 0)": red, "color(srgb-linear 0 0.2158605 0)": green,
		"color(display-p3 1 1 1)": {255, 255, 255, 255}, "color(display-p3 0 0 0)": {0, 0, 0, 255},
		"oklab(100% 0 0)": {255, 255, 255, 255}, "oklab(0.627955 0.224863 0.125846)": red,
		"oklch(0.627955 0.257683 29.2339)": red, "oklch(0.452014 0.313214 264.052)": blue,
		"light-dark(red, blue)": red, "light-dark(rgb(255, 0, 0), blue)": red,
		"transparent": {},
	} {
		u, ok := ParseColor(v).(*image.Uniform)
		if !assert.True(t, ok, v) {
			continue
		}
		c := color.RGBAModel.Convert(u.C).(color.RGBA)
		assert.InDelta(t, want.R, c.R, 1, v)
		assert.InDelta(t, want.G, c.G, 1, v)
		assert.InDelta(t, want.B, c.B, 1, v)
		assert.InDelta(t, want.A, c.A, 1, v)
	}
	for _, v := range []string{"", "foo bar", "rgb(1, 2)", "url(a.png)"} {
		assert.Nil(t, ParseColor(v), v)
	}
	assert.NotNil(t, ParseColor("linear-gradient(red, blue)"))
	_, ok := ColorFunction("foo(1, 2, 3)")
	assert.False(t, ok)
}

func TestBackgroundColor(t *testing.T) {
	for v, want := range map[string]string{
		"url(a.png) no-repeat #fff":             "#fff",
		"linear-gradient(red, blue)":            "",
		"rgb(1, 2, 3) url(x)":                   "rgb(1, 2, 3)",
		"none":                                  "none",
		"url(a.png) center / cover Transparent": "transparent",
	} {
		assert.Equal(t, want, BackgroundColor(v), v)
	}
}

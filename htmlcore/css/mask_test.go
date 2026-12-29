// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"testing"

	"cogentcore.org/core/math32"
	"github.com/stretchr/testify/assert"
)

func TestMaskSize(t *testing.T) {
	box, img := math32.Vec2(200, 100), math32.Vec2(40, 10)
	for v, want := range map[string]math32.Vector2{
		"contain": math32.Vec2(200, 50), "cover": math32.Vec2(400, 100),
		"auto": img, "": img, "foo": img,
		"50% 20%": math32.Vec2(100, 20), "20px": math32.Vec2(40, 10), "auto 20px": math32.Vec2(160, 40),
	} {
		assert.Equal(t, want, MaskSize(v, box, img, 2), v)
	}
	env := testEnv()
	assert.Equal(t, "20px auto", ResolveMaskSize(env, "2rem auto"))
	assert.Equal(t, "50% 14px", ResolveMaskSize(env, "50% calc(1rem + 4px)"))
	assert.Equal(t, "contain", ResolveMaskSize(env, "contain"))
}

func TestMaskPosition(t *testing.T) {
	for v, want := range map[string][2]float32{
		"": {0, 0}, "center": {0.5, 0.5}, "left": {0, 0.5}, "top": {0.5, 0}, "right bottom": {1, 1},
		"top right": {1, 0}, "25% 75%": {0.25, 0.75}, "3px 5px": {0, 0},
	} {
		x, y := MaskPosition(v)
		assert.Equal(t, want, [2]float32{x, y}, v)
	}
	for v, want := range map[string][2]float32{
		"": {0, 0}, "0 -261px": {0, -261}, "5px": {5, 0}, "top left": {0, 0}, "50% 3px": {0, 3},
	} {
		x, y := MaskOffset(v)
		assert.Equal(t, want, [2]float32{x, y}, v)
	}
	for f, want := range map[string]bool{"left": true, "center": true, "5px": true, "-3px": true, ".5em": true, "red": false, "": false} {
		assert.Equal(t, want, IsPositionWord(f), f)
	}
}

func TestMaskURL(t *testing.T) {
	for v, want := range map[string]string{
		"url(a.svg)": "a.svg", "url( a.svg ) no-repeat": "a.svg", `URL("a(1).svg")`: "a(1).svg",
		`url("a\"b")`: `a"b`, "url('x')": "x", "none": "", "url(a": "", `url("a`: "",
	} {
		assert.Equal(t, want, MaskURL(v), v)
	}
}

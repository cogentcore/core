// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"image"
	"testing"
	"unicode/utf8"

	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

func TestSplitValues(t *testing.T) {
	assert.Equal(t, []string{"1px", "solid", "rgb(1, 2, 3)"}, SplitColors("1px  solid\trgb(1, 2, 3)"))
	assert.Nil(t, SplitColors("  "))
	assert.Equal(t, []string{"calc(1rem + 4px)", "auto"}, SplitTopLevelSpaces("calc(1rem + 4px)  auto"))
	assert.Nil(t, SplitTopLevelSpaces(""))
	assert.Equal(t, []string{"url(a,b)", "c", ""}, SplitTopLevel("url(a,b), c,", ','))

	before, after, found := CutTopLevel("f(a:b) : c", ':')
	assert.Equal(t, []any{"f(a:b)", "c", true}, []any{before, after, found})
	before, after, found = CutTopLevel("f(a:b)", ':')
	assert.Equal(t, []any{"f(a:b)", "", false}, []any{before, after, found})
}

func TestZeroAreaClip(t *testing.T) {
	for _, tt := range []struct {
		prop, v string
		want    bool
	}{
		{"clip", "rect(0 0 0 0)", true},
		{"clip", "rect(1px, 1px, 1px, 1px)", true},
		{"clip", "rect(0, 10px, 10px, 0)", false},
		{"clip", "rect(0, 0, 10px, 5px)", true},
		{"clip", "rect(auto, auto, auto, auto)", false},
		{"clip", "rect(0 0 0)", false},
		{"clip", "rect(0 0 0 x)", false},
		{"clip", "auto", false},
		{"clip-path", "rect(0 0 0 0)", true},
		{"clip-path", "inset(50%)", true},
		{"clip-path", "inset(40%)", false},
		{"clip-path", "inset(0 50%)", true},
		{"clip-path", "inset(100% 0 0)", true},
		{"clip-path", "inset(0px 30% 0 70%)", true},
		{"clip-path", "inset(0 30% 0 20%)", false},
		{"clip-path", "inset(10px)", false},
		{"clip-path", "inset(x%)", false},
		{"clip-path", "inset(50% round 5px)", false},
		{"clip-path", "inset()", false},
		{"clip-path", "circle(50%)", false},
	} {
		assert.Equal(t, tt.want, ZeroAreaClip(tt.prop, tt.v), tt.prop+": "+tt.v)
	}
}

func TestParseFlex(t *testing.T) {
	type flex struct {
		grow, shrink float32
		basis        string
		ok           bool
	}
	for v, want := range map[string]flex{
		"none": {0, 0, "auto", true}, "auto": {1, 1, "auto", true}, "initial": {0, 1, "auto", true},
		"1": {1, 1, "0", true}, "2 3": {2, 3, "0", true}, "2 3 10px": {2, 3, "10px", true},
		"1 50%": {1, 1, "50%", true}, "10px": {1, 1, "10px", true}, "": {0, 0, "", false},
	} {
		grow, shrink, basis, ok := ParseFlex(v)
		assert.Equal(t, want, flex{grow, shrink, basis, ok}, v)
	}
}

func TestSides(t *testing.T) {
	assert.Nil(t, ExpandSides(nil))
	assert.Equal(t, []string{"1", "1", "1", "1"}, ExpandSides([]string{"1"}))
	assert.Equal(t, []string{"1", "2", "1", "2"}, ExpandSides([]string{"1", "2"}))
	assert.Equal(t, []string{"1", "2", "3", "2"}, ExpandSides([]string{"1", "2", "3"}))
	assert.Equal(t, []string{"1", "2", "3", "4"}, ExpandSides([]string{"1", "2", "3", "4", "5"}))

	for i, p := range []string{"margin-top", "border-right-width", "padding-bottom", "margin-left"} {
		assert.Equal(t, i, SideIndex(p), p)
	}
	var fs sides.Sides[int]
	var vs sides.Values
	for i := range 4 {
		SetSide(&fs, i, i+1)
		SetValueSide(&vs, i, units.Dp(float32(i+1)))
	}
	assert.Equal(t, sides.Sides[int]{Top: 1, Right: 2, Bottom: 3, Left: 4}, fs)
	assert.Equal(t, sides.NewFloats(2, 4, 6, 8), SideDots(&vs, func(v *units.Value) float32 { return 2 * v.Value }))
}

func TestSetBorderStyle(t *testing.T) {
	s := styles.NewStyle()
	s.Border.Width.Set(units.Dp(2))
	SetBorderStyle(s, 1, "dashed")
	assert.Equal(t, styles.BorderDashed, s.Border.Style.Right)
	assert.Equal(t, units.Dp(2), s.Border.Width.Right)
	SetBorderStyle(s, 1, "foo")
	assert.Equal(t, styles.BorderDashed, s.Border.Style.Right, "not valid")
	SetBorderStyle(s, 1, "none")
	assert.Equal(t, styles.BorderNone, s.Border.Style.Right)
	assert.Equal(t, units.Dp(0), s.Border.Width.Right)
	assert.Equal(t, units.Dp(2), s.Border.Width.Left)
}

func TestAlignValue(t *testing.T) {
	for v, want := range map[string]styles.Aligns{
		"flex-start": styles.Start, "normal": styles.Start, "end": styles.End, "right": styles.End,
		"center": styles.Center, "first baseline": styles.Baseline, "space-between": styles.SpaceBetween,
		"space-around": styles.SpaceAround, "space-evenly": styles.SpaceEvenly, "auto": styles.Auto,
	} {
		assert.Equal(t, want, AlignValue(v), v)
	}
}

func TestGridColumns(t *testing.T) {
	assert.Equal(t, 3, GridColumns("repeat(3, 1fr)"))
	assert.Equal(t, 2, GridColumns("1fr minmax(0, 2fr)"))
	assert.Equal(t, 1, GridColumns("repeat(auto-fill, 100px)"))
}

func TestAspectRatio(t *testing.T) {
	for v, want := range map[string]float32{
		"16 / 9": 16.0 / 9, "1.5": 1.5, "auto 4/2": 2, "auto": 0, "0": 0, "1/0": 0, "1/x": 0, "-1": 0,
	} {
		assert.Equal(t, want, AspectRatio(v), v)
	}
}

func TestTransforms(t *testing.T) {
	for v, want := range map[string]bool{
		"scalex(0)": true, "scale(1, 0)": true, "rotate(3deg) scaley(0)": true, "scale3d(0, 1, 1)": true,
		"scale(1)": false, "scale(0.5, 2)": false, "none": false, "scale(0": false, "translatex(0)": false,
	} {
		assert.Equal(t, want, ZeroScale(v), v)
	}
	for _, tt := range []struct {
		prop, v, x, y string
		ok            bool
	}{
		{"transform", "none", "0", "0", true},
		{"translate", "", "0", "0", true},
		{"translate", "10px", "10px", "0", true},
		{"translate", "10px 20% 3px", "10px", "20%", true},
		{"transform", "translate(-50%, 5px)", "-50%", "5px", true},
		{"transform", "translatex(1px) rotate(3deg) translate3d(2px, 3px, 4px)", "calc(1px + 2px)", "3px", true},
		{"transform", "translatey(1em)", "0", "1em", true},
		{"transform", "translate(1px", "", "", false},
	} {
		x, y, ok := Translate(tt.prop, tt.v)
		assert.Equal(t, []any{tt.x, tt.y, tt.ok}, []any{x, y, ok}, tt.v)
	}
	for v, want := range map[string]float32{
		"rotate(90deg)": 90, "rotate(0.25turn) scale(2) rotatez(-100grad)": 0, "none": 0,
		"rotate(3.14159265rad)": 180, "rotate(10": 0,
	} {
		assert.InDelta(t, want, Rotate("", v), 0.001, v)
	}
	assert.Equal(t, float32(5), Angle("5"))
}

func TestEm(t *testing.T) {
	for v, want := range map[string]float64{"2em": 2, " 2REM ": 2, "8px": 0.5, "5%": 0, "xem": 0} {
		assert.Equal(t, want, EmLength(v), v)
	}
	assert.Equal(t, "\u2003\u2003\u2002", EmSpaces(2.5))
	assert.Equal(t, "", EmSpaces(0))
	assert.Less(t, utf8.RuneCountInString(EmSpaces(1000)), 25, "limited")
}

func TestUnits(t *testing.T) {
	assert.True(t, PercentUnit(units.UnitPw))
	assert.True(t, PercentUnit(units.UnitEh))
	assert.False(t, PercentUnit(units.UnitDp))

	v, ok := UnitlessCalc("calc(3 / 2 + 1)")
	assert.True(t, ok)
	assert.Equal(t, float32(2.5), v)
	for _, s := range []string{"calc(1px + 1)", "calc(5%)", "2.5"} {
		_, ok = UnitlessCalc(s)
		assert.False(t, ok, s)
	}
	for v, want := range map[string]bool{"0": true, " 0px": true, "0%": true, "0.0em": true, "1px": false, "auto": false} {
		assert.Equal(t, want, ZeroLength(v), v)
	}
}

func TestColorFunc(t *testing.T) {
	red := ColorFunc("red")
	assert.Same(t, red().(*image.Uniform), red().(*image.Uniform), "shared")
	assert.Nil(t, ColorFunc("foo bar")())
	assert.NotNil(t, ColorFunc("linear-gradient(red, blue)")())
}

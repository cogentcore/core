// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"sync/atomic"
	"testing"

	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	_ "cogentcore.org/core/text/shaped/shapers" // for the ch unit
	"github.com/stretchr/testify/assert"
)

// testEnv returns a length environment with a font size of 20px in a page
// of 10px, and a viewport of 1000x500.
func testEnv() *LengthEnv {
	return &LengthEnv{Em: 20, Rem: 10, Vw: 10, Vh: 5}
}

// TestLength tests the lengths that are absolute, in px.
func TestLength(t *testing.T) {
	env := testEnv()
	env.Ch = func() float64 { return 9 }
	for v, want := range map[string]float32{
		"12px": 12, "12": 12, "-3px": -3, ".5px": 0.5, "0": 0,
		"1in": 96, "72pt": 96, "6pc": 96, "2.54cm": 96, "25.4mm": 96, "101.6q": 96,
		"2rem": 20, "3ch": 27,
		"calc(1rem + 4px)": 14, "calc(2 * 3px)": 6, "calc(3px * 2)": 6, "calc(10px / 4)": 2.5,
		"calc((1px + 2px) * 3)": 9, "calc(10px - 2 * 3px)": 4, "calc(calc(1px + 1px) + 1px)": 3,
		"calc(1em + 1vw)": 30, "calc(1vh + 1px)": 6, "calc(1vmin + 1vmax)": 15, "calc(3pt + 0px)": 4,
		"min(10px, 1em)": 10, "max(10px, 1em, 5px)": 20,
		"clamp(10px, 5px, 20px)": 10, "clamp(10px, 15px, 20px)": 15, "clamp(10px, 25px, 20px)": 20,
		"calc(100px - 2 * clamp(1rem, 2rem, 3rem))": 60,
		"max(calc(1px + 2px), 2px)":                 3,
		// the container units are of the viewport without a container
		"1cqw": 10, "1cqi": 10, "2cqh": 10, "1cqb": 5, "1cqmin": 5, "1cqmax": 10, "calc(1cqw + 1px)": 11,
	} {
		l, ok := env.Length(v, units.UnitPw)
		if assert.True(t, ok, v) {
			assert.Equal(t, units.UnitDp, l.Unit, v)
			assert.InDelta(t, want, l.Value, 0.001, v)
		}
	}
	env.Cqw, env.Cqh = 2, 3
	l, ok := env.Length("10cqmax", units.UnitPw)
	assert.True(t, ok)
	assert.InDelta(t, 30, l.Value, 0.001, "of the container")
}

func TestLengthInvalid(t *testing.T) {
	env := testEnv()
	for _, v := range []string{
		"auto", "none", "", "px", "x%", "xpx", "xcqw",
		"calc(1px * 1px)", "calc(1 / 1px)", "calc(1px / 0)", "calc(1px +)", "calc(1px", "calc((1px)", "calc()",
		"min()", "clamp(1px, 2px)", "min(1px, foo)", "foo(1px)", "calc(min(1px + 2px)", "calc(1px + min(foo))",
	} {
		_, ok := env.Length(v, units.UnitPw)
		assert.False(t, ok, v)
		assert.Nil(t, env.LengthPtr(v, units.UnitPw), v)
	}
}

// TestLengthPercent tests percentages, and those with lengths, which are
// only known from the size of the parent.
func TestLengthPercent(t *testing.T) {
	env := testEnv()
	l, ok := env.Length("50%", units.UnitPh)
	assert.True(t, ok)
	assert.Equal(t, units.Value{Value: 50, Unit: units.UnitPh}, l)
	l, ok = env.Length("calc(100% / 4)", units.UnitPw)
	assert.True(t, ok)
	assert.Equal(t, units.Value{Value: 25, Unit: units.UnitPw}, l)
	assert.Equal(t, float32(50), env.LengthPtr("50%", units.UnitPw).Value)

	uc := &units.Context{}
	uc.Defaults()
	uc.Paw, uc.Pah, uc.Elw, uc.Elh = 400, 200, 100, 60
	dp := uc.Dots(units.UnitDp)
	for _, tt := range []struct {
		v    string
		pct  units.Units
		want float32
	}{
		{"calc(100% - 10px)", units.UnitPw, 400 - 10*dp},
		{"calc(50% + 10px)", units.UnitPh, 100 + 10*dp},
		{"calc(50% + 10px)", units.UnitEw, 50 + 10*dp},
		{"calc(50% + 10px)", units.UnitEh, 30 + 10*dp},
		{"min(100%, 50px)", units.UnitPw, 50 * dp},
		{"max(100%, 50px)", units.UnitPw, 400},
		{"clamp(10px, 50%, 20px)", units.UnitPw, 20 * dp},
		{"clamp(10px, 50%, 1000px)", units.UnitPw, 200},
	} {
		l, ok := env.Length(tt.v, tt.pct)
		if assert.True(t, ok, tt.v) && assert.NotNil(t, l.Custom, tt.v) {
			assert.InDelta(t, tt.want, l.Custom(uc), 0.01, tt.v)
		}
	}
	// percentages alone are compared
	for v, want := range map[string]float32{"min(50%, 20%)": 20, "max(50%, 20%)": 50, "clamp(10%, 30%, 20%)": 20} {
		l, ok := env.Length(v, units.UnitPw)
		assert.True(t, ok, v)
		assert.Equal(t, units.UnitPw, l.Unit, v)
		assert.Equal(t, want, l.Value, v)
	}
}

// TestLengthViewport tests that the lengths that use the height of the
// viewport are recorded, and the fixed height of it.
func TestLengthViewport(t *testing.T) {
	for v, uses := range map[string]bool{
		"10vh": true, "10vmin": true, "calc(1px + 1vh)": true, "calc(1vmin + 1px)": true, "calc(1vmax + 1px)": true,
		"10vw": false, "10px": false, "50%": false,
	} {
		env := testEnv()
		env.VhUsed = &atomic.Bool{}
		_, ok := env.Length(v, units.UnitPw)
		assert.True(t, ok, v)
		assert.Equal(t, uses, env.VhUsed.Load(), v)
	}
	env := testEnv()
	l, _ := env.Length("10vmin", units.UnitPw)
	assert.Equal(t, units.Vmin(10), l, "not inches")
	l, _ = env.Length("10vh", units.UnitPw)
	assert.Equal(t, units.Vh(10), l)
	env.FixedVh = true
	l, _ = env.Length("10vh", units.UnitPw)
	assert.Equal(t, units.Dp(50), l)
}

func TestLengthPx(t *testing.T) {
	env := testEnv()
	for v, want := range map[string]float32{" 5px ": 5, "2rem": 20, "2em": 32, "1in": 96} {
		px, ok := env.LengthPx(v)
		assert.True(t, ok, v)
		assert.InDelta(t, want, px, 0.001, v)
	}
	for _, v := range []string{"auto", "50%", "xem", "10vw"} {
		_, ok := env.LengthPx(v)
		assert.False(t, ok, v)
	}
	def := DefaultLengthEnv()
	px, ok := def.LengthPx("1rem")
	assert.True(t, ok)
	assert.Equal(t, float32(16), px)
}

func TestBorderWidth(t *testing.T) {
	env := testEnv()
	for v, want := range map[string]float32{"thin": 1, "medium": 3, "thick": 5, "7px": 7, "foo": 0} {
		assert.Equal(t, want, env.BorderWidth(v).Value, v)
	}
}

// TestChOf tests the size of the ch unit, which is in proportion to the
// size of the font, and is that of the font: a digit of the default font is
// between a third of an em and an em.
func TestChOf(t *testing.T) {
	s := styles.NewStyle()
	assert.Zero(t, ChOf(nil, s, 0))
	ch := ChOf(nil, s, 16)
	assert.Greater(t, ch, 16.0/3)
	assert.Less(t, ch, 16.0)
	assert.InDelta(t, 2*ch, ChOf(nil, s, 32), 0.001)
}

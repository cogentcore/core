// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"os"
	"testing"

	"cogentcore.org/core/styles"
	"cogentcore.org/core/text/fonts"
	"cogentcore.org/core/text/rich"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetFontWeight(t *testing.T) {
	bold := styles.NewStyle()
	bold.Font.Weight = rich.Bold
	for _, tt := range []struct {
		v      string
		parent *styles.Style
		want   rich.Weights
	}{
		{"normal", nil, rich.Normal}, {"bold", nil, rich.Bold}, {"lighter", nil, rich.Light},
		{"bolder", nil, rich.Bold}, {"bolder", bold, rich.Black},
		{"100", nil, rich.Thin}, {"600", nil, rich.Semibold}, {"640", nil, rich.Semibold}, {"1000", nil, rich.Black}, {"1", nil, rich.Thin},
	} {
		s := styles.NewStyle()
		SetFontWeight(s, tt.parent, tt.v)
		assert.Equal(t, tt.want, s.Font.Weight, tt.v)
	}
	s := styles.NewStyle()
	s.Font.Weight = rich.Medium
	SetFontWeight(s, nil, "foo")
	assert.Equal(t, rich.Medium, s.Font.Weight, "not valid")
}

func TestFontFamily(t *testing.T) {
	for v, want := range map[string]rich.Family{
		"Foo, 'Courier New', serif": rich.Monospace, `"Georgia"`: rich.Serif, "Foo, Arial": rich.SansSerif,
		"cursive": rich.Cursive, "fantasy": rich.Fantasy, "Foo": rich.SansSerif,
	} {
		assert.Equal(t, want, FontFamily(v), v)
	}
	assert.Equal(t, "", WebFontFamily("Not Loaded, serif"))

	b, err := os.ReadFile("../../text/fonts/noto/NotoSans-Regular.ttf")
	require.NoError(t, err)
	require.NoError(t, fonts.AddWebFont("Web One", b))
	require.NoError(t, fonts.AddWebFont("Web Two", b))
	assert.Equal(t, "Web One, Web Two", WebFontFamily("'Web One', Not Loaded, Web Two, serif"), "the others are for what the first does not have")
}

func TestFontSource(t *testing.T) {
	for s, want := range map[string][2]string{
		`url("a.woff2") format("woff2")`: {"a.woff2", "woff2"}, "url( a.ttf )": {"a.ttf", ""},
		"local(Arial)": {}, "url(a.ttf": {}, "url(a) format(x": {"a", ""},
	} {
		url, format := FontSource(s)
		assert.Equal(t, want, [2]string{url, format}, s)
	}
	assert.True(t, IsFontData([]byte("OTTO...")))
	assert.True(t, IsFontData([]byte("\x00\x01\x00\x00...")))
	assert.False(t, IsFontData([]byte("wOF2...")))
	assert.False(t, IsFontData([]byte("OT")))
}

func TestUnicodeRangeHas(t *testing.T) {
	for _, tt := range []struct {
		rng  string
		r    rune
		want bool
	}{
		{"U+0-7F", 'a', true}, {"U+0-7F", 'é', false}, {"u+26", '&', true}, {"U+4??", 'Я', true},
		{"U+0-40, U+E9", 'é', true}, {"foo", 'a', false},
	} {
		assert.Equal(t, tt.want, UnicodeRangeHas(tt.rng, tt.r), tt.rng+" "+string(tt.r))
	}
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// t1Encrypt encrypts data with the given key, after skip random bytes
// (here zeros), the inverse of [eexecDecrypt].
func t1Encrypt(data []byte, key uint16, skip int) []byte {
	plain := append(make([]byte, skip), data...)
	out := make([]byte, len(plain))
	r := key
	for i, p := range plain {
		c := p ^ byte(r>>8)
		out[i] = c
		r = (uint16(c)+r)*52845 + 22719
	}
	return out
}

// t1Charstring encodes a charstring from numbers and operator names.
func t1Charstring(code string) []byte {
	ops := map[string][]byte{
		"hsbw": {13}, "rmoveto": {21}, "rlineto": {5}, "closepath": {9},
		"endchar": {14}, "callsubr": {10}, "return": {11},
		"div": {12, 12}, "callothersubr": {12, 16}, "pop": {12, 17},
		"setcurrentpoint": {12, 33}, "seac": {12, 6},
	}
	var b []byte
	for _, t := range strings.Fields(code) {
		if op, ok := ops[t]; ok {
			b = append(b, op...)
			continue
		}
		var v int
		fmt.Sscan(t, &v)
		switch {
		case v >= -107 && v <= 107:
			b = append(b, byte(v+139))
		case v >= 108 && v <= 1131:
			v -= 108
			b = append(b, byte(v/256+247), byte(v%256))
		case v >= -1131 && v <= -108:
			v = -v - 108
			b = append(b, byte(v/256+251), byte(v%256))
		default:
			b = append(b, 255, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
		}
	}
	return b
}

// makeType1 returns a Type 1 font program with the given subroutines
// and charstrings, as its clear text and encrypted parts.
func makeType1(subrs []string, glyphs map[string]string) (clear, encrypted []byte) {
	clear = []byte("%!PS-AdobeFont-1.0: Test\n/FontMatrix [0.001 0 0 0.001 0 0] readonly def\n/Encoding StandardEncoding def\ncurrentfile eexec\n")
	var p bytes.Buffer
	p.WriteString("dup /Private 8 dict dup begin /RD{string currentfile exch readstring pop}executeonly def\n")
	fmt.Fprintf(&p, "/Subrs %d array\n", len(subrs))
	for i, s := range subrs {
		cs := t1Encrypt(t1Charstring(s), 4330, 4)
		fmt.Fprintf(&p, "dup %d %d RD ", i, len(cs))
		p.Write(cs)
		p.WriteString(" NP\n")
	}
	fmt.Fprintf(&p, "ND\n2 index /CharStrings %d dict dup begin\n", len(glyphs))
	for name, g := range glyphs {
		cs := t1Encrypt(t1Charstring(g), 4330, 4)
		fmt.Fprintf(&p, "/%s %d RD ", name, len(cs))
		p.Write(cs)
		p.WriteString(" ND\n")
	}
	p.WriteString("end\nend\nreadonly put\nput\ndup /FontName get exch definefont pop\nmark currentfile closefile\n")
	return clear, t1Encrypt(p.Bytes(), 55665, 4)
}

// TestType1 tests the Type 1 font parser and charstring interpreter,
// with div, hint replacement, flex, and seac.
func TestType1(t *testing.T) {
	subrs := []string{
		"3 0 callothersubr pop pop setcurrentpoint return", // end flex
		"0 1 callothersubr return",                         // start flex
		"0 2 callothersubr return",                         // add a flex point
		"100 100 rmoveto return",                           // hint replacement target
	}
	glyphs := map[string]string{
		".notdef": "0 250 hsbw endchar",
		// a 500 square, with a width of 1000/2
		"a": "0 1000 2 div hsbw 0 0 rmoveto 500 0 rlineto 0 500 rlineto -500 0 rlineto closepath endchar",
		// a square at 100,100 moved to by a hint replacement subroutine
		"b": "0 600 hsbw 3 1 3 callothersubr pop callsubr 200 0 rlineto 0 200 rlineto -200 0 rlineto closepath endchar",
		// a flex from 0,0 to 200,0 through a bump at y 20, then up
		"d": "0 300 hsbw 0 0 rmoveto 1 callsubr 100 0 rmoveto 2 callsubr -50 0 rmoveto 2 callsubr 0 20 rmoveto 2 callsubr 50 0 rmoveto 2 callsubr " +
			"50 0 rmoveto 2 callsubr 50 -20 rmoveto 2 callsubr 0 0 rmoveto 2 callsubr 50 200 0 0 callsubr 0 100 rlineto closepath endchar",
		// a with b as an accent at 300,0
		"c": "0 700 hsbw 0 300 0 97 98 seac",
	}
	clear, enc := makeType1(subrs, glyphs)
	f := parseType1(clear, enc)
	require.NotNil(t, f)
	assert.Equal(t, 0.001, f.matrix[0])
	assert.Equal(t, "a", f.encoding['a'])

	bounds := func(name string) (minX, minY, maxX, maxY float32, width float64) {
		g := f.glyph(f.index[name])
		require.False(t, g.path.Empty(), name)
		b := g.path.FastBounds()
		return b.Min.X, b.Min.Y, b.Max.X, b.Max.Y, g.width
	}
	x0, y0, x1, y1, w := bounds("a")
	assert.Equal(t, []float32{0, 0, 500, 500}, []float32{x0, y0, x1, y1})
	assert.Equal(t, 500.0, w, "div")

	x0, y0, x1, y1, _ = bounds("b")
	assert.Equal(t, []float32{100, 100, 300, 300}, []float32{x0, y0, x1, y1}, "hint replacement")

	x0, y0, x1, y1, _ = bounds("d")
	assert.Equal(t, float32(0), x0, "flex")
	assert.Equal(t, float32(200), x1, "flex end point")
	assert.Equal(t, float32(100), y1, "after the flex")
	assert.InDelta(t, 0, y0, 0.01)

	x0, _, x1, y1, w = bounds("c")
	assert.Equal(t, float32(0), x0, "seac base")
	assert.Equal(t, float32(600), x1, "seac accent at 300 + 300")
	assert.Equal(t, float32(500), y1)
	assert.Equal(t, 700.0, w)

	// as a PDF font
	p := t1ProgFor(f)
	gid, ok := p.byCode('b')
	assert.True(t, ok)
	assert.Equal(t, f.index["b"], gid)
	r, ok := p.byRune('a')
	assert.True(t, ok)
	assert.Equal(t, f.index["a"], r)
	assert.InDelta(t, 0.5, p.advance(f.index["a"]), 1e-6)
}

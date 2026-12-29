// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostScript tests the operators of PostScript calculator functions,
// with the results of the PDF and PostScript references.
func TestPostScript(t *testing.T) {
	for code, want := range map[string][]float64{
		"3 4 add": {7}, "3 4 sub": {-1}, "3 4 mul": {12}, "3 4 div": {0.75}, "3 0 div": {0},
		"7 2 idiv": {3}, "-7 2 idiv": {-3}, "5 3 mod": {2}, "-5 3 mod": {-2}, "5 0 idiv": {0}, "5 0 mod": {0},
		"4.5 neg": {-4.5}, "-3 abs": {3}, "3.2 ceiling": {4}, "-4.8 ceiling": {-4}, "3.2 floor": {3}, "-4.8 floor": {-5},
		"6.5 round": {7}, "-6.5 round": {-6}, "-4.8 truncate": {-4}, "-47.8 cvi": {-47}, "5 cvr": {5},
		"16 sqrt": {4}, "30 sin": {0.5}, "60 cos": {0.5}, "0 1 atan": {0}, "1 0 atan": {90}, "-100 0 atan": {270}, "4 4 atan": {45},
		"9 0.5 exp": {3}, "100 log": {2}, "10 ln": {2.302585},
		"4 4 eq": {1}, "4 5 eq": {0}, "4 5 ne": {1}, "4 5 gt": {0}, "4 4 ge": {1}, "4 5 lt": {1}, "5 4 le": {0},
		"99 1 and": {1}, "17 5 or": {21}, "7 3 xor": {4}, "true not": {0}, "false not": {1}, "7 3 bitshift": {56}, "142 -3 bitshift": {17},
		"1 2 pop": {1}, "1 2 exch": {2, 1}, "1 dup": {1, 1}, "1 2 3 2 copy": {1, 2, 3, 2, 3}, "1 2 3 2 index": {1, 2, 3, 1},
		"1 2 3 3 -1 roll": {2, 3, 1}, "1 2 3 3 1 roll": {3, 1, 2},
		"1 0 gt { 5 } { 6 } ifelse": {5}, "1 2 gt { 5 } { 6 } ifelse": {6}, "8 1 2 gt { pop 9 } if": {8},
		"add": {0}, // with an empty stack
	} {
		assert.InDeltaSlice(t, want, runPS(parsePS([]byte("{ "+code+" }")), nil), 1e-6, code)
	}
}

// TestSampledFunctions tests functions of samples, which are interpolated.
func TestSampledFunctions(t *testing.T) {
	f := &File{cache: map[int]Object{}}
	samples := func(bps int, data string, size Array, d Dict) function {
		sd := Dict{"FunctionType": 0, "Domain": Array{0, 1}, "Range": Array{0, 1}, "Size": size, "BitsPerSample": bps}
		maps.Copy(sd, d)
		return f.function(&Stream{Dict: sd, Raw: []byte(data)})
	}
	for _, tt := range []struct {
		name string
		fn   function
		in   []float64
		want []float64
	}{
		{"8 bits", samples(8, "\x00\xff\x00", Array{3}, nil), []float64{0.25}, []float64{0.5}},
		{"a sample", samples(8, "\x00\xff\x00", Array{3}, nil), []float64{0.5}, []float64{1}},
		{"clipped to the domain", samples(8, "\x00\x00\xff", Array{3}, nil), []float64{2}, []float64{1}},
		{"4 bits", samples(4, "\x0f", Array{2}, nil), []float64{1}, []float64{1}},
		{"12 bits", samples(12, "\x00\x0f\xff", Array{2}, nil), []float64{1}, []float64{1}},
		{"12 bits, the first", samples(12, "\x80\x0f\xff", Array{2}, nil), []float64{0}, []float64{0.5}},
		{"16 bits", samples(16, "\x00\x00\xff\xff", Array{2}, nil), []float64{0.5}, []float64{0.5}},
		{"2 outputs", samples(8, "\x00\xff\xff\x00", Array{2}, Dict{"Range": Array{0, 1, 0, 1}}), []float64{0.25}, []float64{0.25, 0.75}},
		{"decode", samples(8, "\x00\xff", Array{2}, Dict{"Decode": Array{1, 0}}), []float64{0}, []float64{1}},
		{"encode", samples(8, "\x00\xff", Array{2}, Dict{"Encode": Array{1, 0}}), []float64{0}, []float64{1}},
		{"2 inputs", samples(8, "\x00\x00\xff\x00", Array{2, 2}, Dict{"Domain": Array{0, 1, 0, 1}}), []float64{0, 1}, []float64{1}},
	} {
		require.NotNil(t, tt.fn, tt.name)
		assert.InDeltaSlice(t, tt.want, tt.fn.eval(tt.in), 0.002, tt.name)
	}
}

func TestFunctionObjects(t *testing.T) {
	f := &File{cache: map[int]Object{}}
	exp := func(c0, c1 float64) Dict {
		return Dict{"FunctionType": 2, "Domain": Array{0, 1}, "C0": Array{c0}, "C1": Array{c1}, "N": 1}
	}
	fn := f.function(Array{exp(0, 1), exp(1, 0)})
	assert.InDeltaSlice(t, []float64{0.25, 0.75}, fn.eval([]float64{0.25}), 1e-6, "an array")

	fn = f.function(Dict{"FunctionType": 2, "Domain": Array{0, 1}, "N": 2})
	assert.InDeltaSlice(t, []float64{0.25}, fn.eval([]float64{0.5}), 1e-6, "defaults")

	fn = f.function(Dict{"FunctionType": 3, "Domain": Array{0, 1}, "Bounds": Array{0.5}, "Encode": Array{0, 1, 1, 0}, "Functions": Array{exp(0, 1), exp(0, 1)}})
	assert.InDelta(t, 0.5, fn.eval([]float64{0.25})[0], 1e-6, "stitched")
	assert.InDelta(t, 0.0, fn.eval([]float64{1})[0], 1e-6, "stitched, encoded in reverse")

	fn = f.function(&Stream{Dict: Dict{"FunctionType": 4, "Domain": Array{0, 1}, "Range": Array{0, 1, 0, 0.5}}, Raw: []byte("{ dup }")})
	assert.InDeltaSlice(t, []float64{0.75, 0.5}, fn.eval([]float64{0.75}), 1e-6, "in the range")

	for _, o := range []Object{nil, 3, Array{}, Dict{"FunctionType": 0}, Dict{"FunctionType": 4}, Dict{"FunctionType": 9},
		Dict{"FunctionType": 3, "Domain": Array{0, 1}}, &Stream{Dict: Dict{"FunctionType": 0}}} {
		assert.Nil(t, f.function(o), "%v", o)
	}
}

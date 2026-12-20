// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textpos

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWordAt(t *testing.T) {
	txt := []rune(`assert.Equal(t, 1, s.Decoration.NumColors())`)

	tests := []struct {
		pos int
		rg  Range
	}{
		{0, Range{0, 6}},
		{5, Range{0, 6}},
		{6, Range{6, 12}},
		{8, Range{7, 12}},
		{12, Range{12, 14}},
		{13, Range{13, 14}},
		{14, Range{14, 17}},
		{15, Range{15, 17}},
		{16, Range{16, 17}},
		{20, Range{20, 31}},
		{21, Range{21, 31}},
		{43, Range{43, 44}},
		{42, Range{42, 44}},
		{41, Range{41, 44}},
		{40, Range{32, 41}},
		{50, Range{43, 44}},
	}
	for _, test := range tests {
		rg := WordAt(txt, test.pos)
		// fmt.Println(test.pos, rg, string(txt[rg.Start:rg.End]))
		assert.Equal(t, test.rg, rg)
	}
}

func TestForwardWord(t *testing.T) {
	txt := []rune(`assert.Equal(t, 1, s.Decoration.NumColors())`)

	tests := []struct {
		pos   int
		steps int
		wpos  int
		nstep int
	}{
		{0, 1, 6, 1},
		{1, 1, 6, 1},
		{6, 1, 12, 1},
		{7, 1, 12, 1},
		{0, 2, 12, 2},
		{40, 1, 41, 1},
		{40, 2, 44, 2},
		{42, 1, 44, 1},
		{43, 1, 44, 1},
		{44, 1, 44, 0},
	}
	for _, test := range tests {
		wp, ns := ForwardWord(txt, test.pos, test.steps)
		// fmt.Println(test.pos, test.steps, wp, ns, string(txt[test.pos:wp]))
		assert.Equal(t, test.wpos, wp)
		assert.Equal(t, test.nstep, ns)
	}
}

func TestBackwardWord(t *testing.T) {
	txt := []rune(`assert.Equal(t, 1, s.Decoration.NumColors())`)

	tests := []struct {
		pos   int
		steps int
		wpos  int
		nstep int
	}{
		{0, 1, 0, 0},
		{1, 1, 0, 1},
		{5, 1, 0, 1},
		{6, 1, 0, 1},
		{6, 2, 0, 1},
		{7, 1, 0, 1},
		{8, 1, 7, 1},
		{9, 1, 7, 1},
		{9, 2, 0, 2},
		{44, 1, 32, 1},
	}
	for _, test := range tests {
		wp, ns := BackwardWord(txt, test.pos, test.steps)
		// fmt.Println(test.pos, test.steps, wp, ns, string(txt[wp:test.pos]))
		assert.Equal(t, test.wpos, wp)
		assert.Equal(t, test.nstep, ns)
	}
}

// TestWordEndOfText tests that moving by words reaches the end and start
// of text that has no word break there, and that underscores are part of
// words.
func TestWordEndOfText(t *testing.T) {
	txt := []rune("x := some_value + 2")
	var stops []int
	for p, n := 0, 1; n > 0; {
		p, n = ForwardWord(txt, p, 1)
		if n > 0 {
			stops = append(stops, p)
		}
	}
	assert.Equal(t, []int{1, 15, 19}, stops)
	stops = nil
	for p, n := len(txt), 1; n > 0; {
		p, n = BackwardWord(txt, p, 1)
		if n > 0 {
			stops = append(stops, p)
		}
	}
	assert.Equal(t, []int{18, 5, 0}, stops)
}

func TestWordPart(t *testing.T) {
	txt := []rune("tf.layoutCurrent(HTTPServer, snake_case2X)")
	var stops []int
	for p, n := 0, 1; n > 0; {
		p, n = ForwardWordPart(txt, p, 1)
		if n > 0 {
			stops = append(stops, p)
		}
	}
	// tf| .layout| Current| (HTTP| Server| , snake| _case2| X| )|
	assert.Equal(t, []int{2, 9, 16, 21, 27, 34, 40, 41, 42}, stops)
	stops = nil
	for p, n := len(txt), 1; n > 0; {
		p, n = BackwardWordPart(txt, p, 1)
		if n > 0 {
			stops = append(stops, p)
		}
	}
	assert.Equal(t, []int{40, 35, 29, 21, 17, 9, 3, 0}, stops)

	wp, ns := ForwardWordPart(txt, 3, 2)
	assert.Equal(t, 16, wp)
	assert.Equal(t, 2, ns)
	wp, ns = BackwardWordPart(txt, 0, 1)
	assert.Equal(t, 0, wp)
	assert.Equal(t, 0, ns)
}

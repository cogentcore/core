// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCFFDict tests the numbers of DICTs, with the examples of the CFF
// specification (Adobe technical note 5176).
func TestCFFDict(t *testing.T) {
	for _, tt := range []struct {
		b    []byte
		want float64
	}{
		{[]byte{0x8b}, 0}, {[]byte{0xef}, 100}, {[]byte{0x27}, -100}, {[]byte{0xfa, 0x7c}, 1000}, {[]byte{0xfe, 0x7c}, -1000},
		{[]byte{0x1c, 0x27, 0x10}, 10000}, {[]byte{0x1c, 0xd8, 0xf0}, -10000},
		{[]byte{0x1d, 0x00, 0x01, 0x86, 0xa0}, 100000}, {[]byte{0x1d, 0xff, 0xfe, 0x79, 0x60}, -100000},
		{[]byte{0x1e, 0xe2, 0xa2, 0x5f}, -2.25}, {[]byte{0x1e, 0x0a, 0x14, 0x05, 0x41, 0xc3, 0xff}, 0.140541e-3},
	} {
		d := cffDict(append(tt.b, 17, 0x8c, 12, 7))
		assert.Equal(t, []float64{tt.want}, d[17], "% x", tt.b)
		assert.Equal(t, []float64{1}, d[1207], "an escaped operator")
	}
}

func TestCFFIndex(t *testing.T) {
	items, end, ok := cffIndex([]byte{9, 0, 2, 1, 1, 3, 4, 'a', 'b', 'c', 9}, 1)
	assert.True(t, ok)
	assert.Equal(t, [][]byte{[]byte("ab"), []byte("c")}, items)
	assert.Equal(t, 10, end)
	_, end, ok = cffIndex([]byte{0, 0, 5}, 0)
	assert.True(t, ok, "empty")
	assert.Equal(t, 2, end)
	for _, b := range [][]byte{{0}, {0, 1}, {0, 1, 5, 1, 1}, {0, 9, 1, 1}, {0, 1, 1, 3, 1, 'a', 'b'}, {0, 1, 1, 1, 9, 'a'}} {
		_, _, ok = cffIndex(b, 0)
		assert.False(t, ok, "%v", b)
	}
}

func TestCFFCharset(t *testing.T) {
	assert.Equal(t, []int{0, 5, 300}, parseCFFCharset([]byte{0, 0, 5, 1, 44}, 0, 3))
	assert.Equal(t, []int{0, 5, 6, 7, 20}, parseCFFCharset([]byte{1, 0, 5, 2, 0, 20, 0}, 0, 5), "ranges")
	assert.Equal(t, []int{0, 5, 6, 7}, parseCFFCharset([]byte{2, 0, 5, 1, 0}, 0, 4), "ranges of 2 bytes, up to the number of glyphs")
	assert.Nil(t, parseCFFCharset([]byte{0}, 5, 3))
}

func TestCFFEncoding(t *testing.T) {
	assert.Equal(t, map[int]int{65: 1, 70: 2}, parseCFFEncoding([]byte{0, 2, 65, 70}, 0, nil))
	assert.Equal(t, map[int]int{65: 1, 66: 2, 97: 3}, parseCFFEncoding([]byte{1, 2, 65, 1, 97, 0}, 0, nil), "ranges")
	assert.Equal(t, map[int]int{65: 1, 80: 2}, parseCFFEncoding([]byte{0x80, 1, 65, 1, 80, 0, 7}, 0, []int{0, 5, 7}), "a supplement")
	assert.Nil(t, parseCFFEncoding([]byte{0}, 5, nil))
	assert.Nil(t, parseCFFEncoding([]byte{0}, 0, nil))
	assert.Nil(t, parseCFFEncoding([]byte{1}, 0, nil))
}

func TestCFFInfoInvalid(t *testing.T) {
	for _, b := range [][]byte{nil, {1, 0, 4, 1}, {1, 0, 4, 1, 0, 0}, {1, 0, 4, 1, 0, 0, 0, 0}} {
		ci := parseCFFInfo(b)
		assert.Equal(t, [6]float64{0.001, 0, 0, 0.001, 0, 0}, ci.matrix)
		assert.False(t, ci.isCID)
	}
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"compress/flate"
	"compress/lzw"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLZWLate tests LZW without the early change of the code size, as the
// lzw package of Go encodes it, with enough data to fill the table.
func TestLZWLate(t *testing.T) {
	var data []byte
	v := uint32(1)
	for range 20000 {
		v = v*1664525 + 1013904223
		data = append(data, byte(v>>24)&15)
	}
	var b bytes.Buffer
	w := lzw.NewWriter(&b, lzw.MSB, 8)
	w.Write(data)
	w.Close()
	out, err := decodeFilter(b.Bytes(), "LZWDecode", Dict{"EarlyChange": 0})
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, out))
	_, err = decodeFilter([]byte{0xff, 0xff}, "LZWDecode", Dict{"EarlyChange": 0})
	assert.Error(t, err)
}

func TestRawFlate(t *testing.T) {
	var b bytes.Buffer
	w, err := flate.NewWriter(&b, 9)
	require.NoError(t, err)
	w.Write([]byte("no zlib header"))
	w.Close()
	out, err := decodeFilter(b.Bytes(), "FlateDecode", nil)
	require.NoError(t, err)
	assert.Equal(t, "no zlib header", string(out))

	_, err = decodeFilter(nil, "Other", nil)
	assert.Error(t, err)
	_, err = decodeFilter([]byte("\x01"), "ASCII85Decode", nil)
	assert.Error(t, err)
}

// TestPredictors tests the predictors of PNG and TIFF.
func TestPredictors(t *testing.T) {
	out, err := applyPredictor([]byte{
		0, 10, 20, 30, // none
		1, 1, 1, 1, // sub: of the one to the left
		2, 1, 1, 1, // up
		3, 1, 1, 1, // average of those to the left and up
		4, 1, 1, 1, // paeth
	}, Dict{"Predictor": 15, "Columns": 3})
	require.NoError(t, err)
	assert.Equal(t, []byte{10, 20, 30, 1, 2, 3, 2, 3, 4, 2, 3, 4, 3, 4, 5}, out)

	out, err = applyPredictor([]byte{1, 2, 3, 1, 1, 1, 5, 5, 5, 1, 1, 1}, Dict{"Predictor": 2, "Columns": 2, "Colors": 3})
	require.NoError(t, err)
	assert.Equal(t, []byte{1, 2, 3, 2, 3, 4, 5, 5, 5, 6, 6, 6}, out, "TIFF, in RGB")

	out, err = applyPredictor([]byte{1, 2}, Dict{"Predictor": 1})
	require.NoError(t, err)
	assert.Equal(t, []byte{1, 2}, out)

	// the one of left, up, and upper left that is nearest to left + up - upper left
	assert.Equal(t, byte(10), paeth(10, 20, 20))
	assert.Equal(t, byte(20), paeth(10, 20, 10))
	assert.Equal(t, byte(15), paeth(10, 20, 15))
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package jpeg2000

import (
	"bytes"
	"encoding/base64"
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The JPEG 2000 test images were encoded by OpenJPEG (opj_compress)
// from testPattern, 24x20 pixels.

// testTiled: lossless, 2 decomposition levels, 16x12 tiles, RPCL
// order, precincts, 4x4 code-blocks, all code-block style flags
// (-M 63), 2 quality layers, SOP and EPH markers.
var testTiled = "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" +
	"HEzStkxMtkxMtv/Z"

// testLossy: the 9/7 irreversible wavelet, 3 levels, 8x8 code-blocks,
// CPRL order.
var testLossy = "/0//UQAvAAAAAAAYAAAAFAAAAAAAAAAAAAAAGAAAABQAAAAAAAAAAAADBwEBBwEBBwEB/1IA" +
	"DAAEAAEBAgEBAAD/XAARQl9SUAVQBVBHV9NX01di/2QAJQABQ3JlYXRlZCBieSBPcGVuSlBF" +
	"RyB2ZXJzaW9uIDIuNS40/5AACgAAAAACbgAB/5PH5kwRHbZPyeLRrlYapGXl/cuxh3BzAXX6" +
	"KZX3z6K+2oXhUiX2aORWf8D5x0H1CMB8goAtxslRZRGH/z1J3VRvv0pwBDyETywTuo06uLAy" +
	"5Cc/JKkQwRInd342JuAnRPyC/xA18IuAnRfyDPyCfyB8BfCH+QR+QLEQYlRZLzL6guIG7qqU" +
	"/29vJxzWpgV/BN+bvn8ngtb0oCklxfaOIrDV7lpF6CSS1vMfpRb/fwtIE/Rk639iRX8pgJlQ" +
	"qQnpHyQczbN/DD/H5kRMqk2eT0BS/MiZOu4pmVak72fIZGyy5iG1Wpt7huNSt0Trw+0Sh9op" +
	"D7RALyH9KS7a0DXsajilVS5RfXnVKQFKRjqkoHyiRjJawUFt0YfmcGsuXe0ofIjJgA1mg3te" +
	"4a9/4J8gb9Qf+oHvnD4R8gT9oh+0JnzhsL6gX9oZfUDw+ENiWLgArc8y+o27X/Oe6Hczmkp7" +
	"238nHNap76t5BUtcauAHX2JYBSUpPKlmfAVgswkfmvtVi0fPKg4GdDDr4A2/Ao8wvjO5Ylnv" +
	"N38t2aoRzt3QuV2DSLckHAQubKkfCRrux+ZIJ3NJEbw/PXRLQ7SH8uOZKNjR1WQ+oS3HHftt" +
	"SRqpdysj75FfwPnHwPnIwHyCACw1OeBOAGCiEOm9wAY/ry4Osc2vU+qcVYUYb9wQLP9/LOgf" +
	"rcAlqc/gIkvhK/IEnQ8BEf5Bn5BF8IuAvhD/EDXwiREAFBj/XyIHRU18S/0SJcQn7YkPB4eH" +
	"Eo4VKePO0f973qE3TYs/KNykmy3GaT8MGEgTv2IBfy0tqBGFYCVNy08Lf//Z"

// testAlpha: a JP2 file with an opacity channel (cdef box), lossless.
var testAlpha = "AAAADGpQICANCocKAAAAFGZ0eXBqcDIgAAAAAGpwMiAAAABPanAyaAAAABZpaGRyAAAAFAAA" +
	"ABgABAcHAAAAAAAPY29scgEAAAAAABAAAAAiY2RlZgAEAAAAAAABAAEAAAACAAIAAAADAAMA" +
	"AQAAAAACsmpwMmP/T/9RADIAAAAAABgAAAAUAAAAAAAAAAAAAAAYAAAAFAAAAAAAAAAAAAQH" +
	"AQEHAQEHAQEHAQH/UgAMAAAAAQEBBAQAAf9cAAdAQEhIUP9kACUAAUNyZWF0ZWQgYnkgT3Bl" +
	"bkpQRUcgdmVyc2lvbiAyLjUuNP+QAAoAAAAAAjQAAf+T34M4EjModoa+xfSjlE/eehWKTha5" +
	"nuNgfRVQ4s80FxLlubxOvGoAD2N2e3UTGIX9znCMHDf9HFxBUas7xjPzgrXzv80GmPwO/lNm" +
	"LrzyRFD4kT1JMP9ZUSRNF5yMW2WKTQIgv2uSToDrcd+CsFDW5f7FEHcnkPC3WBgEAaKKSFoq" +
	"6t4Y67EKA/gyJB8DWpryoAvM8O03xhWNTaR8Vj7a5IMUKrBLdBKxCvR0hTB9IndKIs2EkS6d" +
	"ukbZf84NZDjgiA+P34MoNthm2P6NXLP0o44qJte7gjboWwjRIkSTqSEUNF3RLRSiSCqbHHL0" +
	"tR9eYp9TBGCpvnYN0D7LNzrUNoPCafpnlZq37PYa/N83zfN89jKqcDiKI+kGv29/XfejKIIJ" +
	"aFfzmyjz5R/PtSgUAEop7hXg8IIREGBXU5f8irORoLu2gmHGvNvlzj4j78XkKc/2CiC8W5Zf" +
	"d7j92Ntj+rG3zirZPa1FvNRU6GBagEVAMC0pSZFJf8PqFofUMwfUGqiSL4CZpRNP2iDzuJOG" +
	"mqDzvcxZUad7RylMEK0mJGZlueFtWszmytCF+ESAaKQ4e5CS72x+9Ppiwxn/f8/AXn4DkfgH" +
	"AKiSL4CZpRNP2irkVVaLE+/o8BbSS7Qie0cpTBTJe/eO2NR2/LSuvBjICzs/suXOFs+KL3uQ" +
	"ku9sfvT6YsMZ/3afwPkEQPkCAEsl7UYAkv9/h5ZZl8D5BABKeetGAJL/f//Z"

// testPattern returns the RGBA test pattern at x, y.
func testPattern(x, y int) [4]int {
	return [4]int{(x * 10) & 255, (y * 12) & 255, (x * y) & 255, (255 - x*10) & 255}
}

func decodeTest(t *testing.T, b64 string) *Image {
	data, err := base64.StdEncoding.DecodeString(b64)
	require.NoError(t, err)
	im, err := DecodeImage(data)
	require.NoError(t, err)
	require.Equal(t, 24, im.Width)
	require.Equal(t, 20, im.Height)
	return im
}

// checkImage checks the channels of a decoded image against the pattern,
// within the given tolerance.
func checkImage(t *testing.T, im *Image, nc, tol int) {
	require.Len(t, im.Channels, nc)
	bad := 0
	for y := range im.Height {
		for x := range im.Width {
			want := testPattern(x, y)
			for c := range nc {
				got := int(im.Sample8(c, y*im.Width+x))
				if d := got - want[c]; d > tol || d < -tol {
					if bad < 5 {
						t.Errorf("pixel %d,%d channel %d: got %d, want %d", x, y, c, got, want[c])
					}
					bad++
				}
			}
		}
	}
	assert.Zero(t, bad, "differing samples")
}

func TestLossless(t *testing.T) {
	im := decodeTest(t, testTiled)
	checkImage(t, im, 3, 0)
	assert.Equal(t, -1, im.Alpha)
}

func TestLossy(t *testing.T) {
	checkImage(t, decodeTest(t, testLossy), 3, 4)
}

func TestAlpha(t *testing.T) {
	im := decodeTest(t, testAlpha)
	checkImage(t, im, 4, 0)
	assert.Equal(t, 3, im.Alpha)
	assert.Equal(t, 3, im.NumColors())
}

// TestDecode tests decoding through the image package.
func TestDecode(t *testing.T) {
	for _, tc := range []struct {
		data  string
		alpha bool
	}{{testTiled, false}, {testAlpha, true}} {
		data, err := base64.StdEncoding.DecodeString(tc.data)
		require.NoError(t, err)
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		require.NoError(t, err)
		assert.Equal(t, "jpeg2000", format)
		assert.Equal(t, 24, cfg.Width)
		assert.Equal(t, 20, cfg.Height)
		im, _, err := image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		nrgba, ok := im.(*image.NRGBA)
		require.True(t, ok)
		for y := range 20 {
			for x := range 24 {
				want := testPattern(x, y)
				if !tc.alpha {
					want[3] = 255
				}
				c := nrgba.NRGBAAt(x, y)
				require.Equal(t, want, [4]int{int(c.R), int(c.G), int(c.B), int(c.A)}, "pixel %d,%d", x, y)
			}
		}
	}
}

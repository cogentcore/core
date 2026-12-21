// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The JPEG 2000 test image was encoded by OpenJPEG (opj_compress) from
// jpxPattern, 24x20 pixels; base/imagex/jpeg2000 tests the decoding.

// jpxAlpha: a JP2 file with an opacity channel (cdef box), lossless.
var jpxAlpha = "AAAADGpQICANCocKAAAAFGZ0eXBqcDIgAAAAAGpwMiAAAABPanAyaAAAABZpaGRyAAAAFAAA" +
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

// jpxPattern returns the RGBA test pattern at x, y.
func jpxPattern(x, y int) [4]int {
	return [4]int{(x * 10) & 255, (y * 12) & 255, (x * y) & 255, (255 - x*10) & 255}
}

// TestJPXImage tests a JPEG 2000 image in a PDF, without a color
// space (the color space of the image is used), and with its opacity
// channel as the soft mask (SMaskInData).
func TestJPXImage(t *testing.T) {
	for _, smask := range []int{0, 1} {
		data, err := base64.StdEncoding.DecodeString(jpxAlpha)
		require.NoError(t, err)
		// the image fills the page, 10 points per pixel
		img := renderPDF(t, makePDF(240, 200, `q 240 0 0 200 0 0 cm /Im1 Do Q`, "<< /XObject << /Im1 4 0 R >> >>",
			fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 24 /Height 20 /BitsPerComponent 8 /SMaskInData %d /Filter /JPXDecode /Length %d >>\nstream\n%s\nendstream", smask, len(data), data)))
		require.NotNil(t, img)
		// pixel 2, 3 of the image: page y is from the top
		c := img.At(25, 35)
		r, g, b, _ := c.RGBA()
		want := jpxPattern(2, 3)
		if smask == 0 {
			assert.InDelta(t, want[0], int(r>>8), 2)
			assert.InDelta(t, want[1], int(g>>8), 2)
			assert.InDelta(t, want[2], int(b>>8), 2)
		} else {
			// mostly opaque near the left, transparent at the right
			a := float64(want[3]) / 255
			assert.InDelta(t, float64(want[0])*a+255*(1-a), float64(r>>8), 3)
			assertColor(t, img, 235, 35, white, "transparent")
		}
	}
}

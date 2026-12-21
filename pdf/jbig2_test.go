// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// jbig2Page is a JBIG2 stream of a 100x100 page with a 64x40 arithmetic
// coded generic region at 20, 30, made by the tests of
// base/imagex/jbig2, which test the decoding. The region has a filled
// rectangle at 10..30, 5..15.
var jbig2Page = "0000000030000100000013000000640000006400000000000000000000000000" +
	"0001260001000000500000004000000028000000140000001e000003fffdff02" +
	"fefefe8f342dbaa83a2c404cd79cf0441143d1ec90a5bf9089ff2731d8e46207" +
	"704b1ebdb940f70b05d2b661bd6555557373232285ff7fffac00000002310001" +
	"00000000"

// TestJBIG2Image tests a JBIG2 image in a PDF.
func TestJBIG2Image(t *testing.T) {
	stream, err := hex.DecodeString(jbig2Page)
	require.NoError(t, err)
	img := renderPDF(t, makePDF(100, 100, `q 100 0 0 100 0 0 cm /Im1 Do Q`, "<< /XObject << /Im1 4 0 R >> >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 100 /Height 100 /BitsPerComponent 1 /ColorSpace /DeviceGray /Filter /JBIG2Decode /Length %d >>\nstream\n%s\nendstream", len(stream), stream)))
	require.NotNil(t, img)
	// the filled rectangle of the bitmap is at 30..50, 35..45 on the page
	assertColor(t, img, 40, 40, black, "the rectangle")
	assertColor(t, img, 5, 5, white, "outside the region")
	assertColor(t, img, 25, 40, white, "left of the rectangle")
}

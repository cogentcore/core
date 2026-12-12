// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"testing"

	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
)

// TestWriteValSpaces tests that a name is followed by a space before a
// number or a reference, but not before a value that starts with a
// delimiter, as in the trailer of a PDF file. On js (goscript), a type
// switch case of several types that includes a map type matched numbers,
// which wrote /Size14 for /Size 14.
func TestWriteValSpaces(t *testing.T) {
	var b bytes.Buffer
	w := newPDFWriter(&b, units.NewContext())
	b.Reset() // the header of the file
	w.writeVal(pdfDict{
		"Size":   14,
		"Root":   pdfRef(1),
		"Scale":  1.5,
		"Name":   pdfName("Font"),
		"Kids":   pdfArray{pdfRef(3), pdfRef(4)},
		"Title":  "Home",
		"Inner":  pdfDict{"A": 2},
		"Filter": pdfFilterFlate,
	})
	assert.Equal(t, "<</Filter/FlateDecode/Inner<</A 2>>/Kids[3 0 R 4 0 R]/Name/Font/Root 1 0 R/Scale 1.5/Size 14/Title(Home)>>", b.String())

	for _, v := range []any{14, pdfRef(1), 1.5, float32(2), true} {
		assert.True(t, pdfValContinuesName(v), "%T", v)
	}
	for _, v := range []any{"s", pdfName("n"), pdfFilterFlate, pdfArray{}, pdfDict{}, pdfStream{}} {
		assert.False(t, pdfValContinuesName(v), "%T", v)
	}
}

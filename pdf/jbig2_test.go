// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"encoding/binary"
	"fmt"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mqEncoder is the MQ arithmetic encoder of T.88 Annex E, for tests.
type mqEncoder struct {
	a, c uint32
	ct   int
	out  []byte // out[0] is the byte before the first one
}

func newMQEncoder() *mqEncoder {
	return &mqEncoder{a: 0x8000, ct: 12, out: []byte{0}}
}

func (e *mqEncoder) b() *byte { return &e.out[len(e.out)-1] }

func (e *mqEncoder) byteOut() {
	if *e.b() == 0xff {
		e.out = append(e.out, byte(e.c>>20))
		e.c &= 0xfffff
		e.ct = 7
		return
	}
	if e.c < 0x8000000 {
		e.out = append(e.out, byte(e.c>>19))
		e.c &= 0x7ffff
		e.ct = 8
		return
	}
	*e.b()++
	if *e.b() == 0xff {
		e.c &= 0x7ffffff
		e.out = append(e.out, byte(e.c>>20))
		e.c &= 0xfffff
		e.ct = 7
		return
	}
	e.out = append(e.out, byte(e.c>>19))
	e.c &= 0x7ffff
	e.ct = 8
}

func (e *mqEncoder) renorm() {
	for {
		e.a <<= 1
		e.c <<= 1
		e.ct--
		if e.ct == 0 {
			e.byteOut()
		}
		if e.a&0x8000 != 0 {
			break
		}
	}
}

func (e *mqEncoder) encode(contexts []byte, cx, bit int) {
	idx := int(contexts[cx] >> 1)
	mps := int(contexts[cx] & 1)
	q := mqQe[idx]
	e.a -= q.qe
	if bit == mps {
		if e.a&0x8000 != 0 {
			e.c += q.qe
			return
		}
		if e.a < q.qe {
			e.a = q.qe
		} else {
			e.c += q.qe
		}
		idx = int(q.nmps)
	} else {
		if e.a < q.qe {
			e.c += q.qe
		} else {
			e.a = q.qe
		}
		if q.sw {
			mps = 1 - mps
		}
		idx = int(q.nlps)
	}
	contexts[cx] = byte(idx<<1 | mps)
	e.renorm()
}

// flush ends the coding, with the 0xFF 0xAC marker.
func (e *mqEncoder) flush() []byte {
	tmp := e.c + e.a
	e.c |= 0xffff
	if e.c >= tmp {
		e.c -= 0x8000
	}
	e.c <<= uint(e.ct)
	e.byteOut()
	e.c <<= uint(e.ct)
	e.byteOut()
	if *e.b() != 0xff {
		e.out = append(e.out, 0xff)
	}
	e.out = append(e.out, 0xac)
	return e.out[1:]
}

// jbig2Encode arithmetic codes a generic region bitmap, as
// [jbig2Generic] decodes it.
func jbig2Encode(bm []byte, w, h, tmpl int, tpgdon bool, at []jbig2Pt) []byte {
	t := append(append([]jbig2Pt(nil), jbig2Templates[tmpl]...), at...)
	sort.SliceStable(t, func(i, j int) bool {
		if t[i].y != t[j].y {
			return t[i].y < t[j].y
		}
		return t[i].x < t[j].x
	})
	contexts := make([]byte, 1<<len(t))
	enc := newMQEncoder()
	ltp := 0
	for y := range h {
		if tpgdon {
			same := y > 0 && string(bm[y*w:(y+1)*w]) == string(bm[(y-1)*w:y*w])
			if !same && y == 0 {
				same = true
				for _, v := range bm[:w] {
					if v != 0 {
						same = false
					}
				}
			}
			s := 0
			if same {
				s = 1
			}
			enc.encode(contexts, jbig2TPGDContexts[tmpl], s^ltp)
			ltp = s
			if same {
				continue
			}
		}
		for x := range w {
			cx := 0
			for _, p := range t {
				px, py := x+p.x, y+p.y
				b := byte(0)
				if px >= 0 && px < w && py >= 0 {
					b = bm[py*w+px]
				}
				cx = cx<<1 | int(b)
			}
			enc.encode(contexts, cx, int(bm[y*w+x]))
		}
	}
	return enc.flush()
}

// jbig2Segment returns a segment with the given number, type and data.
func jbig2Segment(num uint32, typ byte, data []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, num)
	b = append(b, typ, 0, 1) // no referred-to segments, page 1
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

// testBitmap returns a bitmap with a filled rectangle, a diagonal line
// and repeated rows, for typical prediction.
func testBitmap(w, h int) []byte {
	bm := make([]byte, w*h)
	for y := range h {
		for x := range w {
			if x >= 10 && x < 30 && y >= 5 && y < 15 || x == y+20 || x%7 == 0 && y >= 25 {
				bm[y*w+x] = 1
			}
		}
	}
	return bm
}

// TestJBIG2Generic tests the arithmetic decoding of generic regions,
// with each template, adaptive pixels, and typical prediction.
func TestJBIG2Generic(t *testing.T) {
	w, h := 64, 40
	bm := testBitmap(w, h)
	for tmpl := range 4 {
		for _, tpgdon := range []bool{false, true} {
			at := []jbig2Pt{{3, -1}, {-3, -1}, {2, -2}, {-2, -2}}
			if tmpl != 0 {
				at = []jbig2Pt{{2, -1}}
				if tmpl == 1 {
					at = []jbig2Pt{{3, -1}}
				}
			}
			data := jbig2Encode(bm, w, h, tmpl, tpgdon, at)
			got := jbig2Generic(data, w, h, tmpl, tpgdon, at)
			assert.Equal(t, bm, got, fmt.Sprintf("template %d, typical prediction %v", tmpl, tpgdon))
		}
	}
}

// TestJBIG2Image tests a JBIG2 image in a PDF: a page information
// segment and a generic region at an offset on it.
func TestJBIG2Image(t *testing.T) {
	w, h := 64, 40
	bm := testBitmap(w, h)
	page := binary.BigEndian.AppendUint32(nil, 100)
	page = binary.BigEndian.AppendUint32(page, 100)
	page = append(page, make([]byte, 8)...) // resolution
	page = append(page, 0, 0, 0)            // flags, striping
	region := binary.BigEndian.AppendUint32(nil, uint32(w))
	region = binary.BigEndian.AppendUint32(region, uint32(h))
	region = binary.BigEndian.AppendUint32(region, 20) // x
	region = binary.BigEndian.AppendUint32(region, 30) // y
	region = append(region, 0, 0)                      // or, template 0
	region = append(region, 3, 0xff, 0xfd, 0xff, 2, 0xfe, 0xfe, 0xfe)
	region = append(region, jbig2Encode(bm, w, h, 0, false, []jbig2Pt{{3, -1}, {-3, -1}, {2, -2}, {-2, -2}})...)
	stream := append(jbig2Segment(0, 48, page), jbig2Segment(1, 38, region)...)
	stream = append(stream, jbig2Segment(2, 49, nil)...)

	img := renderPDF(t, makePDF(100, 100, `q 100 0 0 100 0 0 cm /Im1 Do Q`, "<< /XObject << /Im1 4 0 R >> >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 100 /Height 100 /BitsPerComponent 1 /ColorSpace /DeviceGray /Filter /JBIG2Decode /Length %d >>\nstream\n%s\nendstream", len(stream), stream)))
	require.NotNil(t, img)
	// the filled rectangle of the bitmap is at 30..50, 35..45 on the page
	assertColor(t, img, 40, 40, black, "the rectangle")
	assertColor(t, img, 5, 5, white, "outside the region")
	assertColor(t, img, 25, 40, white, "left of the rectangle")
}

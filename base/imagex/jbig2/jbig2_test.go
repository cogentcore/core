// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package jbig2

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"sort"
	"testing"

	"cogentcore.org/core/base/imagex/internal/mq"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// encodeGeneric arithmetic codes a generic region bitmap, as
// [decodeGeneric] decodes it.
func encodeGeneric(bm []byte, w, h, tmpl int, tpgdon bool, at []pt) []byte {
	t := append(append([]pt(nil), templates[tmpl]...), at...)
	sort.SliceStable(t, func(i, j int) bool {
		if t[i].y != t[j].y {
			return t[i].y < t[j].y
		}
		return t[i].x < t[j].x
	})
	contexts := make([]byte, 1<<len(t))
	enc := mq.NewEncoder()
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
			enc.Encode(contexts, tpgdContexts[tmpl], s^ltp)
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
			enc.Encode(contexts, cx, int(bm[y*w+x]))
		}
	}
	return enc.Flush()
}

// makeSegment returns a segment with the given number, type and data.
func makeSegment(num uint32, typ byte, data []byte) []byte {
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

// TestGeneric tests the arithmetic decoding of generic regions,
// with each template, adaptive pixels, and typical prediction.
func TestGeneric(t *testing.T) {
	w, h := 64, 40
	bm := testBitmap(w, h)
	for tmpl := range 4 {
		for _, tpgdon := range []bool{false, true} {
			at := []pt{{3, -1}, {-3, -1}, {2, -2}, {-2, -2}}
			if tmpl != 0 {
				at = []pt{{2, -1}}
				if tmpl == 1 {
					at = []pt{{3, -1}}
				}
			}
			data := encodeGeneric(bm, w, h, tmpl, tpgdon, at)
			got := decodeGeneric(data, w, h, tmpl, tpgdon, at)
			assert.Equal(t, bm, got, fmt.Sprintf("template %d, typical prediction %v", tmpl, tpgdon))
		}
	}
}

// testPage returns the segments of a 100x100 page with the test bitmap
// as a generic region at 20, 30, and an end of page segment.
func testPage() []byte {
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
	region = append(region, encodeGeneric(bm, w, h, 0, false, []pt{{3, -1}, {-3, -1}, {2, -2}, {-2, -2}})...)
	stream := append(makeSegment(0, 48, page), makeSegment(1, 38, region)...)
	return append(stream, makeSegment(2, 49, nil)...)
}

// checkPage checks the decoded test page.
func checkPage(t *testing.T, im image.Image) {
	g, ok := im.(*image.Gray)
	require.True(t, ok)
	require.Equal(t, image.Rect(0, 0, 100, 100), g.Bounds())
	bm := testBitmap(64, 40)
	for y := range 100 {
		for x := range 100 {
			want := byte(255)
			if x >= 20 && x < 84 && y >= 30 && y < 70 && bm[(y-30)*64+x-20] == 1 {
				want = 0
			}
			if g.GrayAt(x, y).Y != want {
				t.Fatalf("pixel %d,%d: got %d, want %d", x, y, g.GrayAt(x, y).Y, want)
			}
		}
	}
}

// TestDecodeEmbedded tests JBIG2 data as embedded in PDF files, with
// global segments.
func TestDecodeEmbedded(t *testing.T) {
	data := testPage()
	im, err := DecodeEmbedded(data, nil)
	require.NoError(t, err)
	checkPage(t, im)
	// the page information as a global segment
	n := 11 + 19
	im, err = DecodeEmbedded(data[n:], data[:n])
	require.NoError(t, err)
	checkPage(t, im)
}

// TestDecodeFile tests JBIG2 files, in the sequential and random-access
// organizations, through [image.Decode].
func TestDecodeFile(t *testing.T) {
	data := testPage()
	data = append(data, makeSegment(3, 51, nil)...) // end of file
	seq := append([]byte(fileID+"\x01\x00\x00\x00\x01"), data...)
	im, format, err := image.Decode(bytes.NewReader(seq))
	require.NoError(t, err)
	assert.Equal(t, "jbig2", format)
	checkPage(t, im)

	// random access: the segment headers, then their data
	var hdrs, bodies []byte
	for pos := 0; pos < len(data); {
		s, p, ok := parseHeader(data, pos)
		require.True(t, ok)
		hdrs = append(hdrs, data[pos:p]...)
		bodies = append(bodies, data[p:p+int(s.length)]...)
		pos = p + int(s.length)
	}
	rnd := append([]byte(fileID+"\x02"), hdrs...)
	rnd = append(rnd, bodies...)
	im, err = Decode(bytes.NewReader(rnd))
	require.NoError(t, err)
	checkPage(t, im)

	cfg, err := DecodeConfig(bytes.NewReader(seq))
	require.NoError(t, err)
	assert.Equal(t, 100, cfg.Width)
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"encoding/binary"
	"io"
	"sort"

	"golang.org/x/image/ccitt"
)

// This file decodes JBIG2 images (ITU T.88), as embedded in PDF files:
// the page information, generic regions (with arithmetic or MMR coding),
// and end of stripe segments. Symbol dictionaries, text regions,
// halftone and refinement regions are not supported: their segments
// are skipped.

// jbig2Page is the bitmap of a JBIG2 page, 1 for black.
type jbig2Page struct {
	w, h  int
	bits  []byte // a byte per pixel
	defPx byte   // the default pixel value
	op    int    // the default combination operator
}

// decodeJBIG2 decodes the JBIG2 data of an image (with the given global
// segments, if any) to 1 bit samples of the given size, with 1 for
// white, as for the DeviceGray color space.
func decodeJBIG2(data, globals []byte, w, h int) []byte {
	var pg *jbig2Page
	for _, d := range [][]byte{globals, data} {
		pg = decodeJBIG2Segments(d, pg)
	}
	if pg == nil {
		return nil
	}
	stride := (w + 7) / 8
	out := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			black := byte(0)
			if x < pg.w && y < pg.h {
				black = pg.bits[y*pg.w+x]
			} else {
				black = pg.defPx
			}
			if black == 0 {
				out[y*stride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return out
}

// decodeJBIG2Segments decodes the segments of the given data (in the
// sequential organization of embedded streams) onto the given page,
// which is made by a page information segment.
func decodeJBIG2Segments(data []byte, pg *jbig2Page) *jbig2Page {
	pos := 0
	for pos+11 <= len(data) {
		num := binary.BigEndian.Uint32(data[pos:])
		flags := data[pos+4]
		typ := flags & 63
		pos += 5
		// the referred-to segments
		nref := int(data[pos] >> 5)
		if nref == 7 {
			if pos+4 > len(data) {
				return pg
			}
			nref = int(binary.BigEndian.Uint32(data[pos:]) & 0x1fffffff)
			pos += 4 + (nref+8)/8
		} else {
			pos++
		}
		refSize := 1
		if num > 65536 {
			refSize = 4
		} else if num > 256 {
			refSize = 2
		}
		pos += nref * refSize
		if flags&64 != 0 { // the page association size
			pos += 4
		} else {
			pos++
		}
		if pos+4 > len(data) {
			return pg
		}
		length := binary.BigEndian.Uint32(data[pos:])
		pos += 4
		end := len(data)
		if length != 0xffffffff && pos+int(length) <= len(data) {
			end = pos + int(length)
		}
		seg := data[pos:end]
		switch typ {
		case 48: // page information
			pg = jbig2PageInfo(seg)
		case 38, 39: // immediate (lossless) generic region
			if pg != nil {
				pg.genericRegion(seg, length == 0xffffffff)
			}
		case 50: // end of stripe
			if pg != nil && len(seg) >= 4 {
				pg.grow(int(binary.BigEndian.Uint32(seg)) + 1)
			}
		case 51: // end of file
			return pg
		}
		pos = end
	}
	return pg
}

// jbig2PageInfo returns a new page for a page information segment.
func jbig2PageInfo(seg []byte) *jbig2Page {
	if len(seg) < 19 {
		return nil
	}
	w := int(binary.BigEndian.Uint32(seg))
	h := binary.BigEndian.Uint32(seg[4:])
	if w <= 0 || w > 1<<16 {
		return nil
	}
	pg := &jbig2Page{w: w}
	flags := seg[16]
	pg.defPx = (flags >> 2) & 1
	pg.op = int(flags>>3) & 3
	if h != 0xffffffff && h < 1<<16 {
		pg.grow(int(h))
	}
	return pg
}

// grow makes the page at least the given height, for striped pages.
func (pg *jbig2Page) grow(h int) {
	if h <= pg.h || h > 1<<16 {
		return
	}
	nb := make([]byte, pg.w*h)
	copy(nb, pg.bits)
	for i := len(pg.bits); i < len(nb); i++ {
		nb[i] = pg.defPx
	}
	pg.bits, pg.h = nb, h
}

// genericRegion decodes a generic region segment and combines it with
// the page.
func (pg *jbig2Page) genericRegion(seg []byte, unknownLength bool) {
	if len(seg) < 18 {
		return
	}
	rw := int(binary.BigEndian.Uint32(seg))
	rh := int(binary.BigEndian.Uint32(seg[4:]))
	rx := int(binary.BigEndian.Uint32(seg[8:]))
	ry := int(binary.BigEndian.Uint32(seg[12:]))
	op := int(seg[16] & 7)
	gflags := seg[17]
	mmr := gflags&1 != 0
	tmpl := int(gflags>>1) & 3
	tpgdon := gflags&8 != 0
	pos := 18
	var at []jbig2Pt
	if !mmr {
		nat := 1
		if tmpl == 0 {
			nat = 4
		}
		if pos+2*nat > len(seg) {
			return
		}
		for i := range nat {
			at = append(at, jbig2Pt{int(int8(seg[pos+2*i])), int(int8(seg[pos+2*i+1]))})
		}
		pos += 2 * nat
	}
	body := seg[pos:]
	// an unknown length ends with a marker (0xFF 0xAC, or 0 0 for MMR)
	// and the number of rows
	if unknownLength && len(body) >= 6 {
		n := len(body)
		if (!mmr && body[n-6] == 0xff && body[n-5] == 0xac) || (mmr && body[n-6] == 0 && body[n-5] == 0) {
			rows := int(binary.BigEndian.Uint32(body[n-4:]))
			if rows < rh {
				rh = rows
			}
			body = body[:n-6]
		}
	}
	if rw <= 0 || rh <= 0 || rw > 1<<16 || rh > 1<<16 {
		return
	}
	var bm []byte
	if mmr {
		bm = jbig2MMR(body, rw, rh)
	} else {
		bm = jbig2Generic(body, rw, rh, tmpl, tpgdon, at)
	}
	if bm == nil {
		return
	}
	if pg.h < ry+rh {
		pg.grow(ry + rh) // for striped pages of unknown height
	}
	pg.combine(bm, rw, rh, rx, ry, op)
}

// combine combines a region bitmap with the page at the given position,
// with the given combination operator.
func (pg *jbig2Page) combine(bm []byte, w, h, x0, y0, op int) {
	for y := range h {
		py := y0 + y
		if py < 0 || py >= pg.h {
			continue
		}
		for x := range w {
			px := x0 + x
			if px < 0 || px >= pg.w {
				continue
			}
			d := &pg.bits[py*pg.w+px]
			s := bm[y*w+x]
			switch op {
			case 0: // or
				*d |= s
			case 1: // and
				*d &= s
			case 2: // xor
				*d ^= s
			case 3: // xnor
				*d = 1 ^ (*d ^ s)
			default: // replace
				*d = s
			}
		}
	}
}

// jbig2MMR decodes an MMR (CCITT Group 4) coded generic region.
func jbig2MMR(data []byte, w, h int) []byte {
	rd := ccitt.NewReader(bytes.NewReader(data), ccitt.MSB, ccitt.Group4, w, h, &ccitt.Options{Invert: true})
	packed, _ := io.ReadAll(rd)
	stride := (w + 7) / 8
	bm := make([]byte, w*h)
	for y := range h {
		for x := range w {
			i := y*stride + x/8
			if i < len(packed) && packed[i]&(0x80>>(x%8)) != 0 {
				bm[y*w+x] = 1
			}
		}
	}
	return bm
}

// jbig2Pt is a pixel offset of a context template.
type jbig2Pt struct{ x, y int }

// jbig2Templates are the fixed pixels of the generic region templates,
// without the adaptive pixels.
var jbig2Templates = [4][]jbig2Pt{
	{{-1, -2}, {0, -2}, {1, -2}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {2, -1}, {-4, 0}, {-3, 0}, {-2, 0}, {-1, 0}},
	{{-1, -2}, {0, -2}, {1, -2}, {2, -2}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {2, -1}, {-3, 0}, {-2, 0}, {-1, 0}},
	{{-1, -2}, {0, -2}, {1, -2}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {-2, 0}, {-1, 0}},
	{{-3, -1}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {-4, 0}, {-3, 0}, {-2, 0}, {-1, 0}},
}

// jbig2TPGDContexts are the contexts of the typical prediction bit,
// for each template.
var jbig2TPGDContexts = [4]int{0x9b25, 0x0795, 0x00e5, 0x0195}

// jbig2Generic decodes an arithmetic coded generic region.
func jbig2Generic(data []byte, w, h, tmpl int, tpgdon bool, at []jbig2Pt) []byte {
	// the context of a pixel is the bits of its template pixels, sorted
	// by row and then column, the first being the high bit, which gives
	// the context numbers of the standard (and of typical prediction)
	t := append(append([]jbig2Pt(nil), jbig2Templates[tmpl]...), at...)
	sort.SliceStable(t, func(i, j int) bool {
		if t[i].y != t[j].y {
			return t[i].y < t[j].y
		}
		return t[i].x < t[j].x
	})
	contexts := make([]byte, 1<<len(t))
	dec := newMQDecoder(data)
	bm := make([]byte, w*h)
	ltp := 0
	for y := range h {
		if tpgdon {
			ltp ^= dec.decode(contexts, jbig2TPGDContexts[tmpl])
			if ltp != 0 {
				if y > 0 {
					copy(bm[y*w:(y+1)*w], bm[(y-1)*w:y*w])
				}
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
			bm[y*w+x] = byte(dec.decode(contexts, cx))
		}
	}
	return bm
}

// mqQe is the probability estimation table of the MQ decoder (T.88
// Table E.1): Qe, the next index for an MPS and an LPS, and whether
// to switch the MPS.
var mqQe = [47]struct {
	qe         uint32
	nmps, nlps byte
	sw         bool
}{
	{0x5601, 1, 1, true}, {0x3401, 2, 6, false}, {0x1801, 3, 9, false}, {0x0ac1, 4, 12, false},
	{0x0521, 5, 29, false}, {0x0221, 38, 33, false}, {0x5601, 7, 6, true}, {0x5401, 8, 14, false},
	{0x4801, 9, 14, false}, {0x3801, 10, 14, false}, {0x3001, 11, 17, false}, {0x2401, 12, 18, false},
	{0x1c01, 13, 20, false}, {0x1601, 29, 21, false}, {0x5601, 15, 14, true}, {0x5401, 16, 14, false},
	{0x5101, 17, 15, false}, {0x4801, 18, 16, false}, {0x3801, 19, 17, false}, {0x3401, 20, 18, false},
	{0x3001, 21, 19, false}, {0x2801, 22, 19, false}, {0x2401, 23, 20, false}, {0x2201, 24, 21, false},
	{0x1c01, 25, 22, false}, {0x1801, 26, 23, false}, {0x1601, 27, 24, false}, {0x1401, 28, 25, false},
	{0x1201, 29, 26, false}, {0x1101, 30, 27, false}, {0x0ac1, 31, 28, false}, {0x09c1, 32, 29, false},
	{0x08a1, 33, 30, false}, {0x0521, 34, 31, false}, {0x0441, 35, 32, false}, {0x02a1, 36, 33, false},
	{0x0221, 37, 34, false}, {0x0141, 38, 35, false}, {0x0111, 39, 36, false}, {0x0085, 40, 37, false},
	{0x0049, 41, 38, false}, {0x0025, 42, 39, false}, {0x0015, 43, 40, false}, {0x0009, 44, 41, false},
	{0x0005, 45, 42, false}, {0x0001, 45, 43, false}, {0x5601, 46, 46, false},
}

// mqDecoder is the MQ arithmetic decoder of JBIG2 (T.88 Annex E).
// A context is a byte: its state index times 2, plus its MPS.
type mqDecoder struct {
	data        []byte
	bp          int
	chigh, clow uint32
	a           uint32
	ct          int
}

func newMQDecoder(data []byte) *mqDecoder {
	d := &mqDecoder{data: data}
	if len(data) > 0 {
		d.chigh = uint32(data[0])
	} else {
		d.chigh = 0xff
	}
	d.byteIn()
	d.chigh = (d.chigh<<7)&0xffff | (d.clow>>9)&0x7f
	d.clow = (d.clow << 7) & 0xffff
	d.ct -= 7
	d.a = 0x8000
	return d
}

// at returns the data byte at i, 0xFF past the end.
func (d *mqDecoder) at(i int) uint32 {
	if i < len(d.data) {
		return uint32(d.data[i])
	}
	return 0xff
}

func (d *mqDecoder) byteIn() {
	if d.at(d.bp) == 0xff {
		if d.at(d.bp+1) > 0x8f {
			d.clow += 0xff00
			d.ct = 8
		} else {
			d.bp++
			d.clow += d.at(d.bp) << 9
			d.ct = 7
		}
	} else {
		d.bp++
		d.clow += d.at(d.bp) << 8
		d.ct = 8
	}
	if d.clow > 0xffff {
		d.chigh += d.clow >> 16
		d.clow &= 0xffff
	}
}

// decode decodes a bit with the given context.
func (d *mqDecoder) decode(contexts []byte, cx int) int {
	idx := int(contexts[cx] >> 1)
	mps := int(contexts[cx] & 1)
	q := mqQe[idx]
	var bit int
	a := d.a - q.qe
	if d.chigh < q.qe {
		// the LPS exchange
		if a < q.qe {
			a = q.qe
			bit = mps
			idx = int(q.nmps)
		} else {
			a = q.qe
			bit = 1 ^ mps
			if q.sw {
				mps = bit
			}
			idx = int(q.nlps)
		}
	} else {
		d.chigh -= q.qe
		if a&0x8000 != 0 {
			d.a = a
			return mps
		}
		// the MPS exchange
		if a < q.qe {
			bit = 1 ^ mps
			if q.sw {
				mps = bit
			}
			idx = int(q.nlps)
		} else {
			bit = mps
			idx = int(q.nmps)
		}
	}
	// renormalize
	for {
		if d.ct == 0 {
			d.byteIn()
		}
		a <<= 1
		d.chigh = (d.chigh<<1)&0xffff | (d.clow>>15)&1
		d.clow = (d.clow << 1) & 0xffff
		d.ct--
		if a&0x8000 != 0 {
			break
		}
	}
	d.a = a
	contexts[cx] = byte(idx<<1 | mps)
	return bit
}

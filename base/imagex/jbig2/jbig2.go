// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package jbig2 decodes JBIG2 images (ITU T.88), the bi-level image
// compression of scanned documents: JBIG2 files, registered with the
// image package for [image.Decode] (import it for its side effect, as
// for other image formats), and the JBIG2 data embedded in PDF files,
// with [DecodeEmbedded].
//
// The page information, generic regions (with arithmetic or MMR coding),
// and end of stripe segments are supported. Symbol dictionaries, text
// regions, halftone and refinement regions are not: their segments are
// skipped.
package jbig2

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"sort"

	"cogentcore.org/core/base/imagex/internal/mq"
	"golang.org/x/image/ccitt"
)

// fileID is the ID string at the start of JBIG2 files.
const fileID = "\x97JB2\r\n\x1a\n"

func init() {
	image.RegisterFormat("jbig2", fileID, Decode, DecodeConfig)
}

// ErrFormat is returned for data that is not JBIG2 data with a page.
var ErrFormat = errors.New("jbig2: bad JBIG2 data")

// Decode decodes the first page of a JBIG2 file, as an [*image.Gray]
// with 0 for black and 255 for white.
func Decode(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(data) < 9 || string(data[:8]) != fileID {
		return nil, ErrFormat
	}
	flags := data[8]
	data = data[9:]
	if flags&2 == 0 { // the number of pages is known
		if len(data) < 4 {
			return nil, ErrFormat
		}
		data = data[4:]
	}
	var pg *page
	if flags&1 != 0 {
		pg = decodeSegments(data, pg)
	} else {
		pg = decodeRandom(data)
	}
	if pg == nil {
		return nil, ErrFormat
	}
	return pg.gray(), nil
}

// DecodeConfig returns the size of the first page of a JBIG2 file.
func DecodeConfig(r io.Reader) (image.Config, error) {
	im, err := Decode(r)
	if err != nil {
		return image.Config{}, err
	}
	b := im.Bounds()
	return image.Config{ColorModel: color.GrayModel, Width: b.Dx(), Height: b.Dy()}, nil
}

// DecodeEmbedded decodes JBIG2 data embedded in another format, as in
// PDF files: segments of one page in the sequential organization,
// without a file header, after the given global segments, if any.
// It returns the page as an [*image.Gray] with 0 for black and 255 for
// white.
func DecodeEmbedded(data, globals []byte) (*image.Gray, error) {
	var pg *page
	for _, d := range [][]byte{globals, data} {
		pg = decodeSegments(d, pg)
	}
	if pg == nil {
		return nil, ErrFormat
	}
	return pg.gray(), nil
}

// page is the bitmap of a page, 1 for black.
type page struct {
	w, h  int
	bits  []byte // a byte per pixel
	defPx byte   // the default pixel value
	op    int    // the default combination operator
}

// gray returns the page as a gray image.
func (pg *page) gray() *image.Gray {
	im := image.NewGray(image.Rect(0, 0, pg.w, pg.h))
	for i, b := range pg.bits {
		if b == 0 {
			im.Pix[i] = 255
		}
	}
	return im
}

// segment is a segment header.
type segment struct {
	typ    byte
	length uint32 // 0xffffffff if unknown
}

// parseHeader parses the segment header at the given position, returning
// the position after it.
func parseHeader(data []byte, pos int) (segment, int, bool) {
	if pos+11 > len(data) {
		return segment{}, pos, false
	}
	num := binary.BigEndian.Uint32(data[pos:])
	flags := data[pos+4]
	s := segment{typ: flags & 63}
	pos += 5
	// the referred-to segments
	nref := int(data[pos] >> 5)
	if nref == 7 {
		if pos+4 > len(data) {
			return s, pos, false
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
		return s, pos, false
	}
	s.length = binary.BigEndian.Uint32(data[pos:])
	return s, pos + 4, true
}

// decodeSegments decodes the segments of the given data, in the
// sequential organization, onto the given page, which is made by a page
// information segment.
func decodeSegments(data []byte, pg *page) *page {
	pos := 0
	for {
		s, p, ok := parseHeader(data, pos)
		if !ok {
			return pg
		}
		end := len(data)
		if s.length != 0xffffffff && p+int(s.length) <= len(data) {
			end = p + int(s.length)
		}
		var done bool
		pg, done = pg.segment(s, data[p:end])
		if done {
			return pg
		}
		pos = end
	}
}

// decodeRandom decodes the segments of a file in the random-access
// organization: all of the segment headers, then all of their data.
func decodeRandom(data []byte) *page {
	var segs []segment
	pos := 0
	for {
		s, p, ok := parseHeader(data, pos)
		if !ok || s.length == 0xffffffff {
			return nil
		}
		segs = append(segs, s)
		pos = p
		if s.typ == 51 { // end of file
			break
		}
	}
	var pg *page
	for _, s := range segs {
		end := min(pos+int(s.length), len(data))
		var done bool
		pg, done = pg.segment(s, data[pos:end])
		if done {
			break
		}
		pos = end
	}
	return pg
}

// segment decodes a segment onto the page, returning the page and
// whether the segment ends the page or the file.
func (pg *page) segment(s segment, seg []byte) (*page, bool) {
	switch s.typ {
	case 48: // page information
		if pg != nil { // the next page
			return pg, true
		}
		pg = pageInfo(seg)
	case 38, 39: // immediate (lossless) generic region
		if pg != nil {
			pg.genericRegion(seg, s.length == 0xffffffff)
		}
	case 50: // end of stripe
		if pg != nil && len(seg) >= 4 {
			pg.grow(int(binary.BigEndian.Uint32(seg)) + 1)
		}
	case 49, 51: // end of page, end of file
		return pg, true
	}
	return pg, false
}

// pageInfo returns a new page for a page information segment.
func pageInfo(seg []byte) *page {
	if len(seg) < 19 {
		return nil
	}
	w := int(binary.BigEndian.Uint32(seg))
	h := binary.BigEndian.Uint32(seg[4:])
	if w <= 0 || w > 1<<16 {
		return nil
	}
	pg := &page{w: w}
	flags := seg[16]
	pg.defPx = (flags >> 2) & 1
	pg.op = int(flags>>3) & 3
	if h != 0xffffffff && h < 1<<16 {
		pg.grow(int(h))
	}
	return pg
}

// grow makes the page at least the given height, for striped pages.
func (pg *page) grow(h int) {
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
func (pg *page) genericRegion(seg []byte, unknownLength bool) {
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
	var at []pt
	if !mmr {
		nat := 1
		if tmpl == 0 {
			nat = 4
		}
		if pos+2*nat > len(seg) {
			return
		}
		for i := range nat {
			at = append(at, pt{int(int8(seg[pos+2*i])), int(int8(seg[pos+2*i+1]))})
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
		bm = decodeMMR(body, rw, rh)
	} else {
		bm = decodeGeneric(body, rw, rh, tmpl, tpgdon, at)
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
func (pg *page) combine(bm []byte, w, h, x0, y0, op int) {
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

// decodeMMR decodes an MMR (CCITT Group 4) coded generic region.
func decodeMMR(data []byte, w, h int) []byte {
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

// pt is a pixel offset of a context template.
type pt struct{ x, y int }

// templates are the fixed pixels of the generic region templates,
// without the adaptive pixels.
var templates = [4][]pt{
	{{-1, -2}, {0, -2}, {1, -2}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {2, -1}, {-4, 0}, {-3, 0}, {-2, 0}, {-1, 0}},
	{{-1, -2}, {0, -2}, {1, -2}, {2, -2}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {2, -1}, {-3, 0}, {-2, 0}, {-1, 0}},
	{{-1, -2}, {0, -2}, {1, -2}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {-2, 0}, {-1, 0}},
	{{-3, -1}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {-4, 0}, {-3, 0}, {-2, 0}, {-1, 0}},
}

// tpgdContexts are the contexts of the typical prediction bit,
// for each template.
var tpgdContexts = [4]int{0x9b25, 0x0795, 0x00e5, 0x0195}

// decodeGeneric decodes an arithmetic coded generic region.
func decodeGeneric(data []byte, w, h, tmpl int, tpgdon bool, at []pt) []byte {
	// the context of a pixel is the bits of its template pixels, sorted
	// by row and then column, the first being the high bit, which gives
	// the context numbers of the standard (and of typical prediction)
	t := append(append([]pt(nil), templates[tmpl]...), at...)
	sort.SliceStable(t, func(i, j int) bool {
		if t[i].y != t[j].y {
			return t[i].y < t[j].y
		}
		return t[i].x < t[j].x
	})
	contexts := make([]byte, 1<<len(t))
	dec := mq.NewDecoder(data)
	bm := make([]byte, w*h)
	ltp := 0
	for y := range h {
		if tpgdon {
			ltp ^= dec.Decode(contexts, tpgdContexts[tmpl])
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
			bm[y*w+x] = byte(dec.Decode(contexts, cx))
		}
	}
	return bm
}

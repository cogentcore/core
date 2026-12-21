// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"encoding/binary"
	"errors"
	"math"
)

// This file decodes JPEG 2000 images (ITU T.800), as embedded in PDF
// files with the JPXDecode filter: JP2 files (with palettes, channel
// definitions and color specifications) and raw codestreams. All of
// the coding options of Part 1 are supported, except that progression
// order changes (POC) are ignored. See jpxcode.go for the decoding of
// the coefficients and the wavelet transforms.

// jpxImage is a decoded JPEG 2000 image.
type jpxImage struct {
	w, h int

	// channels are the samples of each channel, after any palette
	// mapping, in the order of the channel definitions, with color
	// channels first.
	channels [][]int32

	// depths are the bit depths of the channels, and signed whether
	// their samples are signed.
	depths []int
	signed []bool

	// alpha is the index of the opacity channel, or -1.
	alpha int

	// enumCS is the enumerated color space of the JP2 file, 0 if none:
	// 16 sRGB, 17 grayscale, 18 sYCC, 12 CMYK.
	enumCS int
}

// ncolor returns the number of color channels.
func (im *jpxImage) ncolor() int {
	if im.alpha >= 0 {
		return len(im.channels) - 1
	}
	return len(im.channels)
}

// sample8 returns a sample of a channel scaled to 8 bits.
func (im *jpxImage) sample8(c, i int) byte {
	v := im.channels[c][i]
	d := im.depths[c]
	if im.signed[c] {
		v += 1 << (d - 1)
	}
	if d != 8 {
		v = int32((int64(v)*255 + int64(1)<<(d-1)) / (int64(1)<<d - 1))
	}
	return byte(max(0, min(255, v)))
}

// errJPX is returned for malformed or unsupported JPEG 2000 data.
var errJPX = errors.New("pdf: bad JPEG 2000 data")

// decodeJPX decodes JPEG 2000 data: a JP2 file or a codestream.
func decodeJPX(data []byte) (*jpxImage, error) {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0x4f {
		return decodeJ2K(data, nil)
	}
	jp := &jp2Header{}
	cs := jp.parseBoxes(data)
	if cs == nil {
		return nil, errJPX
	}
	return decodeJ2K(cs, jp)
}

// jp2Header has the image header boxes of a JP2 file.
type jp2Header struct {
	enumCS int

	// palette is the palette (pclr) box: entries by column, and the
	// bit depths and signedness of the columns.
	palette       [][]int32
	paletteDepths []int
	paletteSigned []bool

	// cmap is the component mapping: for each channel, the component,
	// and the palette column or -1 to use the component directly.
	cmap []jp2Map

	// cdef are the channel definitions: for each channel, its type
	// (0 color, 1 opacity, 2 premultiplied opacity), and its
	// association (1-based color index, 0 the whole image).
	cdef []jp2Channel
}

type jp2Map struct{ comp, col int }

type jp2Channel struct{ ch, typ, assoc int }

// parseBoxes reads the boxes of a JP2 file, recursing into super
// boxes, and returns the contiguous codestream.
func (jp *jp2Header) parseBoxes(data []byte) []byte {
	var cs []byte
	for len(data) >= 8 {
		n := uint64(binary.BigEndian.Uint32(data))
		typ := string(data[4:8])
		hdr := uint64(8)
		switch n {
		case 0:
			n = uint64(len(data))
		case 1:
			if len(data) < 16 {
				return cs
			}
			n = binary.BigEndian.Uint64(data[8:])
			hdr = 16
		}
		if n < hdr || n > uint64(len(data)) {
			n = uint64(len(data)) // truncated: use what is there
		}
		body := data[hdr:n]
		data = data[n:]
		switch typ {
		case "jp2h", "res ", "uinf":
			if c := jp.parseBoxes(body); c != nil && cs == nil {
				cs = c
			}
		case "jp2c":
			if cs == nil {
				cs = body
			}
		case "colr":
			if len(body) >= 7 && body[0] == 1 && jp.enumCS == 0 {
				jp.enumCS = int(binary.BigEndian.Uint32(body[3:]))
			}
		case "pclr":
			jp.parsePalette(body)
		case "cmap":
			for i := 0; i+4 <= len(body); i += 4 {
				m := jp2Map{comp: int(binary.BigEndian.Uint16(body[i:])), col: -1}
				if body[i+2] == 1 {
					m.col = int(body[i+3])
				}
				jp.cmap = append(jp.cmap, m)
			}
		case "cdef":
			if len(body) < 2 {
				continue
			}
			n := int(binary.BigEndian.Uint16(body))
			for i := range n {
				o := 2 + 6*i
				if o+6 > len(body) {
					break
				}
				jp.cdef = append(jp.cdef, jp2Channel{
					ch:    int(binary.BigEndian.Uint16(body[o:])),
					typ:   int(binary.BigEndian.Uint16(body[o+2:])),
					assoc: int(binary.BigEndian.Uint16(body[o+4:])),
				})
			}
		}
	}
	return cs
}

// parsePalette reads a palette (pclr) box.
func (jp *jp2Header) parsePalette(b []byte) {
	if len(b) < 3 {
		return
	}
	ne, npc := int(binary.BigEndian.Uint16(b)), int(b[2])
	if len(b) < 3+npc {
		return
	}
	jp.palette = make([][]int32, npc)
	for c := range npc {
		jp.paletteDepths = append(jp.paletteDepths, int(b[3+c]&0x7f)+1)
		jp.paletteSigned = append(jp.paletteSigned, b[3+c]&0x80 != 0)
		jp.palette[c] = make([]int32, ne)
	}
	pos := 3 + npc
	for e := range ne {
		for c := range npc {
			nb := (jp.paletteDepths[c] + 7) / 8
			if pos+nb > len(b) {
				return
			}
			v := int32(0)
			for k := range nb {
				v = v<<8 | int32(b[pos+k])
			}
			pos += nb
			jp.palette[c][e] = v
		}
	}
}

// jpxComp is a component of the image (SIZ marker).
type jpxComp struct {
	depth    int
	signed   bool
	dx, dy   int // subsampling
	coding   jpxCoding
	quant    jpxQuant
	roiShift int
}

// jpxCoding are the coding parameters of a component (COD and COC
// markers).
type jpxCoding struct {
	levels     int // decomposition levels
	cbw, cbh   int // log2 of the code-block size
	style      int // code-block style flags
	reversible bool
	ppx, ppy   []int // log2 of the precinct sizes, by resolution
}

// code-block style flags
const (
	cbBypass  = 1
	cbReset   = 2
	cbTermAll = 4
	cbVCausal = 8
	cbSegSym  = 32
)

// jpxQuant are the quantization parameters of a component (QCD and
// QCC markers).
type jpxQuant struct {
	style  int // 0 none, 1 scalar derived, 2 scalar expounded
	guard  int
	eps    []int // exponents, by subband
	mantis []int // mantissas, by subband
}

// band returns the exponent and mantissa of subband b (0 for LL, then
// 3 per resolution).
func (q *jpxQuant) band(b, levels int) (eps, mu int) {
	if len(q.eps) == 0 {
		return 0, 0
	}
	if q.style == 1 { // derived from the LL values
		nb := levels // decomposition level of the band
		if b > 0 {
			nb = levels - (b-1)/3
		}
		return q.eps[0] - levels + nb, q.mantis[0]
	}
	if b >= len(q.eps) {
		b = len(q.eps) - 1
	}
	return q.eps[b], q.mantis[b]
}

// j2kStream is the state of decoding a codestream.
type j2kStream struct {
	x0, y0, x1, y1   int // the image area
	tx0, ty0, tw, th int // the tile grid
	ntx, nty         int
	comps            []jpxComp
	layers           int
	order            int
	mct              bool
	sop, eph         bool
	ppm              []byte // packed packet headers of all tiles
	parts            []int  // the tile of each tile-part, in order
	tiles            []*jpxTile
	out              [][]int32 // decoded components
	compDefined      []bool    // a COC defined the coding of the component
	quantDefined     []bool    // a QCC defined the quantization of the component
}

// decodeJ2K decodes a codestream, with the given JP2 header, if any.
func decodeJ2K(data []byte, jp *jp2Header) (*jpxImage, error) {
	s := &j2kStream{}
	if err := s.parse(data); err != nil {
		return nil, err
	}
	w, h := s.x1-s.x0, s.y1-s.y0
	for i, c := range s.comps {
		cw := ceilDiv(s.x1, c.dx) - ceilDiv(s.x0, c.dx)
		ch := ceilDiv(s.y1, c.dy) - ceilDiv(s.y0, c.dy)
		s.out[i] = make([]int32, cw*ch)
	}
	s.splitPPM()
	for _, t := range s.tiles {
		if t.comps != nil {
			s.decodeTile(t)
		}
	}
	// components at the image size
	comps := make([][]int32, len(s.comps))
	for i, c := range s.comps {
		comps[i] = s.out[i]
		if c.dx == 1 && c.dy == 1 {
			continue
		}
		cw := ceilDiv(s.x1, c.dx) - ceilDiv(s.x0, c.dx)
		cx0, cy0 := ceilDiv(s.x0, c.dx), ceilDiv(s.y0, c.dy)
		full := make([]int32, w*h)
		for y := range h {
			sy := (s.y0+y)/c.dy - cy0
			for x := range w {
				sx := (s.x0+x)/c.dx - cx0
				full[y*w+x] = s.out[i][sy*cw+sx]
			}
		}
		comps[i] = full
	}
	im := &jpxImage{w: w, h: h, alpha: -1}
	if jp != nil {
		im.enumCS = jp.enumCS
	}
	// channels, through the palette
	if jp != nil && len(jp.palette) > 0 && len(jp.cmap) > 0 {
		for _, m := range jp.cmap {
			if m.comp >= len(comps) {
				return nil, errJPX
			}
			src := comps[m.comp]
			if m.col < 0 || m.col >= len(jp.palette) {
				im.channels = append(im.channels, src)
				im.depths = append(im.depths, s.comps[m.comp].depth)
				im.signed = append(im.signed, s.comps[m.comp].signed)
				continue
			}
			pal := jp.palette[m.col]
			ch := make([]int32, len(src))
			for i, v := range src {
				ch[i] = pal[max(0, min(int(v), len(pal)-1))]
			}
			im.channels = append(im.channels, ch)
			im.depths = append(im.depths, jp.paletteDepths[m.col])
			im.signed = append(im.signed, jp.paletteSigned[m.col])
		}
	} else {
		for i, c := range s.comps {
			im.channels = append(im.channels, comps[i])
			im.depths = append(im.depths, c.depth)
			im.signed = append(im.signed, c.signed)
		}
	}
	if jp != nil && len(jp.cdef) > 0 {
		im.reorder(jp.cdef)
	}
	if im.enumCS == 18 && im.ncolor() >= 3 && !s.mct {
		im.syccToRGB()
	}
	return im, nil
}

// reorder puts the channels in the order of their channel definitions:
// color channels by association, then the opacity channel.
func (im *jpxImage) reorder(cdef []jp2Channel) {
	n := len(im.channels)
	order := make([]int, 0, n)
	for assoc := 1; assoc <= n; assoc++ {
		for _, d := range cdef {
			if d.typ == 0 && d.assoc == assoc && d.ch < n {
				order = append(order, d.ch)
			}
		}
	}
	alpha := -1
	for _, d := range cdef {
		if (d.typ == 1 || d.typ == 2) && d.ch < n && alpha < 0 {
			alpha = d.ch
		}
	}
	if len(order) == 0 {
		return
	}
	if alpha >= 0 {
		order = append(order, alpha)
	}
	chans, depths, signed := im.channels, im.depths, im.signed
	im.channels, im.depths, im.signed = nil, nil, nil
	for _, c := range order {
		im.channels = append(im.channels, chans[c])
		im.depths = append(im.depths, depths[c])
		im.signed = append(im.signed, signed[c])
	}
	if alpha >= 0 {
		im.alpha = len(order) - 1
	}
}

// syccToRGB converts sYCC color channels to RGB.
func (im *jpxImage) syccToRGB() {
	y, cb, cr := im.channels[0], im.channels[1], im.channels[2]
	off := float64(int32(1) << (im.depths[1] - 1))
	if im.signed[1] {
		off = 0
	}
	maxv := float64(int32(1)<<im.depths[0] - 1)
	for i := range y {
		Y, Cb, Cr := float64(y[i]), float64(cb[i])-off, float64(cr[i])-off
		y[i] = int32(max(0, min(maxv, math.Round(Y+1.402*Cr))))
		cb[i] = int32(max(0, min(maxv, math.Round(Y-0.344136*Cb-0.714136*Cr))))
		cr[i] = int32(max(0, min(maxv, math.Round(Y+1.772*Cb))))
	}
	im.depths[1], im.depths[2] = im.depths[0], im.depths[0]
	im.signed[1], im.signed[2] = im.signed[0], im.signed[0]
}

// ceilDiv returns a/b rounded up, for a >= 0 and b > 0.
func ceilDiv(a, b int) int { return (a + b - 1) / b }

// marker codes
const (
	mSOC = 0xff4f
	mSOT = 0xff90
	mSOD = 0xff93
	mEOC = 0xffd9
	mSIZ = 0xff51
	mCOD = 0xff52
	mCOC = 0xff53
	mRGN = 0xff5e
	mQCD = 0xff5c
	mQCC = 0xff5d
	mPPM = 0xff60
	mPPT = 0xff61
)

// parse reads the main header and the tile-parts of a codestream.
func (s *j2kStream) parse(d []byte) error {
	if len(d) < 4 || binary.BigEndian.Uint16(d) != mSOC {
		return errJPX
	}
	pos := 2
	var tile *jpxTile // the tile of the current tile-part header
	for pos+2 <= len(d) {
		m := int(binary.BigEndian.Uint16(d[pos:]))
		pos += 2
		if m == mEOC {
			break
		}
		if m < 0xff00 {
			return errJPX
		}
		if m >= 0xff30 && m <= 0xff3f { // markers without segments
			continue
		}
		if pos+2 > len(d) {
			break
		}
		n := int(binary.BigEndian.Uint16(d[pos:]))
		if n < 2 || pos+n > len(d) {
			return errJPX
		}
		seg := d[pos+2 : pos+n]
		pos += n
		switch m {
		case mSIZ:
			if err := s.siz(seg); err != nil {
				return err
			}
		case mCOD:
			if s.comps == nil || len(seg) < 10 {
				return errJPX
			}
			s.cod(seg, tile)
		case mCOC:
			if s.comps == nil {
				return errJPX
			}
			s.coc(seg, tile)
		case mQCD:
			if s.comps == nil {
				return errJPX
			}
			s.qcd(seg, tile, -1)
		case mQCC:
			if s.comps == nil {
				return errJPX
			}
			c, rest := s.compIndex(seg)
			if c >= 0 {
				s.qcd(rest, tile, c)
			}
		case mRGN:
			if s.comps == nil {
				return errJPX
			}
			c, rest := s.compIndex(seg)
			if c >= 0 && len(rest) >= 2 && rest[0] == 0 {
				comps := s.comps
				if tile != nil {
					comps = tile.comps
				}
				comps[c].roiShift = int(rest[1])
			}
		case mPPM:
			if len(seg) > 1 {
				s.ppm = append(s.ppm, seg[1:]...)
			}
		case mPPT:
			if tile != nil && len(seg) > 1 {
				tile.ppt = append(tile.ppt, seg[1:]...)
			}
		case mSOT:
			if s.comps == nil || len(seg) < 8 {
				return errJPX
			}
			ti := int(binary.BigEndian.Uint16(seg))
			psot := int(binary.BigEndian.Uint32(seg[2:]))
			if ti >= len(s.tiles) {
				return errJPX
			}
			tile = s.tiles[ti]
			s.parts = append(s.parts, ti)
			if tile.comps == nil { // the first tile-part: tile defaults
				tile.comps = append([]jpxComp(nil), s.comps...)
				tile.layers, tile.order, tile.mct = s.layers, s.order, s.mct
				tile.sop, tile.eph = s.sop, s.eph
			}
			// the end of this tile-part, from the start of SOT
			end := len(d)
			if psot != 0 && pos-n-2+psot <= len(d) {
				end = pos - n - 2 + psot
			}
			// the tile-part header, then SOD and the data
			for pos+4 <= end {
				tm := int(binary.BigEndian.Uint16(d[pos:]))
				if tm == mSOD {
					pos += 2
					break
				}
				tn := int(binary.BigEndian.Uint16(d[pos+2:]))
				if tn < 2 || pos+2+tn > end {
					return errJPX
				}
				tseg := d[pos+4 : pos+2+tn]
				pos += 2 + tn
				switch tm {
				case mCOD:
					if len(tseg) >= 10 {
						s.cod(tseg, tile)
					}
				case mCOC:
					s.coc(tseg, tile)
				case mQCD:
					s.qcd(tseg, tile, -1)
				case mQCC:
					if c, rest := s.compIndex(tseg); c >= 0 {
						s.qcd(rest, tile, c)
					}
				case mRGN:
					if c, rest := s.compIndex(tseg); c >= 0 && len(rest) >= 2 && rest[0] == 0 {
						tile.comps[c].roiShift = int(rest[1])
					}
				case mPPT:
					if len(tseg) > 1 {
						tile.ppt = append(tile.ppt, tseg[1:]...)
					}
				}
			}
			if pos <= end {
				tile.data = append(tile.data, d[pos:end]...)
			}
			pos = end
			tile.parts++
		}
	}
	if s.comps == nil {
		return errJPX
	}
	return nil
}

// compIndex returns the component index at the start of a COC, QCC or
// RGN segment, one or two bytes, and the rest of the segment.
func (s *j2kStream) compIndex(seg []byte) (int, []byte) {
	if len(s.comps) < 257 {
		if len(seg) < 1 || int(seg[0]) >= len(s.comps) {
			return -1, nil
		}
		return int(seg[0]), seg[1:]
	}
	if len(seg) < 2 {
		return -1, nil
	}
	c := int(binary.BigEndian.Uint16(seg))
	if c >= len(s.comps) {
		return -1, nil
	}
	return c, seg[2:]
}

// siz reads the image and tile size marker.
func (s *j2kStream) siz(b []byte) error {
	if len(b) < 36 {
		return errJPX
	}
	u := func(i int) int { return int(binary.BigEndian.Uint32(b[i:])) }
	s.x1, s.y1, s.x0, s.y0 = u(2), u(6), u(10), u(14)
	s.tw, s.th, s.tx0, s.ty0 = u(18), u(22), u(26), u(30)
	nc := int(binary.BigEndian.Uint16(b[34:]))
	w, h := s.x1-s.x0, s.y1-s.y0
	if w <= 0 || h <= 0 || w*h > 1<<28 || s.tw <= 0 || s.th <= 0 || nc == 0 || len(b) < 36+3*nc ||
		s.tx0 > s.x0 || s.ty0 > s.y0 || s.tx0+s.tw <= s.x0 || s.ty0+s.th <= s.y0 {
		return errJPX
	}
	s.ntx, s.nty = ceilDiv(s.x1-s.tx0, s.tw), ceilDiv(s.y1-s.ty0, s.th)
	if s.ntx*s.nty > 65535 {
		return errJPX
	}
	s.comps = make([]jpxComp, nc)
	s.out = make([][]int32, nc)
	s.compDefined = make([]bool, nc)
	s.quantDefined = make([]bool, nc)
	for i := range nc {
		c := &s.comps[i]
		ss := b[36+3*i]
		c.depth = int(ss&0x7f) + 1
		c.signed = ss&0x80 != 0
		c.dx, c.dy = int(b[37+3*i]), int(b[38+3*i])
		if c.dx == 0 || c.dy == 0 || c.depth > 31 {
			return errJPX
		}
		c.coding = jpxCoding{levels: 5, cbw: 6, cbh: 6}
	}
	for t := range s.ntx * s.nty {
		p, q := t%s.ntx, t/s.ntx
		s.tiles = append(s.tiles, &jpxTile{
			x0: max(s.tx0+p*s.tw, s.x0), y0: max(s.ty0+q*s.th, s.y0),
			x1: min(s.tx0+(p+1)*s.tw, s.x1), y1: min(s.ty0+(q+1)*s.th, s.y1),
		})
	}
	return nil
}

// codingParams reads the coding style parameters of a COD or COC
// segment (SPcod), with precinct sizes if precincts is set.
func codingParams(b []byte, precincts bool) (jpxCoding, bool) {
	if len(b) < 5 {
		return jpxCoding{}, false
	}
	c := jpxCoding{levels: int(b[0]), cbw: int(b[1]&15) + 2, cbh: int(b[2]&15) + 2,
		style: int(b[3]), reversible: b[4] == 1}
	if c.levels > 32 || c.cbw > 10 || c.cbh > 10 || c.cbw+c.cbh > 12 {
		return jpxCoding{}, false
	}
	for r := 0; r <= c.levels; r++ {
		px, py := 15, 15
		if precincts && 5+r < len(b) {
			px, py = int(b[5+r]&15), int(b[5+r]>>4)
		}
		c.ppx = append(c.ppx, px)
		c.ppy = append(c.ppy, py)
	}
	return c, true
}

// cod reads a coding style default marker, for the image or a tile.
func (s *j2kStream) cod(b []byte, t *jpxTile) {
	scod := b[0]
	layers := int(binary.BigEndian.Uint16(b[2:]))
	c, ok := codingParams(b[5:], scod&1 != 0)
	if !ok {
		return
	}
	order, mct := int(b[1]), b[4] == 1
	sop, eph := scod&2 != 0, scod&4 != 0
	comps := s.comps
	if t != nil {
		comps = t.comps
		t.order, t.layers, t.mct, t.sop, t.eph = order, layers, mct, sop, eph
	} else {
		s.order, s.layers, s.mct, s.sop, s.eph = order, layers, mct, sop, eph
	}
	for i := range comps {
		// a main header COC takes precedence over a main header COD;
		// a tile COD over both, but not over a tile COC
		if t == nil && s.compDefined[i] || t != nil && t.compDefined(i) {
			continue
		}
		comps[i].coding = c
	}
}

// coc reads a coding style component marker.
func (s *j2kStream) coc(b []byte, t *jpxTile) {
	ci, rest := s.compIndex(b)
	if ci < 0 || len(rest) < 1 {
		return
	}
	c, ok := codingParams(rest[1:], rest[0]&1 != 0)
	if !ok {
		return
	}
	if t != nil {
		t.comps[ci].coding = c
		t.setCompDefined(ci)
		return
	}
	s.comps[ci].coding = c
	s.compDefined[ci] = true
}

// qcd reads a quantization marker (QCD, or QCC for component ci).
func (s *j2kStream) qcd(b []byte, t *jpxTile, ci int) {
	if len(b) < 1 {
		return
	}
	q := jpxQuant{style: int(b[0] & 31), guard: int(b[0] >> 5)}
	b = b[1:]
	switch q.style {
	case 0:
		for _, v := range b {
			q.eps = append(q.eps, int(v>>3))
			q.mantis = append(q.mantis, 0)
		}
	case 1, 2:
		for i := 0; i+2 <= len(b); i += 2 {
			v := int(binary.BigEndian.Uint16(b[i:]))
			q.eps = append(q.eps, v>>11)
			q.mantis = append(q.mantis, v&0x7ff)
		}
	default:
		return
	}
	comps := s.comps
	if t != nil {
		comps = t.comps
	}
	if ci >= 0 {
		comps[ci].quant = q
		if t != nil {
			t.setQuantDefined(ci)
		} else {
			s.quantDefined[ci] = true
		}
		return
	}
	for i := range comps {
		if t == nil && s.quantDefined[i] || t != nil && t.quantDefined(i) {
			continue
		}
		comps[i].quant = q
	}
}

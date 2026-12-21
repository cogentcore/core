// Package jpeg2000 decodes JPEG 2000 images (ITU T.800, Part 1): JP2
// files and raw codestreams, registered with the image package for
// [image.Decode] (import it for its side effect, as for other image
// formats), and with [DecodeImage] for their channels, as for the JPX
// images of PDF files.
//
// All of the coding options of Part 1 are supported (tiles, all
// progression orders, precincts, quality layers, all code-block styles,
// SOP and EPH markers, packed packet headers, regions of interest, the
// 5/3 and 9/7 wavelets, component transforms, and subsampling), and the
// palettes, channel definitions (with opacity) and color specifications
// of JP2 files, except that progression order changes (POC markers) are
// ignored. See code.go for the decoding of the coefficients and the
// wavelet transforms.
package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
)

func init() {
	image.RegisterFormat("jpeg2000", "\x00\x00\x00\x0cjP  \r\n\x87\n", Decode, DecodeConfig)
	image.RegisterFormat("jpeg2000", "\xff\x4f\xff\x51", Decode, DecodeConfig)
}

// Color spaces of JP2 files, as their enumerated color space values.
const (
	CMYK = 12
	SRGB = 16
	Gray = 17
	SYCC = 18
)

// Image is a decoded JPEG 2000 image, by channels.
type Image struct {
	Width, Height int

	// Channels are the samples of each channel, after any palette
	// mapping, in the order of the channel definitions, with color
	// channels first.
	Channels [][]int32

	// Depths are the bit depths of the channels, and Signed whether
	// their samples are signed.
	Depths []int
	Signed []bool

	// Alpha is the index of the opacity channel, or -1.
	Alpha int

	// ColorSpace is the enumerated color space of the JP2 file, 0 if
	// none, as [SRGB], [Gray], or [CMYK]. Images in [SYCC] are
	// converted to RGB, and so have [SRGB].
	ColorSpace int
}

// NumColors returns the number of color channels.
func (im *Image) NumColors() int {
	if im.Alpha >= 0 {
		return len(im.Channels) - 1
	}
	return len(im.Channels)
}

// Sample8 returns a sample of a channel scaled to 8 bits.
func (im *Image) Sample8(c, i int) byte {
	v := im.Channels[c][i]
	d := im.Depths[c]
	if im.Signed[c] {
		v += 1 << (d - 1)
	}
	if d != 8 {
		v = int32((int64(v)*255 + int64(1)<<(d-1)) / (int64(1)<<d - 1))
	}
	return byte(max(0, min(255, v)))
}

// ErrFormat is returned for malformed or unsupported JPEG 2000 data.
var ErrFormat = errors.New("jpeg2000: bad JPEG 2000 data")

// DecodeImage decodes JPEG 2000 data, a JP2 file or a codestream,
// into its channels.
func DecodeImage(data []byte) (*Image, error) {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0x4f {
		return decodeCodestream(data, nil)
	}
	jp := &jp2Header{}
	cs := jp.parseBoxes(data)
	if cs == nil {
		return nil, ErrFormat
	}
	return decodeCodestream(cs, jp)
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

// compInfo is a component of the image (SIZ marker).
type compInfo struct {
	depth    int
	signed   bool
	dx, dy   int // subsampling
	coding   codingStyle
	quant    quantization
	roiShift int
}

// codingStyle are the coding parameters of a component (COD and COC
// markers).
type codingStyle struct {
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

// quantization are the quantization parameters of a component (QCD and
// QCC markers).
type quantization struct {
	style  int // 0 none, 1 scalar derived, 2 scalar expounded
	guard  int
	eps    []int // exponents, by subband
	mantis []int // mantissas, by subband
}

// band returns the exponent and mantissa of subband b (0 for LL, then
// 3 per resolution).
func (q *quantization) band(b, levels int) (eps, mu int) {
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

// codestream is the state of decoding a codestream.
type codestream struct {
	x0, y0, x1, y1   int // the image area
	tx0, ty0, tw, th int // the tile grid
	ntx, nty         int
	comps            []compInfo
	layers           int
	order            int
	mct              bool
	sop, eph         bool
	ppm              []byte // packed packet headers of all tiles
	parts            []int  // the tile of each tile-part, in order
	tiles            []*tileInfo
	out              [][]int32 // decoded components
	compDefined      []bool    // a COC defined the coding of the component
	quantDefined     []bool    // a QCC defined the quantization of the component
}

// decodeCodestream decodes a codestream, with the given JP2 header, if any.
func decodeCodestream(data []byte, jp *jp2Header) (*Image, error) {
	s := &codestream{}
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
	im := &Image{Width: w, Height: h, Alpha: -1}
	if jp != nil {
		im.ColorSpace = jp.enumCS
	}
	// channels, through the palette
	if jp != nil && len(jp.palette) > 0 && len(jp.cmap) > 0 {
		for _, m := range jp.cmap {
			if m.comp >= len(comps) {
				return nil, ErrFormat
			}
			src := comps[m.comp]
			if m.col < 0 || m.col >= len(jp.palette) {
				im.Channels = append(im.Channels, src)
				im.Depths = append(im.Depths, s.comps[m.comp].depth)
				im.Signed = append(im.Signed, s.comps[m.comp].signed)
				continue
			}
			pal := jp.palette[m.col]
			ch := make([]int32, len(src))
			for i, v := range src {
				ch[i] = pal[max(0, min(int(v), len(pal)-1))]
			}
			im.Channels = append(im.Channels, ch)
			im.Depths = append(im.Depths, jp.paletteDepths[m.col])
			im.Signed = append(im.Signed, jp.paletteSigned[m.col])
		}
	} else {
		for i, c := range s.comps {
			im.Channels = append(im.Channels, comps[i])
			im.Depths = append(im.Depths, c.depth)
			im.Signed = append(im.Signed, c.signed)
		}
	}
	if jp != nil && len(jp.cdef) > 0 {
		im.reorder(jp.cdef)
	}
	if im.ColorSpace == SYCC && im.NumColors() >= 3 && !s.mct {
		im.syccToRGB()
		im.ColorSpace = SRGB
	}
	return im, nil
}

// reorder puts the channels in the order of their channel definitions:
// color channels by association, then the opacity channel.
func (im *Image) reorder(cdef []jp2Channel) {
	n := len(im.Channels)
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
	chans, depths, signed := im.Channels, im.Depths, im.Signed
	im.Channels, im.Depths, im.Signed = nil, nil, nil
	for _, c := range order {
		im.Channels = append(im.Channels, chans[c])
		im.Depths = append(im.Depths, depths[c])
		im.Signed = append(im.Signed, signed[c])
	}
	if alpha >= 0 {
		im.Alpha = len(order) - 1
	}
}

// syccToRGB converts sYCC color channels to RGB.
func (im *Image) syccToRGB() {
	y, cb, cr := im.Channels[0], im.Channels[1], im.Channels[2]
	off := float64(int32(1) << (im.Depths[1] - 1))
	if im.Signed[1] {
		off = 0
	}
	maxv := float64(int32(1)<<im.Depths[0] - 1)
	for i := range y {
		Y, Cb, Cr := float64(y[i]), float64(cb[i])-off, float64(cr[i])-off
		y[i] = int32(max(0, min(maxv, math.Round(Y+1.402*Cr))))
		cb[i] = int32(max(0, min(maxv, math.Round(Y-0.344136*Cb-0.714136*Cr))))
		cr[i] = int32(max(0, min(maxv, math.Round(Y+1.772*Cb))))
	}
	im.Depths[1], im.Depths[2] = im.Depths[0], im.Depths[0]
	im.Signed[1], im.Signed[2] = im.Signed[0], im.Signed[0]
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
func (s *codestream) parse(d []byte) error {
	if len(d) < 4 || binary.BigEndian.Uint16(d) != mSOC {
		return ErrFormat
	}
	pos := 2
	var tile *tileInfo // the tile of the current tile-part header
	for pos+2 <= len(d) {
		m := int(binary.BigEndian.Uint16(d[pos:]))
		pos += 2
		if m == mEOC {
			break
		}
		if m < 0xff00 {
			return ErrFormat
		}
		if m >= 0xff30 && m <= 0xff3f { // markers without segments
			continue
		}
		if pos+2 > len(d) {
			break
		}
		n := int(binary.BigEndian.Uint16(d[pos:]))
		if n < 2 || pos+n > len(d) {
			return ErrFormat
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
				return ErrFormat
			}
			s.cod(seg, tile)
		case mCOC:
			if s.comps == nil {
				return ErrFormat
			}
			s.coc(seg, tile)
		case mQCD:
			if s.comps == nil {
				return ErrFormat
			}
			s.qcd(seg, tile, -1)
		case mQCC:
			if s.comps == nil {
				return ErrFormat
			}
			c, rest := s.compIndex(seg)
			if c >= 0 {
				s.qcd(rest, tile, c)
			}
		case mRGN:
			if s.comps == nil {
				return ErrFormat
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
				return ErrFormat
			}
			ti := int(binary.BigEndian.Uint16(seg))
			psot := int(binary.BigEndian.Uint32(seg[2:]))
			if ti >= len(s.tiles) {
				return ErrFormat
			}
			tile = s.tiles[ti]
			s.parts = append(s.parts, ti)
			if tile.comps == nil { // the first tile-part: tile defaults
				tile.comps = append([]compInfo(nil), s.comps...)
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
					return ErrFormat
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
		return ErrFormat
	}
	return nil
}

// compIndex returns the component index at the start of a COC, QCC or
// RGN segment, one or two bytes, and the rest of the segment.
func (s *codestream) compIndex(seg []byte) (int, []byte) {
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
func (s *codestream) siz(b []byte) error {
	if len(b) < 36 {
		return ErrFormat
	}
	u := func(i int) int { return int(binary.BigEndian.Uint32(b[i:])) }
	s.x1, s.y1, s.x0, s.y0 = u(2), u(6), u(10), u(14)
	s.tw, s.th, s.tx0, s.ty0 = u(18), u(22), u(26), u(30)
	nc := int(binary.BigEndian.Uint16(b[34:]))
	w, h := s.x1-s.x0, s.y1-s.y0
	if w <= 0 || h <= 0 || w*h > 1<<28 || s.tw <= 0 || s.th <= 0 || nc == 0 || len(b) < 36+3*nc ||
		s.tx0 > s.x0 || s.ty0 > s.y0 || s.tx0+s.tw <= s.x0 || s.ty0+s.th <= s.y0 {
		return ErrFormat
	}
	s.ntx, s.nty = ceilDiv(s.x1-s.tx0, s.tw), ceilDiv(s.y1-s.ty0, s.th)
	if s.ntx*s.nty > 65535 {
		return ErrFormat
	}
	s.comps = make([]compInfo, nc)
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
			return ErrFormat
		}
		c.coding = codingStyle{levels: 5, cbw: 6, cbh: 6}
	}
	for t := range s.ntx * s.nty {
		p, q := t%s.ntx, t/s.ntx
		s.tiles = append(s.tiles, &tileInfo{
			x0: max(s.tx0+p*s.tw, s.x0), y0: max(s.ty0+q*s.th, s.y0),
			x1: min(s.tx0+(p+1)*s.tw, s.x1), y1: min(s.ty0+(q+1)*s.th, s.y1),
		})
	}
	return nil
}

// codingParams reads the coding style parameters of a COD or COC
// segment (SPcod), with precinct sizes if precincts is set.
func codingParams(b []byte, precincts bool) (codingStyle, bool) {
	if len(b) < 5 {
		return codingStyle{}, false
	}
	c := codingStyle{levels: int(b[0]), cbw: int(b[1]&15) + 2, cbh: int(b[2]&15) + 2,
		style: int(b[3]), reversible: b[4] == 1}
	if c.levels > 32 || c.cbw > 10 || c.cbh > 10 || c.cbw+c.cbh > 12 {
		return codingStyle{}, false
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
func (s *codestream) cod(b []byte, t *tileInfo) {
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
func (s *codestream) coc(b []byte, t *tileInfo) {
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
func (s *codestream) qcd(b []byte, t *tileInfo, ci int) {
	if len(b) < 1 {
		return
	}
	q := quantization{style: int(b[0] & 31), guard: int(b[0] >> 5)}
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

// Decode decodes a JPEG 2000 image: a JP2 file or a codestream. Images
// with up to 8 bits per sample are [*image.Gray], [*image.NRGBA], or
// [*image.CMYK]; deeper images are [*image.Gray16] or [*image.NRGBA64].
func Decode(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	im, err := DecodeImage(data)
	if err != nil {
		return nil, err
	}
	return im.Image(), nil
}

// Image returns the image as an [image.Image]: see [Decode].
func (im *Image) Image() image.Image {
	nc := im.NumColors()
	if nc == 0 {
		return nil
	}
	rect := image.Rect(0, 0, im.Width, im.Height)
	n := im.Width * im.Height
	deep := false
	for _, d := range im.Depths {
		deep = deep || d > 8
	}
	switch {
	case nc >= 4 && im.Alpha < 0:
		out := image.NewCMYK(rect)
		for i := range n {
			for c := range 4 {
				out.Pix[4*i+c] = im.Sample8(c, i)
			}
		}
		return out
	case nc < 3 && im.Alpha < 0 && deep:
		out := image.NewGray16(rect)
		for i := range n {
			binary.BigEndian.PutUint16(out.Pix[2*i:], im.sample16(0, i))
		}
		return out
	case nc < 3 && im.Alpha < 0:
		out := image.NewGray(rect)
		for i := range n {
			out.Pix[i] = im.Sample8(0, i)
		}
		return out
	case deep:
		out := image.NewNRGBA64(rect)
		for i := range n {
			for c := range 4 {
				binary.BigEndian.PutUint16(out.Pix[8*i+2*c:], im.channel16(c, i))
			}
		}
		return out
	}
	out := image.NewNRGBA(rect)
	for i := range n {
		for c := range 4 {
			out.Pix[4*i+c] = byte(im.channel16(c, i) >> 8)
		}
	}
	return out
}

// channel16 returns the 16 bit sample of RGBA channel c: gray for
// RGB with one color channel, and opaque without an alpha channel.
func (im *Image) channel16(c, i int) uint16 {
	switch {
	case c == 3 && im.Alpha < 0:
		return 0xffff
	case c == 3:
		return im.sample16(im.Alpha, i)
	case im.NumColors() < 3:
		return im.sample16(0, i)
	}
	return im.sample16(c, i)
}

// sample16 returns a sample of a channel scaled to 16 bits.
func (im *Image) sample16(c, i int) uint16 {
	v := int64(im.Channels[c][i])
	d := im.Depths[c]
	if im.Signed[c] {
		v += 1 << (d - 1)
	}
	v = (v*65535 + int64(1)<<(d-1)) / (int64(1)<<d - 1)
	return uint16(max(0, min(65535, v)))
}

// DecodeConfig returns the size and color model of a JPEG 2000 image,
// from its headers.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return image.Config{}, err
	}
	cs := data
	jp := &jp2Header{}
	if !bytes.HasPrefix(data, []byte{0xff, 0x4f}) {
		cs = jp.parseBoxes(data)
	}
	// the SIZ marker segment follows SOC
	if len(cs) < 4+38 || binary.BigEndian.Uint16(cs[2:]) != mSIZ {
		return image.Config{}, ErrFormat
	}
	s := &codestream{}
	n := int(binary.BigEndian.Uint16(cs[4:]))
	if 4+n > len(cs) {
		return image.Config{}, ErrFormat
	}
	if err := s.siz(cs[6 : 4+n]); err != nil {
		return image.Config{}, err
	}
	cfg := image.Config{Width: s.x1 - s.x0, Height: s.y1 - s.y0, ColorModel: color.NRGBAModel}
	deep := false
	for _, c := range s.comps {
		deep = deep || c.depth > 8
	}
	nc := len(s.comps)
	if len(jp.cmap) > 0 {
		nc = len(jp.cmap)
	}
	alpha := false
	for _, d := range jp.cdef {
		alpha = alpha || d.typ == 1 || d.typ == 2
	}
	switch {
	case nc >= 4 && !alpha:
		cfg.ColorModel = color.CMYKModel
	case nc < 3 && !alpha && deep:
		cfg.ColorModel = color.Gray16Model
	case nc < 3 && !alpha:
		cfg.ColorModel = color.GrayModel
	case deep:
		cfg.ColorModel = color.NRGBA64Model
	}
	return cfg, nil
}

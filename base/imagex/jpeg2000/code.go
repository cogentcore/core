// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package jpeg2000

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// This file decodes the tiles of a JPEG 2000 codestream: the packets
// of the code-blocks (tier 2), the coefficients of the code-blocks
// (tier 1, EBCOT), dequantization, the inverse wavelet transforms, and
// the inverse component transforms.

// tileInfo is a tile of the image.
type tileInfo struct {
	x0, y0, x1, y1 int

	// the coding parameters of the tile, from the main header and
	// the tile-part headers
	comps         []compInfo
	layers, order int
	mct, sop, eph bool
	cdef, qdef    []bool // a tile COC or QCC defined a component

	ppt   []byte // packed packet headers
	data  []byte // the packet data of all tile-parts
	parts int
}

func (t *tileInfo) compDefined(i int) bool  { return i < len(t.cdef) && t.cdef[i] }
func (t *tileInfo) quantDefined(i int) bool { return i < len(t.qdef) && t.qdef[i] }

func (t *tileInfo) setCompDefined(i int) {
	if t.cdef == nil {
		t.cdef = make([]bool, len(t.comps))
	}
	t.cdef[i] = true
}

func (t *tileInfo) setQuantDefined(i int) {
	if t.qdef == nil {
		t.qdef = make([]bool, len(t.comps))
	}
	t.qdef[i] = true
}

// splitPPM gives the packed packet headers of the main header to the
// tiles, in the order of their tile-parts.
func (s *codestream) splitPPM() {
	d := s.ppm
	for _, ti := range s.parts {
		if len(d) < 4 {
			return
		}
		n := int(binary.BigEndian.Uint32(d))
		d = d[4:]
		n = min(n, len(d))
		s.tiles[ti].ppt = append(s.tiles[ti].ppt, d[:n]...)
		d = d[n:]
	}
}

// tileComp is a component of a tile.
type tileComp struct {
	c              *compInfo
	x0, y0, x1, y1 int
	res            []*resolution
}

// resolution is a resolution level of a tile-component.
type resolution struct {
	x0, y0, x1, y1 int
	ppx, ppy       int // log2 of the precinct size
	pw, ph         int // the number of precincts
	bands          []*subband
}

// subband is a subband of a resolution level.
type subband struct {
	typ            int // 0 LL, 1 HL, 2 LH, 3 HH
	x0, y0, x1, y1 int
	numbps         int     // the number of magnitude bit-planes
	step           float32 // the quantization step size
	precincts      []*precinct
	coef           []float32
}

// precinct is the part of a subband in a precinct.
type precinct struct {
	cw, ch    int // the size of the code-block grid
	blocks    []*codeBlock
	incl, zbp *tagTree
}

// codeBlock is a code-block.
type codeBlock struct {
	x0, y0, x1, y1 int
	included       bool
	lblock         int
	planes         int // the number of coded bit-planes
	segs           []codeSegment
}

// codeSegment is a codeword segment of a code-block.
type codeSegment struct {
	data      []byte
	passes    int // the passes in the data
	maxPasses int
	pending   int // the passes of the current packet
}

// build makes the resolutions, subbands, precincts and code-blocks of
// a tile-component.
func (t *tileInfo) build(ci int) *tileComp {
	c := &t.comps[ci]
	tc := &tileComp{c: c,
		x0: ceilDiv(t.x0, c.dx), y0: ceilDiv(t.y0, c.dy),
		x1: ceilDiv(t.x1, c.dx), y1: ceilDiv(t.y1, c.dy)}
	cd := &c.coding
	nl := cd.levels
	for r := 0; r <= nl; r++ {
		sc := 1 << (nl - r)
		res := &resolution{x0: ceilDiv(tc.x0, sc), y0: ceilDiv(tc.y0, sc),
			x1: ceilDiv(tc.x1, sc), y1: ceilDiv(tc.y1, sc),
			ppx: cd.ppx[r], ppy: cd.ppy[r]}
		if res.x1 > res.x0 && res.y1 > res.y0 {
			res.pw = ceilDiv(res.x1, 1<<res.ppx) - res.x0>>res.ppx
			res.ph = ceilDiv(res.y1, 1<<res.ppy) - res.y0>>res.ppy
		}
		types := []int{1, 2, 3}
		if r == 0 {
			types = []int{0}
		}
		for _, typ := range types {
			b := &subband{typ: typ}
			bi := 0 // the index of the band in the quantization
			if r == 0 {
				b.x0, b.y0, b.x1, b.y1 = res.x0, res.y0, res.x1, res.y1
			} else {
				nb := nl - r + 1
				xo, yo := typ&1, typ>>1
				h := (1 << (nb - 1))
				b.x0 = ceilDiv(tc.x0-h*xo, 1<<nb)
				b.y0 = ceilDiv(tc.y0-h*yo, 1<<nb)
				b.x1 = ceilDiv(tc.x1-h*xo, 1<<nb)
				b.y1 = ceilDiv(tc.y1-h*yo, 1<<nb)
				bi = 1 + 3*(r-1) + typ - 1
			}
			eps, mu := c.quant.band(bi, nl)
			b.numbps = c.quant.guard + eps - 1
			gain := []int{0, 1, 1, 2}[typ]
			if cd.reversible {
				b.step = 1
			} else {
				b.step = float32(math.Ldexp(1+float64(mu)/2048, c.depth+gain-eps))
			}
			t.buildPrecincts(res, b, r, cd)
			res.bands = append(res.bands, b)
		}
		tc.res = append(tc.res, res)
	}
	return tc
}

// buildPrecincts makes the precincts and code-blocks of a subband.
func (t *tileInfo) buildPrecincts(res *resolution, b *subband, r int, cd *codingStyle) {
	ppx, ppy := res.ppx, res.ppy
	if r > 0 {
		ppx, ppy = max(ppx-1, 0), max(ppy-1, 0)
	}
	cbw, cbh := min(cd.cbw, ppx), min(cd.cbh, ppy)
	px0, py0 := res.x0>>res.ppx, res.y0>>res.ppy // the first precinct
	for pj := range res.ph {
		for pi := range res.pw {
			p := &precinct{}
			b.precincts = append(b.precincts, p)
			// the precinct in subband coordinates
			x0 := max(b.x0, (px0+pi)<<ppx)
			x1 := min(b.x1, (px0+pi+1)<<ppx)
			y0 := max(b.y0, (py0+pj)<<ppy)
			y1 := min(b.y1, (py0+pj+1)<<ppy)
			if x0 >= x1 || y0 >= y1 {
				continue
			}
			cx0, cy0 := x0>>cbw, y0>>cbh
			p.cw, p.ch = ceilDiv(x1, 1<<cbw)-cx0, ceilDiv(y1, 1<<cbh)-cy0
			for j := range p.ch {
				for i := range p.cw {
					p.blocks = append(p.blocks, &codeBlock{lblock: 3,
						x0: max(x0, (cx0+i)<<cbw), x1: min(x1, (cx0+i+1)<<cbw),
						y0: max(y0, (cy0+j)<<cbh), y1: min(y1, (cy0+j+1)<<cbh)})
				}
			}
			p.incl = newTagTree(p.cw, p.ch)
			p.zbp = newTagTree(p.cw, p.ch)
		}
	}
}

// decodeTile decodes a tile into the output components.
func (s *codestream) decodeTile(t *tileInfo) {
	tcs := make([]*tileComp, len(t.comps))
	for i := range t.comps {
		tcs[i] = t.build(i)
	}
	s.readPackets(t, tcs)
	planes := make([][]float32, len(tcs))
	for i, tc := range tcs {
		planes[i] = tc.decode()
	}
	// the inverse component transform
	if t.mct && len(tcs) >= 3 && len(planes[0]) == len(planes[1]) && len(planes[0]) == len(planes[2]) {
		y0, y1, y2 := planes[0], planes[1], planes[2]
		if tcs[0].c.coding.reversible {
			for i := range y0 {
				g := y0[i] - float32(math.Floor(float64(y1[i]+y2[i])/4))
				y0[i], y1[i], y2[i] = y2[i]+g, g, y1[i]+g
			}
		} else {
			for i := range y0 {
				y, cb, cr := y0[i], y1[i], y2[i]
				y0[i] = y + 1.402*cr
				y1[i] = y - 0.34413*cb - 0.71414*cr
				y2[i] = y + 1.772*cb
			}
		}
	}
	// level shift into the components
	for i, tc := range tcs {
		c := tc.c
		cw := ceilDiv(s.x1, c.dx) - ceilDiv(s.x0, c.dx)
		ox, oy := ceilDiv(s.x0, c.dx), ceilDiv(s.y0, c.dy)
		lo, hi := float32(0), float32(int64(1)<<c.depth-1)
		shift := float32(int64(1) << (c.depth - 1))
		if c.signed {
			lo, hi, shift = -shift, shift-1, 0
		}
		w := tc.x1 - tc.x0
		out := s.out[i]
		for y := tc.y0; y < tc.y1; y++ {
			row := planes[i][(y-tc.y0)*w:]
			o := out[(y-oy)*cw+tc.x0-ox:]
			for x := range w {
				v := row[x] + shift
				if !c.coding.reversible {
					v = float32(math.Round(float64(v)))
				}
				o[x] = int32(max(lo, min(hi, v)))
			}
		}
	}
}

// pktBits reads the bits of packet headers.
type pktBits struct {
	d   []byte
	pos int
	buf uint32
	ct  int
}

func (b *pktBits) byteIn() {
	b.buf = (b.buf << 8) & 0xffff
	if b.buf == 0xff00 {
		b.ct = 7
	} else {
		b.ct = 8
	}
	if b.pos < len(b.d) {
		b.buf |= uint32(b.d[b.pos])
	}
	b.pos++
}

func (b *pktBits) bit() int {
	if b.ct == 0 {
		b.byteIn()
	}
	b.ct--
	return int(b.buf>>b.ct) & 1
}

func (b *pktBits) bitsN(n int) int {
	v := 0
	for range n {
		v = v<<1 | b.bit()
	}
	return v
}

// align ends a packet header, after a stuffed bit.
func (b *pktBits) align() {
	if b.buf&0xff == 0xff {
		b.byteIn()
	}
	b.ct = 0
	b.buf = 0
}

// readPackets reads the packets of a tile, in its progression order,
// into the code-blocks.
func (s *codestream) readPackets(t *tileInfo, tcs []*tileComp) {
	body := &pktBits{d: t.data}
	hdr := body
	if t.ppt != nil {
		hdr = &pktBits{d: t.ppt}
	}
	s.forPackets(t, tcs, func(l, r, c, p int) bool {
		if body.pos >= len(body.d) && hdr == body {
			return false
		}
		// a start of packet marker
		if t.sop && body.pos+6 <= len(body.d) && body.d[body.pos] == 0xff && body.d[body.pos+1] == 0x91 {
			body.pos += 6
			if hdr == body {
				hdr.ct, hdr.buf = 0, 0
			}
		}
		res := tcs[c].res[r]
		type read struct {
			blk *codeBlock
			seg int
			n   int
		}
		var reads []read
		if hdr.bit() == 1 {
			for _, b := range res.bands {
				if p >= len(b.precincts) {
					continue
				}
				pr := b.precincts[p]
				for bi, blk := range pr.blocks {
					// inclusion
					var inc bool
					if !blk.included {
						inc = pr.incl.decode(hdr, bi, l+1)
					} else {
						inc = hdr.bit() == 1
					}
					if !inc {
						continue
					}
					if !blk.included {
						i := 1
						for !pr.zbp.decode(hdr, bi, i) {
							i++
							if i > 64 {
								break
							}
						}
						blk.planes = b.numbps + tcs[c].c.roiShift - (i - 1)
						blk.included = true
					}
					// the number of passes
					n := 1
					if hdr.bit() == 1 {
						n = 2
						if hdr.bit() == 1 {
							n = 3 + hdr.bitsN(2)
							if n == 6 {
								n = 6 + hdr.bitsN(5)
								if n == 37 {
									n = 37 + hdr.bitsN(7)
								}
							}
						}
					}
					for hdr.bit() == 1 {
						blk.lblock++
					}
					// the lengths of the codeword segments
					style := tcs[c].c.coding.style
					for n > 0 {
						if len(blk.segs) == 0 || blk.segs[len(blk.segs)-1].passes+blk.segs[len(blk.segs)-1].pending >= blk.segs[len(blk.segs)-1].maxPasses {
							blk.segs = append(blk.segs, codeSegment{maxPasses: segMaxPasses(style, len(blk.segs))})
						}
						si := len(blk.segs) - 1
						sg := &blk.segs[si]
						take := min(n, sg.maxPasses-sg.passes-sg.pending)
						nb := blk.lblock + bits.Len(uint(take)) - 1
						reads = append(reads, read{blk, si, hdr.bitsN(nb)})
						sg.pending += take
						n -= take
					}
				}
			}
		}
		hdr.align()
		if t.eph && hdr.pos+2 <= len(hdr.d) && hdr.d[hdr.pos] == 0xff && hdr.d[hdr.pos+1] == 0x92 {
			hdr.pos += 2
		}
		if hdr == body {
			body.pos = hdr.pos
		}
		// the packet body
		for _, rd := range reads {
			sg := &rd.blk.segs[rd.seg]
			end := min(body.pos+rd.n, len(body.d))
			if body.pos < end {
				sg.data = append(sg.data, body.d[body.pos:end]...)
			}
			body.pos += rd.n
			sg.passes += sg.pending
			sg.pending = 0
		}
		return true
	})
}

// segMaxPasses returns the maximum number of passes of the given
// codeword segment of a code-block.
func segMaxPasses(style, seg int) int {
	switch {
	case style&cbTermAll != 0:
		return 1
	case style&cbBypass != 0:
		if seg == 0 {
			return 10
		}
		if seg%2 == 1 {
			return 2 // raw significance and refinement passes
		}
		return 1 // cleanup pass
	}
	return 1 << 30
}

// forPackets calls f for each packet of a tile, in its progression
// order, until it returns false.
func (s *codestream) forPackets(t *tileInfo, tcs []*tileComp, f func(l, r, c, p int) bool) {
	maxRes := 0
	for _, tc := range tcs {
		maxRes = max(maxRes, len(tc.res))
	}
	precincts := func(c, r int) int {
		if r >= len(tcs[c].res) {
			return 0
		}
		res := tcs[c].res[r]
		return res.pw * res.ph
	}
	switch t.order {
	case 0, 1: // LRCP, RLCP
		for a := 0; a < max(t.layers, maxRes); a++ {
			for b := 0; b < max(t.layers, maxRes); b++ {
				l, r := a, b
				if t.order == 1 {
					l, r = b, a
				}
				if l >= t.layers || r >= maxRes {
					continue
				}
				for c := range tcs {
					for p := range precincts(c, r) {
						if !f(l, r, c, p) {
							return
						}
					}
				}
			}
		}
		return
	}
	// position based orders: RPCL, PCRL, CPRL
	dx, dy := 1<<62, 1<<62
	for _, tc := range tcs {
		nl := len(tc.res) - 1
		for r, res := range tc.res {
			dx = min(dx, tc.c.dx<<min(res.ppx+nl-r, 40))
			dy = min(dy, tc.c.dy<<min(res.ppy+nl-r, 40))
		}
	}
	// the precincts at a position of the tile, for a component and
	// resolution, or -1
	at := func(x, y, c, r int) int {
		tc := tcs[c]
		if r >= len(tc.res) {
			return -1
		}
		res := tc.res[r]
		if res.pw == 0 || res.ph == 0 {
			return -1
		}
		lev := len(tc.res) - 1 - r
		rpx, rpy := min(res.ppx+lev, 40), min(res.ppy+lev, 40)
		if !(y%(tc.c.dy<<rpy) == 0 || (y == t.y0 && (res.y0<<lev)%(1<<rpy) != 0)) {
			return -1
		}
		if !(x%(tc.c.dx<<rpx) == 0 || (x == t.x0 && (res.x0<<lev)%(1<<rpx) != 0)) {
			return -1
		}
		pi := ceilDiv(x, tc.c.dx<<lev)>>res.ppx - res.x0>>res.ppx
		pj := ceilDiv(y, tc.c.dy<<lev)>>res.ppy - res.y0>>res.ppy
		if pi < 0 || pj < 0 || pi >= res.pw || pj >= res.ph {
			return -1
		}
		return pi + pj*res.pw
	}
	positions := func(fn func(x, y int) bool) bool {
		for y := t.y0; y < t.y1; y += dy - y%dy {
			for x := t.x0; x < t.x1; x += dx - x%dx {
				if !fn(x, y) {
					return false
				}
			}
		}
		return true
	}
	layers := func(c, r, p int) bool {
		for l := range t.layers {
			if !f(l, r, c, p) {
				return false
			}
		}
		return true
	}
	switch t.order {
	case 2: // RPCL
		for r := range maxRes {
			if !positions(func(x, y int) bool {
				for c := range tcs {
					if p := at(x, y, c, r); p >= 0 && !layers(c, r, p) {
						return false
					}
				}
				return true
			}) {
				return
			}
		}
	case 3: // PCRL
		positions(func(x, y int) bool {
			for c := range tcs {
				for r := range len(tcs[c].res) {
					if p := at(x, y, c, r); p >= 0 && !layers(c, r, p) {
						return false
					}
				}
			}
			return true
		})
	case 4: // CPRL
		for c := range tcs {
			if !positions(func(x, y int) bool {
				for r := range len(tcs[c].res) {
					if p := at(x, y, c, r); p >= 0 && !layers(c, r, p) {
						return false
					}
				}
				return true
			}) {
				return
			}
		}
	}
}

// tagTree is a tag tree of the packet headers.
type tagTree struct {
	w, h   []int // the size of each level, leaves first
	value  [][]int
	low    [][]int
	levels int
}

func newTagTree(w, h int) *tagTree {
	t := &tagTree{}
	for {
		t.w = append(t.w, w)
		t.h = append(t.h, h)
		v := make([]int, w*h)
		for i := range v {
			v[i] = math.MaxInt32
		}
		t.value = append(t.value, v)
		t.low = append(t.low, make([]int, w*h))
		if w <= 1 && h <= 1 {
			break
		}
		w, h = (w+1)/2, (h+1)/2
	}
	t.levels = len(t.w)
	return t
}

// decode decodes the value of the given leaf up to the threshold,
// returning whether it is less than the threshold.
func (t *tagTree) decode(b *pktBits, leaf, threshold int) bool {
	if len(t.w) == 0 || t.w[0] == 0 {
		return false
	}
	x, y := leaf%t.w[0], leaf/t.w[0]
	low := 0
	for lv := t.levels - 1; lv >= 0; lv-- {
		i := (y>>lv)*t.w[lv] + x>>lv
		if low > t.low[lv][i] {
			t.low[lv][i] = low
		} else {
			low = t.low[lv][i]
		}
		for low < threshold && low < t.value[lv][i] {
			if b.bit() == 1 {
				t.value[lv][i] = low
			} else {
				low++
			}
		}
		t.low[lv][i] = low
	}
	return t.value[0][leaf] < threshold
}

// decode decodes the code-blocks of a tile-component and returns its
// samples after the inverse wavelet transform.
func (tc *tileComp) decode() []float32 {
	cd := &tc.c.coding
	t1 := &t1Decoder{}
	for _, res := range tc.res {
		for _, b := range res.bands {
			bw, bh := b.x1-b.x0, b.y1-b.y0
			if bw <= 0 || bh <= 0 {
				continue
			}
			b.coef = make([]float32, bw*bh)
			for _, p := range b.precincts {
				for _, blk := range p.blocks {
					if !blk.included || blk.planes <= 0 {
						continue
					}
					t1.decode(blk, b.typ, cd.style)
					t1.store(blk, b, tc.c.roiShift, cd.reversible)
				}
			}
		}
	}
	return tc.inverseDWT()
}

// inverseDWT reconstructs the samples of a tile-component from its
// subbands.
func (tc *tileComp) inverseDWT() []float32 {
	w, h := tc.x1-tc.x0, tc.y1-tc.y0
	out := make([]float32, max(w*h, 0))
	if w <= 0 || h <= 0 {
		return out
	}
	rev := tc.c.coding.reversible
	// the lowest resolution: the LL band
	ll := tc.res[0].bands[0]
	if ll.coef != nil {
		lw := ll.x1 - ll.x0
		for y := range ll.y1 - ll.y0 {
			copy(out[y*w:y*w+lw], ll.coef[y*lw:(y+1)*lw])
		}
	}
	var line []float32
	for r := 1; r < len(tc.res); r++ {
		res := tc.res[r]
		u0, u1, v0, v1 := res.x0, res.x1, res.y0, res.y1
		rw, rh := u1-u0, v1-v0
		if rw <= 0 || rh <= 0 {
			continue
		}
		// interleave the bands into out, from its low resolution part
		low := make([]float32, 0)
		pr := tc.res[r-1]
		lw, lh := pr.x1-pr.x0, pr.y1-pr.y0
		low = append(low, make([]float32, lw*lh)...)
		for y := range lh {
			copy(low[y*lw:(y+1)*lw], out[y*w:y*w+lw])
		}
		get := func(b *subband, x, y int) float32 {
			if b.coef == nil {
				return 0
			}
			return b.coef[(y-b.y0)*(b.x1-b.x0)+x-b.x0]
		}
		hl, lh2, hh := res.bands[0], res.bands[1], res.bands[2]
		for v := v0; v < v1; v++ {
			for u := u0; u < u1; u++ {
				var val float32
				switch {
				case u%2 == 0 && v%2 == 0:
					val = low[(v/2-ceilDiv(v0, 2))*lw+u/2-ceilDiv(u0, 2)]
				case v%2 == 0:
					val = get(hl, u/2, v/2)
				case u%2 == 0:
					val = get(lh2, u/2, v/2)
				default:
					val = get(hh, u/2, v/2)
				}
				out[(v-v0)*w+u-u0] = val
			}
		}
		// rows, then columns
		line = growFloats(line, max(rw, rh)+16)
		for y := range rh {
			row := out[y*w : y*w+rw]
			idwt1(row, line, u0, rev)
		}
		col := make([]float32, rh)
		for x := range rw {
			for y := range rh {
				col[y] = out[y*w+x]
			}
			idwt1(col, line, v0, rev)
			for y := range rh {
				out[y*w+x] = col[y]
			}
		}
	}
	return out
}

func growFloats(s []float32, n int) []float32 {
	if cap(s) < n {
		return make([]float32, n)
	}
	return s[:n]
}

// 9/7 lifting constants
const (
	dwtAlpha = -1.586134342059924
	dwtBeta  = -0.052980118572961
	dwtGamma = 0.882911075530934
	dwtDelta = 0.443506852043971
	dwtK     = 1.230174104914001
)

// idwt1 runs the inverse 1D wavelet transform of interleaved samples
// x, which start at the given absolute index, using buf.
func idwt1(x, buf []float32, i0 int, rev bool) {
	n := len(x)
	if n == 1 {
		if i0%2 == 1 {
			if rev {
				x[0] = float32(int32(x[0]) / 2)
			} else {
				x[0] /= 2
			}
		}
		return
	}
	const pad = 4
	e := buf[:n+2*pad]
	i1 := i0 + n
	for k := range e {
		i := i0 - pad + k
		for i < i0 || i >= i1 { // symmetric extension
			if i < i0 {
				i = 2*i0 - i
			}
			if i >= i1 {
				i = 2*(i1-1) - i
			}
		}
		e[k] = x[i-i0]
	}
	// apply a lifting step to the samples of the given parity from
	// absolute index a to b
	step := func(odd bool, a, b int, fn func(k int)) {
		if (a%2+2)%2 == 1 != odd {
			a++
		}
		for i := a; i < b; i += 2 {
			fn(i - (i0 - pad))
		}
	}
	if rev {
		step(false, i0-pad+1, i1+pad-1, func(k int) {
			e[k] -= float32(math.Floor(float64(e[k-1]+e[k+1]+2) / 4))
		})
		step(true, i0-pad+2, i1+pad-2, func(k int) {
			e[k] += float32(math.Floor(float64(e[k-1]+e[k+1]) / 2))
		})
	} else {
		step(false, i0-pad, i1+pad, func(k int) { e[k] *= dwtK })
		step(true, i0-pad, i1+pad, func(k int) { e[k] *= 1 / dwtK })
		step(false, i0-3, i1+3, func(k int) { e[k] -= dwtDelta * (e[k-1] + e[k+1]) })
		step(true, i0-2, i1+2, func(k int) { e[k] -= dwtGamma * (e[k-1] + e[k+1]) })
		step(false, i0-1, i1+1, func(k int) { e[k] -= dwtBeta * (e[k-1] + e[k+1]) })
		step(true, i0, i1, func(k int) { e[k] -= dwtAlpha * (e[k-1] + e[k+1]) })
	}
	copy(x, e[pad:pad+n])
}

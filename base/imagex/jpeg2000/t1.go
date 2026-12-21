// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package jpeg2000

import "cogentcore.org/core/base/imagex/internal/mq"

// This file decodes the coefficients of JPEG 2000 code-blocks (tier 1,
// T.800 Annex D): the significance propagation, magnitude refinement
// and cleanup passes of each bit-plane, with arithmetic (MQ) or raw
// coding.

// coefficient state flags
const (
	t1Sig    = 1 // significant
	t1Visit  = 2 // coded in the current bit-plane
	t1Refine = 4 // refined at least once
	t1Neg    = 8 // negative
)

// contexts
const (
	t1CtxRL      = 17
	t1CtxUniform = 18
)

// t1Decoder decodes code-blocks, reusing its buffers.
type t1Decoder struct {
	w, h  int
	flags []uint8 // with a border of one
	mag   []int32 // magnitudes, with one fractional bit
	ctx   [19]byte
	mqd   *mq.Decoder
	raw   rawDecoder
	isRaw bool
	vc    bool // vertically causal contexts
	band  int
}

// rawDecoder reads the raw coded bits of the bypass mode.
type rawDecoder struct {
	d   []byte
	pos int
	c   byte
	ct  int
}

func (r *rawDecoder) bit() int {
	if r.ct == 0 {
		next := byte(0xff)
		if r.pos < len(r.d) {
			next = r.d[r.pos]
		}
		if r.c == 0xff {
			if next > 0x8f {
				r.c, r.ct = 0xff, 8
			} else {
				r.c, r.ct = next, 7
				r.pos++
			}
		} else {
			r.c, r.ct = next, 8
			r.pos++
		}
	}
	r.ct--
	return int(r.c>>r.ct) & 1
}

func (t *t1Decoder) resetContexts() {
	for i := range t.ctx {
		t.ctx[i] = 0
	}
	t.ctx[0] = 4 << 1
	t.ctx[t1CtxRL] = 3 << 1
	t.ctx[t1CtxUniform] = 46 << 1
}

// dec decodes a bit with the given context, or a raw bit.
func (t *t1Decoder) dec(cx int) int {
	if t.isRaw {
		return t.raw.bit()
	}
	return t.mqd.Decode(t.ctx[:], cx)
}

// fi returns the index of the flags of a coefficient.
func (t *t1Decoder) fi(x, y int) int { return (y+1)*(t.w+2) + x + 1 }

// neighbors returns the numbers of significant horizontal, vertical
// and diagonal neighbors of a coefficient.
func (t *t1Decoder) neighbors(x, y int) (h, v, d int) {
	s := t.w + 2
	i := t.fi(x, y)
	f := t.flags
	h = int(f[i-1]&t1Sig) + int(f[i+1]&t1Sig)
	v = int(f[i-s] & t1Sig)
	d = int(f[i-s-1]&t1Sig) + int(f[i-s+1]&t1Sig)
	if !t.vc || y%4 != 3 {
		v += int(f[i+s] & t1Sig)
		d += int(f[i+s-1]&t1Sig) + int(f[i+s+1]&t1Sig)
	}
	return
}

// zcContext returns the zero coding context of a coefficient.
func (t *t1Decoder) zcContext(x, y int) int {
	h, v, d := t.neighbors(x, y)
	switch t.band {
	case 1: // HL: horizontally high-pass
		h, v = v, h
	case 3: // HH
		hv := h + v
		switch {
		case d >= 3:
			return 8
		case d == 2:
			if hv >= 1 {
				return 7
			}
			return 6
		case d == 1:
			if hv >= 2 {
				return 5
			}
			if hv == 1 {
				return 4
			}
			return 3
		}
		if hv >= 2 {
			return 2
		}
		return hv
	}
	switch {
	case h == 2:
		return 8
	case h == 1:
		if v >= 1 {
			return 7
		}
		if d >= 1 {
			return 6
		}
		return 5
	}
	switch {
	case v == 2:
		return 4
	case v == 1:
		return 3
	case d >= 2:
		return 2
	}
	return d
}

// signContext returns the sign coding context of a coefficient and
// the bit to xor with the decoded sign.
func (t *t1Decoder) signContext(x, y int) (int, int) {
	s := t.w + 2
	i := t.fi(x, y)
	f := t.flags
	contrib := func(fl uint8) int {
		if fl&t1Sig == 0 {
			return 0
		}
		if fl&t1Neg != 0 {
			return -1
		}
		return 1
	}
	hc := max(-1, min(1, contrib(f[i-1])+contrib(f[i+1])))
	down := 0
	if !t.vc || y%4 != 3 {
		down = contrib(f[i+s])
	}
	vc := max(-1, min(1, contrib(f[i-s])+down))
	switch hc {
	case 1:
		return 12 + vc, 0
	case 0:
		switch vc {
		case 1:
			return 10, 0
		case 0:
			return 9, 0
		}
		return 10, 1
	}
	return 12 - vc, 1
}

// decodeSig decodes the sign of a coefficient becoming significant.
func (t *t1Decoder) decodeSig(x, y int, one int32) {
	var neg int
	if t.isRaw {
		neg = t.raw.bit()
	} else {
		cx, xr := t.signContext(x, y)
		neg = t.dec(cx) ^ xr
	}
	i := t.fi(x, y)
	t.flags[i] |= t1Sig
	if neg == 1 {
		t.flags[i] |= t1Neg
	}
	t.mag[y*t.w+x] = one
}

// decode decodes the coefficients of a code-block.
func (t *t1Decoder) decode(blk *codeBlock, band, style int) {
	t.w, t.h = blk.x1-blk.x0, blk.y1-blk.y0
	t.band = band
	t.vc = style&cbVCausal != 0
	n := (t.w + 2) * (t.h + 2)
	if cap(t.flags) < n {
		t.flags = make([]uint8, n)
	}
	t.flags = t.flags[:n]
	clear(t.flags)
	if cap(t.mag) < t.w*t.h {
		t.mag = make([]int32, t.w*t.h)
	}
	t.mag = t.mag[:t.w*t.h]
	clear(t.mag)
	t.resetContexts()
	plane := blk.planes - 1
	if plane > 29 {
		plane = 29 // magnitudes fit in an int32 with the fractional bit
	}
	passType := 2 // cleanup first
	pass := 0
	for si := range blk.segs {
		sg := &blk.segs[si]
		for k := 0; k < sg.passes && plane >= 0; k++ {
			if k == 0 { // a new segment
				t.isRaw = style&cbBypass != 0 && pass >= 10 && passType != 2
				if t.isRaw {
					t.raw = rawDecoder{d: sg.data}
				} else {
					t.mqd = mq.NewDecoder(sg.data)
				}
			}
			switch passType {
			case 0:
				t.sigPass(plane)
			case 1:
				t.refPass(plane)
			case 2:
				t.cleanupPass(plane)
				if style&cbSegSym != 0 {
					for range 4 {
						t.dec(t1CtxUniform)
					}
				}
				for i := range t.flags {
					t.flags[i] &^= t1Visit
				}
				plane--
			}
			if style&cbReset != 0 {
				t.resetContexts()
			}
			passType = (passType + 1) % 3
			pass++
		}
	}
}

// sigPass runs a significance propagation pass.
func (t *t1Decoder) sigPass(plane int) {
	one := int32(3) << plane // the bit and its half
	for y0 := 0; y0 < t.h; y0 += 4 {
		for x := range t.w {
			for y := y0; y < min(y0+4, t.h); y++ {
				i := t.fi(x, y)
				if t.flags[i]&t1Sig != 0 {
					continue
				}
				h, v, d := t.neighbors(x, y)
				if h+v+d == 0 {
					continue
				}
				var bit int
				if t.isRaw {
					bit = t.raw.bit()
				} else {
					bit = t.dec(t.zcContext(x, y))
				}
				t.flags[i] |= t1Visit
				if bit == 1 {
					t.decodeSig(x, y, one)
				}
			}
		}
	}
}

// refPass runs a magnitude refinement pass.
func (t *t1Decoder) refPass(plane int) {
	half := int32(1) << plane
	for y0 := 0; y0 < t.h; y0 += 4 {
		for x := range t.w {
			for y := y0; y < min(y0+4, t.h); y++ {
				i := t.fi(x, y)
				if t.flags[i]&(t1Sig|t1Visit) != t1Sig {
					continue
				}
				cx := 16
				if t.flags[i]&t1Refine == 0 {
					cx = 14
					if h, v, d := t.neighbors(x, y); h+v+d > 0 {
						cx = 15
					}
				}
				m := &t.mag[y*t.w+x]
				if t.dec(cx) == 1 {
					*m += half
				} else {
					*m -= half
				}
				t.flags[i] |= t1Refine
			}
		}
	}
}

// cleanupPass runs a cleanup pass.
func (t *t1Decoder) cleanupPass(plane int) {
	one := int32(3) << plane
	for y0 := 0; y0 < t.h; y0 += 4 {
		for x := range t.w {
			y := y0
			if y0+4 <= t.h && t.runMode(x, y0) {
				if t.dec(t1CtxRL) == 0 {
					continue
				}
				r := t.dec(t1CtxUniform) << 1
				r |= t.dec(t1CtxUniform)
				y = y0 + r
				t.decodeSig(x, y, one)
				y++
			}
			for ; y < min(y0+4, t.h); y++ {
				i := t.fi(x, y)
				if t.flags[i]&(t1Sig|t1Visit) != 0 {
					continue
				}
				if t.dec(t.zcContext(x, y)) == 1 {
					t.decodeSig(x, y, one)
				}
			}
		}
	}
}

// runMode returns whether a column of a stripe is coded in run mode:
// its four coefficients are insignificant, not yet coded, and have no
// significant neighbors.
func (t *t1Decoder) runMode(x, y0 int) bool {
	for y := y0; y < y0+4; y++ {
		if t.flags[t.fi(x, y)]&(t1Sig|t1Visit) != 0 {
			return false
		}
		if h, v, d := t.neighbors(x, y); h+v+d != 0 {
			return false
		}
	}
	return true
}

// store dequantizes the decoded coefficients of a code-block into its
// subband.
func (t *t1Decoder) store(blk *codeBlock, b *subband, roiShift int, reversible bool) {
	bw := b.x1 - b.x0
	for y := range t.h {
		row := b.coef[(blk.y0-b.y0+y)*bw+blk.x0-b.x0:]
		for x := range t.w {
			m := t.mag[y*t.w+x]
			if m == 0 {
				continue
			}
			if roiShift > 0 && m >= int32(1)<<min(roiShift+1, 30) {
				m >>= roiShift
			}
			var v float32
			if reversible {
				v = float32(m >> 1)
			} else {
				v = float32(m) / 2 * b.step
			}
			if t.flags[t.fi(x, y)]&t1Neg != 0 {
				v = -v
			}
			row[x] = v
		}
	}
}

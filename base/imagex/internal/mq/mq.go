// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package mq has the MQ arithmetic decoder (and an encoder, for tests)
// of JBIG2 (ITU T.88 Annex E) and JPEG 2000 (ITU T.800 Annex C).
//
// A context is a byte: the index of its probability state times two,
// plus its more probable symbol.
package mq

// qe is the probability estimation table of the MQ decoder (T.88
// Table E.1): Qe, the next index for an MPS and an LPS, and whether
// to switch the MPS.
var qe = [47]struct {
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

// Decoder is an MQ arithmetic decoder.
// A context is a byte: its state index times 2, plus its MPS.
type Decoder struct {
	data        []byte
	bp          int
	chigh, clow uint32
	a           uint32
	ct          int
}

// NewDecoder returns a decoder of the given data.
func NewDecoder(data []byte) *Decoder {
	d := &Decoder{data: data}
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
func (d *Decoder) at(i int) uint32 {
	if i < len(d.data) {
		return uint32(d.data[i])
	}
	return 0xff
}

func (d *Decoder) byteIn() {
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

// Decode decodes a bit with the given context.
func (d *Decoder) Decode(contexts []byte, cx int) int {
	idx := int(contexts[cx] >> 1)
	mps := int(contexts[cx] & 1)
	q := qe[idx]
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

// Encoder is an MQ arithmetic encoder, for tests.
type Encoder struct {
	a, c uint32
	ct   int
	out  []byte // out[0] is the byte before the first one
}

// NewEncoder returns a new encoder.
func NewEncoder() *Encoder {
	return &Encoder{a: 0x8000, ct: 12, out: []byte{0}}
}

func (e *Encoder) b() *byte { return &e.out[len(e.out)-1] }

func (e *Encoder) byteOut() {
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

func (e *Encoder) renorm() {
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

// Encode encodes a bit with the given context.
func (e *Encoder) Encode(contexts []byte, cx, bit int) {
	idx := int(contexts[cx] >> 1)
	mps := int(contexts[cx] & 1)
	q := qe[idx]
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

// Flush ends the coding, with the 0xFF 0xAC marker.
func (e *Encoder) Flush() []byte {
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

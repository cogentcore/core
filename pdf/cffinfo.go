// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"encoding/binary"
	"math"
	"strconv"
)

// cffInfo is the information of a bare CFF font program that the
// typesetting cff package does not export: its font matrix, its
// built-in encoding, and, for a CID-keyed font, its CIDs.
type cffInfo struct {
	matrix [6]float64
	isCID  bool

	// encoding maps codes to glyph IDs (non-CID fonts).
	encoding map[int]int

	// cidToGID maps CIDs to glyph IDs (CID-keyed fonts).
	cidToGID map[int]int
}

// cffIndex reads an INDEX at the given offset, returning its items
// and the offset after it.
func cffIndex(b []byte, off int) ([][]byte, int, bool) {
	if off+2 > len(b) {
		return nil, off, false
	}
	count := int(binary.BigEndian.Uint16(b[off:]))
	if count == 0 {
		return nil, off + 2, true
	}
	if off+3 > len(b) {
		return nil, off, false
	}
	osz := int(b[off+2])
	if osz < 1 || osz > 4 {
		return nil, off, false
	}
	base := off + 3 + (count+1)*osz - 1
	if base > len(b) {
		return nil, off, false
	}
	readOff := func(i int) int {
		v := 0
		for k := range osz {
			v = v<<8 | int(b[off+3+i*osz+k])
		}
		return v
	}
	items := make([][]byte, count)
	for i := range count {
		s, e := base+readOff(i), base+readOff(i+1)
		if s > e || e > len(b) {
			return nil, off, false
		}
		items[i] = b[s:e]
	}
	return items, base + readOff(count), true
}

// cffDict parses a DICT into operands by operator
// (escaped operators are 1200+op).
func cffDict(b []byte) map[int][]float64 {
	d := map[int][]float64{}
	var ops []float64
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c <= 21:
			op := int(c)
			i++
			if c == 12 && i < len(b) {
				op = 1200 + int(b[i])
				i++
			}
			d[op] = ops
			ops = nil
		case c == 28 && i+2 < len(b):
			ops = append(ops, float64(int16(binary.BigEndian.Uint16(b[i+1:]))))
			i += 3
		case c == 29 && i+4 < len(b):
			ops = append(ops, float64(int32(binary.BigEndian.Uint32(b[i+1:]))))
			i += 5
		case c == 30:
			i++
			var s []byte
		real:
			for i < len(b) {
				for _, nib := range []byte{b[i] >> 4, b[i] & 15} {
					switch {
					case nib <= 9:
						s = append(s, '0'+nib)
					case nib == 0xa:
						s = append(s, '.')
					case nib == 0xb:
						s = append(s, 'E')
					case nib == 0xc:
						s = append(s, 'E', '-')
					case nib == 0xe:
						s = append(s, '-')
					case nib == 0xf:
						i++
						break real
					}
				}
				i++
			}
			v, _ := strconv.ParseFloat(string(s), 64)
			ops = append(ops, v)
		case c >= 32 && c <= 246:
			ops = append(ops, float64(int(c)-139))
			i++
		case c >= 247 && c <= 250 && i+1 < len(b):
			ops = append(ops, float64((int(c)-247)*256+int(b[i+1])+108))
			i += 2
		case c >= 251 && c <= 254 && i+1 < len(b):
			ops = append(ops, float64(-(int(c)-251)*256-int(b[i+1])-108))
			i += 2
		default:
			i++
		}
	}
	return d
}

// parseCFFInfo parses the information of a bare CFF font program.
func parseCFFInfo(b []byte) *cffInfo {
	ci := &cffInfo{matrix: [6]float64{0.001, 0, 0, 0.001, 0, 0}}
	if len(b) < 4 {
		return ci
	}
	off := int(b[2])               // header size
	_, off, ok := cffIndex(b, off) // names
	if !ok {
		return ci
	}
	tops, off, ok := cffIndex(b, off)
	if !ok || len(tops) == 0 {
		return ci
	}
	top := cffDict(tops[0])
	if m := top[1207]; len(m) == 6 {
		copy(ci.matrix[:], m)
	}
	_, ci.isCID = top[1230]
	nGlyphs := 0
	if cs, ok := top[17]; ok && len(cs) > 0 {
		if items, _, ok := cffIndex(b, int(cs[0])); ok {
			nGlyphs = len(items)
		}
	}
	// charset: glyph IDs to SIDs or CIDs
	var charset []int
	if cs, ok := top[15]; ok && len(cs) > 0 && cs[0] > 2 {
		charset = parseCFFCharset(b, int(cs[0]), nGlyphs)
	}
	if ci.isCID {
		ci.cidToGID = map[int]int{}
		for gid, cid := range charset {
			ci.cidToGID[cid] = gid
		}
		if charset == nil { // identity
			ci.cidToGID = nil
		}
		return ci
	}
	if enc, ok := top[16]; ok && len(enc) > 0 && enc[0] > 1 {
		ci.encoding = parseCFFEncoding(b, int(enc[0]), charset)
	}
	return ci
}

// parseCFFCharset parses a charset, returning the SIDs or CIDs by
// glyph ID.
func parseCFFCharset(b []byte, off, nGlyphs int) []int {
	if off >= len(b) || nGlyphs == 0 {
		return nil
	}
	out := make([]int, 1, nGlyphs) // .notdef
	format := b[off]
	off++
	u16 := func(o int) int {
		if o+2 > len(b) {
			return 0
		}
		return int(binary.BigEndian.Uint16(b[o:]))
	}
	switch format {
	case 0:
		for len(out) < nGlyphs && off+2 <= len(b) {
			out = append(out, u16(off))
			off += 2
		}
	case 1, 2:
		for len(out) < nGlyphs && off+3 <= len(b) {
			first := u16(off)
			var left int
			if format == 1 {
				left = int(b[off+2])
				off += 3
			} else {
				left = u16(off + 2)
				off += 4
			}
			for k := 0; k <= left && len(out) < nGlyphs; k++ {
				out = append(out, first+k)
			}
		}
	}
	return out
}

// parseCFFEncoding parses an encoding, returning the glyph IDs by code.
func parseCFFEncoding(b []byte, off int, charset []int) map[int]int {
	if off >= len(b) {
		return nil
	}
	enc := map[int]int{}
	format := b[off]
	off++
	switch format & 0x7f {
	case 0:
		if off >= len(b) {
			return nil
		}
		n := int(b[off])
		off++
		for i := 0; i < n && off < len(b); i++ {
			enc[int(b[off])] = i + 1
			off++
		}
	case 1:
		if off >= len(b) {
			return nil
		}
		n := int(b[off])
		off++
		gid := 1
		for i := 0; i < n && off+1 < len(b); i++ {
			first, left := int(b[off]), int(b[off+1])
			off += 2
			for k := 0; k <= left; k++ {
				enc[first+k] = gid
				gid++
			}
		}
	}
	if format&0x80 != 0 && off < len(b) { // supplements: code -> SID
		n := int(b[off])
		off++
		for i := 0; i < n && off+2 < len(b); i++ {
			c := int(b[off])
			sid := int(binary.BigEndian.Uint16(b[off+1:]))
			off += 3
			for gid, s := range charset {
				if s == sid {
					enc[c] = gid
					break
				}
			}
		}
	}
	return enc
}

// matrixScale returns the scale of a font matrix, for units per em.
func matrixScale(m [6]float64) float64 {
	return math.Abs(m[3])
}

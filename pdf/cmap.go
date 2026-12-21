// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"unicode/utf16"
)

// code is a character code of a string shown with a font, of
// 1 to 4 bytes.
type code struct {
	v uint32
	n int
}

// codeRange is a range of codes of the same length.
type codeRange struct {
	lo, hi uint32
	n      int
}

// cidRange maps a range of codes to consecutive CIDs.
type cidRange struct {
	codeRange
	cid int
}

// uniRange maps a range of codes to consecutive Unicode strings.
type uniRange struct {
	codeRange
	dst []rune   // incremented in its last rune
	arr []string // or an array of strings
}

// cmap is a CMap: the codes of a composite font and their CIDs, or
// the Unicode strings of codes (ToUnicode).
type cmap struct {
	space     []codeRange
	cidChars  map[code]int
	cidRanges []cidRange
	uniChars  map[code]string
	uniRanges []uniRange

	// identity is whether codes are 2-byte CIDs (Identity-H/V).
	identity bool

	// vertical is whether the writing mode is vertical.
	vertical bool
}

// bytesCode returns the code of the given bytes.
func bytesCode(b []byte) code {
	var v uint32
	for _, c := range b {
		v = v<<8 | uint32(c)
	}
	return code{v, len(b)}
}

// parseCMap parses a CMap stream.
func parseCMap(data []byte) *cmap {
	cm := &cmap{cidChars: map[code]int{}, uniChars: map[code]string{}}
	lx := newLexer(data, 0)
	lx.refs = false
	var stack []Object
	next := func() (Object, bool) {
		t, err := lx.next()
		if err != nil {
			return nil, false
		}
		return t, true
	}
	for {
		t, ok := next()
		if !ok {
			break
		}
		kw, isKw := t.(Keyword)
		if !isKw {
			stack = append(stack, t)
			if len(stack) > 8 {
				stack = stack[1:]
			}
			continue
		}
		switch kw {
		case "usecmap":
			if len(stack) > 0 {
				if n, ok := stack[len(stack)-1].(Name); ok {
					if n == "Identity-H" || n == "Identity-V" {
						cm.identity = true
					}
				}
			}
		case "begincodespacerange":
			for {
				a, ok := next()
				if !ok || a == Keyword("endcodespacerange") {
					break
				}
				b, _ := next()
				lo, _ := a.(String)
				hi, _ := b.(String)
				if len(lo) > 0 && len(lo) == len(hi) {
					cm.space = append(cm.space, codeRange{bytesCode([]byte(lo)).v, bytesCode([]byte(hi)).v, len(lo)})
				}
			}
		case "begincidchar":
			for {
				a, ok := next()
				if !ok || a == Keyword("endcidchar") {
					break
				}
				b, _ := next()
				src, _ := a.(String)
				cid, _ := Int(b)
				cm.cidChars[bytesCode([]byte(src))] = cid
			}
		case "begincidrange":
			for {
				a, ok := next()
				if !ok || a == Keyword("endcidrange") {
					break
				}
				b, _ := next()
				c, _ := next()
				lo, _ := a.(String)
				hi, _ := b.(String)
				cid, _ := Int(c)
				if len(lo) > 0 {
					cm.cidRanges = append(cm.cidRanges, cidRange{codeRange{bytesCode([]byte(lo)).v, bytesCode([]byte(hi)).v, len(lo)}, cid})
				}
			}
		case "beginbfchar":
			for {
				a, ok := next()
				if !ok || a == Keyword("endbfchar") {
					break
				}
				b, _ := next()
				src, _ := a.(String)
				switch dst := b.(type) {
				case String:
					cm.uniChars[bytesCode([]byte(src))] = utf16String([]byte(dst))
				case Name:
					if r, ok := glyphRune(string(dst)); ok {
						cm.uniChars[bytesCode([]byte(src))] = string(r)
					}
				}
			}
		case "beginbfrange":
			for {
				a, ok := next()
				if !ok || a == Keyword("endbfrange") {
					break
				}
				b, _ := next()
				c, _ := next()
				lo, _ := a.(String)
				hi, _ := b.(String)
				if len(lo) == 0 {
					continue
				}
				ur := uniRange{codeRange: codeRange{bytesCode([]byte(lo)).v, bytesCode([]byte(hi)).v, len(lo)}}
				switch dst := c.(type) {
				case String:
					ur.dst = []rune(utf16String([]byte(dst)))
				case Array:
					for _, v := range dst {
						s, _ := v.(String)
						ur.arr = append(ur.arr, utf16String([]byte(s)))
					}
				}
				cm.uniRanges = append(cm.uniRanges, ur)
			}
		case "WMode":
		case "def":
			if len(stack) >= 2 && stack[len(stack)-2] == Name("WMode") {
				if v, _ := Int(stack[len(stack)-1]); v == 1 {
					cm.vertical = true
				}
			}
		}
		stack = stack[:0]
	}
	return cm
}

// utf16String decodes a UTF-16BE string.
func utf16String(b []byte) string {
	if len(b)%2 == 1 {
		b = append(b, 0)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return string(utf16.Decode(u))
}

// codes splits a string into codes by the code space ranges, with the
// given default code length for no code space.
func (cm *cmap) codes(s []byte, def int) []code {
	var out []code
	for i := 0; i < len(s); {
		n := 0
		if cm != nil && len(cm.space) > 0 {
			var v uint32
			for l := 1; l <= 4 && i+l <= len(s); l++ {
				v = v<<8 | uint32(s[i+l-1])
				for _, r := range cm.space {
					if r.n == l && v >= r.lo && v <= r.hi {
						n = l
						break
					}
				}
				if n > 0 {
					break
				}
			}
			if n == 0 { // not in a range: the shortest code length
				n = cm.space[0].n
				for _, r := range cm.space {
					n = min(n, r.n)
				}
			}
		} else {
			n = def
		}
		n = min(n, len(s)-i)
		out = append(out, bytesCode(s[i:i+n]))
		i += n
	}
	return out
}

// cid returns the CID of a code.
func (cm *cmap) cid(c code) int {
	if cm.identity && len(cm.cidChars) == 0 && len(cm.cidRanges) == 0 {
		return int(c.v)
	}
	if v, ok := cm.cidChars[c]; ok {
		return v
	}
	for _, r := range cm.cidRanges {
		if r.n == c.n && c.v >= r.lo && c.v <= r.hi {
			return r.cid + int(c.v-r.lo)
		}
	}
	if cm.identity {
		return int(c.v)
	}
	return 0
}

// unicode returns the Unicode string of a code, if any.
func (cm *cmap) unicode(c code) (string, bool) {
	if s, ok := cm.uniChars[c]; ok {
		return s, true
	}
	for _, r := range cm.uniRanges {
		if r.n == c.n && c.v >= r.lo && c.v <= r.hi {
			off := int(c.v - r.lo)
			if r.arr != nil {
				if off < len(r.arr) {
					return r.arr[off], true
				}
				return "", false
			}
			if len(r.dst) == 0 {
				return "", false
			}
			d := append([]rune{}, r.dst...)
			d[len(d)-1] += rune(off)
			return string(d), true
		}
	}
	return "", false
}

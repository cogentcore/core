// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
)

// op is an operator of a content stream, with its operands.
type op struct {
	name string
	args []Object

	// image is the inline image of a BI operator.
	image *Stream
}

// parseContent parses the operators of a content stream.
func parseContent(data []byte, fn func(o *op) bool) {
	lx := newLexer(data, 0)
	lx.refs = false
	var args []Object
	for {
		t, err := lx.next()
		if err != nil {
			return
		}
		switch x := t.(type) {
		case Keyword:
			o := &op{name: string(x), args: args}
			if x == "BI" {
				o.image = readInlineImage(lx)
			}
			if !fn(o) {
				return
			}
			args = nil
		case delim:
			// procedures ({ }) are not in content streams
		default:
			args = append(args, t)
		}
	}
}

// inlineKeys are the abbreviations of the keys of inline images.
var inlineKeys = map[Name]Name{
	"BPC": "BitsPerComponent", "CS": "ColorSpace", "D": "Decode",
	"DP": "DecodeParms", "F": "Filter", "H": "Height", "IM": "ImageMask",
	"I": "Interpolate", "W": "Width", "L": "Length",
}

// inlineValues are the abbreviations of the names of inline images.
var inlineValues = map[Name]Name{
	"G": "DeviceGray", "RGB": "DeviceRGB", "CMYK": "DeviceCMYK", "I": "Indexed",
	"AHx": "ASCIIHexDecode", "A85": "ASCII85Decode", "LZW": "LZWDecode",
	"Fl": "FlateDecode", "RL": "RunLengthDecode", "CCF": "CCITTFaxDecode",
	"DCT": "DCTDecode",
}

// expandInline expands the abbreviated names of an inline image value.
func expandInline(o Object) Object {
	switch x := o.(type) {
	case Name:
		if v, ok := inlineValues[x]; ok {
			return v
		}
	case Array:
		for i, v := range x {
			x[i] = expandInline(v)
		}
	}
	return o
}

// readInlineImage reads an inline image, after BI.
func readInlineImage(lx *lexer) *Stream {
	d := Dict{}
	for {
		t, err := lx.next()
		if err != nil {
			return nil
		}
		if t == Keyword("ID") {
			break
		}
		k, ok := t.(Name)
		if !ok {
			continue
		}
		v, err := lx.next()
		if err != nil {
			return nil
		}
		if lk, ok := inlineKeys[k]; ok {
			k = lk
		}
		if k != "DecodeParms" {
			v = expandInline(v)
		}
		d[k] = v
	}
	// a single white space after ID
	if lx.pos < len(lx.buf) && isSpace(lx.buf[lx.pos]) {
		lx.pos++
	}
	st := lx.pos
	end := -1
	if l, ok := Int(d["Length"]); ok && st+l <= len(lx.buf) {
		end = st + l
	}
	if end < 0 { // find EI after white space, followed by white space
		for i := st; i+2 <= len(lx.buf); {
			j := bytes.Index(lx.buf[i:], []byte("EI"))
			if j < 0 {
				break
			}
			p := i + j
			if (p == st || isSpace(lx.buf[p-1])) && (p+2 == len(lx.buf) || isSpace(lx.buf[p+2])) {
				end = p
				if end > st {
					end-- // the white space before EI
				}
				break
			}
			i = p + 2
		}
	}
	if end < 0 {
		end = len(lx.buf)
	}
	s := &Stream{Dict: d, Raw: lx.buf[st:end]}
	lx.pos = end
	lx.skipSpace()
	if bytes.HasPrefix(lx.buf[lx.pos:], []byte("EI")) {
		lx.pos += 2
	}
	return s
}

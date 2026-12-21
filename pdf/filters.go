// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"fmt"
	"io"

	"golang.org/x/image/tiff/lzw"
)

// imageFilters are the filters whose data is decoded as an image
// (by the image decoding), not by [decodeFilter].
var imageFilters = map[Name]bool{
	"DCTDecode": true, "DCT": true, "JPXDecode": true,
	"CCITTFaxDecode": true, "CCF": true, "JBIG2Decode": true,
}

// decodeFilter decodes data encoded with the given filter and its
// parameters.
func decodeFilter(data []byte, filter Name, parms Dict) ([]byte, error) {
	var out []byte
	var err error
	switch filter {
	case "FlateDecode", "Fl":
		out, err = flateDecode(data)
	case "LZWDecode", "LZW":
		early := 1
		if v, ok := Int(parms["EarlyChange"]); ok {
			early = v
		}
		out, err = lzwDecode(data, early)
	case "ASCIIHexDecode", "AHx":
		out = asciiHexDecode(data)
	case "ASCII85Decode", "A85":
		out, err = ascii85Decode(data)
	case "RunLengthDecode", "RL":
		out = runLengthDecode(data)
	case "Crypt":
		return data, nil // only Identity is supported
	default:
		return data, fmt.Errorf("pdf: unsupported filter %s", filter)
	}
	if err != nil && len(out) == 0 {
		return nil, err
	}
	if parms != nil && (filter == "FlateDecode" || filter == "Fl" || filter == "LZWDecode" || filter == "LZW") {
		out, err = applyPredictor(out, parms)
	}
	return out, err
}

// flateDecode decodes zlib data, returning what decodes of truncated
// or corrupt data.
func flateDecode(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		// try raw deflate, without a header
		return rawFlate(data)
	}
	out, err := io.ReadAll(r)
	if err != nil && len(out) > 0 {
		err = nil
	}
	return out, err
}

// asciiHexDecode decodes ASCIIHexDecode data.
func asciiHexDecode(data []byte) []byte {
	var out []byte
	hi := -1
	for _, c := range data {
		if c == '>' {
			break
		}
		v := unhex(c)
		if v < 0 {
			continue
		}
		if hi < 0 {
			hi = v
		} else {
			out = append(out, byte(hi<<4|v))
			hi = -1
		}
	}
	if hi >= 0 {
		out = append(out, byte(hi<<4))
	}
	return out
}

// ascii85Decode decodes ASCII85Decode data.
func ascii85Decode(data []byte) ([]byte, error) {
	var out []byte
	var tuple uint32
	n := 0
	data = bytes.TrimPrefix(bytes.TrimSpace(data), []byte("<~"))
	for _, c := range data {
		switch {
		case c == '~':
			goto done
		case isSpace(c):
			continue
		case c == 'z' && n == 0:
			out = append(out, 0, 0, 0, 0)
			continue
		case c < '!' || c > 'u':
			return out, fmt.Errorf("pdf: invalid ASCII85 character %q", c)
		}
		tuple = tuple*85 + uint32(c-'!')
		n++
		if n == 5 {
			out = append(out, byte(tuple>>24), byte(tuple>>16), byte(tuple>>8), byte(tuple))
			tuple, n = 0, 0
		}
	}
done:
	if n > 1 {
		for i := n; i < 5; i++ {
			tuple = tuple*85 + 84
		}
		b := []byte{byte(tuple >> 24), byte(tuple >> 16), byte(tuple >> 8), byte(tuple)}
		out = append(out, b[:n-1]...)
	}
	return out, nil
}

// runLengthDecode decodes RunLengthDecode data.
func runLengthDecode(data []byte) []byte {
	var out []byte
	for i := 0; i < len(data); {
		n := int(data[i])
		i++
		switch {
		case n == 128:
			return out
		case n < 128:
			e := min(i+n+1, len(data))
			out = append(out, data[i:e]...)
			i = e
		default:
			if i < len(data) {
				for range 257 - n {
					out = append(out, data[i])
				}
			}
			i++
		}
	}
	return out
}

// lzwDecode decodes LZWDecode data. The PDF default, EarlyChange 1,
// is the TIFF variant of LZW.
func lzwDecode(data []byte, early int) ([]byte, error) {
	if early == 0 {
		return lzwDecodeLate(data)
	}
	r := lzw.NewReader(bytes.NewReader(data), lzw.MSB, 8)
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil && len(out) > 0 {
		err = nil
	}
	return out, err
}

// lzwDecodeLate decodes LZW data with EarlyChange 0.
func lzwDecodeLate(data []byte) ([]byte, error) {
	var out []byte
	table := make([][]byte, 4096)
	reset := func() int {
		for i := range 256 {
			table[i] = []byte{byte(i)}
		}
		return 258
	}
	next := reset()
	width := 9
	var bits uint32
	nbits := 0
	var prev []byte
	for _, c := range data {
		bits = bits<<8 | uint32(c)
		nbits += 8
		for nbits >= width {
			code := int(bits>>(nbits-width)) & (1<<width - 1)
			nbits -= width
			switch {
			case code == 256:
				next = reset()
				width = 9
				prev = nil
				continue
			case code == 257:
				return out, nil
			}
			var entry []byte
			if code < next && table[code] != nil {
				entry = table[code]
			} else if prev != nil {
				entry = append(append([]byte{}, prev...), prev[0])
			} else {
				return out, fmt.Errorf("pdf: invalid LZW code")
			}
			out = append(out, entry...)
			if prev != nil && next < 4096 {
				table[next] = append(append([]byte{}, prev...), entry[0])
				next++
			}
			prev = entry
			if next >= 1<<width && width < 12 {
				width++
			}
		}
	}
	return out, nil
}

// applyPredictor undoes the PNG or TIFF predictor of decoded data.
func applyPredictor(data []byte, parms Dict) ([]byte, error) {
	pred, _ := Int(parms["Predictor"])
	if pred <= 1 {
		return data, nil
	}
	colors, bpc, cols := 1, 8, 1
	if v, ok := Int(parms["Colors"]); ok && v > 0 {
		colors = v
	}
	if v, ok := Int(parms["BitsPerComponent"]); ok && v > 0 {
		bpc = v
	}
	if v, ok := Int(parms["Columns"]); ok && v > 0 {
		cols = v
	}
	bpp := max(1, colors*bpc/8)
	rowLen := (colors*bpc*cols + 7) / 8
	if pred == 2 { // TIFF
		if bpc != 8 {
			return data, nil
		}
		for r := 0; r+rowLen <= len(data); r += rowLen {
			row := data[r : r+rowLen]
			for i := bpp; i < rowLen; i++ {
				row[i] += row[i-bpp]
			}
		}
		return data, nil
	}
	// PNG: each row is prefixed by its filter type.
	var out []byte
	prev := make([]byte, rowLen)
	for r := 0; r < len(data); r += rowLen + 1 {
		ft := data[r]
		end := min(r+1+rowLen, len(data))
		row := make([]byte, rowLen)
		copy(row, data[r+1:end])
		switch ft {
		case 1: // sub
			for i := bpp; i < rowLen; i++ {
				row[i] += row[i-bpp]
			}
		case 2: // up
			for i := range rowLen {
				row[i] += prev[i]
			}
		case 3: // average
			for i := range rowLen {
				var left byte
				if i >= bpp {
					left = row[i-bpp]
				}
				row[i] += byte((int(left) + int(prev[i])) / 2)
			}
		case 4: // paeth
			for i := range rowLen {
				var a, c byte
				if i >= bpp {
					a = row[i-bpp]
					c = prev[i-bpp]
				}
				row[i] += paeth(a, prev[i], c)
			}
		}
		out = append(out, row...)
		prev = row
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// rawFlate decodes deflate data without a zlib header.
func rawFlate(data []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(data))
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil && len(out) > 0 {
		err = nil
	}
	return out, err
}

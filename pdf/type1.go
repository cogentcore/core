// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"strconv"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	"github.com/benoitkugler/textlayout/fonts/simpleencodings"
)

// t1Font is a parsed Type 1 font program (Adobe Type 1 Font Format):
// its encoding, font matrix, and the decrypted charstrings of its
// glyphs and subroutines.
type t1Font struct {
	// matrix is the font matrix, from glyph space to text space.
	matrix [6]float64

	// encoding is the built-in encoding of the font: the glyph name
	// of each code.
	encoding simpleencodings.Encoding

	// names are the glyph names, by glyph index.
	names []string

	// index is the glyph index of each glyph name.
	index map[string]int

	// charstrings are the decrypted charstrings, by glyph index.
	charstrings [][]byte

	// subrs are the decrypted subroutines.
	subrs [][]byte
}

// eexecDecrypt decrypts eexec or charstring encrypted data with the
// given key, skipping the first skip bytes of the result.
func eexecDecrypt(data []byte, key uint16, skip int) []byte {
	out := make([]byte, len(data))
	r := key
	for i, c := range data {
		out[i] = c ^ byte(r>>8)
		r = (uint16(c)+r)*52845 + 22719
	}
	if skip < 0 || skip > len(out) {
		return out[:0]
	}
	return out[skip:]
}

// isHexEexec returns whether eexec data is in hexadecimal form: its
// first 4 bytes are hexadecimal digits.
func isHexEexec(data []byte) bool {
	n := 0
	for _, c := range data {
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
		n++
		if n == 4 {
			return true
		}
	}
	return false
}

// hexBytes decodes hexadecimal digits, skipping white space.
func hexBytes(data []byte) []byte {
	out := make([]byte, 0, len(data)/2)
	hi, have := byte(0), false
	for _, c := range data {
		var v byte
		switch {
		case c >= '0' && c <= '9':
			v = c - '0'
		case c >= 'a' && c <= 'f':
			v = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			v = c - 'A' + 10
		default:
			continue
		}
		if have {
			out = append(out, hi<<4|v)
		} else {
			hi = v
		}
		have = !have
	}
	return out
}

// t1Scanner reads the tokens of the PostScript code of a Type 1 font,
// enough to find its dictionary entries and binary strings.
type t1Scanner struct {
	data []byte
	pos  int
}

// token returns the next token: a name (with its slash), number,
// operator, or a delimiter such as [ or {. It returns "" at the end.
func (s *t1Scanner) token() string {
	d := s.data
	for s.pos < len(d) {
		c := d[s.pos]
		if c == '%' {
			for s.pos < len(d) && d[s.pos] != '\n' && d[s.pos] != '\r' {
				s.pos++
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == 0 {
			s.pos++
			continue
		}
		break
	}
	if s.pos >= len(d) {
		return ""
	}
	start := s.pos
	switch d[s.pos] {
	case '[', ']', '{', '}':
		s.pos++
		return string(d[start:s.pos])
	case '(':
		depth := 0
		for s.pos < len(d) {
			switch d[s.pos] {
			case '\\':
				s.pos++
			case '(':
				depth++
			case ')':
				depth--
			}
			s.pos++
			if depth == 0 {
				return string(d[start:min(s.pos, len(d))])
			}
		}
		return string(d[start:s.pos])
	case '/':
		s.pos++
	}
	for s.pos < len(d) {
		c := d[s.pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == 0 || c == '/' || c == '[' || c == ']' || c == '{' || c == '}' || c == '(' || c == '%' {
			break
		}
		s.pos++
	}
	return string(d[start:s.pos])
}

// binary returns the n bytes of a binary string after an RD token,
// which is followed by one space.
func (s *t1Scanner) binary(n int) []byte {
	s.pos++ // the space after RD
	if n < 0 || s.pos+n > len(s.data) {
		s.pos = len(s.data)
		return nil
	}
	b := s.data[s.pos : s.pos+n]
	s.pos += n
	return b
}

// parseType1 parses a Type 1 font program from its clear text part
// and its eexec encrypted part.
func parseType1(clear, encrypted []byte) *t1Font {
	f := &t1Font{matrix: [6]float64{0.001, 0, 0, 0.001, 0, 0}, index: map[string]int{}}
	f.parseClear(clear)
	if isHexEexec(encrypted) {
		encrypted = hexBytes(encrypted)
	}
	f.parsePrivate(eexecDecrypt(encrypted, 55665, 4))
	if len(f.charstrings) == 0 {
		return nil
	}
	return f
}

// parseClear reads the font matrix and encoding of the clear text part.
func (f *t1Font) parseClear(data []byte) {
	s := &t1Scanner{data: data}
	for {
		t := s.token()
		switch t {
		case "":
			return
		case "/FontMatrix":
			if s.token() != "[" && s.token() != "[" {
				continue
			}
			for i := range 6 {
				v, err := strconv.ParseFloat(s.token(), 64)
				if err != nil {
					break
				}
				f.matrix[i] = v
			}
		case "/Encoding":
			t = s.token()
			if t == "StandardEncoding" {
				f.encoding = simpleencodings.AdobeStandard
				continue
			}
			// dup code /name put entries, up to "def" or "readonly"
			for t != "" && t != "def" && t != "readonly" {
				t = s.token()
				if t != "dup" {
					continue
				}
				code, err := strconv.Atoi(s.token())
				name := s.token()
				if err == nil && code >= 0 && code < 256 && len(name) > 1 && name[0] == '/' {
					f.encoding[code] = name[1:]
				}
			}
		}
	}
}

// parsePrivate reads the subroutines and charstrings of the decrypted
// private part.
func (f *t1Font) parsePrivate(data []byte) {
	lenIV := 4
	if i := bytes.Index(data, []byte("/lenIV")); i >= 0 {
		s := &t1Scanner{data: data, pos: i + 6}
		if v, err := strconv.Atoi(s.token()); err == nil {
			lenIV = v
		}
	}
	decrypt := func(b []byte) []byte {
		if lenIV < 0 {
			return b
		}
		return eexecDecrypt(b, 4330, lenIV)
	}
	// subroutines: dup index length RD binary NP
	if i := bytes.Index(data, []byte("/Subrs")); i >= 0 {
		s := &t1Scanner{data: data, pos: i + 6}
		n, _ := strconv.Atoi(s.token())
		if n > 0 && n < 1<<16 {
			f.subrs = make([][]byte, n)
		}
		for {
			t := s.token()
			if t == "" || t == "/CharStrings" || t == "end" {
				break
			}
			if t != "dup" {
				continue
			}
			idx, err1 := strconv.Atoi(s.token())
			ln, err2 := strconv.Atoi(s.token())
			s.token() // RD or -|
			b := s.binary(ln)
			if err1 == nil && err2 == nil && idx >= 0 && idx < len(f.subrs) {
				f.subrs[idx] = decrypt(b)
			}
		}
	}
	// charstrings: /name length RD binary ND
	i := bytes.Index(data, []byte("/CharStrings"))
	if i < 0 {
		return
	}
	s := &t1Scanner{data: data, pos: i + 12}
	for {
		t := s.token()
		if t == "" || t == "end" && len(f.charstrings) > 0 {
			break
		}
		if len(t) < 2 || t[0] != '/' {
			continue
		}
		mark := s.pos
		ln, err := strconv.Atoi(s.token())
		if err != nil {
			s.pos = mark
			continue
		}
		rd := s.token()
		if rd != "RD" && rd != "-|" {
			s.pos = mark
			continue
		}
		b := s.binary(ln)
		name := t[1:]
		f.index[name] = len(f.charstrings)
		f.names = append(f.names, name)
		f.charstrings = append(f.charstrings, decrypt(b))
	}
}

// t1Glyph is the result of running a Type 1 charstring.
type t1Glyph struct {
	path  ppath.Path
	width float64 // the advance width, in glyph space
}

// t1Interp is a Type 1 charstring interpreter.
type t1Interp struct {
	f         *t1Font
	stack     []float64
	ps        []float64 // the PostScript stack of OtherSubrs results
	x, y      float64
	sbx       float64
	width     float64
	path      ppath.Path
	open      bool // a subpath is open
	flex      bool
	flexStart math32.Vector2
	flexPts   []math32.Vector2
	seac      []float64
	depth     int
	finished  bool
}

// glyph runs the charstring of the given glyph index.
func (f *t1Font) glyph(gid int) t1Glyph {
	if gid < 0 || gid >= len(f.charstrings) {
		return t1Glyph{}
	}
	in := &t1Interp{f: f}
	in.run(f.charstrings[gid])
	if in.open {
		in.path.Close()
	}
	if in.seac != nil {
		return in.composeSeac()
	}
	return t1Glyph{path: in.path, width: in.width}
}

// composeSeac returns the glyph of a seac (standard encoding accented
// character): a base glyph and an accent glyph.
func (in *t1Interp) composeSeac() t1Glyph {
	f := in.f
	asb, adx, ady := in.seac[0], in.seac[1], in.seac[2]
	bchar, achar := int(in.seac[3]), int(in.seac[4])
	res := t1Glyph{width: in.width}
	glyphOf := func(code int) (t1Glyph, bool) {
		if code < 0 || code > 255 {
			return t1Glyph{}, false
		}
		gid, ok := f.index[simpleencodings.AdobeStandard[code]]
		if !ok {
			return t1Glyph{}, false
		}
		sub := &t1Interp{f: f}
		sub.run(f.charstrings[gid])
		if sub.open {
			sub.path.Close()
		}
		return t1Glyph{path: sub.path}, true
	}
	if b, ok := glyphOf(bchar); ok {
		res.path = b.path
	}
	if a, ok := glyphOf(achar); ok {
		// the accent origin is at (adx - asb) from the base origin,
		// moved by the side bearing of this glyph
		dx, dy := float32(in.sbx+adx-asb), float32(ady)
		res.path = append(res.path, a.path.Transform(math32.Translate2D(dx, dy))...)
	}
	return res
}

func (in *t1Interp) push(v float64) {
	if len(in.stack) < 48 {
		in.stack = append(in.stack, v)
	}
}

// arg returns the i'th argument from the bottom of the stack.
func (in *t1Interp) arg(i int) float64 {
	if i < len(in.stack) {
		return in.stack[i]
	}
	return 0
}

func (in *t1Interp) moveTo(dx, dy float64) {
	in.x += dx
	in.y += dy
	if in.flex {
		in.flexPts = append(in.flexPts, math32.Vec2(float32(in.x), float32(in.y)))
		return
	}
	if in.open {
		in.path.Close()
	}
	in.path.MoveTo(float32(in.x), float32(in.y))
	in.open = true
}

func (in *t1Interp) lineTo(dx, dy float64) {
	if !in.open {
		in.path.MoveTo(float32(in.x), float32(in.y))
		in.open = true
	}
	in.x += dx
	in.y += dy
	in.path.LineTo(float32(in.x), float32(in.y))
}

func (in *t1Interp) curveTo(dx1, dy1, dx2, dy2, dx3, dy3 float64) {
	if !in.open {
		in.path.MoveTo(float32(in.x), float32(in.y))
		in.open = true
	}
	x1, y1 := in.x+dx1, in.y+dy1
	x2, y2 := x1+dx2, y1+dy2
	in.x, in.y = x2+dx3, y2+dy3
	in.path.CubeTo(float32(x1), float32(y1), float32(x2), float32(y2), float32(in.x), float32(in.y))
}

// run runs a charstring.
func (in *t1Interp) run(cs []byte) {
	in.depth++
	defer func() { in.depth-- }()
	if in.depth > 10 {
		in.finished = true
		return
	}
	for i := 0; i < len(cs) && !in.finished; {
		v := cs[i]
		i++
		switch {
		case v >= 32 && v <= 246:
			in.push(float64(int(v) - 139))
			continue
		case v >= 247 && v <= 250:
			if i < len(cs) {
				in.push(float64((int(v)-247)*256 + int(cs[i]) + 108))
				i++
			}
			continue
		case v >= 251 && v <= 254:
			if i < len(cs) {
				in.push(float64(-(int(v)-251)*256 - int(cs[i]) - 108))
				i++
			}
			continue
		case v == 255:
			if i+4 <= len(cs) {
				in.push(float64(int32(uint32(cs[i])<<24 | uint32(cs[i+1])<<16 | uint32(cs[i+2])<<8 | uint32(cs[i+3]))))
				i += 4
			}
			continue
		}
		if v == 12 {
			if i >= len(cs) {
				return
			}
			in.escape(cs[i])
			i++
			continue
		}
		in.op(v)
	}
}

// op runs a one byte operator.
func (in *t1Interp) op(v byte) {
	n := len(in.stack)
	switch v {
	case 1, 3: // hstem, vstem
	case 4: // vmoveto
		in.moveTo(0, in.arg(n-1))
	case 5: // rlineto
		in.lineTo(in.arg(n-2), in.arg(n-1))
	case 6: // hlineto
		in.lineTo(in.arg(n-1), 0)
	case 7: // vlineto
		in.lineTo(0, in.arg(n-1))
	case 8: // rrcurveto
		in.curveTo(in.arg(n-6), in.arg(n-5), in.arg(n-4), in.arg(n-3), in.arg(n-2), in.arg(n-1))
	case 9: // closepath
		if in.open {
			in.path.Close()
			in.open = false
		}
	case 10: // callsubr
		if n == 0 {
			return
		}
		idx := int(in.stack[n-1])
		in.stack = in.stack[:n-1]
		if idx >= 0 && idx < len(in.f.subrs) {
			in.run(in.f.subrs[idx])
		}
		return // the subroutine uses the rest of the stack
	case 11: // return
		return
	case 13: // hsbw
		in.sbx = in.arg(n - 2)
		in.width = in.arg(n - 1)
		in.x, in.y = in.sbx, 0
	case 14: // endchar
		in.finished = true
	case 21: // rmoveto
		in.moveTo(in.arg(n-2), in.arg(n-1))
	case 22: // hmoveto
		in.moveTo(in.arg(n-1), 0)
	case 30: // vhcurveto
		in.curveTo(0, in.arg(n-4), in.arg(n-3), in.arg(n-2), in.arg(n-1), 0)
	case 31: // hvcurveto
		in.curveTo(in.arg(n-4), 0, in.arg(n-3), in.arg(n-2), 0, in.arg(n-1))
	}
	in.stack = in.stack[:0]
}

// escape runs a two byte operator (12 v).
func (in *t1Interp) escape(v byte) {
	n := len(in.stack)
	switch v {
	case 0, 1, 2: // dotsection, vstem3, hstem3
	case 6: // seac
		if n >= 5 {
			in.seac = append([]float64(nil), in.stack[n-5:]...)
		}
		in.finished = true
	case 7: // sbw
		in.sbx = in.arg(n - 4)
		in.width = in.arg(n - 2)
		in.x, in.y = in.sbx, in.arg(n-3)
	case 12: // div
		if n >= 2 {
			b := in.stack[n-1]
			if b != 0 {
				in.stack[n-2] /= b
			}
			in.stack = in.stack[:n-1]
		}
		return // the result stays on the stack
	case 16: // callothersubr
		in.callOtherSubr()
		return
	case 17: // pop: a result of an OtherSubr to the stack
		if len(in.ps) > 0 {
			in.push(in.ps[len(in.ps)-1])
			in.ps = in.ps[:len(in.ps)-1]
		}
		return
	case 33: // setcurrentpoint
		in.x, in.y = in.arg(n-2), in.arg(n-1)
	}
	in.stack = in.stack[:0]
}

// callOtherSubr runs the standard OtherSubrs: flex (0, 1, 2), and
// hint replacement (3) and others, whose arguments are their results.
func (in *t1Interp) callOtherSubr() {
	n := len(in.stack)
	if n < 2 {
		in.stack = in.stack[:0]
		return
	}
	idx := int(in.stack[n-1])
	nargs := int(in.stack[n-2])
	in.stack = in.stack[:n-2]
	if nargs < 0 || nargs > len(in.stack) {
		nargs = len(in.stack)
	}
	args := in.stack[len(in.stack)-nargs:]
	in.stack = in.stack[:len(in.stack)-nargs]
	in.ps = in.ps[:0]
	switch idx {
	case 1: // start flex
		in.flex = true
		in.flexPts = in.flexPts[:0]
		in.flexStart = math32.Vec2(float32(in.x), float32(in.y))
	case 2: // add a flex point: done by the moveto before it
	case 0: // end flex: two curves through the 7 points
		in.flex = false
		p := in.flexPts
		if len(p) >= 7 {
			if !in.open {
				in.path.MoveTo(in.flexStart.X, in.flexStart.Y)
				in.open = true
			}
			in.path.CubeTo(p[1].X, p[1].Y, p[2].X, p[2].Y, p[3].X, p[3].Y)
			in.path.CubeTo(p[4].X, p[4].Y, p[5].X, p[5].Y, p[6].X, p[6].Y)
			in.x, in.y = float64(p[6].X), float64(p[6].Y)
		}
		// the results are the end point, popped as x then y
		in.ps = append(in.ps, in.y, in.x)
	default:
		// hint replacement (3) and the others return their arguments,
		// popped in order
		for i := len(args) - 1; i >= 0; i-- {
			in.ps = append(in.ps, args[i])
		}
	}
}

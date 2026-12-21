// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"errors"
	"strconv"
)

// errEOF is returned at the end of the input.
var errEOF = errors.New("pdf: unexpected end of data")

// token kinds, for the delimiters that are not objects.
type delim byte

const (
	delimArrayEnd delim = ']'
	delimDictEnd  delim = '>'
	delimProcEnd  delim = '}'
	delimProc     delim = '{'
)

// isSpace returns whether c is PDF white space.
func isSpace(c byte) bool {
	switch c {
	case 0, '\t', '\n', '\f', '\r', ' ':
		return true
	}
	return false
}

// isDelim returns whether c is a PDF delimiter.
func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

// lexer reads the objects of PDF data.
type lexer struct {
	buf []byte
	pos int

	// refs is whether "n g R" is parsed as a reference
	// (false in content streams).
	refs bool

	// resolve, if set, resolves the indirect /Length of a stream.
	resolve func(Object) Object
}

func newLexer(buf []byte, pos int) *lexer {
	return &lexer{buf: buf, pos: pos, refs: true}
}

// skipSpace skips white space and comments.
func (lx *lexer) skipSpace() {
	for lx.pos < len(lx.buf) {
		c := lx.buf[lx.pos]
		if isSpace(c) {
			lx.pos++
			continue
		}
		if c == '%' {
			for lx.pos < len(lx.buf) && lx.buf[lx.pos] != '\n' && lx.buf[lx.pos] != '\r' {
				lx.pos++
			}
			continue
		}
		return
	}
}

// readRegular reads a run of regular characters.
func (lx *lexer) readRegular() []byte {
	st := lx.pos
	for lx.pos < len(lx.buf) {
		c := lx.buf[lx.pos]
		if isSpace(c) || isDelim(c) {
			break
		}
		lx.pos++
	}
	return lx.buf[st:lx.pos]
}

// next returns the next token: an object, a [Keyword], or a delim
// for the end of an array or dictionary or for a procedure.
// Arrays and dictionaries are parsed whole.
func (lx *lexer) next() (any, error) {
	lx.skipSpace()
	if lx.pos >= len(lx.buf) {
		return nil, errEOF
	}
	c := lx.buf[lx.pos]
	switch c {
	case '/':
		lx.pos++
		return Name(unescapeName(lx.readRegular())), nil
	case '(':
		lx.pos++
		return lx.readString(), nil
	case '<':
		if lx.pos+1 < len(lx.buf) && lx.buf[lx.pos+1] == '<' {
			lx.pos += 2
			return lx.readDict()
		}
		lx.pos++
		return lx.readHexString(), nil
	case '>':
		lx.pos++
		if lx.pos < len(lx.buf) && lx.buf[lx.pos] == '>' {
			lx.pos++
		}
		return delimDictEnd, nil
	case '[':
		lx.pos++
		return lx.readArray()
	case ']':
		lx.pos++
		return delimArrayEnd, nil
	case '{':
		lx.pos++
		return delimProc, nil
	case '}':
		lx.pos++
		return delimProcEnd, nil
	case ')':
		lx.pos++
		return lx.next() // stray
	}
	tok := lx.readRegular()
	if len(tok) == 0 { // should not happen
		lx.pos++
		return lx.next()
	}
	if n, ok := parseNumber(tok); ok {
		if i, isInt := n.(int); isInt && lx.refs && i >= 0 {
			if r, ok := lx.tryRef(i); ok {
				return r, nil
			}
		}
		return n, nil
	}
	switch string(tok) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	return Keyword(tok), nil
}

// tryRef tries to read "g R" after the object number num.
func (lx *lexer) tryRef(num int) (Ref, bool) {
	save := lx.pos
	lx.skipSpace()
	g := lx.readRegular()
	gen, err := strconv.Atoi(string(g))
	if err != nil || len(g) == 0 {
		lx.pos = save
		return Ref{}, false
	}
	lx.skipSpace()
	if lx.pos < len(lx.buf) && lx.buf[lx.pos] == 'R' && (lx.pos+1 == len(lx.buf) || isSpace(lx.buf[lx.pos+1]) || isDelim(lx.buf[lx.pos+1])) {
		lx.pos++
		return Ref{num, gen}, true
	}
	lx.pos = save
	return Ref{}, false
}

// parseNumber parses an integer or real number.
func parseNumber(tok []byte) (Object, bool) {
	c := tok[0]
	if !(c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.') {
		return nil, false
	}
	real := false
digits:
	for i, c := range tok {
		switch {
		case c >= '0' && c <= '9':
		case c == '.':
			real = true
		case (c == '-' || c == '+') && i == 0:
		case c == '-': // as in 0.00-1, seen in some files
			tok = tok[:i]
			break digits
		default:
			return nil, false
		}
	}
	s := string(tok)
	if !real {
		if i, err := strconv.Atoi(s); err == nil {
			return i, true
		}
	}
	if s == "-" || s == "." || s == "+" || s == "-." {
		return 0, true
	}
	if s[0] == '+' {
		s = s[1:]
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// e.g. "--1": take what parses
		return 0, true
	}
	return f, true
}

// unescapeName replaces the #xx escapes of a name.
func unescapeName(b []byte) string {
	if bytes.IndexByte(b, '#') < 0 {
		return string(b)
	}
	var out []byte
	for i := 0; i < len(b); i++ {
		if b[i] == '#' && i+2 < len(b) {
			if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, b[i])
	}
	return string(out)
}

// readString reads a literal string, after its opening parenthesis.
func (lx *lexer) readString() String {
	var out []byte
	depth := 1
	for lx.pos < len(lx.buf) {
		c := lx.buf[lx.pos]
		lx.pos++
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return String(out)
			}
		case '\r': // end of line in a string is \n
			if lx.pos < len(lx.buf) && lx.buf[lx.pos] == '\n' {
				lx.pos++
			}
			c = '\n'
		case '\\':
			if lx.pos >= len(lx.buf) {
				return String(out)
			}
			c = lx.buf[lx.pos]
			lx.pos++
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r':
				if lx.pos < len(lx.buf) && lx.buf[lx.pos] == '\n' {
					lx.pos++
				}
				continue
			case '\n':
				continue
			case '0', '1', '2', '3', '4', '5', '6', '7':
				v := int(c - '0')
				for k := 0; k < 2 && lx.pos < len(lx.buf); k++ {
					d := lx.buf[lx.pos]
					if d < '0' || d > '7' {
						break
					}
					v = v*8 + int(d-'0')
					lx.pos++
				}
				c = byte(v)
			}
		}
		out = append(out, c)
	}
	return String(out)
}

// unhex returns the value of a hex digit, or -1.
func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// readHexString reads a hexadecimal string, after its opening <.
func (lx *lexer) readHexString() String {
	var out []byte
	hi := -1
	for lx.pos < len(lx.buf) {
		c := lx.buf[lx.pos]
		lx.pos++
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
	return String(out)
}

// readArray reads an array, after its opening [.
func (lx *lexer) readArray() (Array, error) {
	arr := Array{}
	for {
		t, err := lx.next()
		if err != nil {
			return arr, err
		}
		switch t.(type) {
		case delim:
			if t == delimArrayEnd {
				return arr, nil
			}
			continue // stray
		}
		arr = append(arr, t)
	}
}

// readDict reads a dictionary, after its opening <<, and the
// stream that follows it, if any, as a [*Stream].
func (lx *lexer) readDict() (Object, error) {
	d := Dict{}
	for {
		t, err := lx.next()
		if err != nil {
			return d, err
		}
		if t == delimDictEnd {
			break
		}
		k, ok := t.(Name)
		if !ok {
			continue // malformed: skip
		}
		v, err := lx.next()
		if err != nil {
			return d, err
		}
		if v == delimDictEnd {
			break
		}
		if _, ok := v.(delim); ok {
			continue
		}
		d[k] = v
	}
	if !lx.refs { // content streams have no streams
		return d, nil
	}
	// a stream?
	save := lx.pos
	lx.skipSpace()
	if !bytes.HasPrefix(lx.buf[lx.pos:], []byte("stream")) {
		lx.pos = save
		return d, nil
	}
	lx.pos += len("stream")
	if lx.pos < len(lx.buf) && lx.buf[lx.pos] == '\r' {
		lx.pos++
	}
	if lx.pos < len(lx.buf) && lx.buf[lx.pos] == '\n' {
		lx.pos++
	}
	st := lx.pos
	n := -1
	lo := d["Length"]
	if lx.resolve != nil {
		lo = lx.resolve(lo)
	}
	if l, ok := Int(lo); ok && l >= 0 && st+l <= len(lx.buf) {
		// check that endstream follows
		e := st + l
		rest := lx.buf[e:min(len(lx.buf), e+32)]
		rest = bytes.TrimLeft(rest, "\r\n\t \x00")
		if bytes.HasPrefix(rest, []byte("endstream")) {
			n = l
		}
	}
	if n < 0 { // find endstream
		i := bytes.Index(lx.buf[st:], []byte("endstream"))
		if i < 0 {
			i = len(lx.buf) - st
		}
		n = i
		// trim the end of line before endstream
		if n > 0 && lx.buf[st+n-1] == '\n' {
			n--
		}
		if n > 0 && lx.buf[st+n-1] == '\r' {
			n--
		}
	}
	s := &Stream{Dict: d, Raw: lx.buf[st : st+n]}
	lx.pos = st + n
	lx.skipSpace()
	if bytes.HasPrefix(lx.buf[lx.pos:], []byte("endstream")) {
		lx.pos += len("endstream")
	}
	return s, nil
}

// object reads the next object, skipping stray delimiters.
func (lx *lexer) object() (Object, error) {
	for {
		t, err := lx.next()
		if err != nil {
			return nil, err
		}
		if _, ok := t.(delim); ok {
			continue
		}
		return t, nil
	}
}

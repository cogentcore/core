// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

// xrefEntry is an entry of the cross-reference table.
type xrefEntry struct {
	// offset is the byte offset of an object, or the index of a
	// compressed object in its object stream.
	offset int

	// stream is the object number of the object stream of a
	// compressed object, or 0.
	stream int

	gen int
}

// File is a parsed PDF file: its objects, by the cross-reference
// table and trailer. Objects are parsed when they are first resolved.
// A File must not be used concurrently.
type File struct {
	data    []byte
	xref    map[int]xrefEntry
	trailer Dict

	cache map[int]Object

	// objStms are the parsed object streams, by object number.
	objStms map[int]*objStm

	// crypt decrypts strings and streams of an encrypted file.
	crypt *crypt

	// scanned is whether the objects have been found by scanning
	// the file (after the cross-reference table failed).
	scanned bool
}

// objStm is a parsed object stream.
type objStm struct {
	data    []byte
	offsets map[int]int // object number -> offset in data
	index   []int       // object numbers by index
}

// Trailer returns the trailer dictionary.
func (f *File) Trailer() Dict { return f.trailer }

// parseFile parses the cross-reference table and trailer of the given
// PDF data.
func parseFile(data []byte) (*File, error) {
	if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF")) {
		return nil, errors.New("pdf: not a PDF file")
	}
	f := &File{data: data, xref: map[int]xrefEntry{}, cache: map[int]Object{}, objStms: map[int]*objStm{}}
	err := f.readXrefs()
	if err != nil || f.trailer["Root"] == nil {
		f.xref = map[int]xrefEntry{}
		f.trailer = nil
		f.scan()
		if f.trailer["Root"] == nil {
			if err == nil {
				err = errors.New("pdf: no document catalog")
			}
			return nil, err
		}
	}
	if enc := f.trailer["Encrypt"]; enc != nil {
		c, err := newCrypt(f, f.Resolve(enc), f.trailer["ID"])
		if err != nil {
			return nil, err
		}
		f.crypt = c
	}
	return f, nil
}

// readXrefs reads the cross-reference sections, from the last one.
func (f *File) readXrefs() error {
	i := bytes.LastIndex(f.data, []byte("startxref"))
	if i < 0 {
		return errors.New("pdf: no startxref")
	}
	lx := newLexer(f.data, i+len("startxref"))
	o, _ := lx.next()
	off, ok := o.(int)
	if !ok {
		return errors.New("pdf: invalid startxref")
	}
	seen := map[int]bool{}
	for off > 0 && off < len(f.data) && !seen[off] {
		seen[off] = true
		trailer, err := f.readXref(off)
		if err != nil {
			return err
		}
		if f.trailer == nil {
			f.trailer = trailer
		}
		// a hybrid file: its xref stream, before the previous section
		if xs, ok := Int(trailer["XRefStm"]); ok && !seen[xs] {
			seen[xs] = true
			f.readXref(xs)
		}
		off, ok = Int(trailer["Prev"])
		if !ok {
			break
		}
	}
	if f.trailer == nil {
		return errors.New("pdf: no trailer")
	}
	return nil
}

// readXref reads the cross-reference section at the given offset, a
// table or a stream, adding the entries not already set.
func (f *File) readXref(off int) (Dict, error) {
	lx := newLexer(f.data, off)
	lx.skipSpace()
	if bytes.HasPrefix(f.data[lx.pos:], []byte("xref")) {
		lx.pos += 4
		return f.readXrefTable(lx)
	}
	// an xref stream: n g obj << ... >> stream
	_, s, err := f.readObjectAt(off)
	if err != nil {
		return nil, err
	}
	st, ok := s.(*Stream)
	if !ok {
		return nil, fmt.Errorf("pdf: no xref at offset %d", off)
	}
	return st.Dict, f.readXrefStream(st)
}

// readXrefTable reads a cross-reference table, after "xref".
func (f *File) readXrefTable(lx *lexer) (Dict, error) {
	for {
		t, err := lx.next()
		if err != nil {
			return nil, err
		}
		if t == Keyword("trailer") {
			o, err := lx.next()
			if err != nil {
				return nil, err
			}
			d, ok := o.(Dict)
			if !ok {
				return nil, errors.New("pdf: invalid trailer")
			}
			return d, nil
		}
		start, ok := t.(int)
		if !ok {
			return nil, errors.New("pdf: invalid xref table")
		}
		c, _ := lx.next()
		count, ok := c.(int)
		if !ok {
			return nil, errors.New("pdf: invalid xref table")
		}
		for i := range count {
			lx.skipSpace()
			o := lx.readRegular()
			lx.skipSpace()
			g := lx.readRegular()
			lx.skipSpace()
			kind := lx.readRegular()
			off, _ := strconv.Atoi(string(o))
			gen, _ := strconv.Atoi(string(g))
			num := start + i
			if num == 1 && start == 1 && i == 0 && off == 0 && string(kind) == "f" {
				// a common error: a table starting at 1 that should start at 0
				start = 0
				num = 0
			}
			if _, has := f.xref[num]; has {
				continue
			}
			if string(kind) == "n" {
				f.xref[num] = xrefEntry{offset: off, gen: gen}
			} else {
				f.xref[num] = xrefEntry{offset: -1}
			}
		}
	}
}

// readXrefStream reads the entries of a cross-reference stream.
func (f *File) readXrefStream(st *Stream) error {
	data, err := f.decodeRaw(st)
	if err != nil {
		return err
	}
	w, _ := st.Dict["W"].(Array)
	if len(w) < 3 {
		return errors.New("pdf: invalid xref stream")
	}
	var ws [3]int
	for i := range 3 {
		ws[i], _ = Int(w[i])
	}
	size, _ := Int(st.Dict["Size"])
	index := []int{0, size}
	if ia, ok := st.Dict["Index"].(Array); ok {
		index = index[:0]
		for _, v := range ia {
			n, _ := Int(v)
			index = append(index, n)
		}
	}
	rowLen := ws[0] + ws[1] + ws[2]
	if rowLen == 0 {
		return nil
	}
	field := func(b []byte) int {
		v := 0
		for _, c := range b {
			v = v<<8 | int(c)
		}
		return v
	}
	pos := 0
	for k := 0; k+1 < len(index); k += 2 {
		start, count := index[k], index[k+1]
		for i := range count {
			if pos+rowLen > len(data) {
				return nil
			}
			row := data[pos : pos+rowLen]
			pos += rowLen
			typ := 1
			if ws[0] > 0 {
				typ = field(row[:ws[0]])
			}
			a := field(row[ws[0] : ws[0]+ws[1]])
			b := field(row[ws[0]+ws[1]:])
			num := start + i
			if _, has := f.xref[num]; has {
				continue
			}
			switch typ {
			case 0:
				f.xref[num] = xrefEntry{offset: -1}
			case 1:
				f.xref[num] = xrefEntry{offset: a, gen: b}
			case 2:
				f.xref[num] = xrefEntry{stream: a, offset: b}
			}
		}
	}
	return nil
}

// scan finds the objects of a file whose cross-reference table is
// missing or broken, by scanning for "n g obj", and its trailer.
func (f *File) scan() {
	f.scanned = true
	data := f.data
	for i := 0; i < len(data); {
		j := bytes.Index(data[i:], []byte("obj"))
		if j < 0 {
			break
		}
		p := i + j
		i = p + 3
		if p+3 < len(data) && !isSpace(data[p+3]) && !isDelim(data[p+3]) {
			continue
		}
		// back up over "n g "
		k := p - 1
		for k >= 0 && isSpace(data[k]) {
			k--
		}
		ge := k + 1
		for k >= 0 && data[k] >= '0' && data[k] <= '9' {
			k--
		}
		gs := k + 1
		if gs == ge {
			continue
		}
		for k >= 0 && isSpace(data[k]) {
			k--
		}
		ne := k + 1
		for k >= 0 && data[k] >= '0' && data[k] <= '9' {
			k--
		}
		ns := k + 1
		if ns == ne || ne == gs {
			continue
		}
		num, _ := strconv.Atoi(string(data[ns:ne]))
		gen, _ := strconv.Atoi(string(data[gs:ge]))
		f.xref[num] = xrefEntry{offset: ns, gen: gen} // later ones win
	}
	// the trailer: the last trailer dict with a Root, or an xref stream
	for i := len(data); ; {
		j := bytes.LastIndex(data[:i], []byte("trailer"))
		if j < 0 {
			break
		}
		lx := newLexer(data, j+len("trailer"))
		if o, err := lx.next(); err == nil {
			if d, ok := o.(Dict); ok && d["Root"] != nil {
				f.trailer = d
				return
			}
		}
		i = j
	}
	f.trailer = Dict{}
	// object streams and xref streams
	for num, e := range f.xref {
		_, o, err := f.readObjectAt(e.offset)
		if err != nil {
			continue
		}
		st, ok := o.(*Stream)
		if !ok {
			continue
		}
		switch st.Dict["Type"] {
		case Name("XRef"):
			if st.Dict["Root"] != nil {
				f.trailer = st.Dict
			}
		case Name("ObjStm"):
			if os := f.objStm(num); os != nil {
				for _, n := range os.index {
					if _, has := f.xref[n]; !has {
						f.xref[n] = xrefEntry{stream: num}
					}
				}
			}
		}
	}
	if f.trailer["Root"] == nil { // find a catalog
		for num := range f.xref {
			if d, ok := f.Resolve(Ref{Num: num}).(Dict); ok && d["Type"] == Name("Catalog") {
				f.trailer["Root"] = Ref{Num: num}
				break
			}
		}
	}
}

// readObjectAt reads the "n g obj" object at the given offset.
func (f *File) readObjectAt(off int) (Ref, Object, error) {
	if off < 0 || off >= len(f.data) {
		return Ref{}, nil, errors.New("pdf: invalid object offset")
	}
	lx := newLexer(f.data, off)
	lx.resolve = f.resolveLength
	lx.refs = false
	n, _ := lx.next()
	g, _ := lx.next()
	kw, _ := lx.next()
	num, ok1 := n.(int)
	gen, ok2 := g.(int)
	if !ok1 || !ok2 || kw != Keyword("obj") {
		return Ref{}, nil, fmt.Errorf("pdf: no object at offset %d", off)
	}
	lx.refs = true
	o, err := lx.object()
	if err != nil && o == nil {
		return Ref{}, nil, err
	}
	r := Ref{num, gen}
	if s, ok := o.(*Stream); ok {
		s.ref = r
	}
	return r, o, nil
}

// resolveLength resolves the /Length of a stream, which can be an
// indirect reference.
func (f *File) resolveLength(o Object) Object {
	r, ok := o.(Ref)
	if !ok {
		return o
	}
	e, ok := f.xref[r.Num]
	if !ok || e.stream != 0 || e.offset <= 0 {
		return nil
	}
	lx := newLexer(f.data, e.offset)
	lx.refs = false
	lx.next()
	lx.next()
	lx.next()
	v, _ := lx.next()
	return v
}

// Resolve returns the object that the given object refers to,
// if it is a [Ref], and otherwise the object.
func (f *File) Resolve(o Object) Object {
	for range 32 { // a reference to a reference...
		r, ok := o.(Ref)
		if !ok {
			return o
		}
		o = f.object(r)
	}
	return nil
}

// object returns the object of the given reference.
func (f *File) object(r Ref) Object {
	if o, ok := f.cache[r.Num]; ok {
		return o
	}
	f.cache[r.Num] = nil // against cycles
	o := f.loadObject(r)
	f.cache[r.Num] = o
	return o
}

// loadObject loads the object of the given reference.
func (f *File) loadObject(r Ref) Object {
	e, ok := f.xref[r.Num]
	if !ok || e.offset < 0 && e.stream == 0 {
		return nil
	}
	if e.stream != 0 {
		os := f.objStm(e.stream)
		if os == nil {
			return nil
		}
		off, ok := os.offsets[r.Num]
		if !ok {
			return nil
		}
		lx := newLexer(os.data, off)
		o, _ := lx.object()
		return o // strings in object streams are not encrypted
	}
	rr, o, err := f.readObjectAt(e.offset)
	if err != nil || rr.Num != r.Num {
		if !f.scanned { // a broken offset: find the objects by scanning
			f.scanXref()
			if e2, ok := f.xref[r.Num]; ok && e2.offset != e.offset && e2.stream == 0 {
				rr, o, err = f.readObjectAt(e2.offset)
			}
		}
		if err != nil {
			return nil
		}
	}
	if f.crypt != nil {
		o = f.crypt.decryptObject(o, rr)
	}
	return o
}

// scanXref replaces the cross-reference entries of the objects
// with those found by scanning the file.
func (f *File) scanXref() {
	trailer, old := f.trailer, f.xref
	f.xref = map[int]xrefEntry{}
	f.scan()
	for num, e := range old {
		if _, has := f.xref[num]; !has {
			f.xref[num] = e
		}
	}
	f.trailer = trailer
}

// objStm returns the parsed object stream of the given number.
func (f *File) objStm(num int) *objStm {
	if os, ok := f.objStms[num]; ok {
		return os
	}
	f.objStms[num] = nil
	st, ok := f.Resolve(Ref{Num: num}).(*Stream)
	if !ok {
		return nil
	}
	data, err := f.Decode(st)
	if err != nil {
		return nil
	}
	n, _ := Int(st.Dict["N"])
	first, _ := Int(st.Dict["First"])
	os := &objStm{data: data, offsets: map[int]int{}}
	lx := newLexer(data, 0)
	lx.refs = false
	for range n {
		a, err1 := lx.next()
		b, err2 := lx.next()
		on, ok1 := a.(int)
		oo, ok2 := b.(int)
		if err1 != nil || err2 != nil || !ok1 || !ok2 {
			break
		}
		os.offsets[on] = first + oo
		os.index = append(os.index, on)
	}
	f.objStms[num] = os
	return os
}

// Decode returns the decoded data of the given stream, decoding all
// of its filters, including the image filters, which it can not
// decode (returning an error).
func (f *File) Decode(s *Stream) ([]byte, error) {
	data, filter, _, err := f.decodeStream(s)
	if err == nil && filter != "" {
		err = fmt.Errorf("pdf: can not decode image filter %s", filter)
	}
	return data, err
}

// decodeRaw decodes an xref stream, which is never encrypted.
func (f *File) decodeRaw(s *Stream) ([]byte, error) {
	c := f.crypt
	f.crypt = nil
	data, err := f.Decode(s)
	f.crypt = c
	return data, err
}

// decodeStream decodes the data of a stream up to its image filter,
// if any, which is returned with its parameters.
func (f *File) decodeStream(s *Stream) ([]byte, Name, Dict, error) {
	data := s.Raw
	if f.crypt != nil && s.Dict["Type"] != Name("XRef") {
		data = f.crypt.decryptStream(s, data)
	}
	var filters []Name
	var parms []Dict
	switch x := f.Resolve(s.Dict["Filter"]).(type) {
	case Name:
		filters = []Name{x}
	case Array:
		for _, v := range x {
			if n, ok := f.Resolve(v).(Name); ok {
				filters = append(filters, n)
			}
		}
	}
	dp := s.Dict["DecodeParms"]
	if dp == nil {
		dp = s.Dict["DP"]
	}
	switch x := f.Resolve(dp).(type) {
	case Dict:
		parms = []Dict{x}
	case Array:
		for _, v := range x {
			d, _ := f.Resolve(v).(Dict)
			parms = append(parms, d)
		}
	}
	for i, flt := range filters {
		var p Dict
		if i < len(parms) {
			p = parms[i]
		}
		if imageFilters[flt] {
			return data, flt, p, nil
		}
		var err error
		data, err = decodeFilter(data, flt, p)
		if err != nil {
			return data, "", nil, err
		}
	}
	return data, "", nil, nil
}

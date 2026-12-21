// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"fmt"
	"strconv"
)

// Object is a PDF object: nil (null), bool, int, float64, [Name],
// [String], [Array], [Dict], [*Stream], or [Ref] (an indirect
// reference, resolved with [File.Resolve]). The operators of content
// streams are [Keyword]s.
type Object any

// Name is a PDF name object, without its leading slash.
type Name string

// String is a PDF string object, as its raw bytes.
type String string

// Keyword is a bare keyword, such as an operator of a content stream,
// or true, false, null, obj, R, stream (which the parser handles).
type Keyword string

// Array is a PDF array object.
type Array []Object

// Dict is a PDF dictionary object.
type Dict map[Name]Object

// Ref is an indirect reference to an object, by its object number
// and generation.
type Ref struct {
	Num, Gen int
}

func (r Ref) String() string {
	return strconv.Itoa(r.Num) + " " + strconv.Itoa(r.Gen) + " R"
}

// Stream is a PDF stream object: its dictionary and its raw (encoded)
// data. Use [File.Decode] for its decoded data.
type Stream struct {
	Dict Dict

	// Raw is the encoded data of the stream.
	Raw []byte

	// ref is the reference of the stream object, for decryption.
	ref Ref
}

// Float returns the number value of the given object, and whether it
// is a number.
func Float(o Object) (float64, bool) {
	switch x := o.(type) {
	case int:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

// Int returns the integer value of the given object, and whether it
// is a number.
func Int(o Object) (int, bool) {
	switch x := o.(type) {
	case int:
		return x, true
	case float64:
		return int(x), true
	}
	return 0, false
}

func (d Dict) String() string {
	return fmt.Sprintf("%v", map[Name]Object(d))
}

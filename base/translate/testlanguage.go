// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package translate

import (
	"regexp"
	"strings"
)

// testLetters are the letters with accents of the [TestLanguage].
var testLetters = strings.NewReplacer(
	"a", "á", "c", "ç", "e", "é", "g", "ğ", "i", "í", "l", "ł", "n", "ñ",
	"o", "ö", "s", "š", "u", "ü", "y", "ý", "z", "ž",
	"A", "Å", "C", "Ç", "D", "Ð", "E", "É", "G", "Ğ", "I", "Î", "L", "Ł",
	"N", "Ñ", "O", "Ö", "S", "Š", "U", "Û", "Y", "Ý", "Z", "Ž")

// testKeep are the parts of a text that are not changed in the
// [TestLanguage]: HTML tags and entities, and formatting verbs.
var testKeep = regexp.MustCompile(`<[^<>]*>|&#?\w+;|%[-+# 0]*(?:\[\d+\])?[\d.*]*[a-zA-Z%]`)

// testText returns the given text in the [TestLanguage].
func testText(text string) string {
	b := &strings.Builder{}
	b.WriteString("[")
	pos, letters := 0, 0
	add := func(s string) {
		letters += len(s)
		testLetters.WriteString(b, s)
	}
	for _, r := range testKeep.FindAllStringIndex(text, -1) {
		add(text[pos:r[0]])
		b.WriteString(text[r[0]:r[1]])
		pos = r[1]
	}
	add(text[pos:])
	// translations are about a third longer than English
	if n := (letters + 2) / 3; n > 0 {
		b.WriteString(" ")
		b.WriteString(strings.Repeat("~", n))
	}
	b.WriteString("]")
	return b.String()
}

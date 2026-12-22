// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textindex

import (
	"strings"
	"unicode"
)

// Language has the rules of a language for the words of an [Index]. Use
// [AddLanguage] to add one, and [LanguageFor] to get one. The package has
// those of English; other languages work without any, with words that only
// match in the same form, or by how they start.
type Language struct {

	// Tag is the BCP 47 language tag of the language, such as "en".
	Tag string

	// Stem returns the stem of the given word in lower case, which is the
	// same for the different forms of a word, as connect for connected and
	// connection. If it is nil, words are not stemmed.
	Stem func(word string) string

	// StopWords are the words, in lower case, that are not indexed and are
	// ignored in searches, because they are too common to be useful.
	StopWords map[string]bool

	// Words returns the words of the given text, in order. If it is nil,
	// they are its [SplitWords]. Languages that are written without spaces
	// between words can find them in a better way, but search.js always
	// uses the same way as SplitWords.
	Words func(text string) []Word
}

// languages are the languages of [AddLanguage], by their tags in lower case.
var languages = map[string]*Language{}

// AddLanguage adds the given language, for [LanguageFor], replacing any
// with the same [Language.Tag]. It must be called before the language is used,
// typically in the init function of a package with the rules of the
// language, so that only apps that import it have them.
func AddLanguage(lang *Language) {
	languages[strings.ToLower(lang.Tag)] = lang
}

// LanguageFor returns the language with the given BCP 47 language tag, or else
// that of the tag without its last parts, such as "pt" for "pt-BR". If there is
// none, it returns one with only the tag, which has no rules.
func LanguageFor(tag string) *Language {
	for t := strings.ToLower(strings.ReplaceAll(tag, "_", "-")); t != ""; {
		if lang, ok := languages[t]; ok {
			return lang
		}
		t = t[:max(strings.LastIndexByte(t, '-'), 0)]
	}
	return &Language{Tag: tag}
}

// Word is a word in a text.
type Word struct {

	// Word is the word, in lower case.
	Word string

	// Start and End are the range of bytes of the word in the text.
	Start, End int
}

// SplitWords returns the words of the given text, in lower case: its runs of
// letters, digits, and underscores, and each character of Chinese and
// Japanese, which have no spaces between words. An s after an apostrophe
// is left out, as in user's. It is the default for [Language.Words].
func SplitWords(text string) []Word {
	var ws []Word
	start := -1
	add := func(end int) {
		if start < 0 {
			return
		}
		w := Word{strings.ToLower(text[start:end]), start, end}
		start = -1
		if w.Word == "s" && len(ws) > 0 {
			if between := text[ws[len(ws)-1].End:w.Start]; between == "'" || between == "\u2019" {
				return
			}
		}
		ws = append(ws, w)
	}
	for i, r := range text {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana):
			add(i)
			start = i
			add(i + len(string(r)))
		case r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || (start >= 0 && unicode.IsMark(r)):
			if start < 0 {
				start = i
			}
		default:
			add(i)
		}
	}
	add(len(text))
	return ws
}

// words returns the words of the given text (see [Language.Words]).
func (lang *Language) words(text string) []Word {
	if lang.Words == nil {
		return SplitWords(text)
	}
	return lang.Words(text)
}

// stem returns the stem of the given word (see [Language.Stem]).
func (lang *Language) stem(word string) string {
	if lang.Stem == nil {
		return word
	}
	return lang.Stem(word)
}

// term returns the term for the given word: its stem, or "" if it is not
// indexed, as it is one of the [Language.StopWords].
func (lang *Language) term(word string) string {
	if lang.StopWords[word] {
		return ""
	}
	return lang.stem(word)
}

// Terms returns the terms of the given text that are indexed: the stems
// of its words, other than the [Language.StopWords].
func (lang *Language) Terms(text string) []string {
	var ts []string
	for _, w := range lang.words(text) {
		if t := lang.term(w.Word); t != "" {
			ts = append(ts, t)
		}
	}
	return ts
}

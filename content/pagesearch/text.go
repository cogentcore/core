// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pagesearch

import (
	"html"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// word is a word in a text.
type word struct {

	// word is the word, in lower case.
	word string

	// start and end are the range of bytes of the word in the text.
	start, end int
}

// words returns the words of the given text, in lower case: its runs of
// letters, digits, and underscores, without a possessive 's, and each
// character of the languages without spaces between words.
func words(text string) []word {
	var ws []word
	start := -1
	add := func(end int) {
		if start < 0 {
			return
		}
		w := strings.ToLower(text[start:end])
		if w == "s" && len(ws) > 0 && isApostrophe(text[ws[len(ws)-1].end:start]) {
			start = -1
			return
		}
		ws = append(ws, word{w, start, end})
		start = -1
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

// Words returns the words of the given text, in lower case (see [Terms]).
func Words(text string) []string {
	var res []string
	for _, w := range words(text) {
		res = append(res, w.word)
	}
	return res
}

// isApostrophe returns whether the given text is an apostrophe.
func isApostrophe(s string) bool {
	return s == "'" || s == "\u2019"
}

// stopWords are the common English words that are not indexed.
var stopWords = func() map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq("a an and are as at be but by for if in into is it its no not of on or " +
		"such that the their then there these they this to was will with") {
		m[w] = true
	}
	return m
}()

// term returns the term for the given word, or "" if it is not indexed:
// a common word, or a single letter or digit.
func term(w string) string {
	if stopWords[w] || (len(w) == 1 && w[0] < 0x80) {
		return ""
	}
	return Stem(w)
}

// Terms returns the terms of the given text that are indexed: the stems
// (see [Stem]) of its words in lower case, other than common words and
// single letters.
func Terms(text string) []string {
	var ts []string
	for _, w := range words(text) {
		if t := term(w.word); t != "" {
			ts = append(ts, t)
		}
	}
	return ts
}

// queryTerm is a term of a [query].
type queryTerm struct {

	// term is the term, and word the word that it is the stem of.
	term, word string

	// prefix is whether words that start with the word match.
	prefix bool
}

// query is a parsed search (see [Index.Search]).
type query struct {

	// terms are the terms that must match.
	terms []queryTerm

	// phrases are the words of the phrases that must match, and exclude
	// those of the words and phrases that must not, as [query.key] has them.
	phrases, exclude [][]string

	// matchCase is whether words only match exactly, with the same case.
	// Each word that must match is then also a phrase.
	matchCase bool

	// openWord is the last word of the last phrase if it has no closing
	// quote, as it is typed, so that it can be the start of a word.
	openWord string
}

// key returns what is compared for the given word of the given text in a
// phrase: its stem, or the word as it is written for [query.matchCase].
func (q *query) key(text string, w word) string {
	if q.matchCase {
		return text[w.start:w.end]
	}
	return Stem(w.word)
}

// keys returns the keys (see [query.key]) of the words of the given text.
func (q *query) keys(text string) []string {
	var ks []string
	for _, w := range words(text) {
		ks = append(ks, q.key(text, w))
	}
	return ks
}

// matchWord returns whether the given word of the given text is one of those
// of the query, for [query.matchCase].
func (q *query) matchWord(text string, w word) bool {
	k := q.key(text, w)
	for i, p := range q.phrases {
		if slices.Contains(p, k) || (i == len(q.phrases)-1 && q.openWord != "" && strings.HasPrefix(k, q.openWord)) {
			return true
		}
	}
	return false
}

// parseQuery returns the query for the given search.
func parseQuery(search string, matchCase bool) *query {
	q := &query{matchCase: matchCase}
	add := func(s string, phrase, not, last bool) {
		ws := words(s)
		keys := q.keys(s)
		switch {
		case len(ws) == 0:
			return
		case not:
			q.exclude = append(q.exclude, keys)
			return
		case phrase:
			q.phrases = append(q.phrases, keys)
			if last {
				q.openWord = ws[len(ws)-1].word
				if matchCase {
					q.openWord = keys[len(keys)-1]
				}
			}
		}
		for i, w := range ws {
			if t := term(w.word); t != "" {
				q.terms = append(q.terms, queryTerm{term: t, word: w.word, prefix: last && i == len(ws)-1})
				if matchCase && !phrase {
					q.phrases = append(q.phrases, keys[i:i+1])
					if last && i == len(ws)-1 {
						q.openWord = keys[i]
					}
				}
			}
		}
	}
	for search != "" {
		search = strings.TrimLeftFunc(search, unicode.IsSpace)
		rest, not := strings.CutPrefix(search, "-")
		if s, ok := strings.CutPrefix(rest, `"`); ok {
			var closed bool
			s, search, closed = strings.Cut(s, `"`)
			add(s, true, not, !closed)
			continue
		}
		end := strings.IndexFunc(rest, func(r rune) bool { return unicode.IsSpace(r) || r == '"' })
		if end < 0 {
			add(rest, false, not, true)
			break
		}
		add(rest[:end], false, not, false)
		search = rest[end:]
	}
	return q
}

// The sizes of a [snippet], in bytes: of the text in it, and
// of that before the first matching word.
const (
	snippetSize   = 180
	snippetBefore = 50
)

// snippet returns the part of the given text with the most of the given
// terms, or its start, as HTML with the words of the terms in <b> elements.
// If q is not nil, only the words that match its case are.
func snippet(text string, terms map[string]bool, q *query) string {
	ws := words(text)
	var matches []int // the indexes of the words that match
	for i, w := range ws {
		if t := term(w.word); t != "" && terms[t] && (q == nil || !q.matchCase || q.matchWord(text, w)) {
			matches = append(matches, i)
		}
	}

	// The part starts before the first match of those that fit in it with the
	// most different terms.
	start := 0
	bestCount := 0
	for i, m := range matches {
		seen := map[string]bool{}
		for _, m2 := range matches[i:] {
			if ws[m2].end > ws[m].start+snippetSize-snippetBefore {
				break
			}
			seen[term(ws[m2].word)] = true
		}
		if len(seen) > bestCount {
			bestCount = len(seen)
			start = ws[m].start
		}
	}
	if start <= snippetBefore || len(text) <= snippetSize {
		start = 0
	} else {
		for _, w := range ws { // from the start of a word
			if w.start >= start-snippetBefore {
				start = w.start
				break
			}
		}
	}
	end := len(text)
	if end > start+snippetSize {
		for _, w := range ws { // to the end of a word
			if w.end > start+snippetSize {
				break
			}
			end = w.end
		}
		if end == len(text) || end <= start { // a very long word
			end = start + len(strings.ToValidUTF8(text[start:start+snippetSize], ""))
		}
	}

	var b strings.Builder
	if start > 0 {
		b.WriteString("…")
	}
	pos := start
	for _, m := range matches {
		w := ws[m]
		if w.start < start || w.end > end {
			continue
		}
		b.WriteString(html.EscapeString(text[pos:w.start]))
		b.WriteString("<b>" + html.EscapeString(text[w.start:w.end]) + "</b>")
		pos = w.end
	}
	b.WriteString(html.EscapeString(text[pos:end]))
	if end < len(text) {
		b.WriteString("…")
	}
	return b.String()
}

// Match is a match of a word in a text, as a range of its runes.
type Match struct {
	Start, End int
}

// Matches returns the words in the given text that match those of the given
// search (see [Index.Search]), as for highlighting them.
func Matches(text, search string, matchCase bool) []Match {
	q := parseQuery(search, matchCase)
	var res []Match
	pos, n := 0, 0 // the bytes and runes of the text so far
	runes := func(end int) int {
		n += utf8.RuneCountInString(text[pos:end])
		pos = end
		return n
	}
	for _, w := range words(text) {
		t := term(w.word)
		if t == "" || !slices.ContainsFunc(q.terms, func(qt queryTerm) bool {
			return t == qt.term || (qt.prefix && strings.HasPrefix(w.word, qt.word))
		}) || (matchCase && !q.matchWord(text, w)) {
			continue
		}
		start := runes(w.start)
		res = append(res, Match{start, runes(w.end)})
	}
	return res
}

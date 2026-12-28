// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package textindex provides a full-text search index of a set of documents,
// by their sections, such as the pages of a website. The words are found in any
// of their forms, by the rules of the [Language] of the index. It is made at
// once, in memory, and is compact when encoded as JSON, and fast to load, for
// the web, where it can be downloaded when it is first needed.
//
// The search.js file of the web package of the core build tool searches
// the same index in the same way, for web pages without an app.
package textindex

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Index is a full-text search index of the sections of documents. Make it with
// [NewIndex] and [Index.AddDoc], and call [Index.Finish] before it is
// searched or saved.
type Index struct {

	// Language is the language of the documents, as a BCP 47 language tag
	// (such as "en" or "pt-BR"; see [LanguageFor]).
	Language string

	// Docs are the documents.
	Docs []Doc

	// Sections are the sections of the documents, in order.
	Sections []Section

	// Terms are all of the terms in the sections (see [Language.Terms]), sorted.
	Terms []string

	// Postings have the sections that each of the [Index.Terms] is in: their
	// indexes, each minus the one before it, separated by spaces, and each
	// followed by a colon and the weight of the term in it if it is not 1.
	// They are strings because each is only decoded when it is searched for.
	Postings []string

	// Forms are the words in the sections that differ from their terms, so
	// that search.js can find the term of a word without the rules of the
	// [Language]. Each line has a term and then its words, separated by
	// spaces. The first line has no term, and has all of the
	// [Language.StopWords]. It is one string so that it is fast to load
	// where it is not used.
	Forms string `json:",omitempty"`

	// postings are the weights of the terms in each section, while indexing.
	postings map[string][]posting

	// words are the terms of the words in the sections, while indexing.
	words map[string]string

	// meanLen is the mean of [Section.Len].
	meanLen float64

	// language is the rules for the Language (see [Index.lang]).
	language *Language
}

// Doc is a document in an [Index].
type Doc struct {

	// Name is the name of the document.
	Name string

	// URL is the URL or path of the document, which identifies it.
	URL string
}

// Section is a section of a document in an [Index]: a heading and the text
// up to the next one, or the text before the first heading.
type Section struct {

	// Doc is the index of the document in [Index.Docs].
	Doc int

	// Heading is the text of the heading, or "" for the start of the document.
	Heading string `json:",omitempty"`

	// ID identifies the heading in the document, as its HTML id does.
	ID string `json:",omitempty"`

	// Text is the text of the section, without its heading.
	Text string

	// Len is the number of terms in the section.
	Len int
}

// posting is the weight of a term in a section.
type posting struct {
	section, weight int
}

// The weights of the terms in the names of documents and in headings,
// relative to those in text.
const (
	// nameWeight is that of the name of the document in its first section.
	nameWeight = 12

	// docWeight is that of the name of the document in its other sections,
	// so that they are found by it with words that are in them.
	docWeight = 2

	// headingWeight is that of the heading of a section.
	headingWeight = 6
)

// NewIndex returns a new empty index for documents in the given
// language (see [Index.Language]).
func NewIndex(language string) *Index {
	return &Index{Language: language, postings: map[string][]posting{}, words: map[string]string{}}
}

// lang returns the rules for the [Index.Language].
func (ix *Index) lang() *Language {
	if ix.language == nil {
		ix.language = LanguageFor(ix.Language)
	}
	return ix.language
}

// addTerms returns the [Language.Terms] of the given text,
// adding its words to the index.
func (ix *Index) addTerms(text string) []string {
	lang := ix.lang()
	var ts []string
	for _, w := range lang.words(text) {
		t, ok := ix.words[w.Word]
		if !ok {
			t = lang.term(w.Word)
			ix.words[w.Word] = t
		}
		if t != "" {
			ts = append(ts, t)
		}
	}
	return ts
}

// AddDoc adds the document with the given name and URL, and the given
// sections, of which the [Section.Doc] and [Section.Len] are set here.
func (ix *Index) AddDoc(name, url string, sections []Section) {
	doc := len(ix.Docs)
	ix.Docs = append(ix.Docs, Doc{Name: name, URL: url})
	if len(sections) == 0 || sections[0].Heading != "" {
		sections = append([]Section{{}}, sections...) // the document is found by its name
	}
	for i, sec := range sections {
		weights := map[string]int{}
		for _, t := range ix.addTerms(sec.Text) {
			weights[t]++
			sec.Len++
		}
		for _, t := range ix.addTerms(sec.Heading) {
			weights[t] += headingWeight
			sec.Len++
		}
		nw := docWeight
		if i == 0 {
			nw = nameWeight
		}
		for _, t := range ix.addTerms(name) {
			weights[t] += nw
			sec.Len++
		}
		sec.Doc = doc
		for t, w := range weights {
			ix.postings[t] = append(ix.postings[t], posting{len(ix.Sections), w})
		}
		ix.Sections = append(ix.Sections, sec)
	}
}

// Finish makes the terms of the index from the documents that were added.
func (ix *Index) Finish() {
	ix.Terms = make([]string, 0, len(ix.postings))
	for t := range ix.postings {
		ix.Terms = append(ix.Terms, t)
	}
	slices.Sort(ix.Terms)
	ix.Postings = make([]string, len(ix.Terms))
	for i, t := range ix.Terms {
		var b strings.Builder
		last := 0
		for _, p := range ix.postings[t] {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strconv.Itoa(p.section - last))
			if p.weight != 1 {
				b.WriteByte(':')
				b.WriteString(strconv.Itoa(p.weight))
			}
			last = p.section
		}
		ix.Postings[i] = b.String()
	}
	ix.Forms = ix.encodeForms()
	ix.postings, ix.words = nil, nil
}

// encodeForms returns the [Index.Forms] for the words of the index.
func (ix *Index) encodeForms() string {
	forms := map[string][]string{}
	for w, t := range ix.words {
		if t != w && t != "" {
			forms[t] = append(forms[t], w)
		}
	}
	for w := range ix.lang().StopWords {
		forms[""] = append(forms[""], w)
	}
	var b strings.Builder
	for i, t := range slices.Sorted(maps.Keys(forms)) {
		if i > 0 {
			b.WriteByte('\n')
		}
		slices.Sort(forms[t])
		b.WriteString(t + " " + strings.Join(forms[t], " "))
	}
	return b.String()
}

// decodePostings returns the postings encoded in the given string
// (see [Index.Postings]).
func decodePostings(s string) []posting {
	var ps []posting
	last := 0
	for f := range strings.SplitSeq(s, " ") {
		sec, wt, has := strings.Cut(f, ":")
		d, err := strconv.Atoi(sec)
		if err != nil {
			continue
		}
		last += d
		p := posting{section: last, weight: 1}
		if has {
			p.weight, _ = strconv.Atoi(wt)
		}
		ps = append(ps, p)
	}
	return ps
}

// Result is a section found by [Index.Search].
type Result struct {

	// Doc is the document of the section.
	Doc *Doc

	// Section is the section.
	Section *Section

	// Score is how well the section matches the search.
	Score float64

	// Snippet is the part of the text of the section that best matches the
	// search, as HTML with the matching words in <b> elements.
	Snippet string
}

// maxDocSections is the maximum number of sections of one document in the
// results of a search, so that a long one does not hide the others.
const maxDocSections = 3

// searchHit is a section that matches a query, for [Index.Search].
type searchHit struct {
	section int
	score   float64
}

// Search returns the sections that match the given search, the best first,
// up to the given maximum number. All of the words of the search must be in
// the section, or else in the document, of which the best section is then found.
// Words match other forms of them (running and run), and the last word, as it
// is typed, matches the words that start with it. A "phrase in quotes" must
// be in the section, and a word or phrase with a - before it must not be.
// Common words, such as the, are ignored. If matchCase, words only match
// exactly as they are written, with the same case, and must all be in the section.
func (ix *Index) Search(search string, limit int, matchCase bool) []Result {
	q := ix.lang().parseQuery(search, matchCase)
	if len(q.terms) == 0 || len(ix.Sections) == 0 {
		return nil
	}
	if ix.meanLen == 0 {
		n := 0
		for i := range ix.Sections {
			n += ix.Sections[i].Len
		}
		ix.meanLen = max(float64(n)/float64(len(ix.Sections)), 1)
	}

	// The score of each section is the sum of those of the words in it. The
	// words found in each section, and in each document, are sets of bits.
	scores := map[int]float64{}
	found := map[int]uint64{}
	docFound := map[int]uint64{}
	shown := map[string]bool{} // the terms shown in the snippets
	q.terms = q.terms[:min(len(q.terms), 64)]
	for qi, qt := range q.terms {
		best := map[int]float64{}
		for ti, exact := range ix.matchTerms(qt) {
			shown[ix.Terms[ti]] = true
			ps := decodePostings(ix.Postings[ti])
			idf := math.Log(1 + (float64(len(ix.Sections)-len(ps))+0.5)/(float64(len(ps))+0.5))
			if !exact {
				idf /= 2
			}
			for _, p := range ps {
				best[p.section] = max(best[p.section], idf*ix.termWeight(p))
			}
		}
		for si, s := range best {
			scores[si] += s
			found[si] |= 1 << qi
			docFound[ix.Sections[si].Doc] |= 1 << qi
		}
	}
	all := ^uint64(0) >> (64 - len(q.terms))
	hasAll := map[int]bool{} // the documents with a section with all of the words
	for si, f := range found {
		if f == all {
			hasAll[ix.Sections[si].Doc] = true
		}
	}

	var hits []searchHit
	for si, s := range scores {
		doc := ix.Sections[si].Doc
		if docFound[doc] != all || (hasAll[doc] && found[si] != all) || !ix.matchPhrases(si, q) {
			continue
		}
		if !hasAll[doc] {
			s /= 2
		}
		hits = append(hits, searchHit{si, s})
	}
	slices.SortFunc(hits, func(a, b searchHit) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.section, b.section))
	})

	var res []Result
	docHits := map[int]int{}
	for _, h := range hits {
		if len(res) >= limit {
			break
		}
		sec := &ix.Sections[h.section]
		n := docHits[sec.Doc]
		if n >= maxDocSections || (n > 0 && !hasAll[sec.Doc]) {
			continue
		}
		docHits[sec.Doc]++
		res = append(res, Result{Doc: &ix.Docs[sec.Doc], Section: sec, Score: h.score, Snippet: q.snippet(sec.Text, shown)})
	}
	return res
}

// termWeight returns the BM25 weight of a term with the given posting,
// which grows less with each more of it, and is less in a longer section.
func (ix *Index) termWeight(p posting) float64 {
	const k, b = 1.2, 0.5
	w := float64(p.weight)
	return w * (k + 1) / (w + k*(1-b+b*float64(ix.Sections[p.section].Len)/ix.meanLen))
}

// matchTerms returns the indexes of the terms that match the given one of
// a query, with whether each is the term itself and not a longer one.
func (ix *Index) matchTerms(qt queryTerm) map[int]bool {
	res := map[int]bool{}
	i, ok := slices.BinarySearch(ix.Terms, qt.term)
	if ok {
		res[i] = true
	}
	if !qt.prefix {
		return res
	}
	for _, pre := range []string{qt.word, qt.term} {
		if len(pre) < 2 {
			continue
		}
		i, _ := slices.BinarySearch(ix.Terms, pre)
		for ; i < len(ix.Terms) && strings.HasPrefix(ix.Terms[i], pre); i++ {
			if _, has := res[i]; !has {
				res[i] = false
			}
		}
	}
	// The start of a word can be longer than its term, as in configuri,
	// which is not found until it is configuring, with the term configur.
	for n := len(qt.word) - 1; len(res) == 0 && n >= 4 && n >= len(qt.word)-4; n-- {
		if i, ok := slices.BinarySearch(ix.Terms, qt.word[:n]); ok {
			res[i] = false
		}
	}
	return res
}

// matchPhrases returns whether the section with the given index has all of
// the phrases of the query, and none of its excluded ones.
func (ix *Index) matchPhrases(section int, q *query) bool {
	if len(q.phrases) == 0 && len(q.exclude) == 0 {
		return true
	}
	sec := &ix.Sections[section]
	texts := [][]string{q.keys(sec.Text), q.keys(sec.Heading), q.keys(ix.Docs[sec.Doc].Name)}
	// has returns whether the section has the given phrase, of which the last
	// word can be the start of one if it is prefix, as it is typed.
	has := func(phrase []string, prefix string) bool {
		n := len(phrase) - 1
		for _, keys := range texts {
			for i := range len(keys) - n {
				last := keys[i+n]
				if slices.Equal(keys[i:i+n], phrase[:n]) && (last == phrase[n] || (prefix != "" && strings.HasPrefix(last, prefix))) {
					return true
				}
			}
		}
		return false
	}
	for i, p := range q.phrases {
		prefix := ""
		if i == len(q.phrases)-1 {
			prefix = q.openWord
		}
		if !has(p, prefix) {
			return false
		}
	}
	return !slices.ContainsFunc(q.exclude, func(p []string) bool { return has(p, "") })
}

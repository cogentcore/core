// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pagesearch provides a full-text search index of the pages of a
// website or app made with the content package, by the sections of the pages.
// The index is compact when encoded as JSON, and fast to load, for the web,
// where it is downloaded when it is first needed. The search.js file of
// the web package of the core build tool searches the same index in the same
// way, for pages without the app.
package pagesearch

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Filename is the name of the JSON file of the [Index] of a website,
// in its root directory.
const Filename = "search.json"

// Index is a full-text search index of the sections of pages. Make it with
// [NewIndex] and [Index.AddPage], and call [Index.Finish] before it is
// searched or saved.
type Index struct {

	// Pages are the pages.
	Pages []Page

	// Sections are the sections of the pages, in order.
	Sections []Section

	// Terms are all of the terms in the sections (see [Terms]), sorted.
	Terms []string

	// Postings have the sections that each of the [Index.Terms] is in: their
	// indexes, each minus the one before it, separated by spaces, and each
	// followed by a colon and the weight of the term in it if it is not 1.
	// They are strings because each is only decoded when it is searched for.
	Postings []string

	// postings are the weights of the terms in each section, while indexing.
	postings map[string][]posting

	// meanLen is the mean of [Section.Len].
	meanLen float64
}

// Page is a page in an [Index].
type Page struct {

	// Name is the name of the page.
	Name string

	// URL is the URL of the page, relative to the root of the website.
	URL string
}

// Section is a section of a page in an [Index]: a heading and the text up
// to the next one, or the text before the first heading.
type Section struct {

	// Page is the index of the page in [Index.Pages].
	Page int

	// Heading is the text of the heading, or "" for the start of the page.
	Heading string `json:",omitempty"`

	// ID is the HTML id of the heading.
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

// The weights of the terms in the names of pages and in headings,
// relative to those in text.
const (
	// nameWeight is that of the name of the page in its first section.
	nameWeight = 12

	// pageWeight is that of the name of the page in its other sections,
	// so that they are found by it with words that are in them.
	pageWeight = 2

	// headingWeight is that of the heading of a section.
	headingWeight = 6
)

// NewIndex returns a new empty index.
func NewIndex() *Index {
	return &Index{postings: map[string][]posting{}}
}

// AddPage adds the page with the given name and URL, and the given
// sections, of which the [Section.Page] and [Section.Len] are set here
// (see [HTMLSections]).
func (ix *Index) AddPage(name, url string, sections []Section) {
	page := len(ix.Pages)
	ix.Pages = append(ix.Pages, Page{Name: name, URL: url})
	if len(sections) == 0 || sections[0].Heading != "" {
		sections = append([]Section{{}}, sections...) // the page is found by its name
	}
	for i, sec := range sections {
		weights := map[string]int{}
		for _, t := range Terms(sec.Text) {
			weights[t]++
			sec.Len++
		}
		for _, t := range Terms(sec.Heading) {
			weights[t] += headingWeight
			sec.Len++
		}
		nw := pageWeight
		if i == 0 {
			nw = nameWeight
		}
		for _, t := range Terms(name) {
			weights[t] += nw
			sec.Len++
		}
		sec.Page = page
		for t, w := range weights {
			ix.postings[t] = append(ix.postings[t], posting{len(ix.Sections), w})
		}
		ix.Sections = append(ix.Sections, sec)
	}
}

// Finish makes the terms of the index from the pages that were added.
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
	ix.postings = nil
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

	// Page is the page of the section.
	Page *Page

	// Section is the section.
	Section *Section

	// Score is how well the section matches the search.
	Score float64

	// Snippet is the part of the text of the section that best matches the
	// search, as HTML with the matching words in <b> elements.
	Snippet string
}

// maxPageSections is the maximum number of sections of one page in the
// results of a search, so that a long page does not hide the others.
const maxPageSections = 3

// Search returns the sections that match the given search, the best first,
// up to the given maximum number. All of the words of the search must be in
// the section, or else in the page, of which the best section is then found.
// Words match other forms of them (running and run), and the last word, as it
// is typed, matches the words that start with it. A "phrase in quotes" must
// be in the section, and a word or phrase with a - before it must not be.
// Common words, such as the, are ignored. If matchCase, words only match
// exactly as they are written, with the same case, and must all be in the section.
func (ix *Index) Search(search string, limit int, matchCase bool) []Result {
	q := parseQuery(search, matchCase)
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
	// words found in each section, and in each page, are sets of bits.
	scores := map[int]float64{}
	found := map[int]uint64{}
	pageFound := map[int]uint64{}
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
			pageFound[ix.Sections[si].Page] |= 1 << qi
		}
	}
	all := ^uint64(0) >> (64 - len(q.terms))
	hasAll := map[int]bool{} // the pages with a section with all of the words
	for si, f := range found {
		if f == all {
			hasAll[ix.Sections[si].Page] = true
		}
	}

	type hit struct {
		section int
		score   float64
	}
	var hits []hit
	for si, s := range scores {
		page := ix.Sections[si].Page
		if pageFound[page] != all || (hasAll[page] && found[si] != all) || !ix.matchPhrases(si, q) {
			continue
		}
		if !hasAll[page] {
			s /= 2
		}
		hits = append(hits, hit{si, s})
	}
	slices.SortFunc(hits, func(a, b hit) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.section, b.section))
	})

	var res []Result
	pageHits := map[int]int{}
	for _, h := range hits {
		if len(res) >= limit {
			break
		}
		sec := &ix.Sections[h.section]
		n := pageHits[sec.Page]
		if n >= maxPageSections || (n > 0 && !hasAll[sec.Page]) {
			continue
		}
		pageHits[sec.Page]++
		res = append(res, Result{Page: &ix.Pages[sec.Page], Section: sec, Score: h.score, Snippet: snippet(sec.Text, shown, q)})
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
	texts := [][]string{q.keys(sec.Text), q.keys(sec.Heading), q.keys(ix.Pages[sec.Page].Name)}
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

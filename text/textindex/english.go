// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textindex

import "strings"

func init() {
	AddLanguage(&Language{Tag: "en", Stem: stemEnglish, StopWords: englishStopWords(), Words: englishWords})
}

// englishStopWords returns the common English words that are not indexed,
// with the single letters and digits.
func englishStopWords() map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq("a an and are as at be but by for if in into is it its no not of on or " +
		"such that the their then there these they this to was will with") {
		m[w] = true
	}
	for _, c := range "abcdefghijklmnopqrstuvwxyz0123456789_" {
		m[string(c)] = true
	}
	return m
}

// englishWords returns the [SplitWords] of the given text,
// without a possessive 's.
func englishWords(text string) []Word {
	ws := SplitWords(text)
	res := ws[:0]
	for _, w := range ws {
		if w.Word == "s" && len(res) > 0 {
			if between := text[res[len(res)-1].End:w.Start]; between == "'" || between == "\u2019" {
				continue
			}
		}
		res = append(res, w)
	}
	return res
}

// stemEnglish returns the stem of the given English word, in lower case, with the
// Porter stemming algorithm (M. F. Porter, 1980, An algorithm for suffix
// stripping), so that different forms of a word are the same term, as connect
// for connected and connection. Words of one or two letters, and words with
// other than ASCII letters, are not changed.
func stemEnglish(w string) string {
	if len(w) <= 2 {
		return w
	}
	for i := range len(w) {
		if w[i] < 'a' || w[i] > 'z' {
			return w
		}
	}

	// step 1a: plurals
	switch {
	case strings.HasSuffix(w, "sses"), strings.HasSuffix(w, "ies"):
		w = w[:len(w)-2]
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		w = w[:len(w)-1]
	}

	// step 1b: -ed and -ing
	if s, ok := strings.CutSuffix(w, "eed"); ok {
		if measure(s) > 0 {
			w = s + "ee"
		}
	} else {
		s, ok := strings.CutSuffix(w, "ed")
		if !ok {
			s, ok = strings.CutSuffix(w, "ing")
		}
		if ok && hasVowel(s) {
			w = s
			switch {
			case strings.HasSuffix(w, "at"), strings.HasSuffix(w, "bl"), strings.HasSuffix(w, "iz"):
				w += "e"
			case endsDouble(w) && !strings.ContainsAny(w[len(w)-1:], "lsz"):
				w = w[:len(w)-1]
			case measure(w) == 1 && endsCVC(w):
				w += "e"
			}
		}
	}

	// step 1c: -y
	if s, ok := strings.CutSuffix(w, "y"); ok && hasVowel(s) {
		w = s + "i"
	}

	w = replaceSuffix(w, stemStep2, 0)
	w = replaceSuffix(w, stemStep3, 0)

	// step 4: the other suffixes of long words
	for _, suf := range stemStep4 {
		s, ok := strings.CutSuffix(w, suf)
		if !ok {
			continue
		}
		if measure(s) > 1 && (suf != "ion" || strings.HasSuffix(s, "s") || strings.HasSuffix(s, "t")) {
			w = s
		}
		break
	}

	// step 5: a final -e and -ll
	if s, ok := strings.CutSuffix(w, "e"); ok {
		if m := measure(s); m > 1 || (m == 1 && !endsCVC(s)) {
			w = s
		}
	}
	if strings.HasSuffix(w, "ll") && measure(w) > 1 {
		w = w[:len(w)-1]
	}
	return w
}

// stemStep2 and stemStep3 are the suffixes of those steps of the stemming
// algorithm, each followed by the one that replaces it. A suffix is before
// those that it ends with.
var (
	stemStep2 = []string{"ational", "ate", "tional", "tion", "enci", "ence", "anci", "ance", "izer", "ize",
		"abli", "able", "alli", "al", "entli", "ent", "eli", "e", "ousli", "ous", "ization", "ize",
		"ation", "ate", "ator", "ate", "alism", "al", "iveness", "ive", "fulness", "ful",
		"ousness", "ous", "aliti", "al", "iviti", "ive", "biliti", "ble"}
	stemStep3 = []string{"icate", "ic", "ative", "", "alize", "al", "iciti", "ic", "ical", "ic", "ful", "", "ness", ""}
)

// stemStep4 are the suffixes that step 4 of the stemming algorithm removes.
var stemStep4 = []string{"al", "ance", "ence", "er", "ic", "able", "ible", "ant", "ement", "ment", "ent", "ion",
	"ou", "ism", "ate", "iti", "ous", "ive", "ize"}

// replaceSuffix replaces the first of the given suffixes that the word has
// with the one after it, if the measure of the rest is more than the given one.
func replaceSuffix(w string, suffixes []string, m int) string {
	for i := 0; i < len(suffixes); i += 2 {
		if s, ok := strings.CutSuffix(w, suffixes[i]); ok {
			if measure(s) > m {
				return s + suffixes[i+1]
			}
			break
		}
	}
	return w
}

// isConsonant returns whether the letter at the given index is a consonant:
// not a vowel, nor a y after a consonant.
func isConsonant(w string, i int) bool {
	switch w[i] {
	case 'a', 'e', 'i', 'o', 'u':
		return false
	case 'y':
		return i == 0 || !isConsonant(w, i-1)
	}
	return true
}

// measure returns the number of sequences of vowels followed by
// consonants in the given word.
func measure(w string) int {
	n := 0
	for i := 1; i < len(w); i++ {
		if isConsonant(w, i) && !isConsonant(w, i-1) {
			n++
		}
	}
	return n
}

// hasVowel returns whether the given word has a vowel.
func hasVowel(w string) bool {
	for i := range len(w) {
		if !isConsonant(w, i) {
			return true
		}
	}
	return false
}

// endsDouble returns whether the given word ends with a double consonant.
func endsDouble(w string) bool {
	n := len(w)
	return n >= 2 && w[n-1] == w[n-2] && isConsonant(w, n-1)
}

// endsCVC returns whether the given word ends with a consonant, a vowel,
// and a consonant other than w, x, or y.
func endsCVC(w string) bool {
	n := len(w)
	return n >= 3 && isConsonant(w, n-3) && !isConsonant(w, n-2) && isConsonant(w, n-1) && !strings.ContainsAny(w[n-1:], "wxy")
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textindex

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStemEnglish(t *testing.T) {
	// from the examples in the paper of the algorithm
	for w, s := range map[string]string{
		"caresses": "caress", "ponies": "poni", "ties": "ti", "cats": "cat", "feed": "feed", "agreed": "agre",
		"plastered": "plaster", "bled": "bled", "motoring": "motor", "sing": "sing", "conflated": "conflat",
		"troubled": "troubl", "sized": "size", "hopping": "hop", "falling": "fall", "hissing": "hiss",
		"failing": "fail", "filing": "file", "happy": "happi", "sky": "sky", "relational": "relat",
		"conditional": "condit", "digitizer": "digit", "vietnamization": "vietnam", "predication": "predic",
		"operator": "oper", "decisiveness": "decis", "hopefulness": "hope", "formality": "formal",
		"sensibility": "sensibl", "triplicate": "triplic", "formative": "form", "electrical": "electr",
		"goodness": "good", "revival": "reviv", "allowance": "allow", "airliner": "airlin", "adjustable": "adjust",
		"replacement": "replac", "adoption": "adopt", "effective": "effect", "probate": "probat", "rate": "rate",
		"cease": "ceas", "controlling": "control", "roll": "roll", "go": "go", "x86": "x86", "naïve": "naïve",
		"running": "run", "configuration": "configur", "configured": "configur", "buttons": "button",
	} {
		assert.Equal(t, s, stemEnglish(w), w)
	}
}

func TestTerms(t *testing.T) {
	assert.Equal(t, []string{"user", "button", "core", "newbutton", "clicklisten", "don"}, LanguageFor("en-US").Terms("The user's buttons: core.NewButton(b), a ClickListener; don't"))
}

// testIndex returns an index of a few documents, saved and loaded as JSON.
func testIndex(t *testing.T) *Index {
	ix := NewIndex("en")
	ix.AddDoc("Home", "", []Section{{Text: "Welcome to the documentation, with buttons and more."}})
	ix.AddDoc("Button", "button", []Section{
		{Text: "A button is a widget that the user clicks."},
		{Heading: "Icons", ID: "icons", Text: "A button can have an icon, such as icons.Send."},
		{Heading: "Events", ID: "events", Text: "Running code when the user clicks it: configure an OnClick listener, running late."},
	})
	ix.AddDoc("Text field", "text-field", []Section{
		{Text: "A widget for editing a line of text."},
		{Heading: "Validation", ID: "validation", Text: "The text can be validated <here>."},
	})
	ix.AddDoc("Empty", "empty", nil)
	ix.Finish()
	b, err := json.Marshal(ix)
	require.NoError(t, err)
	res := &Index{}
	require.NoError(t, json.Unmarshal(b, res))
	return res
}

func TestSearch(t *testing.T) {
	ix := testIndex(t)
	search := func(s string) string {
		var res []string
		for _, r := range ix.Search(s, 10, false) {
			res = append(res, strings.TrimSuffix(r.Doc.URL+"#"+r.Section.ID, "#"))
		}
		return strings.Join(res, " ")
	}
	assert.Equal(t, "button button#icons button#events ", search("button"), "the document itself, its sections, and then others")
	assert.Equal(t, "button button#icons button#events ", search("butt"), "as it is typed")
	assert.Equal(t, "", search("butt "), "a whole word")
	assert.Equal(t, "button#events", search("runs"), "stemmed")
	assert.Equal(t, "button#events", search("configuri"), "between the stem and the word")
	assert.Equal(t, "button#icons", search("button icon"))
	assert.Equal(t, "button#icons", search("icons.Send"))
	assert.Equal(t, "button#events", search("widget listener"), "in different sections of a document")
	assert.Equal(t, "", search("validated button"), "in different documents")
	assert.Equal(t, "button#events", search(`"running late"`))
	assert.Equal(t, "", search(`"late running"`))
	assert.Equal(t, "button#events", search(`"running la`), "as it is typed")
	assert.Equal(t, "text-field", search("widget -clicks"))
	assert.Equal(t, "empty", search("empty"), "a document without text")
	assert.Equal(t, "", search("the"))
	assert.Equal(t, "", search(""))
	assert.Equal(t, "", search(" - \" "))
	assert.Len(t, ix.Search("button", 2, false), 2)

	assert.Equal(t, "The text can be <b>validated</b> &lt;here&gt;.", ix.Search("validates", 1, false)[0].Snippet)
}

func TestMatchCase(t *testing.T) {
	ix := testIndex(t)
	search := func(s string) string {
		var res []string
		for _, r := range ix.Search(s, 10, true) {
			res = append(res, r.Doc.URL+"#"+r.Section.ID+": "+r.Snippet)
		}
		return strings.Join(res, " ")
	}
	assert.Equal(t, "button#events: <b>Running</b> code when the user clicks it: configure an OnClick listener, running late.", search("Running"))
	assert.Equal(t, "button#events: Running code when the user clicks it: configure an <b>OnClick</b> listener, running late.", search("OnCl"))
	assert.Equal(t, "", search("OnCl "))
	assert.Equal(t, "", search("onclick"))
	assert.Equal(t, "", search("run "), "another form")
	assert.Equal(t, "button#icons: A button can have an icon, such as <b>icons</b>.<b>Send</b>.", search("Send icons "))
	assert.Equal(t, "", search(`"Running late"`))
	assert.Contains(t, search(`"running late"`), "button#events: ")
	assert.Contains(t, search(`user -Running`), "button#: ")
	assert.NotContains(t, search(`user -Running`), "#events")
	assert.Contains(t, search(`user -runs`), "#events")
}

func TestSnippet(t *testing.T) {
	q := &query{lang: LanguageFor("en")}
	text := strings.Repeat("filler words ", 30) + "the match is here " + strings.Repeat("and more filler ", 30)
	s := q.snippet(text, map[string]bool{"match": true})
	assert.Contains(t, s, "the <b>match</b> is here")
	assert.True(t, strings.HasPrefix(s, "…") && strings.HasSuffix(s, "…"), s)
	assert.Less(t, len(s), 220)
	long := strings.Repeat("é", 200)
	assert.Equal(t, strings.Repeat("é", 90)+"…", q.snippet(long, nil))
}

func TestMatches(t *testing.T) {
	text := "Écrit: Buttons and a button, run or -running."
	words := func(search string, matchCase bool) []string {
		var res []string
		for _, m := range NewIndex("en").Matches(text, search, matchCase) {
			res = append(res, string([]rune(text)[m.Start:m.End]))
		}
		return res
	}
	assert.Equal(t, []string{"Buttons", "button"}, words("button", false))
	assert.Equal(t, []string{"button"}, words("button ", true))
	assert.Equal(t, []string{"run", "running"}, words("runs and", false))
	assert.Equal(t, []string{"Écrit"}, words("écr", false), "the start of the last word")
	assert.Empty(t, words("-button", false))
	assert.Empty(t, words("", false))
}

func TestLanguageFor(t *testing.T) {
	assert.Equal(t, "en", LanguageFor("en").Tag)
	assert.Equal(t, "en", LanguageFor("EN_us").Tag)
	assert.Equal(t, "en", LanguageFor("en-Latn-GB").Tag)
	assert.Equal(t, "xx-YY", LanguageFor("xx-YY").Tag)
	assert.Nil(t, LanguageFor("xx-YY").Stem)
	assert.Empty(t, LanguageFor("").Tag)
}

// TestLanguage tests an index in a language with no rules,
// and in one that is added.
func TestLanguage(t *testing.T) {
	search := func(language, s string) string {
		ix := NewIndex(language)
		ix.AddDoc("Häuser", "h", []Section{{Text: "Der Garten hinter den Häusern, the user's running."}})
		ix.AddDoc("漢字", "k", []Section{{Text: "日本語の文章"}})
		ix.Finish()
		var res []string
		for _, r := range ix.Search(s, 10, false) {
			res = append(res, r.Doc.URL+": "+r.Snippet)
		}
		return strings.Join(res, " ")
	}
	text := "h: Der Garten hinter den Häusern, the user&#39;s running."
	bold := func(w string) string { return strings.Replace(text, w, "<b>"+w+"</b>", 1) }

	assert.Equal(t, bold("Garten"), search("xx", "garten "))
	assert.Equal(t, bold("Garten"), search("xx", "gart"), "as it is typed")
	assert.Equal(t, bold("the"), search("xx", "the "), "no stop words")
	assert.Equal(t, "", search("xx", "runs "), "no stemming")
	assert.Equal(t, bold("running"), search("en", "runs "))
	assert.Equal(t, "", search("en", "the "))
	assert.Equal(t, "k: 日<b>本</b>語の文章", search("xx", "本"))

	AddLanguage(&Language{Tag: "x-test", StopWords: map[string]bool{"der": true, "den": true},
		Stem: func(w string) string { return strings.TrimSuffix(strings.TrimSuffix(w, "n"), "er") }})
	defer delete(languages, "x-test")
	assert.Equal(t, bold("Häusern"), search("x-test-DE", "häus "))
	assert.Equal(t, "", search("x-test", "der "))
}

func TestForms(t *testing.T) {
	AddLanguage(&Language{Tag: "x-test", StopWords: map[string]bool{"der": true, "a": true},
		Stem: func(w string) string { return strings.TrimSuffix(w, "s") }})
	defer delete(languages, "x-test")
	ix := NewIndex("x-test")
	ix.AddDoc("Tests", "t", []Section{{Text: "der Autos auto cats"}, {Heading: "Dogs", Text: "one"}})
	ix.Finish()
	assert.Equal(t, " a der\nauto autos\ncat cats\ndog dogs\ntest tests", ix.Forms)
	assert.Equal(t, []string{"auto", "cat", "dog", "one", "test"}, ix.Terms)
}

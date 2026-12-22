// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pagesearch

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStem(t *testing.T) {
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
		assert.Equal(t, s, Stem(w), w)
	}
}

func TestTerms(t *testing.T) {
	assert.Equal(t, []string{"user", "button", "core", "newbutton", "clicklisten", "don"}, Terms("The user's buttons: core.NewButton(b), a ClickListener; don't"))
}

func TestHTMLSections(t *testing.T) {
	secs := HTMLSections([]byte(`<p>The <b>le</b>ad &amp; more.</p>
<h2 id="first-one">First <code>one</code></h2><p>Text</p><ul><li>a</li><li>b</li></ul>
<style>p { }</style><span class="math inline">\(x\)</span><p><span class="math display">\[ y <span>z</span> \]</span></p>
<img src="x.png" alt="A caption"><h3 id="empty">Empty</h3><h2 id="last">Last</h2>end`))
	assert.Equal(t, []Section{
		{Text: "The lead & more."},
		{Heading: "First one", ID: "first-one", Text: `Text a b \(x\) A caption`},
		{Heading: "Empty", ID: "empty"},
		{Heading: "Last", ID: "last", Text: "end"},
	}, secs)
}

// testIndex returns an index of a few pages, saved and loaded as JSON.
func testIndex(t *testing.T) *Index {
	ix := NewIndex()
	add := func(name, url, html string) { ix.AddPage(name, url, HTMLSections([]byte(html))) }
	add("Home", "", "<p>Welcome to the documentation, with buttons and more.</p>")
	add("Button", "button", `<p>A <b>button</b> is a widget that the user clicks.</p>
<h2 id="icons">Icons</h2><p>A button can have an icon, such as <code>icons.Send</code>.</p>
<h2 id="events">Events</h2><p>Running code when the user clicks it: configure an OnClick listener, running late.</p>`)
	add("Text field", "text-field", `<p>A widget for editing a line of text.</p><h2 id="validation">Validation</h2><p>The text can be validated &lt;here&gt;.</p>`)
	add("Empty", "empty", "")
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
			res = append(res, strings.TrimSuffix(r.Page.URL+"#"+r.Section.ID, "#"))
		}
		return strings.Join(res, " ")
	}
	assert.Equal(t, "button button#icons button#events ", search("button"), "the page itself, its sections, and then others")
	assert.Equal(t, "button button#icons button#events ", search("butt"), "as it is typed")
	assert.Equal(t, "", search("butt "), "a whole word")
	assert.Equal(t, "button#events", search("runs"), "stemmed")
	assert.Equal(t, "button#events", search("configuri"), "between the stem and the word")
	assert.Equal(t, "button#icons", search("button icon"))
	assert.Equal(t, "button#icons", search("icons.Send"))
	assert.Equal(t, "button#events", search("widget listener"), "in different sections of a page")
	assert.Equal(t, "", search("validated button"), "in different pages")
	assert.Equal(t, "button#events", search(`"running late"`))
	assert.Equal(t, "", search(`"late running"`))
	assert.Equal(t, "button#events", search(`"running la`), "as it is typed")
	assert.Equal(t, "text-field", search("widget -clicks"))
	assert.Equal(t, "empty", search("empty"), "a page without text")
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
			res = append(res, r.Page.URL+"#"+r.Section.ID+": "+r.Snippet)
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
	text := strings.Repeat("filler words ", 30) + "the match is here " + strings.Repeat("and more filler ", 30)
	s := snippet(text, map[string]bool{"match": true}, nil)
	assert.Contains(t, s, "the <b>match</b> is here")
	assert.True(t, strings.HasPrefix(s, "…") && strings.HasSuffix(s, "…"), s)
	assert.Less(t, len(s), 220)
	long := strings.Repeat("é", 200)
	assert.Equal(t, strings.Repeat("é", 90)+"…", snippet(long, nil, nil))
}

func TestMatches(t *testing.T) {
	text := "Écrit: Buttons and a button, run or -running."
	words := func(search string, matchCase bool) []string {
		var res []string
		for _, m := range Matches(text, search, matchCase) {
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

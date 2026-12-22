// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package web

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cogentcore.org/core/text/textindex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// searchRunJS runs the search.js file given by its first argument, prints
// the terms of the texts in the index, and then the
// results of the searches.
const searchRunJS = `
const fs = require("fs");
const [index, searches] = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
(0, eval)(fs.readFileSync(process.argv[3], "utf8"));
const s = globalThis.ccSearch;
console.log(JSON.stringify({
  Terms: index.Sections.map((sec) => s.terms(index, sec.Text).join(" ")),
  Results: searches.map((q) => s.search(index, q, 20).map((r) =>
    ({ URL: r.doc.URL, ID: r.section.ID || "", Score: r.score, Snippet: r.snippet }))),
}));`

// TestSearchJS tests that search.js finds the same results in the docs of
// Cogent Core as the textindex package, with the rules of
// English, those of a language that has none, and those of another one,
// none of which are in search.js.
func TestSearchJS(t *testing.T) {
	textindex.AddLanguage(&textindex.Language{Tag: "x-test", StopWords: map[string]bool{"button": true, "constructor": true},
		Stem: func(w string) string { return w[:min(len(w), 6)] }})
	for _, language := range []string{"en-US", "xx", "x-test"} {
		t.Run(language, func(t *testing.T) { testSearchJS(t, language) })
	}
}

func testSearchJS(t *testing.T, language string) {
	js, err := exec.LookPath("node")
	if err != nil {
		js, err = exec.LookPath("bun")
	}
	if err != nil {
		t.Skip("needs node or bun")
	}

	// The text of the docs is searched as it is written, which has more
	// kinds of characters than when it is rendered.
	files, err := filepath.Glob("../../docs/content/*.md")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	ix := textindex.NewIndex(language)
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		var secs []textindex.Section
		for i, s := range strings.Split(string(b), "\n## ") {
			head, text, _ := strings.Cut(s, "\n")
			if i == 0 {
				head, text = "", s
			}
			secs = append(secs, textindex.Section{Heading: head, ID: head, Text: text})
		}
		name := strings.TrimSuffix(filepath.Base(f), ".md")
		ix.AddDoc(name, name, secs)
	}
	ix.AddDoc("Unicode", "unicode", []textindex.Section{{Text: "naïve Schrödinger’s ÉCOLE 漢字かな x² don't <b>&\"' " + strings.Repeat("é", 300)}})
	ix.Finish()

	searches := []string{"button", "butt", "button ", "running", "text field style", "the", "", "a b", "icon button color",
		`"text field"`, `"text fie`, "button -icon", `button -"text field"`, "naive", "naïve", "schrödinger", "école", "漢字", "字", "x²",
		"core.NewButton", "set text", "web wasm js", "événement", "don't", "user's", `-`, `"`, "th", "s", "SetText(", "generation of pages"}

	// Words that are not in the docs are found by how they start in js, instead
	// of by their stems, with lower scores.
	other := map[string]bool{"configuri": true, "buttoned ": true, "configures ": true}
	if language == "en-US" {
		searches = slices.AppendSeq(searches, maps.Keys(other))
	}

	dir := t.TempDir()
	in, err := json.Marshal([]any{ix, searches})
	require.NoError(t, err)
	run, data := filepath.Join(dir, "run.js"), filepath.Join(dir, "in.json")
	require.NoError(t, os.WriteFile(run, []byte(searchRunJS), 0666))
	require.NoError(t, os.WriteFile(data, in, 0666))
	cmd := exec.Command(js, run, data, "embed/search.js")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	require.NoError(t, err)

	type result struct {
		URL, ID, Snippet string
		Score            float64
	}
	var got struct {
		Terms   []string
		Results [][]result
	}
	require.NoError(t, json.Unmarshal(out, &got))
	n := 0
	for i, s := range ix.Sections {
		want := textindex.LanguageFor(language).Terms(s.Text)
		assert.Equal(t, strings.Join(want, " "), got.Terms[i])
	}
	for i, s := range searches {
		want := []result{}
		for _, r := range ix.Search(s, 20, false) {
			want = append(want, result{r.Doc.URL, r.Section.ID, r.Snippet, r.Score})
		}
		require.Len(t, got.Results[i], len(want), s)
		for j, w := range want {
			g := got.Results[i][j]
			if !other[s] {
				assert.Less(t, math.Abs(w.Score-g.Score), 1e-9, s)
			}
			w.Score, g.Score = 0, 0
			if strings.ContainsFunc(w.Snippet, func(r rune) bool { return r >= 0x80 && r != '…' }) {
				w.Snippet, g.Snippet = "", "" // the lengths are in bytes, and UTF-16 units in js
			}
			assert.Equal(t, w, g, s)
		}
		n += len(want)
	}
	assert.Greater(t, n, 100)
}

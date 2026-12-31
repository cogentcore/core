// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"encoding/json"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/cmd/config"
	"github.com/stretchr/testify/assert"
)

func TestTranslate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "myapp")
	t.Chdir(filepath.Dir(dir))
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "testdata"), 0750))
	t.Chdir(dir)
	write := func(file, src string) {
		assert.NoError(t, os.WriteFile(file, []byte(src), 0666))
	}
	read := func(lang string) map[string]*translate.Message {
		b, err := os.ReadFile(filepath.Join("translations", lang+".json"))
		assert.NoError(t, err)
		c := &translate.Catalog{}
		assert.NoError(t, json.Unmarshal(b, c))
		res := map[string]*translate.Message{}
		for _, m := range c.Messages {
			res[m.Source+m.Context] = m
		}
		return res
	}
	write("testdata/no.go", `package no; func f() { x.SetText("No") }`)
	write("main.go", `package main
func f() {
	core.NewButton(b).SetText("Save").SetTooltip("Save the " + "file").SetIcon("icon")
	core.NewText(b).SetText("Hello " + name)
	core.NewText(b).SetText("--")
	core.ErrorSnackbar(b, err, "Error saving")
	core.MessageSnackbar(b, translate.Plural(n, "%d file", "%d files", n))
	ch.SetItems([]core.ChooserItem{{Value: "v", Text: "One"}, core.ChooserItem{Text: "Two"}}...)
}`)
	c := &config.Config{Translate: config.Translate{Languages: []string{"de"}, Dir: "translations"}}
	assert.NoError(t, Translate(c))
	b, err := os.ReadFile("translations/embed.go")
	assert.NoError(t, err)
	assert.NotContains(t, string(b), "go:build")
	assert.Contains(t, string(b), "translate.Add(files)")
	assert.NoFileExists(t, "translations/url.go")
	en := read("en")
	assert.Len(t, en, 6)
	for _, s := range []string{"Save", "Save the file", "Error saving", "%d file", "One", "Two"} {
		if assert.Contains(t, en, s) {
			assert.Equal(t, []string{"myapp/main.go"}, en[s].Files)
		}
	}
	assert.Equal(t, "%d files", en["%d file"].Plural)

	// translations are kept, and those that are not used are marked
	write("translations/de.json", `{"Messages": [
		{"Source": "Save", "Text": "Speichern", "Status": "reviewed"},
		{"Source": "Save", "Context": "myapp", "Text": "Sichern"},
		{"Source": "One", "Text": "Eins", "Status": "draft"},
		{"Source": "Two"}]}`)
	write("main.go", `package main; func f() { core.NewButton(b).SetText("Save").SetTooltip("New") }`)
	c.Translate.Languages = nil
	c.Translate.URL = "https://example.com/translations"
	assert.NoError(t, Translate(c))
	de := read("de")
	b, err = os.ReadFile("translations/url.go")
	assert.NoError(t, err)
	assert.Contains(t, string(b), `translate.AddURL("https://example.com/translations", "de")`)
	assert.Contains(t, string(b), "//go:build !embedtranslations")
	b, err = os.ReadFile("translations/embed.go")
	assert.NoError(t, err)
	assert.Contains(t, string(b), "//go:build embedtranslations")
	assert.Len(t, de, 4)
	assert.Equal(t, translate.Reviewed, de["Save"].Status)
	assert.Equal(t, "Sichern", de["Savemyapp"].Text)
	assert.Equal(t, translate.Unused, de["One"].Status)
	assert.Equal(t, "", de["New"].Text)

	write("main.go", `package main; func f() { core.NewButton(b).SetText("One") }`)
	assert.NoError(t, Translate(c))
	assert.Equal(t, translate.Draft, read("de")["One"].Status)
}

// TestTranslateLabels tests that the text that widgets make from
// names and documentation is collected for core: the settings,
// their enums, and the functions of buttons.
func TestTranslateLabels(t *testing.T) {
	t.Chdir("..")
	tx := &textCollector{fset: token.NewFileSet(), messages: map[string]*translate.Message{}}
	exclude := []string{"docs", "filetree", "text/token"}
	assert.NoError(t, tx.collectLabels(func(path string) bool { return skipText(path, exclude) }))
	has := func(s string) bool { return tx.messages[s+"\x00"] != nil }
	for _, s := range []string{
		"Appearance", "The look of all apps: the color theme, zoom, spacing, and fonts", // the settings
		"Font size", "Double click interval", "the color theme", // fields
		"Auto", "Dark", // enums
		"Settings data",                          // a struct with a button
		"Save screen zoom", "New folder", "Name", // functions and arguments
	} {
		assert.True(t, has(s), s)
	}
	assert.Equal(t, []string{"core/settings.go"}, tx.messages["Theme\x00"].Files)
	for _, s := range []string{
		"Object fit",            // of the inspector
		"Add to VCS selected",   // excluded
		"Store user prefs path", // not used
	} {
		assert.False(t, has(s), s)
	}
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"encoding/json"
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
	assert.FileExists(t, "translations/translations.go")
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
	assert.NoError(t, Translate(c))
	de := read("de")
	assert.Len(t, de, 4)
	assert.Equal(t, translate.Reviewed, de["Save"].Status)
	assert.Equal(t, "Sichern", de["Savemyapp"].Text)
	assert.Equal(t, translate.Unused, de["One"].Status)
	assert.Equal(t, "", de["New"].Text)

	write("main.go", `package main; func f() { core.NewButton(b).SetText("One") }`)
	assert.NoError(t, Translate(c))
	assert.Equal(t, translate.Draft, read("de")["One"].Status)
}

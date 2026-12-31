// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package translate

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
)

// setCatalogs sets the only sources for a test, one for each language.
func setCatalogs(t *testing.T, cs map[string]*Catalog) {
	old := sources
	sources = nil
	for l, c := range cs {
		AddCatalog(l, c)
	}
	t.Cleanup(func() {
		SetLanguage(SourceLanguage)
		sources = old
	})
}

func TestText(t *testing.T) {
	setCatalogs(t, nil)
	assert.NoError(t, Add(fstest.MapFS{
		"en.json": {Data: []byte(`{"Messages": [{"Source": "Save"}, {"Source": "New"}]}`)},
		"de.json": {Data: []byte(`{"Messages": [{"Source": "Save", "Text": "Speichern"}, {"Source": "New"}, {"Source": "Old", "Text": "Alt", "Status": "unused"}]}`)},
	}))
	assert.Equal(t, []string{"de"}, Languages())
	assert.Equal(t, "Save", Text("Save"))

	SetLanguage("de-AT")
	assert.Equal(t, "de", Language())
	assert.Equal(t, "Speichern", Text("Save"))
	assert.Equal(t, "New", Text("New"), "no translation yet")
	assert.Equal(t, "Alt", Text("Old"), "of an earlier version")
	assert.Equal(t, "Other", Text("Other"))

	// an app has priority, for the current language too
	AddCatalog("de", &Catalog{Messages: []*Message{{Source: "Save", Text: "Sichern"}}})
	assert.Equal(t, "Sichern", Text("Save"))

	SetLanguage("fr")
	assert.Equal(t, SourceLanguage, Language())
	assert.Equal(t, "Save", Text("Save"))

	SetLanguage(TestLanguage)
	assert.Equal(t, "[Šávé ~~]", Text("Save"))
	assert.Equal(t, "Other", Text("Other"), "not in the catalog")

	assert.Error(t, Add(fstest.MapFS{"it.json": {Data: []byte(`{`)}}))
}

func TestTextIn(t *testing.T) {
	setCatalogs(t, map[string]*Catalog{"de": {Messages: []*Message{
		{Source: "Open", Text: "Öffnen"},
		{Source: "Open", Context: "door", Text: "Offen"},
		{Source: "Open", Context: "door/lock.key.go", Text: "Auf"},
		{Source: "Only", Context: "door", Text: "Nur"},
	}}})
	SetLanguage("de")
	in := func(text string, places ...string) string {
		return TextIn(text, slices.Values(places))
	}
	assert.Equal(t, "Öffnen", in("Open"))
	assert.Equal(t, "Öffnen", in("Open", "frame", "window-main-go-12"))
	assert.Equal(t, "Offen", in("Open", "frame", "door-main-go-12"))
	assert.Equal(t, "Auf", in("Open", "frame", "door-lock-key-go-12"))
	assert.Equal(t, "Offen", in("Open", "door-main-go-12", "door-lock-key-go-12"), "the innermost")
	assert.Equal(t, "Öffnen", in("Open", "doorbell-main-go-12", "door"))
	assert.Equal(t, "Only", in("Only", "window-main-go-12"))
	assert.Equal(t, "Nur", in("Only", "door-main-go-12"))
}

func TestPlural(t *testing.T) {
	file := func(forms map[string]string) *Message {
		return &Message{Source: "%d file in %s", Plural: "%d files in %s", Forms: forms}
	}
	setCatalogs(t, map[string]*Catalog{
		"en": {Messages: []*Message{file(nil)}},
		"pl": {Messages: []*Message{file(map[string]string{One: "%d plik w %s", Few: "%d pliki w %s", Many: "%d plików w %s"})}},
		"ja": {Messages: []*Message{file(map[string]string{Other: "%[2]sに%[1]dファイル"})}},
	})
	files := func(n int) string { return Plural(n, "%d file in %s", "%d files in %s", n, "a") }
	assert.Equal(t, "1 file in a", files(1))
	assert.Equal(t, "0 files in a", files(0))
	SetLanguage("pl")
	assert.Equal(t, "1 plik w a", files(1))
	assert.Equal(t, "22 pliki w a", files(22))
	assert.Equal(t, "12 plików w a", files(12))
	SetLanguage("ja")
	assert.Equal(t, "aに1ファイル", files(1))
	SetLanguage(TestLanguage)
	assert.Equal(t, "[2 fíłéš íñ a ~~~~]", files(2))
}

// TestPluralForms tests that the forms of
// each language are the ones that numbers have.
func TestPluralForms(t *testing.T) {
	for _, l := range []string{"en", "de", "fr", "pt", "ja", "ru", "uk", "pl", "cs", "hr", "lt", "lv", "ro", "sl", "he", "ar"} {
		has := map[string]bool{}
		for n := range 201 {
			has[pluralForm(l, n)] = true
		}
		var forms []string
		for _, f := range []string{Zero, One, Two, Few, Many, Other} {
			if has[f] {
				forms = append(forms, f)
			}
		}
		assert.Equal(t, PluralForms(l), forms, l)
	}
}

func TestMatch(t *testing.T) {
	av := []string{"de", "pt", "pt-BR", "zh-Hans", "zh-Hant"}
	for tag, want := range map[string]string{
		"de": "de", "de_CH": "de", "DE-at": "de", "pt-BR": "pt-BR", "pt-PT": "pt", "fr": "en", "": "en", "en-US": "en",
		"zh": "zh-Hans", "zh-CN": "zh-Hans", "zh-TW": "zh-Hant", "zh-Hant-HK": "zh-Hant", "zh-Hans-HK": "zh-Hans",
		"en-XA": "en-XA",
	} {
		assert.Equal(t, want, match(tag, av), tag)
	}
	av = []string{"he", "nb", "pt-BR", "zh-Hans"}
	for tag, want := range map[string]string{
		"pt": "pt-BR", "pt-PT": "pt-BR", "iw_IL": "he", "no": "nb", "nn-NO": "nb", "zh-TW": "en", "en-XA": "en-XA", "en-GB": "en",
	} {
		assert.Equal(t, want, match(tag, av), tag)
	}
}

func TestTestText(t *testing.T) {
	assert.Equal(t, `[<a href="x">Łíñk</a> &amp; %[1]s, %.4g ~~~]`, testText(`<a href="x">Link</a> &amp; %[1]s, %.4g`))
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package translate translates the text of user interfaces, using the
// text in the source code (typically English) as the key.
//
// The widgets of [cogentcore.org/core/core] translate the text that they
// display themselves (see abilities.Translate), so that most code does not
// use this package directly. Text that is built from parts needs [Sprintf]
// or [Plural], for the whole sentence to be translated.
//
// The translations are in catalogs, made from the source code by the
// core translate command, one for each language (see [Catalog]).
package translate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// SourceLanguage is the language of the text in source code.
const SourceLanguage = "en"

// TestLanguage is a language for testing: text that can be translated is
// displayed with accents and is longer, in brackets, so that text that is
// not translated, or that does not fit when it is longer, is easy to see.
// It is the standard code for this.
const TestLanguage = "en-XA"

var (
	// mu protects sources and the setting of current.
	mu sync.Mutex

	// sources are where the catalogs are from, in the order added.
	sources []*source

	// current has the translations of the current language,
	// or nil if text is not translated.
	current atomic.Pointer[table]
)

// table has the translations of a language.
type table struct {
	language string
	messages map[string][]*Message
}

// Add adds the catalogs in the root directory of the given file system,
// each named by its language, as de.json. If several catalogs have a
// translation of the same text for the same context, the last one added is
// used, so that those of an app have priority over those of the packages
// that it imports.
func Add(fsys fs.FS) error {
	files, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return err
	}
	var errs []error
	for _, file := range files {
		b, err := fs.ReadFile(fsys, file)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		c := &Catalog{}
		if err := json.Unmarshal(b, c); err != nil {
			errs = append(errs, fmt.Errorf("translate: catalog %q: %w", file, err))
			continue
		}
		AddCatalog(strings.TrimSuffix(path.Base(file), ".json"), c)
	}
	return errors.Join(errs...)
}

// AddCatalog adds the given catalog for the given language (see [Add]).
func AddCatalog(language string, c *Catalog) {
	mu.Lock()
	defer mu.Unlock()
	sources = append(sources, &source{catalogs: map[string]*Catalog{language: c}})
	updateTable()
}

// Languages returns the languages that there are translations for, in
// alphabetical order, not including [SourceLanguage] and [TestLanguage].
func Languages() []string {
	mu.Lock()
	defer mu.Unlock()
	return languages()
}

// languages is [Languages] with the lock held.
func languages() []string {
	has := map[string]bool{}
	for _, src := range sources {
		for l := range src.catalogs {
			has[l] = true
		}
		for _, l := range src.languages {
			has[l] = true
		}
	}
	delete(has, SourceLanguage)
	return slices.Sorted(maps.Keys(has))
}

// Language returns the language that text is translated to,
// which is [SourceLanguage] if it is not translated.
func Language() string {
	if t := current.Load(); t != nil {
		return t.language
	}
	return SourceLanguage
}

// SetLanguage sets the language that text is translated to: the one of
// [Languages] that is the best match for the given language tag, as de for
// de-AT. If there is none, text is not translated. Translations that are
// downloaded (see [AddURL]) are used once they are there (see [OnLoad]).
func SetLanguage(tag string) {
	mu.Lock()
	defer mu.Unlock()
	l := match(tag, languages())
	if l == SourceLanguage {
		current.Store(nil)
		return
	}
	if t := current.Load(); t == nil || t.language != l {
		current.Store(&table{language: l})
	}
	loadSources()
	updateTable()
}

// updateTable makes the table of the current language again, for
// sources that have changed, with the lock held.
func updateTable() {
	if t := current.Load(); t != nil {
		current.Store(newTable(t.language))
	}
}

// match returns the best match of the given available languages for the
// given language tag, or [SourceLanguage] if there is none.
func match(tag string, available []string) string {
	tag = strings.ReplaceAll(tag, "_", "-")
	if strings.EqualFold(tag, TestLanguage) {
		return TestLanguage
	}
	parts := strings.Split(tag, "-")
	if l, ok := languageAliases[strings.ToLower(parts[0])]; ok {
		parts[0] = l
	}
	if strings.EqualFold(parts[0], "zh") {
		// the script matters more than the region, which implies it
		script := "Hans"
		for _, p := range parts[1:] {
			switch strings.ToLower(p) {
			case "hant", "tw", "hk", "mo":
				script = "Hant"
			}
			if strings.EqualFold(p, "hans") {
				script = "Hans"
				break
			}
		}
		parts = []string{"zh", script}
	}
	for n := len(parts); n > 0; n-- {
		sub := strings.Join(parts[:n], "-")
		for _, l := range available {
			if strings.EqualFold(l, sub) {
				return l
			}
		}
	}
	if parts[0] != "zh" { // the language of another region, as pt-BR for pt-PT
		for _, l := range available {
			if strings.EqualFold(baseLanguage(l), parts[0]) {
				return l
			}
		}
	}
	return SourceLanguage
}

// languageAliases are the tags of the translations for other tags that
// systems have for a language: old ones, and those of Norwegian.
var languageAliases = map[string]string{"iw": "he", "in": "id", "no": "nb", "nn": "nb"}

// newTable returns the table for the given language, with the lock held.
func newTable(language string) *table {
	t := &table{language: language, messages: map[string][]*Message{}}
	for _, src := range sources {
		c := src.catalogs[t.catalogLanguage()]
		if c == nil {
			continue
		}
		for _, m := range c.Messages {
			if language != TestLanguage && !m.Translated() {
				continue
			}
			ms := t.messages[m.Source]
			i := slices.IndexFunc(ms, func(o *Message) bool { return o.Context == m.Context })
			if i >= 0 {
				ms[i] = m
			} else {
				t.messages[m.Source] = append(ms, m)
			}
		}
	}
	return t
}

// catalogLanguage returns the language of the catalogs that the table is
// made from: that of the source for the [TestLanguage], which has all of the
// text that can be translated.
func (t *table) catalogLanguage() string {
	if t.language == TestLanguage {
		return SourceLanguage
	}
	return t.language
}

// Text returns the translation of the given text to the current language,
// or the text itself if there is none.
func Text(text string) string {
	return TextIn(text, nil)
}

// Mark returns the given text as it is. It marks the text for the core
// translate command to collect it, for text that is translated later, as when
// a widget displays it, where the command does not find it otherwise.
func Mark(text string) string {
	return text
}

// TextIn is [Text] for a text in the given places in the source code, from
// the most to the least specific one, which are only used if there is more
// than one translation of the text (see [Message.Context]). The places are
// in the form of tree.AutoPlanName: directory-file-go-line.
func TextIn(text string, places iter.Seq[string]) string {
	t := current.Load()
	if t == nil || text == "" {
		return text
	}
	m := t.message(text, places)
	switch {
	case m == nil:
		return text
	case t.language == TestLanguage:
		return testText(text)
	case m.Text == "": // only has plural forms
		return text
	}
	return m.Text
}

// message returns the message for the given text, or nil if there is none.
func (t *table) message(text string, places iter.Seq[string]) *Message {
	ms := t.messages[text]
	if len(ms) == 0 {
		return nil
	}
	if places != nil && (len(ms) > 1 || ms[0].Context != "") {
		for p := range places {
			var pkg *Message
			for _, m := range ms {
				switch m.in(p) {
				case inFile:
					return m
				case inPackage:
					pkg = m
				}
			}
			if pkg != nil {
				return pkg
			}
		}
	}
	for _, m := range ms {
		if m.Context == "" {
			return m
		}
	}
	return nil
}

// Sprintf returns the text formatted as with [fmt.Sprintf], using the
// translation of the format, which can have the arguments in another order,
// as in %[2]s. It must be called again when the language changes, as in an
// Updater of a widget.
func Sprintf(format string, args ...any) string {
	return fmt.Sprintf(Text(format), args...)
}

// Plural returns the text for the given number of things formatted as with
// [fmt.Sprintf], using the first format for one thing and the other one for
// other numbers, or their translation, which can have more forms:
//
//	translate.Plural(n, "%d file", "%d files", n)
func Plural(n int, one, other string, args ...any) string {
	format := other
	if n == 1 || n == -1 {
		format = one
	}
	t := current.Load()
	if t == nil {
		return fmt.Sprintf(format, args...)
	}
	m := t.message(one, nil)
	switch {
	case m == nil || m.Plural != other:
	case t.language == TestLanguage:
		format = testText(format)
	default:
		if f := m.Forms[pluralForm(t.language, n)]; f != "" {
			format = f
		} else if f := m.Forms[Other]; f != "" {
			format = f
		}
	}
	return fmt.Sprintf(format, args...)
}

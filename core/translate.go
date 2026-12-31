// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"strings"

	"cogentcore.org/core/base/translate"
	_ "cogentcore.org/core/docs/translations" // of the text of core
	"cogentcore.org/core/styles/abilities"
)

func init() {
	translate.OnLoad = UpdateAll
}

// translate returns the translation of the given text of the widget to the
// language of the user, or the text itself if there is none, or if the
// widget does not have the [abilities.Translate] ability.
func (wb *WidgetBase) translate(text string) string {
	if !wb.AbilityIs(abilities.Translate) {
		return text
	}
	return translate.TextIn(text, wb.sourcePlaces)
}

// translateTooltip returns the translation of the given tooltip of the
// widget, as [WidgetBase.translate]. The notes in brackets that it can start
// with, as (Default: 10), are translated separately from the rest of it.
func (wb *WidgetBase) translateTooltip(tooltip string) string {
	if !wb.AbilityIs(abilities.Translate) || translate.Language() == translate.SourceLanguage {
		return tooltip
	}
	if tr := wb.translate(tooltip); tr != tooltip {
		return tr
	}
	res := ""
	for {
		note, rest, ok := cutNote(tooltip)
		if !ok {
			break
		}
		if def, ok := strings.CutPrefix(note, "(Default: "); ok {
			note = translate.Sprintf("(Default: %s)", strings.TrimSuffix(def, ")"))
		} else {
			note = wb.translate(note)
		}
		res += note + " "
		tooltip = rest
	}
	return strings.TrimSuffix(res+wb.translate(tooltip), " ")
}

// cutNote returns the note in brackets that the given text starts with,
// and the text after it, and whether there is one.
func cutNote(text string) (note, rest string, ok bool) {
	if text == "" || text[0] != '(' && text[0] != '[' {
		return "", text, false
	}
	depth := 0
	for i := range len(text) {
		switch text[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		}
		if depth == 0 {
			return text[:i+1], strings.TrimPrefix(text[i+1:], " "), true
		}
	}
	return "", text, false
}

// translateTitle returns the translation of the given title of a window or
// dialog. The parts of the title of a value, as in Text • Size (Number),
// are translated separately (see [joinValueTitle]).
func translateTitle(title string) string {
	if translate.Language() == translate.SourceLanguage {
		return title
	}
	if tr := translate.Text(title); tr != title {
		return tr
	}
	parts := strings.Split(title, " • ")
	for i, p := range parts {
		tr := translate.Text(p)
		if before, in, ok := strings.Cut(strings.TrimSuffix(p, ")"), " ("); ok && tr == p && strings.HasSuffix(p, ")") {
			tr = translate.Text(before) + " (" + translate.Text(in) + ")"
		}
		parts[i] = tr
	}
	return strings.Join(parts, " • ")
}

// sourcePlaces yields the places in the source code where the widget and
// those that it is in were made, for those that have it in their name
// (see [tree.AutoPlanName]), from the innermost to the outermost, going from
// a popup or dialog to the widget that opened it, for [translate.TextIn].
func (wb *WidgetBase) sourcePlaces(yield func(place string) bool) {
	for wb != nil {
		if !isDisplayPart(wb.Name) && !yield(wb.Name) {
			return
		}
		if pw := wb.parentWidget(); pw != nil {
			wb = pw
			continue
		}
		if wb.Scene == nil || wb.Scene.Stage == nil || wb.Scene.Stage.Context == nil {
			return
		}
		ctx := wb.Scene.Stage.Context.AsWidget()
		if ctx.Scene == wb.Scene {
			return
		}
		wb = ctx
	}
}

// displayParts are the starts of the names of the parts of widgets that
// display the text that those have, which is not from where they are made.
var displayParts = []string{"core-button-go-", "core-chooser-go-", "core-switch-go-", "core-switches-go-", "core-tabs-go-", "core-form-go-", "core-bars-go-"}

// isDisplayPart returns whether the given name is of one of [displayParts].
func isDisplayPart(name string) bool {
	if !strings.HasPrefix(name, "core-") {
		return false
	}
	for _, p := range displayParts {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// LanguageName is the tag of the language that the text of user interfaces
// is translated to, as de or zh-Hans, or "" for that of the system
// (see [AppearanceSettingsData.Language]).
type LanguageName string

// tag returns the tag of the language, using that of the system for "".
func (ln LanguageName) tag() string {
	if ln == "" {
		return string(TheApp.SystemLocale())
	}
	return string(ln)
}

// languageNames are the names of languages in themselves, by their tags,
// for the users who know them, whatever the current language is.
var languageNames = map[string]string{
	"ar": "العربية", "bg": "Български", "bn": "বাংলা", "cs": "Čeština", "da": "Dansk",
	"de": "Deutsch", "el": "Ελληνικά", "en": "English", "es": "Español", "et": "Eesti",
	"fa": "فارسی", "fi": "Suomi", "fr": "Français", "he": "עברית", "hi": "हिन्दी",
	"hr": "Hrvatski", "hu": "Magyar", "id": "Bahasa Indonesia", "it": "Italiano",
	"ja": "日本語", "ko": "한국어", "lt": "Lietuvių", "lv": "Latviešu", "nb": "Norsk bokmål",
	"nl": "Nederlands", "pl": "Polski", "pt": "Português", "pt-BR": "Português (Brasil)",
	"ro": "Română", "ru": "Русский", "sk": "Slovenčina", "sl": "Slovenščina",
	"sr": "Српски", "sv": "Svenska", "th": "ไทย", "tr": "Türkçe", "uk": "Українська",
	"ur": "اردو", "vi": "Tiếng Việt", "zh-Hans": "简体中文", "zh-Hant": "繁體中文",
}

// LanguageChooser represents a [LanguageName] with a chooser
// of the languages that there are translations for.
type LanguageChooser struct {
	Chooser
}

func (lc *LanguageChooser) Init() {
	lc.Chooser.Init()
	lc.ItemsFuncs = append(lc.ItemsFuncs, lc.setLanguages)
	lc.setLanguages()
}

// setLanguages sets the items of the chooser.
func (lc *LanguageChooser) setLanguages() {
	lc.Items = []ChooserItem{
		{Value: LanguageName(""), Text: "System", Tooltip: "Use the language of the system, if there are translations for it"},
		{Value: LanguageName(translate.SourceLanguage), Text: languageNames[translate.SourceLanguage]},
	}
	for _, l := range translate.Languages() {
		name := languageNames[l]
		if name == "" {
			name = l
		}
		lc.Items = append(lc.Items, ChooserItem{Value: LanguageName(l), Text: name})
	}
	lc.Items = append(lc.Items, ChooserItem{Value: LanguageName(translate.TestLanguage), Text: "Test", Tooltip: "For developers: show the text that can be translated with accents, and longer, in brackets"})
}

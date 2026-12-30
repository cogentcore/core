// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package translate

import (
	"strings"
)

// Catalog has the translations of the text of an app or module to a
// language. That of the [SourceLanguage] lists the text to translate,
// without any translations.
type Catalog struct {

	// Messages are the translations, in the order of their source text.
	Messages []*Message
}

// Message is a text and its translation.
type Message struct {

	// Source is the text in the source code.
	Source string

	// Plural is the source text for numbers other than one,
	// for the messages of [Plural].
	Plural string `json:",omitempty"`

	// Context is where in the source code the translation is for, if it is
	// not for all of the uses of the text: a directory name, as filetree, or
	// a file in it, as filetree/copypaste.go. A file has priority
	// over a directory, and both over a translation for all of the uses.
	Context string `json:",omitempty"`

	// Text is the translation, which is empty if there is none yet.
	Text string `json:",omitempty"`

	// Forms are the translations for the plural forms of the language, by
	// their names, for the messages of [Plural] (see [PluralForms]).
	Forms map[string]string `json:",omitempty"`

	// Status is the state of the translation.
	Status Status `json:",omitempty"`

	// Files are the files that use the text, for translators.
	Files []string `json:",omitempty"`
}

// Status is the state of the translation of a [Message].
type Status string

const (
	// Draft is a translation that no one who knows the language has
	// reviewed, as one made by a machine. It is used.
	Draft Status = "draft"

	// Reviewed is a translation that someone who knows the language
	// has written or reviewed.
	Reviewed Status = "reviewed"

	// Unused is a translation of a text that is no longer in the source
	// code, as when it has changed. It is kept for earlier versions of the
	// app, which can download it (see [AddURL]), and so that it can be used
	// for the new text.
	Unused Status = "unused"
)

// Translated returns whether the message has a translation.
func (m *Message) Translated() bool {
	if m.Plural != "" {
		return len(m.Forms) > 0
	}
	return m.Text != ""
}

// where is how specific the context of a message is for a place.
type where int32

const (
	notIn where = iota
	inPackage
	inFile
)

// in returns whether the context of the message is that of the given place,
// in the form of tree.AutoPlanName: directory-file-go-line.
func (m *Message) in(place string) where {
	if m.Context == "" {
		return notIn
	}
	i := strings.LastIndexByte(place, '-')
	if i < 0 {
		return notIn
	}
	file, isFile := strings.CutSuffix(place[:i], "-go")
	if !isFile {
		return notIn // another kind of name
	}
	if dir, name, ok := strings.Cut(m.Context, "/"); ok {
		name = strings.ReplaceAll(strings.TrimSuffix(name, ".go"), ".", "-")
		if file == strings.ReplaceAll(dir, ".", "-")+"-"+name {
			return inFile
		}
		return notIn
	}
	if strings.HasPrefix(file, strings.ReplaceAll(m.Context, ".", "-")+"-") {
		return inPackage
	}
	return notIn
}

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"

	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// setTestLanguage adds translations to a language that there are none for,
// and sets the setting to it for the test.
func setTestLanguage(t *testing.T) {
	translate.AddCatalog("eo", &translate.Catalog{Messages: []*translate.Message{
		{Source: "Open", Text: "Malfermi"},
		{Source: "Open", Context: "core/translate_test.go", Text: "Malfermita"},
		{Source: "Help", Text: "Helpo"},
	}})
	AppearanceSettings.Language = "eo"
	AppearanceSettings.Apply()
	t.Cleanup(func() {
		AppearanceSettings.Language = ""
		AppearanceSettings.Apply()
	})
}

// displayed returns the text that the given widget displays.
func displayed(w Widget) string {
	res := ""
	w.AsWidget().WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if tx, ok := cw.(*Text); ok && res == "" {
			res = tx.richText.String()
		}
		return tree.Continue
	})
	return res
}

func TestTranslate(t *testing.T) {
	setTestLanguage(t)
	b := NewBody()
	tx := NewText(b).SetText("Open")
	bt := NewButton(b).SetText("Open")
	bt.SetShortcut("Control+J").SetTooltip("Help")
	off := NewFrame(b)
	off.Styles.SetAbilities(false, abilities.Translate)
	offText := NewText(off).SetText("Open")
	tr := NewTree(b).SetText("Open")
	NewTree(tr).SetText("Open")
	data := "Open"
	bound := Bind(&data, NewText(b))
	ls := NewList(b).SetSlice(&[]string{"Open"}).SetReadOnly(true)
	fr := NewFrame(b)
	var in *Button
	fr.Maker(func(p *tree.Plan) {
		tree.Add(p, func(w *Button) {
			in = w
			w.SetText("Open")
		})
	})
	AssertRender(t, b, "translate/basic", func() {
		assert.Contains(t, displayed(tx), "Malfermi")
		assert.Equal(t, "Open", tx.Text)
		assert.Contains(t, displayed(bt), "Malfermi")
		assert.NotContains(t, displayed(bt), "Malfermita")
		assert.Contains(t, displayed(in), "Malfermita", "for the file")
		for _, w := range []Widget{offText, tr, bound, ls} {
			assert.NotContains(t, displayed(w), "Malfermi", w)
		}
		tip, _ := bt.WidgetTooltip(image.Point{})
		assert.Contains(t, tip, "] Helpo")

		// the setting applies to what is displayed
		AppearanceSettings.Language = ""
		AppearanceSettings.Apply()
		bt.Restyle()
		assert.NotContains(t, displayed(bt), "Malfermi")
	})
}

func TestLanguageChooser(t *testing.T) {
	setTestLanguage(t)
	b := NewBody()
	lang := LanguageName("")
	ch := Bind(&lang, NewValue(&lang, "", b).(*LanguageChooser))
	AssertRender(t, b, "translate/chooser", func() {
		assert.Equal(t, "System", ch.CurrentItem.Text)
		ch.SetCurrentValue(LanguageName("eo"))
		ch.UpdateChange()
		assert.Equal(t, LanguageName("eo"), lang)
	})
}
